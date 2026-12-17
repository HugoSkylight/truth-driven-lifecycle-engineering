package cli

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/spf13/cobra"
	"github.com/spf13/pflag"

	"github.com/HugoSkylight/truth-driven-lifecycle-engineering/cli/internal/config"
	"github.com/HugoSkylight/truth-driven-lifecycle-engineering/cli/internal/l4"
	"github.com/HugoSkylight/truth-driven-lifecycle-engineering/cli/internal/report"
	"github.com/HugoSkylight/truth-driven-lifecycle-engineering/cli/internal/symbols"
)

type contractReport struct {
	report.Report
	Warnings []string `json:"warnings,omitempty"`
}

func emitNotRun(cmd *cobra.Command, commandName string, nr *symbols.NotRunError) error {
	if Opts.JSON {
		rep := report.New(commandName)
		rep.OK = false
		rep.NotRun = []string{nr.Error()}
		rep.Error = nr.Error()
		if err := rep.WriteJSON(cmd.OutOrStdout()); err != nil {
			return &ExitCodeError{Code: ExitError, Err: err}
		}
		return &ExitCodeError{Code: ExitError, Rendered: true}
	}
	fmt.Fprintln(cmd.ErrOrStderr(), nr.Error())
	return &ExitCodeError{Code: ExitError, Rendered: true}
}

func handleL4Error(cmd *cobra.Command, commandName string, err error) error {
	var nr *symbols.NotRunError
	if errors.As(err, &nr) {
		return emitNotRun(cmd, commandName, nr)
	}
	return &ExitCodeError{Code: ExitError, Err: err}
}

func appendRuleViolations(dst []report.Violation, rule string, msgs []string) []report.Violation {
	for _, m := range msgs {
		dst = append(dst, report.Violation{Rule: rule, Msg: m})
	}
	return dst
}

func resetCommandFlags(cmd *cobra.Command) {
	cmd.Flags().VisitAll(func(f *pflag.Flag) {
		f.Changed = false
		if sv, ok := f.Value.(pflag.SliceValue); ok {
			_ = sv.Replace(nil)
			return
		}
		_ = f.Value.Set(f.DefValue)
	})
}

func resolveRepoWithRootAlias(rootFlag string) (string, error) {
	target := Opts.Repo
	if rootFlag != "" {
		target = rootFlag
	}
	return config.ResolveRepo(target)
}

func isRegularFilePath(p string) bool {
	info, err := os.Stat(p)
	return err == nil && !info.IsDir()
}

