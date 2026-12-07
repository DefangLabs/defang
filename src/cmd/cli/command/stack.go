package command

import (
	"context"
	"fmt"

	"connectrpc.com/connect"
	"github.com/DefangLabs/defang/src/pkg/cli"
	"github.com/DefangLabs/defang/src/pkg/modes"
	"github.com/DefangLabs/defang/src/pkg/recipes"
	"github.com/DefangLabs/defang/src/pkg/stacks"
	"github.com/DefangLabs/defang/src/pkg/term"
	defangv1 "github.com/DefangLabs/defang/src/protos/io/defang/v1"
	"github.com/joho/godotenv"
	"github.com/spf13/cobra"
)

func makeStackCmd() *cobra.Command {
	var stackCmd = &cobra.Command{
		Use:     "stack",
		Aliases: []string{"stacks"},
		Short:   "Manage Defang deployment stacks",
	}
	stackNewCmd := makeStackNewCmd()
	stackCmd.AddCommand(stackNewCmd)
	stackListCmd := makeStackListCmd()
	stackCmd.AddCommand(stackListCmd)
	stackCmd.AddCommand(makeStackDefaultCmd())
	stackRemoveCmd := makeStackRemoveCmd()
	stackRemoveCmd.Hidden = true
	stackCmd.AddCommand(stackRemoveCmd)
	stackCmd.AddCommand(makeStackShowCmd())
	return stackCmd
}

func makeStackNewCmd() *cobra.Command {
	var stackNewCmd = &cobra.Command{
		Use:         "new [STACK_NAME]",
		Aliases:     []string{"init", "create"},
		Annotations: authNeededAlways, // stack tracked remotely
		Args:        cobra.MaximumNArgs(1),
		Short:       "Create a new Defang deployment stack",
		RunE: func(cmd *cobra.Command, args []string) error {
			ctx := cmd.Context()

			var stackName string
			if len(args) > 0 {
				stackName = args[0]
				if err := stacks.ValidateStackName(stackName); err != nil {
					return fmt.Errorf("invalid stack name %q: %v", stackName, err)
				}
			}

			loader := newLoaderForCommand(cmd)
			projectName, _, err := loader.LoadProjectName(ctx)
			if err != nil {
				return err
			}

			if stackName != "" && global.Interactive() {
				// Avoid prompting for stack parameters (interactive mode), if the stack name is provided, but the
				// given stack name already exists in the project. The PutStack gRPC call would fail.
				exists, err := remoteStackExists(ctx, projectName, stackName)
				if err != nil {
					return err
				}
				if exists {
					return fmt.Errorf("a stack with name %q already exists in project %q", stackName, projectName)
				}
			}

			params := stacks.Parameters{
				Name:     stackName,
				Provider: global.Stack.Provider, // default provider
				Region:   global.Stack.Region,
				Recipe:   global.Stack.Recipe,
			}

			if params.Recipe != "" {
				if err := validateRecipeName(ctx, params.Recipe); err != nil {
					return err
				}
			}

			if global.NonInteractive {
				_, err := stacks.CreateInDirectory(".", params)
				return err
			}

			err = promptForStackParameters(ctx, &params)
			if err != nil {
				return err
			}

			exists, err := remoteStackExists(ctx, projectName, params.Name)
			if err != nil {
				return err
			}
			if exists {
				return fmt.Errorf("stack with name %q already exists in project %q", params.Name, projectName)
			}

			term.Debugf("Creating stack with parameters: %+v\n", params)

			_, err = stacks.CreateInDirectory(".", params)
			if err != nil {
				return err
			}

			stacks.PrintCreateMessage(params.Name)
			return nil
		},
	}
	stackNewCmd.Flags().VarP(&global.Stack.Recipe, "mode", "m", fmt.Sprintf("legacy deployment mode; one of %v", modes.AllDeploymentModes()))
	stackNewCmd.Flags().Var(&global.Stack.Recipe, "recipe", "deployment mode/recipe for the new stack")
	stackNewCmd.Flags().StringVarP(&global.Stack.Region, "region", "r", global.Stack.Region, "Cloud region for the stack deployment")

	return stackNewCmd
}

func makeStackListCmd() *cobra.Command {
	stackListCmd := &cobra.Command{
		Use:         "list",
		Aliases:     []string{"ls"},
		Annotations: authNeededAlways, // stack tracked remotely
		Args:        cobra.NoArgs,
		Short:       "List existing Defang deployment stacks",
		RunE: func(cmd *cobra.Command, args []string) error {
			ctx := cmd.Context()
			loader := newLoaderForCommand(cmd)
			projectName, _, err := loader.LoadProjectName(ctx)
			if err != nil {
				return err
			}

			workingDir, _ := loader.ProjectWorkingDir(ctx)
			sm, err := stacks.NewManager(global.Client, workingDir, projectName, ec)
			if err != nil {
				return err
			}

			stacks, err := sm.List(ctx)
			if err != nil {
				return err
			}

			if len(stacks) == 0 {
				_, err = term.Warnf("No Defang stacks found in the current directory.\n")
				return err
			}

			columns := []string{"Name", "Default", "Provider", "Region", "Account", "Mode", "DeployedAt"}
			return term.Table(stacks, columns...)
		},
	}
	stackListCmd.Flags().Bool("json", false, "Output in JSON format")
	return stackListCmd
}

