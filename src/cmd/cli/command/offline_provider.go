package command

import (
	"context"
	"errors"

	"github.com/DefangLabs/defang/src/pkg/cli/client"
	"github.com/DefangLabs/defang/src/pkg/dryrun"
	defangv1 "github.com/DefangLabs/defang/src/protos/io/defang/v1"
)

var errOffline = errors.New("no provider available")

// offlineProvider is used by `compose config` when no stack could be loaded (for example when not
// logged in): it only supports what is needed to render the project, and never talks to a cloud.
// All other Provider methods panic (nil embedded interface).
type offlineProvider struct {
	client.Provider
}

func (offlineProvider) ListConfig(context.Context, *defangv1.ListConfigsRequest) (*defangv1.Secrets, error) {
	return nil, errOffline
}

func (offlineProvider) AccountInfo(context.Context) (*client.AccountInfo, error) {
	return nil, errOffline
}

func (offlineProvider) GetStackNameForDomain() string { return "" }

func (offlineProvider) GetProjectUpdate(context.Context, string) (*defangv1.ProjectUpdate, error) {
	return nil, client.ErrNotExist
}

func (offlineProvider) PrepareDomainDelegation(context.Context, client.PrepareDomainDelegationRequest) (*client.PrepareDomainDelegationResponse, error) {
	return nil, nil
}

func (offlineProvider) Deploy(context.Context, *client.DeployRequest) (*client.DeployResponse, error) {
	return nil, dryrun.ErrDryRun
}

// DNSResolver: there is no shard domain offline, so public/private service names are left as is.
func (offlineProvider) ServicePrivateDNS(name string) string { return name }

func (offlineProvider) ServicePublicDNS(name string, _ string) string { return name }

func (offlineProvider) UpdateShardDomain(context.Context) error { return errOffline }