func init() {
	var (
		allContracts bool
		rootFlag     string
	)

	cmd := &cobra.Command{
		Use:   "contract [paths...]",
		Short: "Verify L4 Contracts, dependency scope, and @covers closure",
		Args:  cobra.ArbitraryArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			all := allContracts
			rootArg := rootFlag
			against := Opts.Against
			defer func() {
				allContracts = false
				rootFlag = ""
				resetCommandFlags(cmd)
			}()

			if all && (len(args) > 0 || against != "") {
				msg := "verify-contract: --all cannot be combined with paths or --against"
				if Opts.JSON {
					return &ExitCodeError{Code: ExitError, Err: errors.New(msg)}
				}
				fmt.Fprintln(cmd.OutOrStdout(), msg)
				return &ExitCodeError{Code: ExitError, Rendered: true}
			}
			if len(args) > 0 && against != "" {
				msg := "verify-contract: paths cannot be combined with --against"
				if Opts.JSON {
					return &ExitCodeError{Code: ExitError, Err: errors.New(msg)}
				}
				fmt.Fprintln(cmd.OutOrStdout(), msg)
				return &ExitCodeError{Code: ExitError, Rendered: true}
			}

			repoRoot, err := resolveRepoWithRootAlias(rootArg)
			if err != nil {
				return &ExitCodeError{Code: ExitError, Err: err}
			}

			lookup := l4.NewCachedSymbolLookup()
			audit := all || (len(args) == 0 && against == "")

			if against != "" {
				claims, diagnostics, texts, err := l4.ClaimsDiagnosticsAndTexts(repoRoot)
				if err != nil {
					return handleL4Error(cmd, "verify contract", err)
				}
				calculated, err := l4.CalculateScope(repoRoot, against, l4.ScopeOptions{
					Claims:       claims,
					SymbolLookup: lookup,
				})
				if err != nil {
					return handleL4Error(cmd, "verify contract", err)
				}
				scopeErrs, err := l4.VerifyCalculated(repoRoot, calculated, against, l4.VerifyCalculatedOptions{
					Claims:       claims,
					Texts:        texts,
					SymbolLookup: lookup,
				})
				if err != nil {
					return handleL4Error(cmd, "verify contract", err)
				}
				orphanErrs, err := l4.OrphanAcceptanceViolations(repoRoot)
				if err != nil {
					return handleL4Error(cmd, "verify contract", err)
				}
				sliceErrs, err := l4.SliceCoverageViolations(repoRoot, nil)
				if err != nil {
					return handleL4Error(cmd, "verify contract", err)
				}
				closureErrs, err := l4.CoversClosureViolations(repoRoot, l4.CoversClosureOptions{
					Claims:       claims,
					Diagnostics:  diagnostics,
					Texts:        texts,
					SymbolLookup: lookup,
				})
				if err != nil {
					return handleL4Error(cmd, "verify contract", err)
				}

				violations := make([]report.Violation, 0, len(scopeErrs)+len(orphanErrs)+len(sliceErrs)+len(closureErrs))
				violations = appendRuleViolations(violations, "contract.scope", scopeErrs)
				violations = appendRuleViolations(violations, "contract.orphan_acceptance", orphanErrs)
				violations = appendRuleViolations(violations, "contract.slice_coverage", sliceErrs)
				violations = appendRuleViolations(violations, "contract.covers_closure", closureErrs)

				if Opts.JSON {
					rep := report.New("verify contract")
					rep.OK = len(violations) == 0
					rep.Violations = violations
					if err := rep.WriteJSON(cmd.OutOrStdout()); err != nil {
						return &ExitCodeError{Code: ExitError, Err: err}
					}
					if !rep.OK {
						return &ExitCodeError{Code: ExitViolations, Rendered: true}
					}
					return nil
				}

				for _, v := range violations {
					fmt.Fprintf(cmd.OutOrStdout(), "VIOLATION: %s\n", v.Msg)
				}
				verdict := "PASS"
				if len(violations) > 0 {
					verdict = "FAIL"
				}
				fmt.Fprintf(
					cmd.OutOrStdout(),
					"verify-contract: GRAPH SCOPE %s; semantic acceptance and executable design proof UNVERIFIED\n",
					verdict,
				)
				if len(violations) > 0 {
					return &ExitCodeError{Code: ExitViolations, Rendered: true}
				}
				return nil
			}

			paths, err := l4.ContractPaths(repoRoot, args, audit, "")
			if err != nil {
				return handleL4Error(cmd, "verify contract", err)
			}
			validPaths := make([]string, 0, len(paths))
			contractRoot := resolvePathForRel(filepath.Join(repoRoot, filepath.FromSlash(l4.ContractRoot)))
			for _, p := range paths {
				resolved := resolvePathForRel(p)
				rel, relErr := filepath.Rel(contractRoot, resolved)
				if relErr == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)) && isRegularFilePath(p) {
					validPaths = append(validPaths, p)
				}
			}
			claims, diagnostics, texts, err := l4.ClaimsDiagnosticsAndTexts(repoRoot)
			if err != nil {
				return handleL4Error(cmd, "verify contract", err)
			}
			designErrs, err := l4.VerifyDesign(repoRoot, paths, l4.DesignOptions{Claims: claims})
			if err != nil {
				return handleL4Error(cmd, "verify contract", err)
			}

			violations := appendRuleViolations(make([]report.Violation, 0, len(designErrs)), "contract.design", designErrs)
			if audit {
				orphanErrs, err := l4.OrphanAcceptanceViolations(repoRoot)
				if err != nil {
					return handleL4Error(cmd, "verify contract", err)
				}
				sliceErrs, err := l4.SliceCoverageViolations(repoRoot, nil)
				if err != nil {
					return handleL4Error(cmd, "verify contract", err)
				}
				closureErrs, err := l4.CoversClosureViolations(repoRoot, l4.CoversClosureOptions{
					Claims:       claims,
					Diagnostics:  diagnostics,
					Texts:        texts,
					SymbolLookup: lookup,
				})
				if err != nil {
					return handleL4Error(cmd, "verify contract", err)
				}
				violations = appendRuleViolations(violations, "contract.orphan_acceptance", orphanErrs)
				violations = appendRuleViolations(violations, "contract.slice_coverage", sliceErrs)
				violations = appendRuleViolations(violations, "contract.covers_closure", closureErrs)
			} else {
				sliceErrs, err := l4.SliceCoverageViolations(repoRoot, validPaths)
				if err != nil {
					return handleL4Error(cmd, "verify contract", err)
				}
				violations = appendRuleViolations(violations, "contract.slice_coverage", sliceErrs)
			}

			var allowlist map[string]struct{}
			if audit {
				cfg, err := config.Load(repoRoot)
				if err != nil {
					return handleL4Error(cmd, "verify contract", err)
				}
				allowlist = cfg.LegacyUnclaimedAllowlist
			}
			landingWarnings, landingViolations, err := l4.AuditLandings(repoRoot, validPaths, l4.ReadinessOptions{
				Claims:       claims,
				Texts:        texts,
				SymbolLookup: lookup,
			}, allowlist)
			if err != nil {
				return handleL4Error(cmd, "verify contract", err)
			}
			violations = appendRuleViolations(violations, "contract.landing", landingViolations)

			if Opts.JSON {
				rep := report.New("verify contract")
				rep.OK = len(violations) == 0
				rep.Violations = violations
				enc := json.NewEncoder(cmd.OutOrStdout())
				enc.SetEscapeHTML(false)
				if err := enc.Encode(contractReport{Report: rep, Warnings: landingWarnings}); err != nil {
					return &ExitCodeError{Code: ExitError, Err: err}
				}
				if !rep.OK {
					return &ExitCodeError{Code: ExitViolations, Rendered: true}
				}
				return nil
			}

			for _, w := range landingWarnings {
				fmt.Fprintf(cmd.OutOrStdout(), "WARNING: %s\n", w)
			}
			for _, v := range violations {
				fmt.Fprintf(cmd.OutOrStdout(), "VIOLATION: %s\n", v.Msg)
			}
			if len(violations) > 0 {
				fmt.Fprintf(cmd.OutOrStdout(), "verify-contract: FAIL (%d violation(s))\n", len(violations))
				return &ExitCodeError{Code: ExitViolations, Rendered: true}
			}
			mode := "PASS"
			if audit {
				mode = "AUDIT"
			}
			fmt.Fprintf(
				cmd.OutOrStdout(),
				"verify-contract: %s (%d Contract(s), %d unclaimed or unready FT/PBT row(s))\n",
				mode,
				len(paths),
				len(landingWarnings),
			)
			return nil
		},
	}

	cmd.Flags().BoolVar(&allContracts, "all", false, "Audit every Contract under docs/contracts")
	cmd.Flags().StringVar(&rootFlag, "root", "", "Repository root path (alias for --repo)")
	VerifyCmd.AddCommand(cmd)
}
