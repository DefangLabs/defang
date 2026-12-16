//go:build revive_estimate

// Parked until the BYOC estimate lands (#2317, #2316): depends on the removed
// PlaygroundProvider. Build with -tags revive_estimate once revived.

package tools

import (
	"context"
	"errors"
	"fmt"

	"github.com/DefangLabs/defang/src/pkg/agent/common"
	"github.com/DefangLabs/defang/src/pkg/auth"
	"github.com/DefangLabs/defang/src/pkg/cli/client"
	"github.com/DefangLabs/defang/src/pkg/modes"
	"github.com/DefangLabs/defang/src/pkg/term"
)

type EstimateParams struct {
	common.LoaderParams
	DeploymentMode string `json:"deployment_mode,omitempty" jsonschema:"default=affordable,enum=affordable,enum=balanced,enum=high_availability,description=The deployment mode for which to estimate costs (e.g., AFFORDABLE, BALANCED, HIGH_AVAILABILITY)."`
	Provider       string `json:"provider" jsonschema:"required,enum=aws,enum=gcp,description=The cloud provider for which to estimate costs."`
	Region         string `json:"region,omitempty" jsonschema:"description=The region in which to estimate costs."`
}

func HandleEstimateTool(ctx context.Context, loader client.Loader, params EstimateParams, cli CLIInterface, sc StackConfig) (string, error) {
	term.Debug("Function invoked: loader.LoadProject")
	project, err := cli.LoadProject(ctx, loader)
	if err != nil {
		err = fmt.Errorf("failed to parse compose file: %w", err)
		return "", fmt.Errorf("failed to parse compose file: %w", err)
	}

	term.Debug("Function invoked: cli.Connect")
	fabric, err := GetClientWithRetry(ctx, cli, sc.FabricAddr)
	if err != nil {
		var noBrowserErr auth.ErrNoBrowser
		if errors.As(err, &noBrowserErr) {
			return noBrowserErr.Error(), nil
		}
		return "", err
	}

	defangProvider := cli.CreatePlaygroundProvider(fabric)

	var providerID client.ProviderID
	err = providerID.Set(params.Provider)
	if err != nil {
		return "", err
	}

	recipe := modes.ParseRecipe(params.DeploymentMode)

	term.Debug("Function invoked: cli.RunEstimate")
	estimate, err := cli.RunEstimate(ctx, project, fabric, defangProvider, providerID, params.Region, recipe)
	if err != nil {
		return "", fmt.Errorf("failed to run estimate: %w", err)
	}
	term.Debugf("Estimate: %+v", estimate)

	estimateText := cli.PrintEstimate(recipe, estimate)

	return "Successfully estimated the cost of the project to " + providerID.Name() + ":\n" + estimateText, nil
}
