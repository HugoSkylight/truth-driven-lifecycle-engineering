package cli

import (
	"errors"
	"fmt"
	"io"
	"strconv"
	"strings"

	"github.com/spf13/cobra"
	"github.com/spf13/pflag"

	"github.com/HugoSkylight/truth-driven-lifecycle-engineering/cli/internal/report"
)

const (
	ExitOK         = 0
	ExitViolations = 1
	ExitError      = 2
)

var Version = "dev"

type Options struct {
	Repo    string
	Against string
	JSON    bool
}

var Opts Options

type ExitCodeError struct {
	Code     int
	Rendered bool
	Err      error
}

func (e *ExitCodeError) Error() string {
	if e.Err != nil {
		return e.Err.Error()
	}
	return fmt.Sprintf("exit status %d", e.Code)
}

func (e *ExitCodeError) Unwrap() error {
	return e.Err
}

var RootCmd = &cobra.Command{
	Use:           "ssotctl",
	Short:         "TDLE SSOT structural verification CLI",
	SilenceUsage:  true,
	SilenceErrors: true,
}

var VerifyCmd = &cobra.Command{
	Use:   "verify",
	Short: "Run SSOT layer structural verifiers",
}

func init() {
	RootCmd.PersistentFlags().StringVar(&Opts.Repo, "repo", "", "Repository root path (defaults to git top-level, fallback cwd)")
	RootCmd.PersistentFlags().StringVar(&Opts.Against, "against", "", "Git base revision for incremental checks")
	RootCmd.PersistentFlags().BoolVar(&Opts.JSON, "json", false, "Emit a single ssotctl/v1 JSON report on stdout")
	RootCmd.AddCommand(VerifyCmd)
}

func EmitVerify(cmd *cobra.Command, commandName, passMsg, failHeader string, violations []report.Violation) error {
	if Opts.JSON {
		rep := report.New(commandName)
		rep.OK = len(violations) == 0
		if violations != nil {
			rep.Violations = violations
		}
		if err := rep.WriteJSON(cmd.OutOrStdout()); err != nil {
			return &ExitCodeError{Code: ExitError, Err: err}
		}
		if !rep.OK {
			return &ExitCodeError{Code: ExitViolations, Rendered: true}
		}
		return nil
	}

	if len(violations) == 0 {
		fmt.Fprintln(cmd.OutOrStdout(), passMsg)
		return nil
	}
	fmt.Fprintln(cmd.ErrOrStderr(), failHeader)
	for _, v := range violations {
		fmt.Fprintf(cmd.ErrOrStderr(), "  - %s\n", v.Msg)
	}
	return &ExitCodeError{Code: ExitViolations, Rendered: true}
}

func resetFlagSet(fs *pflag.FlagSet) {
	fs.VisitAll(func(f *pflag.Flag) {
		if sv, ok := f.Value.(pflag.SliceValue); ok && f.DefValue == "[]" {
			_ = sv.Replace(nil)
		} else {
			_ = f.Value.Set(f.DefValue)
		}
		f.Changed = false
	})
}

func resetFlags(cmd *cobra.Command) {
	resetFlagSet(cmd.PersistentFlags())
	resetFlagSet(cmd.LocalFlags())
	for _, child := range cmd.Commands() {
		resetFlags(child)
	}
}

func prepareCommandGroups(cmd *cobra.Command) {
	for _, child := range cmd.Commands() {
		prepareCommandGroups(child)
	}
	if cmd == RootCmd || len(cmd.Commands()) == 0 || cmd.Run != nil || cmd.RunE != nil {
		return
	}
	cmd.Args = cobra.NoArgs
	cmd.RunE = func(cmd *cobra.Command, _ []string) error {
		names := make([]string, 0, len(cmd.Commands()))
		for _, child := range cmd.Commands() {
			if child.IsAvailableCommand() {
				names = append(names, child.Name())
			}
		}
		return &ExitCodeError{
			Code: ExitError,
			Err:  fmt.Errorf("%s requires a subcommand (available: %s)", cmd.CommandPath(), strings.Join(names, ", ")),
		}
	}
}

func Execute(args []string, stdout, stderr io.Writer) int {
	Opts = Options{}
	resetFlags(RootCmd)
	prepareCommandGroups(RootCmd)
	RootCmd.SetOut(stdout)
	RootCmd.SetErr(stderr)
	RootCmd.SetArgs(args)

	cmd, err := RootCmd.ExecuteC()
	if err == nil {
		return ExitOK
	}

	var outputErr *report.OutputError
	if errors.As(err, &outputErr) {
		return ExitError
	}
	var exitErr *ExitCodeError
	if errors.As(err, &exitErr) && exitErr.Rendered {
		return exitErr.Code
	}

	code := ExitError
	if exitErr != nil {
		code = exitErr.Code
	}

	if jsonMode(args) {
		rep := report.New(resolveCommandName(cmd, args))
		rep.OK = false
		rep.Error = err.Error()
		if err := rep.WriteJSON(stdout); err != nil {
			return ExitError
		}
	} else {
		fmt.Fprintf(stderr, "ssotctl: %s\n", err.Error())
	}
	return code
}

func jsonMode(args []string) bool {
	mode := Opts.JSON
	for _, a := range args {
		if a == "--" {
			break
		}
		if a == "--json" {
			mode = true
			continue
		}
		if value, ok := strings.CutPrefix(a, "--json="); ok {
			if parsed, err := strconv.ParseBool(value); err == nil {
				mode = parsed
			}
		}
	}
	return mode
}

func resolveCommandName(cmd *cobra.Command, args []string) string {
	if cmd != nil && cmd != RootCmd {
		path := strings.TrimPrefix(cmd.CommandPath(), RootCmd.Name())
		path = strings.TrimSpace(path)
		if path != "" {
			return path
		}
	}
	parts := make([]string, 0, 2)
	for _, a := range args {
		if strings.HasPrefix(a, "-") {
			continue
		}
		parts = append(parts, a)
		if len(parts) == 2 {
			break
		}
	}
	if len(parts) > 0 {
		return strings.Join(parts, " ")
	}
	return RootCmd.Name()
}
