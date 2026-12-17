package cli

import (
	"errors"
	"fmt"

	"github.com/spf13/cobra"

	"github.com/HugoSkylight/truth-driven-lifecycle-engineering/cli/internal/config"
	"github.com/HugoSkylight/truth-driven-lifecycle-engineering/cli/internal/report"
	"github.com/HugoSkylight/truth-driven-lifecycle-engineering/cli/internal/rules/design"
)

func init() {
	VerifyCmd.AddCommand(&cobra.Command{
		Use:   "design",
		Short: "Verify frontend DESIGN.md contracts, CSS :root token parity, and incremental diffs",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			repoRoot, err := config.ResolveRepo(Opts.Repo)
			if err != nil {
				return &ExitCodeError{Code: ExitError, Err: err}
			}

			var violations []report.Violation
			cfg, err := config.Load(repoRoot)
			if err != nil {
				var verr *config.ValidationError
				if errors.As(err, &verr) {
					violations = []report.Violation{{
						Rule: "design.config",
						File: config.ConfigRelPath,
						Msg:  verr.Error(),
					}}
				} else {
					return &ExitCodeError{Code: ExitError, Err: err}
				}
			} else {
				violations, err = design.Verify(repoRoot, cfg.DesignSurfaces, cfg.DesignSurfacesOrder, Opts.Against)
				if err != nil {
					return &ExitCodeError{Code: ExitError, Err: err}
				}
			}

			if Opts.JSON {
				return EmitVerify(cmd, "verify design", "", "", violations)
			}
			if len(violations) == 0 {
				fmt.Fprintln(cmd.OutOrStdout(), "design system check passed")
				return nil
			}
			fmt.Fprintln(cmd.OutOrStdout(), "design system check failed:")
			for _, v := range violations {
				fmt.Fprintf(cmd.OutOrStdout(), "- %s\n", v.Msg)
			}
			return &ExitCodeError{Code: ExitViolations, Rendered: true}
		},
	})
}
