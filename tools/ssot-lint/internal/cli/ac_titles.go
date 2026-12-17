package cli

import (
	"fmt"

	"github.com/spf13/cobra"

	"github.com/HugoSkylight/truth-driven-lifecycle-engineering/tools/ssot-lint/internal/config"
	"github.com/HugoSkylight/truth-driven-lifecycle-engineering/tools/ssot-lint/internal/rules/actitles"
)

func init() {
	var fixFlag bool

	cmd := &cobra.Command{
		Use:   "ac-titles",
		Short: "Verify cross-file US/AC and US/EX derived rule-name titles",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			repoRoot, err := config.ResolveRepo(Opts.Repo)
			if err != nil {
				return &ExitCodeError{Code: ExitError, Err: err}
			}

			if fixFlag {
				rewritten, err := actitles.Fix(repoRoot, Opts.Against)
				if err != nil {
					return &ExitCodeError{Code: ExitError, Err: err}
				}
				if !Opts.JSON {
					fmt.Fprintf(cmd.OutOrStdout(), "ac-titles: rewrote %d file(s)\n", len(rewritten))
				}
			}

			violations, err := actitles.Verify(repoRoot, Opts.Against)
			if err != nil {
				return &ExitCodeError{Code: ExitError, Err: err}
			}
			return EmitVerify(
				cmd,
				"ac-titles",
				"PASS: ac-titles verification clean.",
				"FAIL: ac-titles verification found violations:",
				violations,
			)
		},
	}

	cmd.Flags().BoolVar(&fixFlag, "fix", false, "Rewrite cross-file US/AC and US/EX titles in place from Story tables")
	RootCmd.AddCommand(cmd)
}
