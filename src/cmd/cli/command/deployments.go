package command

import (
	"slices"

	"github.com/DefangLabs/defang/src/pkg/cli"
	"github.com/DefangLabs/defang/src/pkg/cli/client"
	"github.com/DefangLabs/defang/src/pkg/stacks"
	"github.com/spf13/cobra"
)

func makeDeploymentsCmd(use string) *cobra.Command {
	deploymentsCmd := &cobra.Command{
		Use:         use,
		Aliases:     slices.Compact([]string{"deployments", use, "ls", "deployment", "deploys", "deps", "dep", "ls", "list"}),
		Annotations: authNeededAlways,
		Args:        cobra.NoArgs,
		Short:       "List all deployments",
		RunE: func(cmd *cobra.Command, args []string) error {
			var limit, _ = cmd.Flags().GetUint32("limit")
			loader := newLoaderForCommand(cmd)
			projectName, _, err := loader.LoadProjectName(cmd.Context())
			if err != nil {
				return err
			}

			localStacks, err := stacks.ListInDirectory(".")
			if err != nil {
				return err
			}

			if global.Stack.Provider != client.ProviderAuto && global.Stack.Provider != "" {
				// Include the stack selected by the flags/environment (default "beta"), which may have no stack file
				name := global.Stack.Name
				if name == "" {
					name = stacks.DefaultBeta
				}
				if (global.Stack.Name != "" || len(localStacks) == 0) && !slices.ContainsFunc(localStacks, func(item stacks.ListItem) bool { return item.Name == name }) {
					localStacks = append(localStacks, stacks.ListItem{Name: name, Provider: global.Stack.Provider, Region: global.Stack.Region})
				}
			}

			return cli.DeploymentsList(cmd.Context(), global.Client, cli.ListDeploymentsParams{
				ProjectName: projectName,
				StackName:   global.Stack.Name,
				Stacks:      localStacks,
				Limit:       limit,
			})
		},
	}
	deploymentsCmd.PersistentFlags().Uint32P("limit", "l", 10, "maximum number of deployments to list")
	deploymentsCmd.PersistentFlags().BoolP("all", "a", false, "show all deployments (currently the same as the default)")
	return deploymentsCmd
}
