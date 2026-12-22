package tools

import (
	"context"
	"fmt"

	"github.com/DefangLabs/defang/src/pkg/cli/client"
)

// connectFabric returns the FabricClient for the tools. It never starts an
// interactive login: without a stored login the tools run against the user's
// own cloud account only (see client.LocalFabric).
func connectFabric(ctx context.Context, cli CLIInterface, fabricAddr string) (client.FabricClient, error) {
	fabric, err := cli.Connect(ctx, fabricAddr)
	if err != nil {
		return nil, fmt.Errorf("unable to use the stored Defang login (run `defang login` to refresh it, or `defang logout` to work without one): %w", err)
	}
	return fabric, nil
}
