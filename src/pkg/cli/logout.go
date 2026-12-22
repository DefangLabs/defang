package cli

import (
	"os"

	"github.com/DefangLabs/defang/src/pkg/cli/client"
	"github.com/DefangLabs/defang/src/pkg/term"
)

// Logout removes the GitHub Actions OIDC token stored by Login, if any.
func Logout() {
	jwtFile := client.WebIdentityTokenFile()
	if err := os.Remove(jwtFile); err != nil {
		if !os.IsNotExist(err) {
			term.Warn("Failed to remove JWT token file:", err)
		}
		return
	}
	term.Debug("Removed JWT token file:", jwtFile)
}
