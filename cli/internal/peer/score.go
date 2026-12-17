package peer

import (
	"fmt"
	"math"
	"sort"
	"strings"
	"time"
)

const PriorStrengthK = 5.0

type RankOptions struct {
	Dimension string
	Mode      TrustMode
	Repo      string
	Self      string
	Refresh   bool
	Now       time.Time
	Getenv    func(string) string
	LookPath  func(string) (string, error)
}

type RankedPeer struct {
	Peer              PeerSpec  `json:"peer"`
	Score             float64   `json:"score"`
	LivePrior         float64   `json:"live_prior"`
	HasPrior          bool      `json:"has_prior"`
	LocalPosterior    float64   `json:"local_posterior"`
	LocalSamples      int       `json:"local_samples"`
	PosteriorWeight   float64   `json:"posterior_weight"`
	Trust             TrustMode `json:"trust"`
	Eligible          bool      `json:"eligible"`
	NeedsTrust        bool      `json:"needs_trust,omitempty"`
	CooldownRemainSec int       `json:"cooldown_remaining_sec,omitempty"`
	CooldownReason    string    `json:"cooldown_reason,omitempty"`
	SkipReason        string    `json:"skip_reason,omitempty"`
}

type RankResult struct {
	Dimension   string       `json:"dimension"`
	Mode        TrustMode    `json:"mode"`
	Self        string       `json:"self,omitempty"`
	PriorsStale bool         `json:"priors_stale"`
	Recommended string       `json:"recommended,omitempty"`
	Candidates  []RankedPeer `json:"candidates"`
}

type StatsOptions struct {
	Dimension string
	Repo      string
	SinceDays int
	Now       time.Time
}

type PeerStat struct {
	Peer             string         `json:"peer"`
	Dimension        string         `json:"dimension"`
	Runs             int            `json:"runs"`
	OKRuns           int            `json:"ok_runs"`
	FailedRuns       int            `json:"failed_runs"`
	FeedbackRuns     int            `json:"feedback_runs"`
	FirstTryPasses   int            `json:"first_try_passes"`
	HighFrictionRuns int            `json:"high_friction_runs"`
	AvgFriction      float64        `json:"avg_friction"`
	AvgDurationMS    int64          `json:"avg_duration_ms"`
	PosteriorScore   float64        `json:"posterior_score"`
	ErrorKinds       map[string]int `json:"error_kinds,omitempty"`
}

func entryQuality(e TelemetryEntry) float64 {
	if !e.OK {
		return 0.0
	}
	base := 0.85
	if e.PassedFirstTry != nil {
		if *e.PassedFirstTry {
			base = 1.0
		} else {
			base = 0.6
		}
	}
	if e.UserFriction != nil {
		f := *e.UserFriction
		if f < 0 {
			f = 0
		}
		if f > 2 {
			f = 2
		}
		base -= 0.35 * float64(f)
	}
	if base < 0 {
		return 0
	}
	if base > 1 {
		return 1
	}
	return base
}

func round3(v float64) float64 {
	return math.Round(v*1000) / 1000
}

func lookupPrior(pf PriorsFile, hasPriors bool, p PeerSpec, dimension string) (float64, bool) {
	if !hasPriors {
		return 0.5, false
	}
	// Exact (harness, model_family, dimension) match first, then best score for (harness, dimension).
	best := -1.0
	for _, e := range pf.Entries {
		if e.Harness != p.Harness || e.Dimension != dimension {
			continue
		}
		if p.ModelFamily != "" && e.ModelFamily == p.ModelFamily {
			return e.Score, true
		}
		if e.Score > best {
			best = e.Score
		}
	}
	if best >= 0 {
		return best, true
	}
	return 0.5, false
}

