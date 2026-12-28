package command

import (
	"errors"

	"github.com/DefangLabs/defang/src/pkg/cli"
	"github.com/DefangLabs/defang/src/pkg/term"
	"github.com/spf13/cobra"
)

var loginCmd = &cobra.Command{
	Use:   "login",
	Args:  cobra.NoArgs,
	Short: "Prepare GitHub Actions credentials (no Defang login is needed)",
	Long:  "Defang no longer has accounts, so there is nothing to log in to. In GitHub Actions this stores the job's OIDC token for the AWS SDK; elsewhere it does nothing.",
	RunE: func(cmd *cobra.Command, args []string) error {
		err := cli.Login(cmd.Context())
		if errors.Is(err, cli.ErrNotGitHubActions) {
			term.Info("No login is needed; Defang uses your cloud credentials")
			return nil
		}
		return err
	},
}
