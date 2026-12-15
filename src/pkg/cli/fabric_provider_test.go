package cli

import (
	"context"

	"connectrpc.com/connect"
	"github.com/DefangLabs/defang/src/pkg/cli/client"
	defangv1 "github.com/DefangLabs/defang/src/protos/io/defang/v1"
)

// fabricTestProvider is a minimal Provider that forwards a few calls to a (mock) Fabric client.
// Calling any other Provider method panics (nil embedded interface).
type fabricTestProvider struct {
	client.Provider
	fabric client.FabricClient
}

func (p fabricTestProvider) GetServices(ctx context.Context, req *defangv1.GetServicesRequest) (*defangv1.GetServicesResponse, error) {
	resp, err := p.fabric.GetFabricClient().GetServices(ctx, connect.NewRequest(req))
	if err != nil {
		return nil, err
	}
	return resp.Msg, nil
}

func (p fabricTestProvider) ListConfig(ctx context.Context, req *defangv1.ListConfigsRequest) (*defangv1.Secrets, error) {
	resp, err := p.fabric.GetFabricClient().ListSecrets(ctx, connect.NewRequest(req))
	if err != nil {
		return nil, err
	}
	return resp.Msg, nil
}

func (p fabricTestProvider) CdCommand(ctx context.Context, req client.CdCommandRequest) (*client.CdCommandResponse, error) {
	resp, err := p.fabric.GetFabricClient().Destroy(ctx, connect.NewRequest(&defangv1.DestroyRequest{Project: req.Project}))
	if err != nil {
		return nil, err
	}
	return &client.CdCommandResponse{ETag: resp.Msg.Etag}, nil
}

func (p fabricTestProvider) AccountInfo(ctx context.Context) (*client.AccountInfo, error) {
	return &client.AccountInfo{
		Provider:  client.ProviderAWS,
		AccountID: string(p.fabric.GetTenantName()),
		Region:    "us-west-2",
	}, nil
}

func (fabricTestProvider) Authenticate(context.Context, bool) error { return nil }
