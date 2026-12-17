package cli

import (
	"encoding/json"
	"fmt"
	"path/filepath"
	"strings"

	"github.com/spf13/cobra"

	"github.com/HugoSkylight/truth-driven-lifecycle-engineering/tools/ssot-lint/internal/l4"
	"github.com/HugoSkylight/truth-driven-lifecycle-engineering/tools/ssot-lint/internal/pyre"
	"github.com/HugoSkylight/truth-driven-lifecycle-engineering/tools/ssot-lint/internal/report"
)

type readinessReport struct {
	report.Report
	Info []string `json:"info,omitempty"`
}

func selectedReadinessChecks(c l4.Contract, checks []string) (map[string]struct{}, error) {
	if len(checks) == 0 {
		return l4.CheckIDs(c), nil
	}
	selected := make(map[string]struct{})
	prefix := c.Slug + "/"
	for _, item := range checks {
		for _, token := range strings.Split(item, ",") {
			part := strings.TrimFunc(token, pyre.IsSpace)
			if part == "" {
				continue
			}
			scoped := part
			if strings.HasPrefix(part, prefix) {
				scoped = part[len(prefix):]
			}
			if !strings.Contains(scoped, "/") {
				parsed, err := l4.ParseCheckIDs(scoped)
				if err != nil {
					return nil, err
				}
				if len(parsed) > 0 {
					for id := range parsed {
						selected[id] = struct{}{}
					}
					continue
				}
			}
			selected[scoped] = struct{}{}
		}
	}
	return selected, nil
}

func resolvePathForRel(p string) string {
	abs, err := filepath.Abs(p)
	if err != nil {
		return filepath.Clean(p)
	}
	if resolved, err := filepath.EvalSymlinks(abs); err == nil {
		return resolved
	}
	return abs
}

func dedupeViolations(items []report.Violation) []report.Violation {
	if len(items) <= 1 {
		return items
	}
	seen := make(map[string]struct{}, len(items))
	out := make([]report.Violation, 0, len(items))
	for _, v := range items {
		if _, ok := seen[v.Msg]; ok {
			continue
		}
		seen[v.Msg] = struct{}{}
		out = append(out, v)
	}
	return out
}

func init() {
	var (
		checkFlags []string
		verifyImpl bool
		rootFlag   string
	)

	cmd := &cobra.Command{
		Use:   "readiness <contract paths...>",
		Short: "Check implementation readiness for explicit L4 Contracts",
		Args:  cobra.MinimumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			checks := append([]string(nil), checkFlags...)
			impl := verifyImpl
			rootArg := rootFlag
			defer func() {
				checkFlags = nil
				verifyImpl = false
				rootFlag = ""
				resetCommandFlags(cmd)
			}()

			repoRoot, err := resolveRepoWithRootAlias(rootArg)
			if err != nil {
				return &ExitCodeError{Code: ExitError, Err: err}
			}

			paths, err := l4.ContractPaths(repoRoot, args, false, "")
			if err != nil {
				return handleL4Error(cmd, "readiness", err)
			}
			claims, _, texts, err := l4.ClaimsDiagnosticsAndTexts(repoRoot)
			if err != nil {
				return handleL4Error(cmd, "readiness", err)
			}
			designErrs, err := l4.VerifyDesign(repoRoot, paths, l4.DesignOptions{Claims: claims})
			if err != nil {
				return handleL4Error(cmd, "readiness", err)
			}

			violations := appendRuleViolations(make([]report.Violation, 0, len(designErrs)), "readiness.design", designErrs)
			lookup := l4.NewCachedSymbolLookup()
			var info []string

			for _, p := range paths {
				if !isRegularFilePath(p) || filepath.Base(p) == "README.md" {
					continue
				}
				rel, err := filepath.Rel(repoRoot, resolvePathForRel(p))
				if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
					violations = append(violations, report.Violation{
						Rule: "readiness.parse",
						Msg:  fmt.Sprintf("%s: unable to parse Contract: path is not in the subpath of %s", p, repoRoot),
					})
					continue
				}
				c, err := l4.ParseContract(p)
				if err != nil {
					violations = append(violations, report.Violation{
						Rule: "readiness.parse",
						Msg:  fmt.Sprintf("%s: unable to parse Contract: %v", p, err),
					})
					continue
				}
				selected, err := selectedReadinessChecks(c, checks)
				if err != nil {
					return &ExitCodeError{Code: ExitError, Err: err}
				}
				violations = appendRuleViolations(violations, "readiness.unknown_check", l4.UnknownCheckViolations(c, selected))
				if impl {
					target := c
					if len(checks) > 0 {
						filtered := make([]l4.FrozenTest, 0, len(c.Tests))
						for _, t := range c.Tests {
							if _, ok := selected[t.Identity]; ok {
								filtered = append(filtered, t)
							}
						}
						target.Tests = filtered
					}
					implErrs, err := l4.VerifyImplementationReadiness(repoRoot, target, l4.ReadinessOptions{
						Claims:       claims,
						Texts:        texts,
						SymbolLookup: lookup,
					})
					if err != nil {
						return handleL4Error(cmd, "readiness", err)
					}
					violations = appendRuleViolations(violations, "readiness.implementation", implErrs)
				}
				info = append(info, fmt.Sprintf("%s: %d ledger test(s)", filepath.ToSlash(rel), len(c.Tests)))
			}

			violations = dedupeViolations(violations)

			if Opts.JSON {
				rep := report.New("readiness")
				rep.OK = len(violations) == 0
				rep.Violations = violations
				enc := json.NewEncoder(cmd.OutOrStdout())
				enc.SetEscapeHTML(false)
				if err := enc.Encode(readinessReport{Report: rep, Info: info}); err != nil {
					return &ExitCodeError{Code: ExitError, Err: err}
				}
				if !rep.OK {
					return &ExitCodeError{Code: ExitViolations, Rendered: true}
				}
				return nil
			}

			for _, line := range info {
				fmt.Fprintln(cmd.OutOrStdout(), line)
			}
			for _, v := range violations {
				fmt.Fprintf(cmd.ErrOrStderr(), "VIOLATION: %s\n", v.Msg)
			}
			if len(violations) > 0 {
				fmt.Fprintf(cmd.ErrOrStderr(), "check-readiness: %d violation(s)\n", len(violations))
				return &ExitCodeError{Code: ExitViolations, Rendered: true}
			}
			fmt.Fprintln(cmd.OutOrStdout(), "check-readiness: OK")
			return nil
		},
	}

	cmd.Flags().StringArrayVar(&checkFlags, "check", nil, "Limit readiness check to selected FT/PBT IDs (repeatable, comma-separated)")
	cmd.Flags().BoolVar(&verifyImpl, "verify-implementation", false, "Require every declared FT/PBT row to be claimed by @covers(...) on a real, non-stub test declaration")
	cmd.Flags().StringVar(&rootFlag, "root", "", "Repository root path (alias for --repo)")
	RootCmd.AddCommand(cmd)
}
