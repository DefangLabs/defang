package cli

import (
	"context"
	"errors"

	"github.com/DefangLabs/defang/src/pkg/cli/client"
	"github.com/DefangLabs/defang/src/pkg/cli/client/byoc/aws"
	"github.com/DefangLabs/defang/src/pkg/cli/client/byoc/azure"
	"github.com/DefangLabs/defang/src/pkg/cli/client/byoc/do"
	"github.com/DefangLabs/defang/src/pkg/cli/client/byoc/gcp"
	"github.com/DefangLabs/defang/src/pkg/cli/client/byoc/scaleway"
	"github.com/DefangLabs/defang/src/pkg/term"
)

// ErrNoProvider is returned when no (valid) BYOC provider was specified.
var ErrNoProvider = errors.New("no provider specified; select a stack with --stack (see `defang stack new`)")

func NewProvider(ctx context.Context, providerID client.ProviderID, fabricClient client.FabricClient, stack string) (client.Provider, error) {
	var provider client.Provider
	term.Debugf("Creating %s provider", providerID)
	switch providerID {
	case client.ProviderAWS:
		provider = aws.NewByocProvider(ctx, fabricClient.GetTenantName(), stack)
	case client.ProviderDO:
		provider = do.NewByocProvider(ctx, fabricClient.GetTenantName(), stack)
	case client.ProviderGCP:
		provider = gcp.NewByocProvider(ctx, fabricClient.GetTenantName(), stack)
	case client.ProviderAzure:
		provider = azure.NewByocProvider(ctx, fabricClient.GetTenantName(), stack)
	case client.ProviderScaleway:
		provider = scaleway.NewByocProvider(ctx, fabricClient.GetTenantName(), stack)
	default:
		return nil, ErrNoProvider
	}
	return provider, nil
}
