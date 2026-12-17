package cli

import (
	"github.com/spf13/cobra"

	"github.com/HugoSkylight/truth-driven-lifecycle-engineering/cli/internal/config"
	"github.com/HugoSkylight/truth-driven-lifecycle-engineering/cli/internal/rules/story"
)

func init() {
	VerifyCmd.AddCommand(&cobra.Command{
		Use:   "story",
		Short: "Verify L2 User Story SSOT structure against User Journey flows",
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
			violations, err := story.Verify(repoRoot, cfg, Opts.Against)
			if err != nil {
				return &ExitCodeError{Code: ExitError, Err: err}
			}
			return EmitVerify(
				cmd,
				"verify story",
				"PASS: to-story verification clean.",
				"FAIL: to-story verification found violations:",
				violations,
			)
		},
	})
}
