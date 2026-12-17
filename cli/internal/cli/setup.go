package cli

import (
	"encoding/json"
	"io"

	"github.com/spf13/cobra"

	"github.com/HugoSkylight/truth-driven-lifecycle-engineering/cli/internal/setup"
)

func init() {
	var (
		setupRoot    string
		setupRuntime string
		documentPath string
	)

	setupCmd := &cobra.Command{
		Use:   "setup",
		Short: "Read SSOT workspace facts and manage the current runtime's global ssot-models.md",
	}
	setupCmd.PersistentFlags().StringVar(&setupRoot, "root", "", "Working directory used for optional Git discovery")
	setupCmd.PersistentFlags().StringVar(&setupRuntime, "runtime", "auto", "Target host runtime (auto|antigravity|claude|codex|omp|opencode)")

	resolveRoot := func() string {
		if setupRoot != "" {
			return setupRoot
		}
		if Opts.Repo != "" {
			return Opts.Repo
		}
		return "."
	}

	writeSetupJSON := func(w io.Writer, v any, indent bool) error {
		enc := json.NewEncoder(w)
		enc.SetEscapeHTML(false)
		if indent {
			enc.SetIndent("", " ")
		}
		return enc.Encode(v)
	}

	emitSetupError := func(cmd *cobra.Command, err error) error {
		_ = writeSetupJSON(cmd.OutOrStdout(), setup.ErrorResult{
			Valid:  false,
			Issues: []string{err.Error()},
		}, false)
		return &ExitCodeError{Code: ExitError, Rendered: true}
	}

	checkCmd := &cobra.Command{
		Use:   "check",
		Short: "Read optional Git facts and the current runtime's ssot-models.md without writing",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			res, err := setup.Check(resolveRoot(), setupRuntime, nil)
			if err != nil {
				return emitSetupError(cmd, err)
			}
			if err := writeSetupJSON(cmd.OutOrStdout(), res, true); err != nil {
				return &ExitCodeError{Code: ExitError, Err: err}
			}
			return nil
		},
	}

	configureCmd := &cobra.Command{
		Use:   "configure-models",
		Short: "Validate and atomically write the current runtime's ssot-models.md",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			res, err := setup.ConfigureModels(resolveRoot(), documentPath, setupRuntime, nil)
			if err != nil {
				return emitSetupError(cmd, err)
			}
			if err := writeSetupJSON(cmd.OutOrStdout(), res, true); err != nil {
				return &ExitCodeError{Code: ExitError, Err: err}
			}
			return nil
		},
	}
	configureCmd.Flags().StringVar(&documentPath, "document", "", "UTF-8 Markdown input; never executed")
	_ = configureCmd.MarkFlagRequired("document")

	setupCmd.AddCommand(checkCmd, configureCmd)
	RootCmd.AddCommand(setupCmd)
}
