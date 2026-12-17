package cli

import (
	"github.com/spf13/cobra"

	"github.com/HugoSkylight/truth-driven-lifecycle-engineering/cli/internal/config"
	"github.com/HugoSkylight/truth-driven-lifecycle-engineering/cli/internal/rules/outcome"
)

func init() {
	VerifyCmd.AddCommand(&cobra.Command{
		Use:   "outcome",
		Short: "Verify L1 Mission, L2 Outcome, and User Journey SSOT structure",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			repoRoot, err := config.ResolveRepo(Opts.Repo)
			if err != nil {
				return &ExitCodeError{Code: ExitError, Err: err}
			}
			cfg, err := config.Load(repoRoot)
			if err != nil {
				return &ExitCodeError{Code: ExitError, Err: err}
			}
			violations, err := outcome.Verify(repoRoot, cfg, Opts.Against)
			if err != nil {
				return &ExitCodeError{Code: ExitError, Err: err}
			}
			return EmitVerify(
				cmd,
				"verify outcome",
				"PASS: to-outcome verification clean.",
				"FAIL: to-outcome verification found violations:",
				violations,
			)
		},
	})
}
