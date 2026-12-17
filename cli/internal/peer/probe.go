package peer

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"
)

const DefaultProbeTimeoutSec = 15

type ProbeOptions struct {
	Cwd        string
	Repo       string
	Self       string
	Refresh    bool
	TimeoutSec int
	Now        time.Time
	Getenv     func(string) string
	LookPath   func(string) (string, error)
}

type ProbedPeer struct {
	ID                    string        `json:"id"`
	Harness               string        `json:"harness"`
	Transport             TransportKind `json:"transport"`
	BinaryPath            string        `json:"binary_path,omitempty"`
	OK                    bool          `json:"ok"`
	IsSelf                bool          `json:"is_self,omitempty"`
	Trust                 TrustMode     `json:"trust"`
	AgentVersion          string        `json:"agent_version,omitempty"`
	CurrentModel          string        `json:"current_model,omitempty"`
	CurrentEffort         string        `json:"current_effort,omitempty"`
	AvailableModelsCount  int           `json:"available_models_count,omitempty"`
	AvailableModelsSample []string      `json:"available_models_sample,omitempty"`
	DurationMS            int64         `json:"duration_ms,omitempty"`
	ErrorKind             string        `json:"error_kind,omitempty"`
	Reason                string        `json:"reason,omitempty"`
}

type ProbeResult struct {
	Self      string       `json:"self,omitempty"`
	ProbedAt  time.Time    `json:"probed_at"`
	Available int          `json:"available"`
	Ready     int          `json:"ready"`
	Peers     []ProbedPeer `json:"peers"`
}

// ClassifyError maps execution/handshake failures into stable error kinds so
// coordinator LLMs can immediately switch peers on rate_limit, timeout, or auth.
func ClassifyError(err error) string {
	if err == nil {
		return ""
	}
	msg := strings.ToLower(err.Error())
	switch {
	case strings.Contains(msg, "rate limit"),
		strings.Contains(msg, "rate_limit"),
		strings.Contains(msg, "too many requests"),
		strings.Contains(msg, "429"),
		strings.Contains(msg, "quota"),
		strings.Contains(msg, "overloaded"),
		strings.Contains(msg, "capacity"),
		strings.Contains(msg, "usage limit"),
		strings.Contains(msg, "limit exceeded"):
		return "rate_limit"
	case strings.Contains(msg, "deadline exceeded"),
		strings.Contains(msg, "timed out"),
		strings.Contains(msg, "timeout"):
		return "timeout"
	case strings.Contains(msg, "authentication required"),
		strings.Contains(msg, "unauthorized"),
		strings.Contains(msg, "unauthenticated"),
		strings.Contains(msg, "401"),
		strings.Contains(msg, "not logged in"),
		strings.Contains(msg, "api key"):
		return "auth"
	case strings.Contains(msg, "failed to parse"),
		strings.Contains(msg, "reload config"),
		strings.Contains(msg, "invalid config"):
		return "config_error"
	default:
		return "execution_error"
	}
}

func probeCLIDefaultModel(cliKind string, getenv func(string) string) string {
	if getenv == nil {
		getenv = os.Getenv
	}
	switch cliKind {
	case "claude":
		if m := strings.TrimSpace(getenv("ANTHROPIC_MODEL")); m != "" {
			return m
		}
		cfgDir := strings.TrimSpace(getenv("CLAUDE_CONFIG_DIR"))
		if cfgDir == "" {
			if home, err := os.UserHomeDir(); err == nil {
				cfgDir = filepath.Join(home, ".claude")
			}
		}
		if cfgDir != "" {
			if raw, err := os.ReadFile(filepath.Join(cfgDir, "settings.json")); err == nil {
				var s struct {
					Model string `json:"model"`
				}
				if json.Unmarshal(raw, &s) == nil && strings.TrimSpace(s.Model) != "" {
					return strings.TrimSpace(s.Model)
				}
			}
		}
	case "codex":
		if m := strings.TrimSpace(getenv("OPENAI_MODEL")); m != "" {
			return m
		}
	}
	return ""
}

// Probe concurrently checks all locally discovered peers for live readiness and
// their currently configured model/effort without sending prompts or source code.
func Probe(ctx context.Context, cfgDir string, opts ProbeOptions) (ProbeResult, error) {
	now := opts.Now
	if now.IsZero() {
		now = time.Now().UTC()
	}
	cwd := opts.Cwd
	if cwd == "" {
		cwd, _ = os.Getwd()
	}
	repo := opts.Repo
	if repo == "" {
		repo = cwd
	}
	timeoutSec := opts.TimeoutSec
	if timeoutSec <= 0 {
		timeoutSec = DefaultProbeTimeoutSec
	}

	disc, err := Discover(cfgDir, DiscoverOptions{
		Refresh:  opts.Refresh,
		Self:     opts.Self,
		Now:      now,
		Getenv:   opts.Getenv,
		LookPath: opts.LookPath,
	})
	if err != nil {
		return ProbeResult{}, err
	}
	tf, err := LoadTrust(cfgDir)
	if err != nil {
		tf = TrustFile{Global: map[string]TrustEntry{}, Repos: map[string]map[string]TrustEntry{}}
	}

	var targets []PeerSpec
	for _, p := range disc.Peers {
		if p.Available {
			targets = append(targets, p)
		}
	}

	results := make([]ProbedPeer, len(targets))
	var wg sync.WaitGroup
	for i, spec := range targets {
		i, spec := i, spec
		base := ProbedPeer{
			ID:         spec.ID,
			Harness:    spec.Harness,
			Transport:  spec.Transport,
			BinaryPath: spec.BinaryPath,
			IsSelf:     spec.IsSelf,
			Trust:      tf.EffectiveTrust(repo, spec.ID),
		}
		if spec.IsSelf {
			base.Reason = "is_self"
			results[i] = base
			continue
		}
		if spec.Transport == TransportCLI {
			base.OK = true
			base.CurrentModel = probeCLIDefaultModel(spec.CLIKind, opts.Getenv)
			results[i] = base
			continue
		}
		wg.Add(1)
		go func() {
			defer wg.Done()
			pCtx, cancel := context.WithTimeout(ctx, time.Duration(timeoutSec)*time.Second)
			defer cancel()
			bin := spec.BinaryPath
			if bin == "" {
				bin = spec.Command
			}
			started := time.Now()
			pr, perr := ProbeACP(pCtx, bin, spec.Args, cwd)
			base.DurationMS = time.Since(started).Milliseconds()
			base.AgentVersion = pr.AgentVersion
			if perr != nil {
				base.OK = false
				base.ErrorKind = ClassifyError(perr)
				base.Reason = perr.Error()
			} else {
				base.OK = true
				base.CurrentModel = pr.CurrentModel
				base.CurrentEffort = pr.CurrentEffort
				base.AvailableModelsCount = pr.AvailableModelsCount
				base.AvailableModelsSample = pr.AvailableModelsSample
			}
			results[i] = base
		}()
	}
	wg.Wait()

	ready := 0
	for _, r := range results {
		if r.OK {
			ready++
		}
	}
	sort.Slice(results, func(i, j int) bool {
		tier := func(r ProbedPeer) int {
			if r.OK {
				return 0
			}
			if !r.IsSelf {
				return 1
			}
			return 2
		}
		ti, tj := tier(results[i]), tier(results[j])
		if ti != tj {
			return ti < tj
		}
		return results[i].ID < results[j].ID
	})

	return ProbeResult{
		Self:      disc.Self,
		ProbedAt:  now,
		Available: len(targets),
		Ready:     ready,
		Peers:     results,
	}, nil
}