func Rank(cfgDir string, opts RankOptions) (RankResult, error) {
	if err := ValidateSlug("dimension", opts.Dimension); err != nil {
		return RankResult{}, err
	}
	mode := opts.Mode
	if mode == "" {
		mode = ModeReadOnly
	}
	now := opts.Now
	if now.IsZero() {
		now = time.Now().UTC()
	}

	disc, err := Discover(cfgDir, DiscoverOptions{
		Refresh:  opts.Refresh,
		Self:     opts.Self,
		Now:      now,
		Getenv:   opts.Getenv,
		LookPath: opts.LookPath,
	})
	if err != nil {
		return RankResult{}, err
	}
	pf, hasPriors, err := LoadPriors(cfgDir)
	if err != nil {
		// Treat broken priors cache as stale rather than failing dispatch.
		hasPriors = false
	}
	priorsStale := !hasPriors || pf.IsStale(now)

	tf, err := LoadTrust(cfgDir)
	if err != nil {
		return RankResult{}, err
	}
	cf, err := LoadCooldowns(cfgDir)
	if err != nil {
		cf = CooldownFile{Peers: map[string]CooldownEntry{}}
	}
	tel, err := LoadTelemetry(cfgDir)
	if err != nil {
		return RankResult{}, err
	}

	type agg struct {
		n   int
		sum float64
	}
	byPeer := map[string]*agg{}
	for _, e := range tel {
		if e.Dimension != opts.Dimension {
			continue
		}
		a := byPeer[e.Peer]
		if a == nil {
			a = &agg{}
			byPeer[e.Peer] = a
		}
		a.n++
		a.sum += entryQuality(e)
	}

	var candidates []RankedPeer
	for _, p := range disc.Peers {
		if !p.Available {
			continue
		}
		prior, hasPrior := lookupPrior(pf, hasPriors, p, opts.Dimension)
		a := byPeer[p.ID]
		n := 0
		post := 0.0
		if a != nil && a.n > 0 {
			n = a.n
			post = a.sum / float64(a.n)
		}
		w := float64(n) / (float64(n) + PriorStrengthK)
		score := (1.0-w)*prior + w*post

		trust := tf.EffectiveTrust(opts.Repo, p.ID)
		remSec, coolReason := cf.RemainingSeconds(p.ID, now)

		rp := RankedPeer{
			Peer:              p,
			Score:             round3(score),
			LivePrior:         round3(prior),
			HasPrior:          hasPrior,
			LocalPosterior:    round3(post),
			LocalSamples:      n,
			PosteriorWeight:   round3(w),
			Trust:             trust,
			CooldownRemainSec: remSec,
			CooldownReason:    coolReason,
		}
		switch {
		case p.IsSelf:
			rp.SkipReason = "is_self"
		case trust == ModeDenied:
			rp.SkipReason = "trust_denied"
		case remSec > 0:
			rp.SkipReason = "cooldown"
		case !Allows(trust, mode):
			rp.NeedsTrust = true
			rp.SkipReason = "trust_required"
		default:
			rp.Eligible = true
		}
		candidates = append(candidates, rp)
	}

	sort.Slice(candidates, func(i, j int) bool {
		// Eligible first, then NeedsTrust, then skipped; within tier sort by Score desc, Samples desc, ID asc.
		tier := func(r RankedPeer) int {
			if r.Eligible {
				return 0
			}
			if r.NeedsTrust {
				return 1
			}
			return 2
		}
		ti, tj := tier(candidates[i]), tier(candidates[j])
		if ti != tj {
			return ti < tj
		}
		if candidates[i].Score != candidates[j].Score {
			return candidates[i].Score > candidates[j].Score
		}
		if candidates[i].LocalSamples != candidates[j].LocalSamples {
			return candidates[i].LocalSamples > candidates[j].LocalSamples
		}
		return candidates[i].Peer.ID < candidates[j].Peer.ID
	})

	recommended := ""
	if len(candidates) > 0 && candidates[0].Eligible {
		recommended = candidates[0].Peer.ID
	}
	return RankResult{
		Dimension:   opts.Dimension,
		Mode:        mode,
		Self:        disc.Self,
		PriorsStale: priorsStale,
		Recommended: recommended,
		Candidates:  candidates,
	}, nil
}

func ComputeStats(cfgDir string, opts StatsOptions) ([]PeerStat, error) {
	if opts.SinceDays < 0 {
		return nil, fmt.Errorf("since days %d must be >= 0", opts.SinceDays)
	}
	entries, err := LoadTelemetry(cfgDir)
	if err != nil {
		return nil, err
	}
	now := opts.Now
	if now.IsZero() {
		now = time.Now().UTC()
	}
	var cutoff time.Time
	if opts.SinceDays > 0 {
		cutoff = now.Add(-time.Duration(opts.SinceDays) * 24 * time.Hour)
	}
	repoFilter := canonicalRepoKey(opts.Repo)

	type bucket struct {
		peer      string
		dim       string
		runs      int
		okRuns    int
		failRuns  int
		fbRuns    int
		firstPass int
		hiFric    int
		fricN     int
		fricSum   int
		durN      int64
		durSum    int64
		qualSum   float64
		errKinds  map[string]int
	}
	m := map[string]*bucket{}
	for _, e := range entries {
		if opts.Dimension != "" && e.Dimension != opts.Dimension {
			continue
		}
		if !cutoff.IsZero() && (e.Timestamp.IsZero() || e.Timestamp.Before(cutoff)) {
			continue
		}
		if repoFilter != "" && canonicalRepoKey(e.Repo) != repoFilter {
			continue
		}
		key := e.Peer + "|" + e.Dimension
		b := m[key]
		if b == nil {
			b = &bucket{peer: e.Peer, dim: e.Dimension}
			m[key] = b
		}
		b.runs++
		if e.OK {
			b.okRuns++
		} else {
			b.failRuns++
			if b.errKinds == nil {
				b.errKinds = map[string]int{}
			}
			kind := strings.TrimSpace(e.ErrorKind)
			if kind == "" {
				kind = "unknown"
			}
			b.errKinds[kind]++
		}
		if e.PassedFirstTry != nil || e.UserFriction != nil {
			b.fbRuns++
		}
		if e.PassedFirstTry != nil && *e.PassedFirstTry {
			b.firstPass++
		}
		if e.UserFriction != nil {
			b.fricN++
			b.fricSum += *e.UserFriction
			if *e.UserFriction >= 1 {
				b.hiFric++
			}
		}
		if e.DurationMS > 0 {
			b.durN++
			b.durSum += e.DurationMS
		}
		b.qualSum += entryQuality(e)
	}
	out := make([]PeerStat, 0, len(m))
	for _, b := range m {
		avgFric := 0.0
		if b.fricN > 0 {
			avgFric = round3(float64(b.fricSum) / float64(b.fricN))
		}
		var avgDur int64
		if b.durN > 0 {
			avgDur = b.durSum / b.durN
		}
		out = append(out, PeerStat{
			Peer:             b.peer,
			Dimension:        b.dim,
			Runs:             b.runs,
			OKRuns:           b.okRuns,
			FailedRuns:       b.failRuns,
			FeedbackRuns:     b.fbRuns,
			FirstTryPasses:   b.firstPass,
			HighFrictionRuns: b.hiFric,
			AvgFriction:      avgFric,
			AvgDurationMS:    avgDur,
			PosteriorScore:   round3(b.qualSum / float64(b.runs)),
			ErrorKinds:       b.errKinds,
		})
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Dimension != out[j].Dimension {
			return out[i].Dimension < out[j].Dimension
		}
		if out[i].PosteriorScore != out[j].PosteriorScore {
			return out[i].PosteriorScore > out[j].PosteriorScore
		}
		return out[i].Peer < out[j].Peer
	})
	return out, nil
}
