package command

import (
	"github.com/DefangLabs/defang/src/pkg/cli"
	"github.com/DefangLabs/defang/src/pkg/term"
	"github.com/spf13/cobra"
)

var logoutCmd = &cobra.Command{
	Use:     "logout",
	Args:    cobra.NoArgs,
	Aliases: []string{"logoff", "revoke"},
	Short:   "Remove credentials stored by `defang login`",
	RunE: func(cmd *cobra.Command, args []string) error {
		cli.Logout()
		term.Info("Successfully logged out")
		return nil
	},
}
