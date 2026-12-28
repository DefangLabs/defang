package tools

import (
	"context"

	"github.com/DefangLabs/defang/src/pkg/cli/client"
)

// connectFabric returns the FabricClient for the tools: the local one, which
// serves only what can be answered without a Defang backend (see client.LocalFabric).
func connectFabric(ctx context.Context, cli CLIInterface, fabricAddr string) (client.FabricClient, error) {
	return cli.Connect(ctx, fabricAddr)
}
