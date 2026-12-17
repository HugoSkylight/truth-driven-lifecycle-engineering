package cli

import (
	"encoding/json"
	"fmt"
	"os"

	"github.com/spf13/cobra"
	"github.com/spf13/pflag"

	"github.com/HugoSkylight/truth-driven-lifecycle-engineering/cli/internal/config"
	"github.com/HugoSkylight/truth-driven-lifecycle-engineering/cli/internal/plan"
	"github.com/HugoSkylight/truth-driven-lifecycle-engineering/cli/internal/report"
)

type planFrontierReport struct {
	report.Report
	Mode     string              `json:"mode"`
	Units    []plan.UnitReport   `json:"units"`
	Runnable []string            `json:"runnable"`
	Carrier  *plan.CarrierReport `json:"carrier,omitempty"`
	Deferred map[string][]string `json:"deferred"`
}

func init() {
	var (
		draftParent string
		planIID     int
		project     string
		rootFlag    string
	)

	planCmd := &cobra.Command{
		Use:   "plan",
		Short: "Validate L4 Delivery Plans and derive the live execution frontier",
	}

	resetFlags := func(cmd *cobra.Command) {
		reset := func(fs *pflag.FlagSet) {
			fs.VisitAll(func(f *pflag.Flag) {
				f.Changed = false
				_ = f.Value.Set(f.DefValue)
			})
		}
		reset(planCmd.PersistentFlags())
		reset(cmd.Flags())
		draftParent = ""
		planIID = 0
		project = ""
		rootFlag = ""
	}

	frontierCmd := &cobra.Command{
		Use:   "frontier",
		Short: "Validate the parent Delivery DAG, optionally deriving the live frontier",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			draftChanged := cmd.Flags().Changed("draft-parent")
			planChanged := cmd.Flags().Changed("plan")
			draft := draftParent
			iid := planIID
			proj := project
			rFlag := rootFlag
			defer resetFlags(cmd)

			if draftChanged == planChanged {
				return &ExitCodeError{
					Code: ExitError,
					Err:  fmt.Errorf("exactly one of --draft-parent or --plan is required"),
				}
			}
			if planChanged && iid <= 0 {
				return &ExitCodeError{
					Code: ExitError,
					Err:  fmt.Errorf("--plan must be a positive issue IID"),
				}
			}

			repoArg := Opts.Repo
			if rFlag != "" {
				repoArg = rFlag
			}
			repoRoot, err := config.ResolveRepo(repoArg)
			if err != nil {
				return emitPlanError(cmd, err)
			}

			var (
				client       plan.Client
				issue        plan.Issue
				description  string
				frontierOpts plan.FrontierOptions
			)
			if planChanged {
				cfg, err := config.Load(repoRoot)
				if err != nil {
					return emitPlanError(cmd, err)
				}
				frontierOpts.GitLabIssueStatusLabels = cfg.GitLabIssueStatusLabels
				client = plan.NewGLabClient(proj, repoRoot)
				issue, err = client.Issue(iid)
				if err != nil {
					return emitPlanError(cmd, err)
				}
				description = issue.Description
			} else {
				raw, err := os.ReadFile(draft)
				if err != nil {
					return emitPlanError(cmd, err)
				}
				description = string(raw)
			}

			res, err := plan.Evaluate(repoRoot, description, planChanged, client, issue, frontierOpts)
			if err != nil {
				if !Opts.JSON {
					for _, line := range res.Lines {
						fmt.Fprintln(cmd.OutOrStdout(), line)
					}
				}
				return emitPlanError(cmd, err)
			}

			if Opts.JSON {
				rep := report.New("plan frontier")
				rep.OK = res.ExitCode == ExitOK
				for _, msg := range res.Violations {
					rep.Violations = append(rep.Violations, report.Violation{
						Rule: "plan.frontier",
						Msg:  msg,
					})
				}
				payload := planFrontierReport{
					Report:   rep,
					Mode:     res.Mode,
					Units:    res.Units,
					Runnable: res.Runnable,
					Carrier:  res.Carrier,
					Deferred: res.Deferred,
				}
				enc := json.NewEncoder(cmd.OutOrStdout())
				enc.SetEscapeHTML(false)
				if err := enc.Encode(payload); err != nil {
					return &ExitCodeError{Code: ExitError, Err: err}
				}
				if res.ExitCode != ExitOK {
					return &ExitCodeError{Code: res.ExitCode, Rendered: true}
				}
				return nil
			}

			for _, line := range res.Lines {
				fmt.Fprintln(cmd.OutOrStdout(), line)
			}
			if res.ExitCode != ExitOK {
				return &ExitCodeError{Code: res.ExitCode, Rendered: true}
			}
			return nil
		},
	}

	frontierCmd.Flags().StringVar(&draftParent, "draft-parent", "", "Path to a local Delivery Plan Markdown draft")
	frontierCmd.Flags().IntVar(&planIID, "plan", 0, "GitLab Parent Delivery Plan issue IID")
	frontierCmd.Flags().StringVar(&project, "project", "", "GitLab project numeric ID or raw group/project path (defaults to :id)")
	frontierCmd.Flags().StringVar(&rootFlag, "root", "", "Repository root path (alias for --repo)")

	planCmd.AddCommand(frontierCmd)
	RootCmd.AddCommand(planCmd)
}

func emitPlanError(cmd *cobra.Command, err error) error {
	if Opts.JSON {
		return &ExitCodeError{Code: ExitError, Err: err}
	}
	fmt.Fprintf(cmd.OutOrStdout(), "plan-frontier: ERROR (%s)\n", err.Error())
	return &ExitCodeError{Code: ExitError, Rendered: true}
}
