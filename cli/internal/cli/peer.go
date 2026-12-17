package cli

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"sort"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"github.com/HugoSkylight/truth-driven-lifecycle-engineering/cli/internal/config"
	"github.com/HugoSkylight/truth-driven-lifecycle-engineering/cli/internal/peer"
	"github.com/HugoSkylight/truth-driven-lifecycle-engineering/cli/internal/report"
)

func init() {
	var configDirOverride string

	peerCmd := &cobra.Command{
		Use:   "peer",
		Short: "Symmetric multi-Harness peer discovery, TOFU trust, live priors, ACP/CLI execution, and RSI telemetry",
	}
	peerCmd.PersistentFlags().StringVar(&configDirOverride, "config-dir", "", "Override TDLE config dir (defaults to $TDLE_CONFIG_DIR or ~/.config/tdle)")

	resolveCfgDir := func() (string, error) {
		return peer.ResolveConfigDir(configDirOverride)
	}
	resolveOptionalRepo := func() string {
		if r, err := config.ResolveRepo(Opts.Repo); err == nil {
			return r
		}
		cwd, _ := os.Getwd()
		return cwd
	}
	writeJSON := func(w io.Writer, v any) error {
		enc := json.NewEncoder(w)
		enc.SetEscapeHTML(false)
		enc.SetIndent("", "  ")
		return enc.Encode(v)
	}

	// ---- peer discover ----
	var (
		discoverRefresh bool
		discoverSelf    string
	)
	discoverCmd := &cobra.Command{
		Use:   "discover",
		Short: "Discover locally installed ACP/CLI peers and detect the current host",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			cfgDir, err := resolveCfgDir()
			if err != nil {
				return &ExitCodeError{Code: ExitError, Err: err}
			}
			res, err := peer.Discover(cfgDir, peer.DiscoverOptions{
				Refresh: discoverRefresh,
				Self:    discoverSelf,
			})
			if err != nil {
				return &ExitCodeError{Code: ExitError, Err: err}
			}
			if Opts.JSON {
				rep := struct {
					report.Report
					peer.DiscoverResult
				}{
					Report:         report.New("peer discover"),
					DiscoverResult: res,
				}
				rep.OK = true
				return writeJSON(cmd.OutOrStdout(), rep)
			}
			fmt.Fprintf(cmd.OutOrStdout(), "self=%s available=%d cached=%v\n", nonEmptyOr(res.Self, "unknown"), res.Available, res.FromCache)
			for _, p := range res.Peers {
				if !p.Available {
					continue
				}
				tag := ""
				if p.IsSelf {
					tag = " (self)"
				}
				fmt.Fprintf(cmd.OutOrStdout(), "  %-14s %-4s %s%s\n", p.ID, p.Transport, p.BinaryPath, tag)
			}
			return nil
		},
	}
	discoverCmd.Flags().BoolVar(&discoverRefresh, "refresh", false, "Bypass discovery cache and rescan PATH")
	discoverCmd.Flags().StringVar(&discoverSelf, "self", "", "Override detected current host ID (use 'none' to disable)")

	// ---- peer register ----
	var (
		regTransport   string
		regHarness     string
		regModelFamily string
		regCmd         string
		regArgs        []string
		regCLIKind     string
	)
	registerCmd := &cobra.Command{
		Use:   "register <id>",
		Short: "Register a custom local ACP or CLI peer in ~/.config/tdle/peers.json",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			cfgDir, err := resolveCfgDir()
			if err != nil {
				return &ExitCodeError{Code: ExitError, Err: err}
			}
			spec := peer.PeerSpec{
				ID:          args[0],
				Harness:     regHarness,
				ModelFamily: regModelFamily,
				Transport:   peer.TransportKind(regTransport),
				CLIKind:     regCLIKind,
				Command:     regCmd,
				Args:        regArgs,
			}
			if err := peer.RegisterCustomPeer(cfgDir, spec); err != nil {
				return &ExitCodeError{Code: ExitError, Err: err}
			}
			if Opts.JSON {
				rep := report.New("peer register")
				rep.OK = true
				return rep.WriteJSON(cmd.OutOrStdout())
			}
			fmt.Fprintf(cmd.OutOrStdout(), "registered peer %s (%s: %s)\n", spec.ID, spec.Transport, spec.Command)
			return nil
		},
	}
	registerCmd.Flags().StringVar(&regTransport, "transport", "acp", "Peer transport (acp|cli)")
	registerCmd.Flags().StringVar(&regHarness, "harness", "", "Harness name (defaults to peer id)")
	registerCmd.Flags().StringVar(&regModelFamily, "model-family", "", "Optional model family slug")
	registerCmd.Flags().StringVar(&regCmd, "cmd", "", "Executable binary name or path")
	registerCmd.Flags().StringArrayVar(&regArgs, "arg", nil, "Launch argument (repeatable)")
	registerCmd.Flags().StringVar(&regCLIKind, "cli-kind", "", "Optional CLI adapter kind (codex|claude|agy|opencode)")
	_ = registerCmd.MarkFlagRequired("cmd")

	// ---- peer trust ----
	trustCmd := &cobra.Command{
		Use:   "trust",
		Short: "Manage TOFU peer trust pool (fail-closed by default)",
	}
	var (
		trustScope string
		trustMode  string
		trustNote  string
	)
	trustListCmd := &cobra.Command{
		Use:   "list",
		Short: "List current TOFU trust entries",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			cfgDir, err := resolveCfgDir()
			if err != nil {
				return &ExitCodeError{Code: ExitError, Err: err}
			}
			tf, err := peer.LoadTrust(cfgDir)
			if err != nil {
				return &ExitCodeError{Code: ExitError, Err: err}
			}
			if Opts.JSON {
				rep := struct {
					report.Report
					Trust peer.TrustFile `json:"trust"`
				}{Report: report.New("peer trust list"), Trust: tf}
				rep.OK = true
				return writeJSON(cmd.OutOrStdout(), rep)
			}
			fmt.Fprintf(cmd.OutOrStdout(), "global (%d), repos (%d)\n", len(tf.Global), len(tf.Repos))
			for id, e := range tf.Global {
				fmt.Fprintf(cmd.OutOrStdout(), "  [global] %-14s %s\n", id, e.Mode)
			}
			for r, m := range tf.Repos {
				for id, e := range m {
					fmt.Fprintf(cmd.OutOrStdout(), "  [repo:%s] %-14s %s\n", r, id, e.Mode)
				}
			}
			return nil
		},
	}
	trustGrantCmd := &cobra.Command{
		Use:   "grant <peer>",
		Short: "Grant read-only or isolated-write trust to a peer",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			cfgDir, err := resolveCfgDir()
			if err != nil {
				return &ExitCodeError{Code: ExitError, Err: err}
			}
			tf, err := peer.SetTrust(cfgDir, trustScope, resolveOptionalRepo(), args[0], peer.TrustMode(trustMode), trustNote, time.Now().UTC())
			if err != nil {
				return &ExitCodeError{Code: ExitError, Err: err}
			}
			if Opts.JSON {
				rep := struct {
					report.Report
					Trust peer.TrustFile `json:"trust"`
				}{Report: report.New("peer trust grant"), Trust: tf}
				rep.OK = true
				return writeJSON(cmd.OutOrStdout(), rep)
			}
			fmt.Fprintf(cmd.OutOrStdout(), "granted %s trust (%s) to %s\n", trustMode, trustScope, args[0])
			return nil
		},
	}
	trustGrantCmd.Flags().StringVar(&trustMode, "mode", string(peer.ModeReadOnly), "Trust mode (read-only|isolated-write)")
	trustGrantCmd.Flags().StringVar(&trustScope, "scope", "global", "Trust scope (global|repo)")
	trustGrantCmd.Flags().StringVar(&trustNote, "note", "", "Optional note")

	trustDenyCmd := &cobra.Command{
		Use:   "deny <peer>",
		Short: "Explicitly deny a peer so dispatch stays silent",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			cfgDir, err := resolveCfgDir()
			if err != nil {
				return &ExitCodeError{Code: ExitError, Err: err}
			}
			tf, err := peer.SetTrust(cfgDir, trustScope, resolveOptionalRepo(), args[0], peer.ModeDenied, trustNote, time.Now().UTC())
			if err != nil {
				return &ExitCodeError{Code: ExitError, Err: err}
			}
			if Opts.JSON {
				rep := struct {
					report.Report
					Trust peer.TrustFile `json:"trust"`
				}{Report: report.New("peer trust deny"), Trust: tf}
				rep.OK = true
				return writeJSON(cmd.OutOrStdout(), rep)
			}
			fmt.Fprintf(cmd.OutOrStdout(), "denied %s (%s)\n", args[0], trustScope)
			return nil
		},
	}
	trustDenyCmd.Flags().StringVar(&trustScope, "scope", "global", "Trust scope (global|repo)")
	trustDenyCmd.Flags().StringVar(&trustNote, "note", "", "Optional note")

	trustRevokeCmd := &cobra.Command{
		Use:   "revoke <peer>",
		Short: "Remove a peer from the trust pool (back to fail-closed untrusted)",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			cfgDir, err := resolveCfgDir()
			if err != nil {
				return &ExitCodeError{Code: ExitError, Err: err}
			}
			tf, err := peer.RevokeTrust(cfgDir, trustScope, resolveOptionalRepo(), args[0])
			if err != nil {
				return &ExitCodeError{Code: ExitError, Err: err}
			}
			if Opts.JSON {
				rep := struct {
					report.Report
					Trust peer.TrustFile `json:"trust"`
				}{Report: report.New("peer trust revoke"), Trust: tf}
				rep.OK = true
				return writeJSON(cmd.OutOrStdout(), rep)
			}
			fmt.Fprintf(cmd.OutOrStdout(), "revoked %s (%s)\n", args[0], trustScope)
			return nil
		},
	}
	trustRevokeCmd.Flags().StringVar(&trustScope, "scope", "global", "Trust scope (global|repo)")
	trustCmd.AddCommand(trustListCmd, trustGrantCmd, trustDenyCmd, trustRevokeCmd)

	// ---- peer priors ----
	priorsCmd := &cobra.Command{
		Use:   "priors",
		Short: "Inspect or strictly validate and update live external priors cache",
	}
	priorsShowCmd := &cobra.Command{
		Use:   "show",
		Short: "Show current priors cache and staleness status",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			cfgDir, err := resolveCfgDir()
			if err != nil {
				return &ExitCodeError{Code: ExitError, Err: err}
			}
			pf, present, err := peer.LoadPriors(cfgDir)
			if err != nil {
				return &ExitCodeError{Code: ExitError, Err: err}
			}
			stale := !present || pf.IsStale(time.Now().UTC())
			if Opts.JSON {
				rep := struct {
					report.Report
					Present bool            `json:"present"`
					Stale   bool            `json:"stale"`
					Priors  peer.PriorsFile `json:"priors,omitempty"`
				}{
					Report:  report.New("peer priors show"),
					Present: present,
					Stale:   stale,
					Priors:  pf,
				}
				rep.OK = true
				return writeJSON(cmd.OutOrStdout(), rep)
			}
			if !present {
				fmt.Fprintln(cmd.OutOrStdout(), "priors: absent (stale=true)")
				return nil
			}
			fmt.Fprintf(cmd.OutOrStdout(), "priors: entries=%d fetched_at=%s ttl_days=%d stale=%v\n", len(pf.Entries), pf.FetchedAt.Format(time.RFC3339), pf.TTLDays, stale)
			return nil
		},
	}
	var priorsFrom string
	priorsSetCmd := &cobra.Command{
		Use:   "set",
		Short: "Validate (anti-injection) and atomically write ~/.config/tdle/priors.json",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			cfgDir, err := resolveCfgDir()
			if err != nil {
				return &ExitCodeError{Code: ExitError, Err: err}
			}
			raw, err := os.ReadFile(priorsFrom)
			if err != nil {
				return &ExitCodeError{Code: ExitError, Err: err}
			}
			pf, err := peer.ParseAndValidatePriors(raw)
			if err != nil {
				return &ExitCodeError{Code: ExitViolations, Err: err}
			}
			if err := peer.SavePriors(cfgDir, pf); err != nil {
				return &ExitCodeError{Code: ExitError, Err: err}
			}
			if Opts.JSON {
				rep := struct {
					report.Report
					Entries int `json:"entries"`
				}{Report: report.New("peer priors set"), Entries: len(pf.Entries)}
				rep.OK = true
				return writeJSON(cmd.OutOrStdout(), rep)
			}
			fmt.Fprintf(cmd.OutOrStdout(), "saved %d validated prior entries\n", len(pf.Entries))
			return nil
		},
	}
	priorsSetCmd.Flags().StringVar(&priorsFrom, "from", "", "Path to structured priors JSON file")
	_ = priorsSetCmd.MarkFlagRequired("from")
	priorsCmd.AddCommand(priorsShowCmd, priorsSetCmd)

	// ---- peer rank ----
	var (
		rankDim     string
		rankMode    string
		rankSelf    string
		rankRefresh bool
	)
	rankCmd := &cobra.Command{
		Use:   "rank",
		Short: "Rank locally available peers using Bayesian cold-to-warm scoring (LivePrior -> LocalPosterior)",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			cfgDir, err := resolveCfgDir()
			if err != nil {
				return &ExitCodeError{Code: ExitError, Err: err}
			}
			res, err := peer.Rank(cfgDir, peer.RankOptions{
				Dimension: rankDim,
				Mode:      peer.TrustMode(rankMode),
				Repo:      resolveOptionalRepo(),
				Self:      rankSelf,
				Refresh:   rankRefresh,
			})
			if err != nil {
				return &ExitCodeError{Code: ExitError, Err: err}
			}
			if Opts.JSON {
				rep := struct {
					report.Report
					peer.RankResult
				}{Report: report.New("peer rank"), RankResult: res}
				rep.OK = true
				return writeJSON(cmd.OutOrStdout(), rep)
			}
			fmt.Fprintf(cmd.OutOrStdout(), "dimension=%s mode=%s recommended=%s priors_stale=%v\n", res.Dimension, res.Mode, nonEmptyOr(res.Recommended, "none"), res.PriorsStale)
			for _, c := range res.Candidates {
				fmt.Fprintf(cmd.OutOrStdout(), "  %-14s score=%.3f (prior=%.2f post=%.2f n=%d w=%.2f) trust=%-14s status=%s\n",
					c.Peer.ID, c.Score, c.LivePrior, c.LocalPosterior, c.LocalSamples, c.PosteriorWeight, c.Trust, nonEmptyOr(c.SkipReason, "eligible"))
			}
			return nil
		},
	}
	rankCmd.Flags().StringVar(&rankDim, "dimension", "independent-review", "Task dimension slug")
	rankCmd.Flags().StringVar(&rankMode, "mode", string(peer.ModeReadOnly), "Execution mode (read-only|isolated-write)")
	rankCmd.Flags().StringVar(&rankSelf, "self", "", "Override detected current host ID")
	rankCmd.Flags().BoolVar(&rankRefresh, "refresh", false, "Rescan PATH before ranking")

	// ---- peer run ----
	var (
		runPeerID     string
		runDim        string
		runMode       string
		runCwd        string
		runPrompt     string
		runPromptFile string
		runModel      string
		runEffort     string
		runResume     string
		runSelf       string
		runTimeout    int
		runAllowOnce  bool
		runForce      bool
	)
	runCmd := &cobra.Command{
		Use:   "run",
		Short: "Run a trusted external peer via ACP or CLI with hard read-only guardrails and telemetry",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			cfgDir, err := resolveCfgDir()
			if err != nil {
				return &ExitCodeError{Code: ExitError, Err: err}
			}
			prompt := runPrompt
			if runPromptFile != "" {
				raw, err := os.ReadFile(runPromptFile)
				if err != nil {
					return &ExitCodeError{Code: ExitError, Err: err}
				}
				prompt = string(raw)
			}
			res, err := peer.Run(cmd.Context(), cfgDir, peer.RunRequest{
				PeerID:     runPeerID,
				Dimension:  runDim,
				Mode:       peer.TrustMode(runMode),
				Cwd:        runCwd,
				Repo:       resolveOptionalRepo(),
				Prompt:     prompt,
				Model:      runModel,
				Effort:     runEffort,
				Resume:     runResume,
				Self:       runSelf,
				TimeoutSec: runTimeout,
				AllowOnce:  runAllowOnce,
				Force:      runForce,
			})
			if err != nil {
				return &ExitCodeError{Code: ExitError, Err: err}
			}
			if Opts.JSON {
				rep := struct {
					report.Report
					Result peer.RunResult `json:"result"`
				}{Report: report.New("peer run"), Result: res}
				rep.OK = res.OK
				if !res.OK {
					rep.Error = res.Error
				}
				if err := writeJSON(cmd.OutOrStdout(), rep); err != nil {
					return &ExitCodeError{Code: ExitError, Err: err}
				}
				if !res.OK {
					return &ExitCodeError{Code: ExitViolations, Rendered: true}
				}
				return nil
			}
			if !res.OK {
				fmt.Fprintf(cmd.ErrOrStderr(), "peer run [%s]: %s\n", res.Status, res.Error)
				return &ExitCodeError{Code: ExitViolations, Rendered: true}
			}
			fmt.Fprintln(cmd.OutOrStdout(), res.Answer)
			fmt.Fprintf(cmd.OutOrStdout(), "\n[peer: %s · %s · %dms]\n", res.Peer, res.Mode, res.DurationMS)
			return nil
		},
	}
	runCmd.Flags().StringVar(&runPeerID, "peer", "", "Explicit peer ID (omit to auto-select top ranked trusted peer)")
	runCmd.Flags().StringVar(&runDim, "dimension", "independent-review", "Task dimension slug")
	runCmd.Flags().StringVar(&runMode, "mode", string(peer.ModeReadOnly), "Execution mode (read-only|isolated-write)")
	runCmd.Flags().StringVar(&runCwd, "cwd", "", "Working directory / isolated worktree path")
	runCmd.Flags().StringVar(&runPrompt, "prompt", "", "Prompt text")
	runCmd.Flags().StringVar(&runPromptFile, "prompt-file", "", "Read prompt text from UTF-8 file")
	runCmd.Flags().StringVar(&runModel, "model", "", "Optional model override")
	runCmd.Flags().StringVar(&runEffort, "effort", "", "Optional effort override")
	runCmd.Flags().StringVar(&runResume, "resume", "", "Optional session ID to resume")
	runCmd.Flags().StringVar(&runSelf, "self", "", "Override detected current host ID")
	runCmd.Flags().IntVar(&runTimeout, "timeout", peer.DefaultRunTimeoutSec, "Timeout in seconds")
	runCmd.Flags().BoolVar(&runAllowOnce, "allow-once", false, "Allow a single run without saving to trust pool")
	runCmd.Flags().BoolVar(&runForce, "force", false, "Bypass active cooldown or dirty-workspace gate")

	// ---- peer feedback ----
	var (
		fbPeer     string
		fbDim      string
		fbFirstTry bool
		fbFriction int
		fbMode     string
	)
	feedbackCmd := &cobra.Command{
		Use:   "feedback",
		Short: "Record empirical outcome and User Friction (0|1|2) into telemetry.jsonl for RSI scoring",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			cfgDir, err := resolveCfgDir()
			if err != nil {
				return &ExitCodeError{Code: ExitError, Err: err}
			}
			if err := peer.ValidateSlug("peer", fbPeer); err != nil {
				return &ExitCodeError{Code: ExitError, Err: err}
			}
			if err := peer.ValidateSlug("dimension", fbDim); err != nil {
				return &ExitCodeError{Code: ExitError, Err: err}
			}
			if fbFriction < 0 || fbFriction > 2 {
				return &ExitCodeError{Code: ExitError, Err: fmt.Errorf("friction %d out of range [0, 2]", fbFriction)}
			}
			passed := fbFirstTry
			fric := fbFriction
			entry := peer.TelemetryEntry{
				Timestamp:      time.Now().UTC(),
				Peer:           fbPeer,
				Harness:        fbPeer,
				Dimension:      fbDim,
				Mode:           peer.TrustMode(fbMode),
				OK:             true,
				PassedFirstTry: &passed,
				UserFriction:   &fric,
				Repo:           resolveOptionalRepo(),
			}
			if err := peer.AppendTelemetry(cfgDir, entry); err != nil {
				return &ExitCodeError{Code: ExitError, Err: err}
			}
			if Opts.JSON {
				rep := report.New("peer feedback")
				rep.OK = true
				return rep.WriteJSON(cmd.OutOrStdout())
			}
			fmt.Fprintf(cmd.OutOrStdout(), "recorded feedback for %s (%s): first_try=%v friction=%d\n", fbPeer, fbDim, passed, fric)
			return nil
		},
	}
	feedbackCmd.Flags().StringVar(&fbPeer, "peer", "", "Peer ID")
	feedbackCmd.Flags().StringVar(&fbDim, "dimension", "independent-review", "Task dimension slug")
	feedbackCmd.Flags().BoolVar(&fbFirstTry, "passed-first-try", true, "Whether tests/checks passed on first try")
	feedbackCmd.Flags().IntVar(&fbFriction, "friction", 0, "User friction level: 0=smooth, 1=minor correction, 2=rework")
	feedbackCmd.Flags().StringVar(&fbMode, "mode", string(peer.ModeReadOnly), "Execution mode")
	_ = feedbackCmd.MarkFlagRequired("peer")

	// ---- peer stats ----
	var (
		statsDim      string
		statsDays     int
		statsRepoOnly bool
	)
	statsCmd := &cobra.Command{
		Use:   "stats",
		Short: "Summarize local empirical peer performance, failures, and User Friction stats",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			cfgDir, err := resolveCfgDir()
			if err != nil {
				return &ExitCodeError{Code: ExitError, Err: err}
			}
			repoFilter := ""
			if statsRepoOnly {
				repoFilter = resolveOptionalRepo()
			}
			stats, err := peer.ComputeStats(cfgDir, peer.StatsOptions{
				Dimension: statsDim,
				Repo:      repoFilter,
				SinceDays: statsDays,
			})
			if err != nil {
				return &ExitCodeError{Code: ExitError, Err: err}
			}
			if Opts.JSON {
				rep := struct {
					report.Report
					Stats []peer.PeerStat `json:"stats"`
				}{Report: report.New("peer stats"), Stats: stats}
				rep.OK = true
				return writeJSON(cmd.OutOrStdout(), rep)
			}
			if len(stats) == 0 {
				fmt.Fprintln(cmd.OutOrStdout(), "no telemetry recorded yet")
				return nil
			}
			for _, s := range stats {
				extra := ""
				if len(s.ErrorKinds) > 0 {
					keys := make([]string, 0, len(s.ErrorKinds))
					for k := range s.ErrorKinds {
						keys = append(keys, k)
					}
					sort.Strings(keys)
					parts := make([]string, 0, len(keys))
					for _, k := range keys {
						parts = append(parts, fmt.Sprintf("%s:%d", k, s.ErrorKinds[k]))
					}
					extra = " errors=" + strings.Join(parts, ",")
				}
				fmt.Fprintf(cmd.OutOrStdout(), "  %-14s %-20s runs=%d ok=%d fail=%d first_try=%d/%d hi_fric=%d avg_friction=%.2f score=%.3f avg=%dms%s\n",
					s.Peer, s.Dimension, s.Runs, s.OKRuns, s.FailedRuns, s.FirstTryPasses, s.FeedbackRuns, s.HighFrictionRuns, s.AvgFriction, s.PosteriorScore, s.AvgDurationMS, extra)
			}
			return nil
		},
	}
	statsCmd.Flags().StringVar(&statsDim, "dimension", "", "Optional dimension filter")
	statsCmd.Flags().IntVar(&statsDays, "days", 0, "Only aggregate telemetry from the last N days (0 = all time)")
	statsCmd.Flags().BoolVar(&statsRepoOnly, "repo-only", false, "Only aggregate telemetry from the current repository")

	peerCmd.AddCommand(discoverCmd, registerCmd, trustCmd, priorsCmd, rankCmd, runCmd, feedbackCmd, statsCmd)
	RootCmd.AddCommand(peerCmd)
}

func nonEmptyOr(s, fallback string) string {
	if strings.TrimSpace(s) == "" {
		return fallback
	}
	return s
}
