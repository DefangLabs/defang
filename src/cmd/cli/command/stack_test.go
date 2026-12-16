package command

import (
	"bytes"
	"context"
	"os"
	"testing"

	"github.com/DefangLabs/defang/src/pkg/cli/client"
	"github.com/DefangLabs/defang/src/pkg/modes"
	"github.com/DefangLabs/defang/src/pkg/stacks"
	"github.com/DefangLabs/defang/src/pkg/term"
	defangv1 "github.com/DefangLabs/defang/src/protos/io/defang/v1"
	"github.com/spf13/cobra"
	"github.com/stretchr/testify/assert"
)

const testComposeYaml = `services:
  web:
    image: nginx`

func MockTerm(t *testing.T, stdout *bytes.Buffer, stdin *bytes.Reader) {
	t.Helper()
	oldTerm := term.DefaultTerm
	term.DefaultTerm = term.NewTerm(
		&FakeStdin{stdin},
		&FakeStdout{stdout},
		new(bytes.Buffer),
	)
	t.Cleanup(func() {
		term.DefaultTerm = oldTerm
	})
}

func TestStackListCmd(t *testing.T) {
	// Save original RootCmd and restore after test
	origRootCmd := RootCmd
	origClient := global.Client
	t.Cleanup(func() {
		RootCmd = origRootCmd
		global.Client = origClient
	})

	// Set up a mock client
	mockClient := client.GrpcClient{}
	mockCtrl := &MockFabricControllerClient{
		canIUseResponse: defangv1.CanIUseResponse{},
	}
	mockClient.SetFabricClient(mockCtrl)
	global.Client = &mockClient

	// Set up a fake RootCmd with required flags
	RootCmd = &cobra.Command{Use: "defang"}
	RootCmd.PersistentFlags().StringVarP(&global.Stack.Name, "stack", "s", global.Stack.Name, "stack name")
	RootCmd.PersistentFlags().VarP(&global.Stack.Provider, "provider", "P", "provider")
	RootCmd.PersistentFlags().StringP("project-name", "p", "", "project name")
	RootCmd.PersistentFlags().StringArrayP("file", "f", []string{}, "compose file path(s)")

	// Create stackListCmd with manual RunE to avoid configureLoader call during test
	var stackListCmd = makeStackListCmd()

	// Add stackListCmd as a child of RootCmd
	RootCmd.AddCommand(stackListCmd)

	tests := []struct {
		name         string
		stacks       []stacks.Parameters
		expectOutput string
	}{
		{
			name:         "no stacks present",
			stacks:       []stacks.Parameters{},
			expectOutput: " ! No Defang stacks found in the current directory.\n",
		},
		{
			name: "multiple stacks present",
			stacks: []stacks.Parameters{
				{
					Name:     "teststack1",
					Provider: client.ProviderAWS,
					Region:   "us-test-2",
					Recipe:   modes.RecipeAffordable,
				},
				{
					Name:     "teststack2",
					Provider: client.ProviderGCP,
					Region:   "us-central1",
					Recipe:   modes.RecipeBalanced,
				},
			},
			expectOutput: "NAME        PROVIDER  REGION       ACCOUNT  MODE\n" +
				"teststack1  aws       us-test-2             AFFORDABLE  \n" +
				"teststack2  gcp       us-central1           BALANCED    \n",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Setup stacks
			t.Chdir(t.TempDir())
			// create a compose file so stackListCmd doesn't error out
			os.WriteFile(
				"compose.yaml",
				[]byte(`services:
  web:
    image: nginx`),
				os.FileMode(0644),
			)
			for _, stack := range tt.stacks {
				stacks.CreateInDirectory(".", stack)
			}

			buffer := new(bytes.Buffer)
			mockStdin := bytes.NewReader([]byte{})
			MockTerm(t, buffer, mockStdin)

			RootCmd.SetArgs([]string{"list"})
			err := RootCmd.Execute()
			assert.NoError(t, err)
			assert.Equal(t, tt.expectOutput, buffer.String())
		})
	}
}

