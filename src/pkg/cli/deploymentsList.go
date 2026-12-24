package cli

import (
	"context"
	"errors"
	"fmt"
	"math"
	"os"
	"slices"
	"strings"

	"github.com/DefangLabs/defang/src/pkg/cli/client"
	"github.com/DefangLabs/defang/src/pkg/stacks"
	"github.com/DefangLabs/defang/src/pkg/term"
	defangv1 "github.com/DefangLabs/defang/src/protos/io/defang/v1"
)

type DeploymentLineItem struct {
	AccountId   string
	DeployedAt  string // no longer populated (project.pb has no timestamp); kept for output schema compatibility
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
	if params.Limit > 0 {
		deployments = deployments[:min(numDeployments, int(min(params.Limit, math.MaxInt32)))]
	}
	return printDeployments(deployments)
}

func getDeployments(ctx context.Context, fabric client.FabricClient, params ListDeploymentsParams) []DeploymentLineItem {
	var deployments []DeploymentLineItem
	for _, item := range params.Stacks {
		if params.StackName != "" && item.Name != params.StackName {
			continue
		}
		var provider client.Provider
		err := withStackEnv(item.Name, func() (err error) {
			provider, err = newProviderForDeployments(ctx, item.Provider, fabric, item.Name)
			return err
		})
		if err != nil {
			term.Warnf("Skipping stack %q: %v", item.Name, err)
			continue
		}
		projectName := params.ProjectName
		var update *defangv1.ProjectUpdate
		// Each stack must be read with its own cloud account/region settings
		err = withStackEnv(item.Name, func() (err error) {
			// Non-interactive: e.g. GitHub Actions OIDC; never prompt for a login while listing
			if err := provider.Authenticate(ctx, false); err != nil {
				return err
			}
			update, err = provider.GetProjectUpdate(ctx, projectName)
			return err
		})
		if errors.Is(err, client.ErrNotExist) {
			continue // not deployed
		}
		if err != nil {
			// Per the plan: warn and skip (e.g. missing credentials for that cloud) instead of failing the whole list
			term.Warnf("Skipping stack %q (%s): could not read deployment: %v", item.Name, item.Provider, err)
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

	return term.Table(deployments, "ProjectName", "Stack", "Provider", "AccountId", "Region", "Deployment", "Mode", "DeployedAt")
}

// newProviderForDeployments is a variable so tests can stub it.
var newProviderForDeployments = NewProvider

// withStackEnv runs fn with the variables of the named local stack file (AWS_PROFILE, AWS_REGION, ...)
// loaded into the process environment, and restores the environment afterwards.
func withStackEnv(name string, fn func() error) error {
	params, err := stacks.ReadInDirectory(".", name)
	if errors.Is(err, os.ErrNotExist) {
		return fn() // no local stack file; use the current environment
	} else if err != nil {
		return fmt.Errorf("failed to read stack %q: %w", name, err)
	}
	type saved struct {
		value string
		set   bool
	}
	old := map[string]saved{}
	for key := range params.ToMap() {
		v, ok := os.LookupEnv(key)
		old[key] = saved{v, ok}
	}
	defer func() {
		for key, o := range old {
			if o.set {
				os.Setenv(key, o.value)
			} else {
				os.Unsetenv(key)
			}
		}
	}()
	if err := stacks.LoadStackEnv(*params, true); err != nil {
		return err
	}
	return fn()
}
