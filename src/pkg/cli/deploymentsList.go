package cli

import (
	"context"
	"errors"
	"slices"
	"strings"

	"github.com/DefangLabs/defang/src/pkg/cli/client"
	"github.com/DefangLabs/defang/src/pkg/stacks"
	"github.com/DefangLabs/defang/src/pkg/term"
)

type DeploymentLineItem struct {
	AccountId   string
	Deployment  string
	ProjectName string
	Stack       string
	Provider    string
	Region      string
	Mode        string // aka recipe name
}

type ListDeploymentsParams struct {
	ProjectName string
	StackName   string
	Stacks      []stacks.ListItem // the stacks to inspect, typically from the local .defang directory
	Limit       uint32
}

// DeploymentsList prints the latest deployment of each known stack, as recorded in
// the project.pb file in the cloud storage of the stack's own cloud account.
func DeploymentsList(ctx context.Context, fabric client.FabricClient, params ListDeploymentsParams) error {
	deployments := getDeployments(ctx, fabric, params)
	numDeployments := len(deployments)
	if numDeployments == 0 {
		if params.ProjectName == "" {
			_, err := term.Warn("No deployments found")
			return err
		}
		_, err := term.Warnf("No deployments found for project %q", params.ProjectName)
		return err
	}
	if params.Limit > 0 && uint32(numDeployments) > params.Limit {
		deployments = deployments[:params.Limit]
	}
	return printDeployments(deployments)
}

func getDeployments(ctx context.Context, fabric client.FabricClient, params ListDeploymentsParams) []DeploymentLineItem {
	var deployments []DeploymentLineItem
	for _, item := range params.Stacks {
		if params.StackName != "" && item.Name != params.StackName {
			continue
		}
		provider, err := newProviderForDeployments(ctx, item.Provider, fabric, item.Name)
		if err != nil {
			term.Warnf("Skipping stack %q: %v", item.Name, err)
			continue
		}
		projectName := params.ProjectName
		update, err := provider.GetProjectUpdate(ctx, projectName)
		if errors.Is(err, client.ErrNotExist) {
			continue // not deployed
		}
		if err != nil {
			// Most likely missing credentials for that cloud
			term.Warnf("Skipping stack %q (%s): %v", item.Name, item.Provider, err)
			continue
		}
		recipeName := update.GetRecipe().GetName()
		if recipeName == "" {
			recipeName = update.Mode.String() // legacy fallback
		}
		deployments = append(deployments, DeploymentLineItem{
			AccountId:   item.Account,
			Deployment:  update.Etag,
			ProjectName: projectName,
			Stack:       item.Name,
			Provider:    strings.ToLower(item.Provider.String()),
			Region:      item.Region,
			Mode:        recipeName,
		})
	}
	return deployments
}

func printDeployments(deployments []DeploymentLineItem) error {
	slices.SortStableFunc(deployments, func(a, b DeploymentLineItem) int {
		return strings.Compare(strings.Join([]string{a.ProjectName, a.Stack, a.Provider, a.AccountId, a.Region}, "|"),
			strings.Join([]string{b.ProjectName, b.Stack, b.Provider, b.AccountId, b.Region}, "|"))
	})

	return term.Table(deployments, "ProjectName", "Stack", "Provider", "AccountId", "Region", "Deployment", "Mode")
}

// newProviderForDeployments is a variable so tests can stub it.
var newProviderForDeployments = NewProvider