func TestStackNewCmd(t *testing.T) {
	origClient := global.Client
	origNI := global.NonInteractive
	t.Cleanup(func() {
		global.Client = origClient
		global.NonInteractive = origNI
	})

	tests := []struct {
		interactive   bool
		name          string
		parameters    stacks.Parameters
		existingStack string
		expectErr     string
	}{
		{
			name: "valid parameters",
			parameters: stacks.Parameters{
				Name:     "teststack",
				Provider: client.ProviderAWS,
				Region:   "us-test-2",
				Recipe:   modes.RecipeAffordable,
			},
		},
		{
			name: "missing stack name",
			parameters: stacks.Parameters{
				Name:     "",
				Provider: client.ProviderAWS,
				Region:   "us-test-2",
				Recipe:   modes.RecipeAffordable,
			},
			expectErr: "invalid stack name",
		},
		{
			name: "stack already exists",
			parameters: stacks.Parameters{
				Name:     "existingstack",
				Provider: client.ProviderAWS,
				Region:   "us-test-2",
				Recipe:   modes.RecipeAffordable,
			},
			existingStack: "existingstack",
			expectErr:     "already exists",
		},
		{
			name:        "stack already exists; interactive mode should error",
			interactive: true,
			parameters: stacks.Parameters{
				Name:     "existingstack",
				Provider: client.ProviderAWS,
				Region:   "us-test-2",
				Recipe:   modes.RecipeAffordable,
			},
			existingStack: "existingstack",
			expectErr:     "already exists",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			global.NonInteractive = !tt.interactive
			t.Chdir(t.TempDir())
			os.WriteFile("compose.yaml", []byte(testComposeYaml), 0644)

			if tt.existingStack != "" {
				_, err := stacks.CreateInDirectory(".", stacks.Parameters{Name: tt.existingStack, Provider: client.ProviderAWS, Region: "us-test-2", Recipe: modes.RecipeAffordable})
				assert.NoError(t, err)
			}

			// Recreate the cmd each subtest so flags reset cleanly
			stackCreateCmd := makeStackNewCmd()
			stackCreateCmd.SetContext(t.Context())
			stackCreateCmd.Flags().Set("region", tt.parameters.Region)

			err := stackCreateCmd.RunE(stackCreateCmd, []string{tt.parameters.Name})
			if tt.expectErr == "" {
				assert.NoError(t, err)
			} else {
				assert.ErrorContains(t, err, tt.expectErr)
			}
		})
	}
}

func TestLoadStackEnv(t *testing.T) {
	tests := []struct {
		name        string
		parameters  stacks.Parameters
		expectedEnv map[string]string
	}{
		{
			name: "AWS parameters",
			parameters: stacks.Parameters{
				Provider: client.ProviderAWS,
				Region:   "us-west-2",
				Recipe:   modes.RecipeAffordable,
				Variables: map[string]string{
					"AWS_PROFILE": "default",
				},
			},
			expectedEnv: map[string]string{
				"DEFANG_PROVIDER": "aws",
				"AWS_REGION":      "us-west-2",
				"AWS_PROFILE":     "default",
				"DEFANG_RECIPE":   "affordable",
			},
		},
		{
			name: "GCP parameters",
			parameters: stacks.Parameters{
				Provider: client.ProviderGCP,
				Region:   "us-central1",
				Recipe:   modes.RecipeBalanced,
				Variables: map[string]string{
					"GCP_PROJECT_ID": "my-gcp-project",
					"DEFANG_PREFIX":  "test",
					"DEFANG_SUFFIX":  "dev",
				},
			},
			expectedEnv: map[string]string{
				"DEFANG_PROVIDER": "gcp",
				"GOOGLE_REGION":   "us-central1",
				"GCP_PROJECT_ID":  "my-gcp-project",
				"DEFANG_RECIPE":   "balanced",
				"DEFANG_PREFIX":   "test",
				"DEFANG_SUFFIX":   "dev",
			},
		},
		{
			name: "With prefix and suffix",
			parameters: stacks.Parameters{
				Provider: client.ProviderAWS,
				Region:   "us-west-2",
				Recipe:   modes.RecipeAffordable,
				Variables: map[string]string{
					"AWS_PROFILE":   "default",
					"DEFANG_PREFIX": "test",
					"DEFANG_SUFFIX": "dev",
				},
			},
			expectedEnv: map[string]string{
				"DEFANG_PROVIDER": "aws",
				"AWS_REGION":      "us-west-2",
				"AWS_PROFILE":     "default",
				"DEFANG_RECIPE":   "affordable",
				"DEFANG_PREFIX":   "test",
				"DEFANG_SUFFIX":   "dev",
			},
		},
		{
			name: "Azure parameters",
			parameters: stacks.Parameters{
				Provider: client.ProviderAzure,
				Region:   "eastus",
				Recipe:   modes.RecipeBalanced,
				Variables: map[string]string{
					"AZURE_SUBSCRIPTION_ID": "my-azure-subscription",
					"DEFANG_PREFIX":         "test",
					"DEFANG_SUFFIX":         "dev",
				},
			},
			expectedEnv: map[string]string{
				"DEFANG_PROVIDER":       "azure",
				"AZURE_LOCATION":        "eastus",
				"AZURE_SUBSCRIPTION_ID": "my-azure-subscription",
				"DEFANG_RECIPE":         "balanced",
				"DEFANG_PREFIX":         "test",
				"DEFANG_SUFFIX":         "dev",
			},
		},
		{
			name: "With TTL",
			parameters: stacks.Parameters{
				Provider: client.ProviderAWS,
				Region:   "us-west-2",
				Recipe:   modes.RecipeAffordable,
				Variables: map[string]string{
					"DEFANG_TTL": "7d12h",
				},
			},
			expectedEnv: map[string]string{
				"DEFANG_PROVIDER": "aws",
				"AWS_REGION":      "us-west-2",
				"DEFANG_RECIPE":   "affordable",
				"DEFANG_TTL":      "7d12h",
			},
		},
		{
			name: "With custom recipe",
			parameters: stacks.Parameters{
				Provider: client.ProviderAWS,
				Region:   "us-west-2",
				Recipe:   "my-custom-recipe",
				Variables: map[string]string{
					"AWS_PROFILE": "default",
				},
			},
			expectedEnv: map[string]string{
				"DEFANG_PROVIDER": "aws",
				"AWS_REGION":      "us-west-2",
				"AWS_PROFILE":     "default",
				"DEFANG_RECIPE":   "my-custom-recipe",
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Clear any existing env vars that might interfere with the test
			for key := range tt.expectedEnv {
				os.Unsetenv(key)
			}

			t.Cleanup(func() {
				// Clean up environment variables after test
				for key := range tt.expectedEnv {
					os.Unsetenv(key)
				}
			})

			err := stacks.LoadStackEnv(tt.parameters, true)
			if err != nil {
				t.Fatalf("LoadStackEnv() error = %v", err)
			}

			for key, expectedValue := range tt.expectedEnv {
				if value := os.Getenv(key); value != expectedValue {
					t.Errorf("Environment variable %s = %s; want %s", key, value, expectedValue)
				}
			}
		})
	}
}

