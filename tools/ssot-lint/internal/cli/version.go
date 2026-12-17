package cli

import (
	"fmt"

	"github.com/spf13/cobra"

	"github.com/HugoSkylight/truth-driven-lifecycle-engineering/tools/ssot-lint/internal/report"
)

func init() {
	RootCmd.AddCommand(&cobra.Command{
		Use:   "version",
		Short: "Print ssot-lint version",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			if Opts.JSON {
				rep := report.New("version")
				rep.OK = true
				rep.Version = Version
				return rep.WriteJSON(cmd.OutOrStdout())
			}
			fmt.Fprintln(cmd.OutOrStdout(), Version)
			return nil
		},
	})
}
