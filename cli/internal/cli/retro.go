package cli

import (
	"encoding/json"
	"fmt"
	"os"
	"strings"

	"github.com/spf13/cobra"

	"github.com/HugoSkylight/truth-driven-lifecycle-engineering/cli/internal/config"
	"github.com/HugoSkylight/truth-driven-lifecycle-engineering/cli/internal/report"
	"github.com/HugoSkylight/truth-driven-lifecycle-engineering/cli/internal/retro"
)

func init() {
	retroCmd := &cobra.Command{
		Use:   "retro",
		Short: "Read-only cross-Harness session indexing and RSI evidence helpers",
	}

	var (
		sessDays      int
		sessAllRepos  bool
		sessHarnesses string
		sessExtraDirs []string
		sessSort      string
		sessLimit     int
	)

	sessionsCmd := &cobra.Command{
		Use:   "sessions",
		Short: "Index recent local sessions across installed Harnesses (Claude, Codex, OMP, Antigravity, custom JSONL) with mechanical friction signals",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			repo := ""
			if !sessAllRepos {
				if r, err := config.ResolveRepo(Opts.Repo); err == nil {
					repo = r
				} else {
					cwd, _ := os.Getwd()
					repo = cwd
				}
			}

			var harnesses []string
			if strings.TrimSpace(sessHarnesses) != "" {
				for _, part := range strings.Split(sessHarnesses, ",") {
					if p := strings.TrimSpace(part); p != "" {
						harnesses = append(harnesses, p)
					}
				}
			}

			extra := map[string]string{}
			for _, spec := range sessExtraDirs {
				label, dir, ok := strings.Cut(spec, "=")
				label = strings.TrimSpace(label)
				dir = strings.TrimSpace(dir)
				if !ok || label == "" || dir == "" {
					return &ExitCodeError{Code: ExitError, Err: fmt.Errorf("invalid --extra-dir %q (want label=/path/to/dir)", spec)}
				}
				if err := retro.ValidateHarnessFilter(strings.ToLower(label)); err != nil {
					return &ExitCodeError{Code: ExitError, Err: err}
				}
				extra[label] = dir
			}

			res, err := retro.ScanSessions(retro.ScanOptions{
				Repo:      repo,
				AllRepos:  sessAllRepos,
				Days:      sessDays,
				Harnesses: harnesses,
				ExtraDirs: extra,
				SortBy:    sessSort,
				Limit:     sessLimit,
			})
			if err != nil {
				return &ExitCodeError{Code: ExitError, Err: err}
			}

			if Opts.JSON {
				rep := struct {
					report.Report
					retro.ScanResult
				}{
					Report:     report.New("retro sessions"),
					ScanResult: res,
				}
				rep.OK = true
				enc := json.NewEncoder(cmd.OutOrStdout())
				enc.SetEscapeHTML(false)
				enc.SetIndent("", "  ")
				return enc.Encode(rep)
			}

			scope := res.Repo
			if res.AllRepos {
				scope = "all-repos"
			}
			fmt.Fprintf(cmd.OutOrStdout(), "scope=%s days=%d sort=%s matched=%d showing=%d harnesses=%s\n",
				scope, res.Days, res.SortBy, res.TotalMatched, len(res.Sessions), strings.Join(res.ScannedHarnesses, ","))
			for _, s := range res.Sessions {
				tags := make([]string, 0, len(s.Signals)+1)
				if s.ReadOnly {
					tags = append(tags, "read-only")
				}
				tags = append(tags, s.Signals...)
				sig := "-"
				if len(tags) > 0 {
					sig = strings.Join(tags, ",")
				}
				fmt.Fprintf(cmd.OutOrStdout(), "  %-11s score=%-3d tools=%-3d edits=%-3d errs=%-2d streak=%-2d %s  [%s]  %s\n",
					s.Harness, s.AnomalyScore, s.ToolCalls, s.EditCalls, s.ToolErrors, s.MaxNoEditStreak,
					s.UpdatedAt.Format("2006-01-02 15:04"), sig, s.Path)
			}
			for _, sk := range res.SkippedSources {
				fmt.Fprintf(cmd.OutOrStdout(), "  [skipped] %s (%s): %s\n", sk.Harness, sk.Reason, sk.Path)
			}
			return nil
		},
	}

	sessionsCmd.Flags().IntVar(&sessDays, "days", retro.DefaultDays, "Lookback window in days (0 = all time)")
	sessionsCmd.Flags().BoolVar(&sessAllRepos, "all-repos", false, "Scan sessions across all repositories instead of current repo only")
	sessionsCmd.Flags().StringVar(&sessHarnesses, "harness", "", "Comma-separated harness filter (e.g. claude,codex,omp,antigravity)")
	sessionsCmd.Flags().StringArrayVar(&sessExtraDirs, "extra-dir", nil, "Additional custom JSONL session directory in label=/path format (repeatable)")
	sessionsCmd.Flags().StringVar(&sessSort, "sort", "anomaly", "Sort order: anomaly|recent")
	sessionsCmd.Flags().IntVar(&sessLimit, "limit", retro.DefaultLimit, "Max sessions to output (0 = unlimited)")

	retroCmd.AddCommand(sessionsCmd)
	RootCmd.AddCommand(retroCmd)
}