func makeStackDefaultCmd() *cobra.Command {
	var stackDefaultCmd = &cobra.Command{
		Use:         "default STACK_NAME",
		Aliases:     []string{"set-default", "select", "use"},
		Annotations: authNeededAlways, // default stack tracked remotely
		Args:        cobra.ExactArgs(1),
		Short:       "Set the default Defang deployment stack for the current directory",
		RunE: func(cmd *cobra.Command, args []string) error {
			ctx := cmd.Context()
			name := args[0]
			loader := newLoaderForCommand(cmd)
			projectName, _, err := loader.LoadProjectName(ctx)
			if err != nil {
				return err
			}

			workingDir, _ := loader.ProjectWorkingDir(ctx)
			sm, err := stacks.NewManager(global.Client, workingDir, projectName, ec)
			if err != nil {
				return err
			}

			err = cli.SetDefaultStack(ctx, global.Client, sm, projectName, name)
			if err != nil {
				return err
			}

			term.Info(fmt.Sprintf("Stack %q is now the default stack for project %q\n", name, projectName))
			return nil
		},
	}
	return stackDefaultCmd
}

// newStackProvider is replaced in tests to observe the environment the provider is created with
var newStackProvider = cli.NewProvider

func makeStackRemoveCmd() *cobra.Command {
	var force bool
	var stackRemoveCmd = &cobra.Command{
		Use:         "remove STACK_NAME",
		Aliases:     []string{"rm"},
		Annotations: authNeededAlways, // stack tracked remotely
		Args:        cobra.ExactArgs(1),
		Short:       "Remove an existing Defang deployment stack",
		RunE: func(cmd *cobra.Command, args []string) error {
			ctx := cmd.Context()
			name := args[0]
			loader := newLoaderForCommand(cmd)
			sm, err := newStackManagerForLoader(ctx, loader)
			if err != nil {
				return err
			}
			projectName, _, err := loader.LoadProjectName(ctx)
			if err != nil {
				return err
			}

			stack, err := sm.Load(ctx, name)
			if err != nil {
				return fmt.Errorf("could not load stack parameters: %w", err)
			}
			// The provider reads its region from the environment, as it does for commands that select the stack through a session
			if err := stacks.LoadStackEnv(*stack, true); err != nil {
				return fmt.Errorf("failed to load stack env: %w", err)
			}
			provider := newStackProvider(ctx, stack.Provider, global.Client, stack.Name)
			if !force {
				// RemoveStack lists deployments through the provider, which needs credentials
				if err := authenticateProvider(ctx, provider); err != nil {
					return fmt.Errorf("%w; use --force to remove the stack without checking for active deployments", err)
				}
			}
			return cli.RemoveStack(ctx, global.Client, provider, ec, projectName, name, force)
		},
	}
	stackRemoveCmd.Flags().BoolVarP(&force, "force", "", false, "Force removal of the stack even if it has active deployments")
	return stackRemoveCmd
}

func makeStackShowCmd() *cobra.Command {
	var stackShowCmd = &cobra.Command{
		Use:         "show STACK_NAME",
		Aliases:     []string{"get", "view", "describe"},
		Annotations: authNeededAlways, // stack tracked remotely
		Args:        cobra.ExactArgs(1),
		Short:       "Show details of a Defang deployment stack",
		RunE: func(cmd *cobra.Command, args []string) error {
			ctx := cmd.Context()
			name := args[0]
			loader := newLoaderForCommand(cmd)
			sm, err := newStackManagerForLoader(ctx, loader)
			if err != nil {
				return err
			}

			stack, err := sm.Load(ctx, name)
			if err != nil {
				return fmt.Errorf("could not load stack parameters: %w", err)
			}

			// TODO: should keep the stack file as-is not (de)ser'ed
			env, err := godotenv.Marshal(stack.ToMap())
			if err != nil {
				return fmt.Errorf("could not marshal: %w", err)
			}
			_, err = term.Println(env)
			return err
		},
	}
	return stackShowCmd
}

func promptForStackParameters(ctx context.Context, params *stacks.Parameters) error {
	wizard := stacks.NewWizard(ec, global.Client)
	newParams, err := wizard.CollectRemainingParameters(ctx, params)
	if err != nil {
		return err
	}

	*params = *newParams
	return nil
}

func remoteStackExists(ctx context.Context, project string, stack string) (bool, error) {
	if stack == "" {
		return false, nil
	}
	resp, err := global.Client.GetStack(ctx, &defangv1.GetStackRequest{
		Project: project,
		Stack:   stack,
	})
	if err != nil {
		if connect.CodeOf(err) == connect.CodeNotFound {
			return false, nil
		}
		return false, err
	}
	return resp.GetStack() != nil, nil
}

func validateRecipeName(ctx context.Context, recipeName modes.Recipe) error {
	// Local files in .defang/recipes and the built-in recipes need no Fabric.
	if _, ok, err := recipes.Get(stacks.Directory, recipeName); err != nil {
		return err
	} else if ok {
		return nil
	}

	// Anything else must be a custom recipe known to Fabric.
	all, err := cli.AllRecipes(ctx, global.Client)
	if err != nil {
		term.Warnf("unable to validate recipe %q: %v", recipeName, err)
		return nil
	}

	var activeRecipes []string
	for _, r := range all {
		if modes.ParseRecipe(r.GetName()) == recipeName {
			if !r.GetActive() {
				term.Warnf("recipe %q is currently deactivated", recipeName)
			}
			return nil
		}
		if r.GetActive() {
			activeRecipes = append(activeRecipes, r.GetName())
		}
	}
	return fmt.Errorf("invalid recipe %q; available recipes: %v", recipeName, activeRecipes)
}
