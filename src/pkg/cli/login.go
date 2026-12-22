package cli

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"github.com/DefangLabs/defang/src/pkg/cli/client"
	"github.com/DefangLabs/defang/src/pkg/github"
	"github.com/DefangLabs/defang/src/pkg/term"
)

// ErrNotGitHubActions is returned by Login outside of a GitHub Actions job.
var ErrNotGitHubActions = errors.New("not running in GitHub Actions")

// Login is only needed in GitHub Actions: it stores the job's OIDC token so the AWS SDK
// can assume a role with it (AWS_WEB_IDENTITY_TOKEN_FILE). Defang itself has no login.
func Login(ctx context.Context) error {
	if os.Getenv("GITHUB_ACTIONS") == "" {
		return ErrNotGitHubActions
	}
	if os.Getenv("AWS_WEB_IDENTITY_TOKEN_FILE") != "" {
		term.Debug("AWS_WEB_IDENTITY_TOKEN_FILE is already set; not writing token to a new file")
		return nil
	}

	idToken, err := github.GetIdToken(ctx, "") // default audience (ie. https://github.com/ORG)
	if err != nil {
		return fmt.Errorf("GitHub Actions login failed: %w", err)
	}

	jwtPath := client.WebIdentityTokenFile()
	term.Debugf("writing web identity token to %s", jwtPath)
	if err := os.MkdirAll(filepath.Dir(jwtPath), 0700); err != nil {
		return fmt.Errorf("failed to create web identity token directory: %w", err)
	}
	if err := os.WriteFile(jwtPath, []byte(idToken), 0600); err != nil {
		return fmt.Errorf("failed to save web identity token: %w", err)
	}
	// Later invocations pick the file up through client.UseStoredWebIdentityToken
	client.UseStoredWebIdentityToken()
	return nil
}
