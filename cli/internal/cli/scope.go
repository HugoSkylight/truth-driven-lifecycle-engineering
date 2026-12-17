package cli

import (
	"encoding/json"
	"fmt"
	"strings"

	"github.com/HugoSkylight/truth-driven-lifecycle-engineering/cli/internal/config"
	"github.com/HugoSkylight/truth-driven-lifecycle-engineering/cli/internal/graph"
	"github.com/spf13/cobra"
)

func init() {
	var (
		scopeRoot string
		anchors   []string
		paths     []string
	)

	emitScopeError := func(cmd *cobra.Command, err error) error {
		if Opts.JSON {
			return &ExitCodeError{Code: ExitError, Err: err}
		}
		fmt.Fprintf(cmd.ErrOrStderr(), "ssot-review-scope: %s\n", err.Error())
		return &ExitCodeError{Code: ExitError, Rendered: true}
	}

	cmd := &cobra.Command{
		Use:   "scope",
		Short: "Derive revision-relative SSOT review scope from the local review graph",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			rootFlag := scopeRoot
			anchorArgs := append([]string(nil), anchors...)
			pathArgs := append([]string(nil), paths...)

			against := strings.TrimSpace(Opts.Against)
			if against == "" {
				return emitScopeError(cmd, fmt.Errorf("--against is required"))
			}

			targetRoot := rootFlag
			if targetRoot == "" {
				targetRoot = Opts.Repo
			}
			if targetRoot == "" {
				discovered, err := config.DiscoverRepoRoot("")
				if err != nil {
					return emitScopeError(cmd, err)
				}
				targetRoot = discovered
			}

			report, err := graph.BuildScopeReport(targetRoot, against, anchorArgs, pathArgs)
			if err != nil {
				return emitScopeError(cmd, err)
			}

			enc := json.NewEncoder(cmd.OutOrStdout())
			enc.SetEscapeHTML(false)
			enc.SetIndent("", "  ")
			if err := enc.Encode(report); err != nil {
				return emitScopeError(cmd, err)
			}

			if report.ScopeStatus == graph.StatusComplete {
				return nil
			}
			return &ExitCodeError{Code: ExitViolations, Rendered: true}
		},
	}

	cmd.Flags().StringVar(&scopeRoot, "root", "", "Repository root (default: --repo or auto-discovered git root)")
	cmd.Flags().StringArrayVar(&anchors, "anchor", nil, "Graph node id to add as a manual seed; must exist, repeatable")
	cmd.Flags().StringArrayVar(&paths, "path", nil, "Document path to add as a manual seed; must exist, repeatable")

	RootCmd.AddCommand(cmd)
}
