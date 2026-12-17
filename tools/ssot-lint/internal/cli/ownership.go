package cli

import (
	"encoding/json"
	"fmt"
	"strings"

	"github.com/spf13/cobra"

	"github.com/HugoSkylight/truth-driven-lifecycle-engineering/tools/ssot-lint/internal/config"
	"github.com/HugoSkylight/truth-driven-lifecycle-engineering/tools/ssot-lint/internal/report"
	"github.com/HugoSkylight/truth-driven-lifecycle-engineering/tools/ssot-lint/internal/rules/domain"
)

type ownershipTraceReport struct {
	report.Report
	Trace []domain.TraceResult `json:"trace"`
}

func init() {
	var (
		traceAnchors  []string
		prodOwnership bool
	)

	cmd := &cobra.Command{
		Use:     "ownership",
		Aliases: []string{"domain", "architecture"},
		Short:   "Verify L3 module ownership, bidirectional seams, and production root mapping",
		Args:    cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			traces := traceAnchors
			onlyProd := prodOwnership

			repoRoot, err := config.ResolveRepo(Opts.Repo)
			if err != nil {
				return &ExitCodeError{Code: ExitError, Err: err}
			}

			if len(traces) > 0 {
				var invalid []string
				for _, anchor := range traces {
					if !domain.ValidateTraceAnchor(anchor) {
						invalid = append(invalid, anchor)
					}
				}
				if len(invalid) > 0 {
					msg := fmt.Sprintf("--trace expects US-NNNN/AC-XX; rejected: %s", strings.Join(invalid, ", "))
					if Opts.JSON {
						return &ExitCodeError{Code: ExitError, Err: fmt.Errorf("%s", msg)}
					}
					fmt.Fprintf(cmd.ErrOrStderr(), "FAIL: %s\n", msg)
					return &ExitCodeError{Code: ExitError, Rendered: true}
				}

				results, err := domain.TraceAnchors(repoRoot, traces)
				if err != nil {
					return &ExitCodeError{Code: ExitError, Err: err}
				}
				if Opts.JSON {
					rep := report.New("ownership")
					rep.OK = true
					enc := json.NewEncoder(cmd.OutOrStdout())
					enc.SetEscapeHTML(false)
					if err := enc.Encode(ownershipTraceReport{Report: rep, Trace: results}); err != nil {
						return &ExitCodeError{Code: ExitError, Err: err}
					}
					return nil
				}
				for _, r := range results {
					owners := "-"
					if len(r.DomainOwners) > 0 {
						owners = strings.Join(r.DomainOwners, "; ")
					}
					fmt.Fprintf(cmd.OutOrStdout(), "%s\n  domain owner   : %s\n", r.Anchor, owners)
				}
				return nil
			}

			cfg, err := config.Load(repoRoot)
			if err != nil {
				return &ExitCodeError{Code: ExitError, Err: err}
			}

			var violations []report.Violation
			if onlyProd {
				violations, err = domain.VerifyProductionOwnership(repoRoot, cfg)
			} else {
				violations, err = domain.Verify(repoRoot, cfg, Opts.Against)
			}
			if err != nil {
				return &ExitCodeError{Code: ExitError, Err: err}
			}
			return EmitVerify(
				cmd,
				"ownership",
				"PASS: ownership verification clean.",
				"FAIL: ownership verification found violations:",
				violations,
			)
		},
	}

	cmd.Flags().StringArrayVar(&traceAnchors, "trace", nil, "Print the Domain owner declared for one L2 acceptance anchor, then exit (repeatable)")
	cmd.Flags().BoolVar(&prodOwnership, "production-ownership", false, "Only verify that production source files belong to registered runtime Root prefixes")
	RootCmd.AddCommand(cmd)
}
