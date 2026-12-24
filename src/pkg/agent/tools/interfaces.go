// Package tools: consolidated interfaces for mocking CLI/tool dependencies
package tools

import (
	"context"

	"github.com/DefangLabs/defang/src/pkg/cli"
	"github.com/DefangLabs/defang/src/pkg/cli/client"
	"github.com/DefangLabs/defang/src/pkg/cli/compose"
	"github.com/DefangLabs/defang/src/pkg/stacks"
	defangv1 "github.com/DefangLabs/defang/src/protos/io/defang/v1"
)

type CLIInterface interface {
	CanIUseProvider(ctx context.Context, fabric client.FabricClient, provider client.Provider, projectName string, serviceCount int, allowUpgrade bool) error
	ComposeDown(ctx context.Context, projectName string, fabric client.FabricClient, provider client.Provider) (string, error)
	ComposeUp(ctx context.Context, fabric client.FabricClient, provider client.Provider, stack *stacks.Parameters, params cli.ComposeUpParams) (*defangv1.DeployResponse, *compose.Project, error)
	ConfigDelete(ctx context.Context, projectName string, provider client.Provider, name string) error
	ConfigSet(ctx context.Context, projectName string, provider client.Provider, name, value string) error
	Connect(ctx context.Context, fabricAddr string) (client.FabricClient, error)
	GenerateAuthURL(authPort int) string
	GetServices(ctx context.Context, projectName string, provider client.Provider) ([]cli.ServiceLineItem, error)
	ListConfig(ctx context.Context, provider client.Provider, projectName string) (*defangv1.Secrets, error)
	LoadProject(ctx context.Context, loader client.Loader) (*compose.Project, error)
	LoadProjectName(ctx context.Context, loader client.Loader) (string, error)
	NewProvider(ctx context.Context, providerId client.ProviderID, client client.FabricClient, stack string) (client.Provider, error)
	Tail(ctx context.Context, provider client.Provider, projectName string, options cli.TailOptions) error
}
