package tools

import (
	"context"
	"strconv"

	"github.com/DefangLabs/defang/src/pkg/cli"
	"github.com/DefangLabs/defang/src/pkg/cli/client"
	"github.com/DefangLabs/defang/src/pkg/cli/compose"
	"github.com/DefangLabs/defang/src/pkg/login"
	"github.com/DefangLabs/defang/src/pkg/recipes"
	"github.com/DefangLabs/defang/src/pkg/stacks"
	"github.com/DefangLabs/defang/src/pkg/types"
	defangv1 "github.com/DefangLabs/defang/src/protos/io/defang/v1"
)

// localBackend wraps fabric so recipes are read from the .defang directory that
// belongs to the project being deployed or estimated (the nearest one at or above
// the project's working directory), not from the process working directory, and
// so no *.defang.app subdomain is delegated.
func localBackend(fabric client.FabricClient, project *compose.Project) client.FabricClient {
	return client.NewLocalDomains(client.NewLocalRecipes(fabric, func() string {
		if project != nil && project.WorkingDir != "" {
			return recipes.FindDir(project.WorkingDir)
		}
		return recipes.FindDir(".")
	}))
}

type StackConfig struct {
	FabricAddr string
	Stack      *stacks.Parameters
}

// DefaultToolCLI implements all tool interfaces as passthroughs to the real CLI logic
// This consolidates all Default<tool>CLI structs into one
// Implements: CLIInterface

type DefaultToolCLI struct{}

func (DefaultToolCLI) CanIUseProvider(ctx context.Context, fabric *client.GrpcClient, provider client.Provider, projectName string, serviceCount int, allowUpgrade bool) error {
	return client.CanIUseProvider(ctx, fabric, provider, projectName, serviceCount, allowUpgrade)
}

func (DefaultToolCLI) ConfigSet(ctx context.Context, projectName string, provider client.Provider, name, value string) error {
	_, err := cli.ConfigSet(ctx, projectName, provider, name, value, cli.ConfigSetOptions{})
	return err
}

func (DefaultToolCLI) ListConfig(ctx context.Context, provider client.Provider, projectName string) (*defangv1.Secrets, error) {
	req := &defangv1.ListConfigsRequest{Project: projectName}
	return provider.ListConfig(ctx, req)
}

func (DefaultToolCLI) Connect(ctx context.Context, fabricAddr string) (*client.GrpcClient, error) {
	// TODO: add workspace support to the MCP server
	return cli.ConnectWithTenant(ctx, fabricAddr, types.TenantUnset)
}

func (DefaultToolCLI) ComposeUp(ctx context.Context, fabric *client.GrpcClient, provider client.Provider, stack *stacks.Parameters, params cli.ComposeUpParams) (*defangv1.DeployResponse, *compose.Project, error) {
	// The agent connects on its own, so serve recipes locally here as the CLI does.
	local := localBackend(fabric, params.Project)
	return cli.ComposeUp(ctx, local, provider, stack, params)
}

func (DefaultToolCLI) Tail(ctx context.Context, provider client.Provider, projectName string, options cli.TailOptions) error {
	return cli.Tail(ctx, provider, projectName, options)
}

func (DefaultToolCLI) ComposeDown(ctx context.Context, projectName string, fabric *client.GrpcClient, provider client.Provider) (string, error) {
	// Destroying must not try to delete a delegated subdomain from the backend either.
	return cli.ComposeDown(ctx, projectName, localBackend(fabric, nil), provider)
}

func (DefaultToolCLI) LoadProjectName(ctx context.Context, loader client.Loader) (string, error) {
	projectName, _, err := loader.LoadProjectName(ctx)
	return projectName, err
}

func (DefaultToolCLI) ConfigDelete(ctx context.Context, projectName string, provider client.Provider, name string) error {
	return cli.ConfigDelete(ctx, projectName, provider, name)
}

func (DefaultToolCLI) GetServices(ctx context.Context, projectName string, provider client.Provider) ([]cli.ServiceLineItem, error) {
	return cli.GetServices(ctx, projectName, provider)
}

func (DefaultToolCLI) LoadProject(ctx context.Context, loader client.Loader) (*compose.Project, error) {
	return loader.LoadProject(ctx)
}

func (DefaultToolCLI) NewProvider(ctx context.Context, providerId client.ProviderID, fabric client.FabricClient, stack string) (client.Provider, error) {
	return cli.NewProvider(ctx, providerId, fabric, stack)
}

func (DefaultToolCLI) GenerateAuthURL(authPort int) string {
	// Use the same logic as the old DefaultLoginCLI
	return "Please open this URL in your browser: http://127.0.0.1:" + strconv.Itoa(authPort) + " to login"
}

func (DefaultToolCLI) InteractiveLoginMCP(ctx context.Context, fabricAddr string, mcpClient string) error {
	return login.InteractiveLoginMCP(ctx, fabricAddr, mcpClient)
}
