package client

import (
	"os"
	"path/filepath"

	"github.com/DefangLabs/defang/src/pkg/term"
	"github.com/DefangLabs/defang/src/pkg/tokenstore"
)

// TokenStore persists cloud-provider login state (e.g. GCP and Azure tokens).
var TokenStore tokenstore.TokenStore = &tokenstore.LocalDirTokenStore{Dir: StateDir}

// WebIdentityTokenFile is where `defang login` stores the GitHub Actions OIDC
// token, so that later invocations can use it for AWS_WEB_IDENTITY_TOKEN_FILE.
func WebIdentityTokenFile() string {
	return filepath.Join(StateDir, "github-oidc.jwt")
}

// UseStoredWebIdentityToken points the AWS SDK at the token stored by
// `defang login`, unless AWS_WEB_IDENTITY_TOKEN_FILE is already set.
func UseStoredWebIdentityToken() {
	if os.Getenv("AWS_WEB_IDENTITY_TOKEN_FILE") != "" {
		return
	}
	if jwtPath := WebIdentityTokenFile(); fileExists(jwtPath) {
		term.Debugf("using web identity token from %s", jwtPath)
		os.Setenv("AWS_WEB_IDENTITY_TOKEN_FILE", jwtPath)
		os.Setenv("AWS_ROLE_SESSION_NAME", "defang-cli")
	}
}

func fileExists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}
