package command

import (
	"os"
	"path/filepath"
	"strconv"

	"github.com/DefangLabs/defang/src/pkg"
	"github.com/DefangLabs/defang/src/pkg/cli/client"
	"github.com/DefangLabs/defang/src/pkg/modes"
	"github.com/DefangLabs/defang/src/pkg/recipes"
	"github.com/DefangLabs/defang/src/pkg/stacks"
	"github.com/DefangLabs/defang/src/pkg/term"
	"github.com/DefangLabs/defang/src/pkg/types"
)

/*
GlobalConfig holds the global configuration options for the Defang CLI.
These options can be configured through multiple sources with the following priority order:

 1. Command-line flags (highest priority)
 2. Environment variables (DEFANG_* prefix)
 3. Configuration files in the .defang directory (lowest priority)

Configuration Flow:

  - Default values are set when initializing the global variable
  - Environment variables are synced to struct fields (syncFlagsWithEnv)
  - Command-line flags take precedence over all other sources

Adding New Configuration Options:
To add a new configuration option, you must update these components:

1. Add the field to this GlobalConfig struct with appropriate type and Go documentation

2. Set a default value in the global variable initialization (top of this file)

3. Register the command-line flag in SetupCommands() function (commands.go):

  - For boolean flags: use BoolVar() or BoolVarP()
  - For string flags: use StringVar() or StringVarP()
  - For custom types: use Var() or VarP() (type must implement pflag.Value interface)
  - Example: RootCmd.PersistentFlags().BoolVar(&global.NewFlag, "new-flag", global.NewFlag, "description")

4. Add environment variable synchronization in syncFlagsWithEnv() method:

  - Check if flag was changed by user with flags.Changed("flag-name")
  - If not changed, read from environment variable DEFANG_FLAG_NAME
  - Handle type conversion (strconv.ParseBool for bool, direct assignment for string, etc.)

Example pattern:

	if !flags.Changed("new-flag") {
		if fromEnv, ok := os.LookupEnv("DEFANG_NEW_FLAG"); ok {
			global.NewFlag, err = strconv.ParseBool(fromEnv) // for bool
			if err != nil {
				return err
			}
		}
	}

5. For non-flag environment variables (like HasTty, HideUpdate), add handling in syncNonFlagEnvVars()

Note: Ensure the flag name, environment variable name, and struct field name are consistent
and follow the established naming conventions.
*/
type GlobalConfig struct {
	Client          client.FabricClient
	ColorMode       ColorMode
	Debug           bool
	FabricAddr      string
	HasTty          bool
	HideUpdate      bool
	Json            bool
	ModelID         string // only for debug/generate; Pro users
	NonInteractive  bool
	Stack           stacks.Parameters
	TenantSelection types.TenantNameOrID // workspace
	Utc             bool
	Verbose         bool
}

func (global *GlobalConfig) Interactive() bool {
	return !global.NonInteractive
}

/*
global is the singleton instance of GlobalConfig that holds all CLI configuration.
This instance is initialized with default values and is modified throughout
the application lifecycle as configuration sources are processed (Stack files, environment
variables, and command-line flags).
*/
var global = NewGlobalConfig()

func NewGlobalConfig() *GlobalConfig {
	color := ColorAuto
	if fromEnv, ok := os.LookupEnv("DEFANG_COLOR"); ok {
		err := color.Set(fromEnv)
		if err != nil {
			term.Debugf("invalid DEFANG_COLOR value: %v", err)
		}
	}

	provider := client.ProviderAuto
	if fromEnv, ok := os.LookupEnv("DEFANG_PROVIDER"); ok {
		err := provider.Set(fromEnv)
		if err != nil {
			term.Debugf("invalid DEFANG_PROVIDER value: %v", err)
		}
	}

	recipe := modes.RecipeUnspecified
	if key, fromEnv := pkg.GetFirstEnv("DEFANG_RECIPE", "DEFANG_MODE"); key != "" {
		err := recipe.Set(fromEnv)
		if err != nil {
			term.Debugf("invalid %s value: %v", key, err)
		}
	}

	json := pkg.GetenvBool("DEFANG_JSON")
	hastty := term.IsTerminal() && !pkg.GetenvBool("CI")

	tenant := types.TenantNameOrID("")
	if fromEnv, ok := os.LookupEnv("DEFANG_WORKSPACE"); ok {
		tenant = types.TenantNameOrID(fromEnv)
	} else if fromEnv, ok := os.LookupEnv("DEFANG_ORG"); ok {
		tenant = types.TenantNameOrID(fromEnv)
		// stderr: this runs at package init, and `mcp serve` needs a clean stdout
		term.WarnToStderr("DEFANG_ORG is deprecated; use DEFANG_WORKSPACE instead")
	}

	return &GlobalConfig{
		ColorMode:      color,
		FabricAddr:     pkg.Getenv("DEFANG_FABRIC", client.DefangFabric),
		Debug:          pkg.GetenvBool("DEFANG_DEBUG"),
		HasTty:         hastty,
		HideUpdate:     pkg.GetenvBool("DEFANG_HIDE_UPDATE"),
		Json:           json,
		NonInteractive: !hastty,
		Stack: stacks.Parameters{
			Name:     pkg.Getenv("DEFANG_STACK", ""),
			Provider: provider,
			Recipe:   recipe,
			Region:   client.GetRegion(provider),
		},
		Verbose:         pkg.GetenvBool("DEFANG_VERBOSE"),
		TenantSelection: tenant,
	}
}

func (global *GlobalConfig) ToMap() map[string]string {
	m := make(map[string]string)
	m["DEFANG_COLOR"] = global.ColorMode.String()
	m["DEFANG_DEBUG"] = strconv.FormatBool(global.Debug)
	m["DEFANG_FABRIC"] = global.FabricAddr
	m["DEFANG_NON_INTERACTIVE"] = strconv.FormatBool(global.NonInteractive)
	if global.Stack.Provider != client.ProviderAuto {
		m["DEFANG_PROVIDER"] = global.Stack.Provider.String()
	}
	regionVarName := client.GetRegionVarName(global.Stack.Provider)
	if regionVarName != "" && global.Stack.Region != "" {
		m[regionVarName] = global.Stack.Region
	}
	if global.Stack.Recipe != modes.RecipeUnspecified {
		m["DEFANG_RECIPE"] = global.Stack.Recipe.String()
	}
	m["DEFANG_VERBOSE"] = strconv.FormatBool(global.Verbose)
	return m
}

// projectDirectory is the directory that holds the project's .defang directory,
// as discovered by newStackManagerForLoader. Empty until the project is loaded.
var projectDirectory string

// recipesDefangDir returns the .defang directory that recipes are read from and
// written to: the one stack discovery selected, which may be in a parent of the
// working directory, or else the nearest one found from the working directory.
func recipesDefangDir() string {
	if projectDirectory != "" {
		return filepath.Join(projectDirectory, stacks.Directory)
	}
	return recipes.FindDir(".")
}

// withLocalBackend serves the parts of the backend that no longer need one:
// recipes come from the built-in recipes and the .defang/recipes folder, and no
// *.defang.app subdomain is delegated (see client.LocalDomains).
func withLocalBackend(fabric client.FabricClient) client.FabricClient {
	if fabric == nil {
		return nil
	}
	return client.NewLocalDomains(client.NewLocalRecipes(fabric, recipesDefangDir))
}
