package cli

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"github.com/HugoSkylight/truth-driven-lifecycle-engineering/cli/internal/peer"
	"github.com/HugoSkylight/truth-driven-lifecycle-engineering/cli/internal/report"
)

func init() {
	var configDirOverride string

	peerCmd := &cobra.Command{
		Use:   "peer",
		Short: "Stateless multi-Harness discovery, live ACP/CLI probe, TOFU trust, and guarded execution",
	}
	peerCmd.PersistentFlags().StringVar(&configDirOverride, "config-dir", "", "Override TDLE config dir (defaults to $TDLE_CONFIG_DIR or ~/.config/tdle)")

	resolveCfgDir := func() (string, error) {
		return peer.ResolveConfigDir(configDirOverride)
	}
	resolveOptionalRepo := func() string {
		if r, err := resolveRepo(Opts.Repo); err == nil {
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

	// ---- peer probe ----
	var (
		probeRefresh bool
		probeSelf    string
		probeCwd     string
		probeTimeout int
	)
	probeCmd := &cobra.Command{
		Use:   "probe",
		Short: "Concurrently probe locally available peers for live readiness and active model",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			cfgDir, err := resolveCfgDir()
			if err != nil {
				return &ExitCodeError{Code: ExitError, Err: err}
			}
			res, err := peer.Probe(cmd.Context(), cfgDir, peer.ProbeOptions{
				Cwd:        probeCwd,
				Repo:       resolveOptionalRepo(),
				Self:       probeSelf,
				Refresh:    probeRefresh,
				TimeoutSec: probeTimeout,
			})
			if err != nil {
				return &ExitCodeError{Code: ExitError, Err: err}
			}
			if Opts.JSON {
				rep := struct {
					report.Report
					peer.ProbeResult
				}{
					Report:      report.New("peer probe"),
					ProbeResult: res,
				}
				rep.OK = true
				return writeJSON(cmd.OutOrStdout(), rep)
			}
			fmt.Fprintf(cmd.OutOrStdout(), "self=%s ready=%d/%d\n", nonEmptyOr(res.Self, "unknown"), res.Ready, res.Available)
			for _, p := range res.Peers {
				if p.IsSelf {
					fmt.Fprintf(cmd.OutOrStdout(), "  %-14s %-4s self\n", p.ID, p.Transport)
					continue
				}
				if p.OK {
					model := nonEmptyOr(p.CurrentModel, "(default)")
					extra := ""
					if p.CurrentEffort != "" {
						extra += " effort=" + p.CurrentEffort
					}
					if p.AvailableModelsCount > 0 {
						extra += fmt.Sprintf(" models=%d", p.AvailableModelsCount)
					}
					if p.DurationMS > 0 {
						extra += fmt.Sprintf(" %dms", p.DurationMS)
					}
					fmt.Fprintf(cmd.OutOrStdout(), "  %-14s %-4s READY  model=%-34s trust=%-14s%s\n", p.ID, p.Transport, model, p.Trust, extra)
				} else {
					fmt.Fprintf(cmd.OutOrStdout(), "  %-14s %-4s DOWN   kind=%-15s %s\n", p.ID, p.Transport, nonEmptyOr(p.ErrorKind, "unavailable"), compactLine(p.Reason, 100))
				}
			}
			return nil
		},
	}
	probeCmd.Flags().BoolVar(&probeRefresh, "refresh", false, "Bypass discovery cache and rescan PATH before probing")
	probeCmd.Flags().StringVar(&probeSelf, "self", "", "Override detected current host ID (use 'none' to disable)")
	probeCmd.Flags().StringVar(&probeCwd, "cwd", "", "Working directory passed to ACP session/new")
	probeCmd.Flags().IntVar(&probeTimeout, "timeout", peer.DefaultProbeTimeoutSec, "Per-peer probe timeout in seconds")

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
	registerCmd.Flags().StringVar(&regCLIKind, "cli-kind", "", "Optional CLI adapter kind (codex|claude|agy|omp|opencode)")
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

	// ---- peer run ----
	var (
		runPeerID         string
		runMode           string
		runCwd            string
		runPrompt         string
		runPromptFile     string
		runModel          string
		runEffort         string
		runResume         string
		runSelf           string
		runTimeout        int
		runAllowOnce      bool
		runForce          bool
		runStrictSnapshot bool
		runStream         bool
	)
	runCmd := &cobra.Command{
		Use:   "run",
		Short: "Run a trusted external peer via ACP or CLI with read-only / worktree guardrails",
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
			var streamWriter io.Writer
			if runStream {
				streamWriter = cmd.ErrOrStderr()
			}
			res, err := peer.Run(cmd.Context(), cfgDir, peer.RunRequest{
				PeerID:         runPeerID,
				Mode:           peer.TrustMode(runMode),
				Cwd:            runCwd,
				Repo:           resolveOptionalRepo(),
				Prompt:         prompt,
				Model:          runModel,
				Effort:         runEffort,
				Resume:         runResume,
				Self:           runSelf,
				TimeoutSec:     runTimeout,
				AllowOnce:      runAllowOnce,
				Force:          runForce,
				StrictSnapshot: runStrictSnapshot,
				Stream:         streamWriter,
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
			if res.Warning != "" {
				fmt.Fprintf(cmd.ErrOrStderr(), "warning: %s\n", res.Warning)
			}
			modelTag := ""
			if res.CurrentModel != "" {
				modelTag = " · " + res.CurrentModel
			}
			fmt.Fprintf(cmd.OutOrStdout(), "\n[peer: %s%s · %s · %dms]\n", res.Peer, modelTag, res.Mode, res.DurationMS)
			return nil
		},
	}
	runCmd.Flags().StringVar(&runPeerID, "peer", "", "Target peer ID (required; run `ssotctl peer probe` to inspect ready peers)")
	runCmd.Flags().StringVar(&runMode, "mode", string(peer.ModeReadOnly), "Execution mode (read-only|isolated-write)")
	runCmd.Flags().StringVar(&runCwd, "cwd", "", "Working directory / isolated worktree path")
	runCmd.Flags().StringVar(&runPrompt, "prompt", "", "Prompt text")
	runCmd.Flags().StringVar(&runPromptFile, "prompt-file", "", "Read prompt text from UTF-8 file")
	runCmd.Flags().StringVar(&runModel, "model", "", "Optional model override (defaults to peer's own configured model)")
	runCmd.Flags().StringVar(&runEffort, "effort", "", "Optional effort/thinking override")
	runCmd.Flags().StringVar(&runResume, "resume", "", "Optional session ID to resume")
	runCmd.Flags().StringVar(&runSelf, "self", "", "Override detected current host ID")
	runCmd.Flags().IntVar(&runTimeout, "timeout", peer.DefaultRunTimeoutSec, "Timeout in seconds")
	runCmd.Flags().BoolVar(&runAllowOnce, "allow-once", false, "Allow a single run without saving to trust pool")
	runCmd.Flags().BoolVar(&runForce, "force", false, "Bypass dirty-workspace gate for isolated-write")
	runCmd.Flags().BoolVar(&runStrictSnapshot, "strict-snapshot", false, "Fail read-only runs if workspace files change (for exclusive worktrees)")
	runCmd.Flags().BoolVar(&runStream, "stream", false, "Stream ACP progress updates to stderr")
	_ = runCmd.MarkFlagRequired("peer")

	peerCmd.AddCommand(discoverCmd, probeCmd, registerCmd, trustCmd, runCmd)
	RootCmd.AddCommand(peerCmd)
}

func nonEmptyOr(s, fallback string) string {
	if strings.TrimSpace(s) == "" {
		return fallback
	}
	return s
}

func compactLine(s string, max int) string {
	s = strings.Join(strings.Fields(s), " ")
	if len(s) > max && max > 3 {
		return s[:max-3] + "..."
	}
	return s
}