func TestLocalStackExists(t *testing.T) {
	t.Chdir(t.TempDir())
	_, err := stacks.CreateInDirectory(".", stacks.Parameters{Name: "mystack", Provider: client.ProviderAWS, Region: "us-east-1", Recipe: modes.RecipeAffordable})
	assert.NoError(t, err)

	exists, err := localStackExists("mystack")
	assert.NoError(t, err)
	assert.True(t, exists)
	exists, err = localStackExists("otherstack")
	assert.NoError(t, err)
	assert.False(t, exists)
	exists, err = localStackExists("")
	assert.NoError(t, err)
	assert.False(t, exists)

	// an unreadable stack file is an error, not "missing"
	assert.NoError(t, os.Mkdir(".defang/broken", 0755))
	_, err = localStackExists("broken")
	assert.Error(t, err)
}

func TestStackRemoveCmdUsesStackRegion(t *testing.T) {
	origClient := global.Client
	origNI := global.NonInteractive
	origNewProvider := newStackProvider
	t.Cleanup(func() {
		global.Client = origClient
		global.NonInteractive = origNI
		newStackProvider = origNewProvider
	})
	global.NonInteractive = true
	global.Client = client.MockFabricClient{}

	t.Chdir(t.TempDir())
	os.WriteFile("compose.yaml", []byte(testComposeYaml), 0644)
	params := stacks.Parameters{
		Name:     "amsstack",
		Provider: client.ProviderScaleway,
		Region:   "nl-ams",
		Recipe:   modes.RecipeAffordable,
	}
	_, err := stacks.CreateInDirectory(".", params)
	assert.NoError(t, err)
	// t.Setenv restores each variable's prior value, including unset, after LoadStackEnv overwrites it
	for key := range params.ToMap() {
		t.Setenv(key, os.Getenv(key))
	}
	t.Setenv("SCW_DEFAULT_REGION", "fr-par")

	var providerRegion string
	newStackProvider = func(ctx context.Context, providerID client.ProviderID, fabricClient client.FabricClient, stack string) (client.Provider, error) {
		providerRegion = os.Getenv("SCW_DEFAULT_REGION")
		return origNewProvider(ctx, providerID, fabricClient, stack)
	}

	stackRemoveCmd := makeStackRemoveCmd()
	stackRemoveCmd.SetContext(t.Context())
	stackRemoveCmd.Flags().Set("force", "true")

	assert.NoError(t, stackRemoveCmd.RunE(stackRemoveCmd, []string{"amsstack"}))
	assert.Equal(t, "nl-ams", providerRegion)
}
