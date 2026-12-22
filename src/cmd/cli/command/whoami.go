package command

import (
	"github.com/DefangLabs/defang/src/pkg/cli"
	"github.com/DefangLabs/defang/src/pkg/cli/client"
	"github.com/DefangLabs/defang/src/pkg/term"
	"github.com/spf13/cobra"
)

var whoamiCmd = &cobra.Command{
	Use:   "whoami",
	Args:  cobra.NoArgs,
	Short: "Show the current cloud account",
	RunE: func(cmd *cobra.Command, args []string) error {
		ctx := cmd.Context()

		global.NonInteractive = true // don't show provider prompt

		var provider client.Provider
		session, err := newCommandSessionWithOpts(cmd, commandSessionOpts{
			CheckAccountInfo: false, // because we do it inside cli.Whoami
		})
		if err != nil {
			term.Warnf("Provider account information not available: %v", err)
		} else {
			provider = session.Provider
		}

		data := cli.Whoami(ctx, global.Client, provider)

		cols := []string{"Provider", "Region"}
		if global.Verbose {
			cols = append(cols, "Tenant")
		}
		return term.Table(data, cols...)
	},
}
