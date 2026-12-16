package stacks

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/DefangLabs/defang/src/pkg/cli/client"
	"github.com/DefangLabs/defang/src/pkg/modes"
	defangv1 "github.com/DefangLabs/defang/src/protos/io/defang/v1"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// mockFabricClient implements RecipeLister for testing
type mockFabricClient struct{}

func (m *mockFabricClient) ListRecipes(ctx context.Context) (*defangv1.ListRecipesResponse, error) {
	return &defangv1.ListRecipesResponse{}, nil
}

func TestNewManager(t *testing.T) {
	workingDir := "/tmp/test-dir"
	mockClient := &mockFabricClient{}
	ec := &mockElicitationsController{supported: true}
	manager, err := NewManager(mockClient, workingDir, "test-project", ec)
	require.NoError(t, err, "NewManager failed")

	assert.NotNil(t, manager, "NewManager should not return nil")
}

func TestManager_CreateListLoad(t *testing.T) {
	// Create a temporary directory for testing
	tmpDir := t.TempDir()

	// Change to temp directory so working directory matches target directory
	t.Chdir(tmpDir)

	mockClient := &mockFabricClient{}
	ec := &mockElicitationsController{supported: true}
	manager, err := NewManager(mockClient, tmpDir, "test-project", ec)
	require.NoError(t, err, "NewManager failed")

	// Test that listing returns empty when no stacks exist
	stacks, err := manager.List(t.Context())
	require.NoError(t, err, "List() should not error on empty directory")
	assert.Len(t, stacks, 0, "Expected empty stack list")

	// Test creating a stack
	params := Parameters{
		Name:     "teststack",
		Provider: client.ProviderAWS,
		Region:   "us-east-1",
		Variables: map[string]string{
			"AWS_PROFILE": "default",
		},
		Recipe: modes.RecipeAffordable,
	}

	filename, err := manager.Create(params)
	require.NoError(t, err, "Create() failed")

	expectedPath := filepath.Join(tmpDir, Directory, "teststack")
	assert.Equal(t, expectedPath, filename, "Expected filename mismatch")

	// Verify the file was created
	if _, err := os.Stat(filename); os.IsNotExist(err) {
		t.Error("Stack file was not created")
	}

	// Test listing after creating a stack
	stacks, err = manager.List(t.Context())

	require.NoError(t, err, "List() failed")
	assert.Len(t, stacks, 1, "Expected 1 stack")
	assert.Equal(t, "teststack", stacks[0].Name, "Expected stack name 'teststack'")
	assert.Equal(t, client.ProviderAWS, stacks[0].Provider, "Expected provider AWS")
	assert.Equal(t, "us-east-1", stacks[0].Region, "Expected region 'us-east-1'")
	assert.Equal(t, modes.RecipeAffordable, stacks[0].Mode, "Expected mode 'AFFORDABLE'")

	// Test loading a stack
	loadedParams, err := manager.Load(t.Context(), "teststack")
	require.NoError(t, err, "Load() failed")
	assert.Equal(t, "teststack", loadedParams.Name, "Expected loaded stack name 'teststack'")
	assert.Equal(t, client.ProviderAWS, loadedParams.Provider, "Expected provider AWS")
	assert.Equal(t, "us-east-1", loadedParams.Region, "Expected region 'us-east-1'")
	assert.Equal(t, "default", loadedParams.Variables["AWS_PROFILE"], "Expected AWS profile 'default'")
	assert.Equal(t, modes.RecipeAffordable, loadedParams.Recipe, "Expected mode affordable")
}

func TestManager_CreateGCPStack(t *testing.T) {
	// Create a temporary directory for testing
	tmpDir := t.TempDir()

	// Change to temp directory so working directory matches target directory
	t.Chdir(tmpDir)

	mockClient := &mockFabricClient{}
	ec := &mockElicitationsController{supported: true}
	manager, err := NewManager(mockClient, tmpDir, "test-project", ec)
	require.NoError(t, err, "NewManager failed")

	// Test creating a GCP stack
	params := Parameters{
		Name:     "gcpstack",
		Provider: client.ProviderGCP,
		Region:   "us-central1",
		Variables: map[string]string{
			"GCP_PROJECT_ID": "my-project",
		},
		Recipe: modes.RecipeBalanced,
	}

	filename, err := manager.Create(params)
	require.NoError(t, err, "Create() failed")

	expectedPath := filepath.Join(tmpDir, Directory, "gcpstack")
	assert.Equal(t, expectedPath, filename, "Expected filename mismatch")

	// Test loading the GCP stack
	loadedParams, err := manager.Load(t.Context(), "gcpstack")
	require.NoError(t, err, "Load() failed")
	assert.Equal(t, client.ProviderGCP, loadedParams.Provider, "Expected provider GCP")
	assert.Equal(t, "my-project", loadedParams.Variables["GCP_PROJECT_ID"], "Expected GCP project ID 'my-project'")
	assert.Equal(t, modes.RecipeBalanced, loadedParams.Recipe, "Expected mode balanced")
}

func TestManager_CreateMultipleStacks(t *testing.T) {
	// Create a temporary directory for testing
	tmpDir := t.TempDir()

	// Change to temp directory so working directory matches target directory
	t.Chdir(tmpDir)

	mockClient := &mockFabricClient{}
	ec := &mockElicitationsController{supported: true}
	manager, err := NewManager(mockClient, tmpDir, "test-project", ec)
	require.NoError(t, err, "NewManager failed")

	// Create multiple stacks
	stacks := []Parameters{
		{
			Name:     "stack1",
			Provider: client.ProviderAWS,
			Region:   "us-east-1",
			Variables: map[string]string{
				"AWS_PROFILE": "default",
			},
			Recipe: modes.RecipeAffordable,
		},
		{
			Name:     "stack2",
			Provider: client.ProviderGCP,
			Region:   "us-west1",
			Variables: map[string]string{
				"GCP_PROJECT_ID": "project2",
			},
			Recipe: modes.RecipeHighAvailability,
		},
		{
			Name:     "stack3",
			Provider: client.ProviderDO,
			Region:   "nyc1",
			Recipe:   modes.RecipeBalanced,
		},
	}

	// Create all stacks
	for _, params := range stacks {
		_, err = manager.Create(params)
		require.NoError(t, err, "Create() failed for stack %s", params.Name)
	}

	// List all stacks
	listedStacks, err := manager.List(t.Context())
	require.NoError(t, err, "List() failed")

	assert.Len(t, listedStacks, 3, "Expected 3 stacks")

	// Verify each stack can be loaded
	for _, params := range stacks {
		loadedParams, err := manager.Load(t.Context(), params.Name)
		require.NoError(t, err, "Load() failed for stack %s", params.Name)
		assert.Equal(t, params.Name, loadedParams.Name, "Expected name %s", params.Name)
		assert.Equal(t, params.Provider, loadedParams.Provider, "Expected provider %s", params.Provider)
	}
}

func TestGetFallbackStack(t *testing.T) {
	tests := []struct {
		name       string
		defaults   Parameters
		awsRegion  string
		wantErr    bool
		wantRegion string
	}{
		{
			name:     "no provider errors",
			defaults: Parameters{Provider: client.ProviderAuto},
			wantErr:  true,
		},
		{
			// The -P flag sets the provider after the region default was computed
			// (while provider was still Auto), so region arrives empty and must be
			// filled with the provider default.
			name:       "provider set but region empty gets provider default",
			defaults:   Parameters{Provider: client.ProviderAWS},
			wantRegion: client.RegionDefaultAWS,
		},
		{
			name:       "empty region falls back to AWS_REGION env",
			defaults:   Parameters{Provider: client.ProviderAWS},
			awsRegion:  "eu-west-1",
			wantRegion: "eu-west-1",
		},
		{
			name:       "explicit region is preserved",
			defaults:   Parameters{Provider: client.ProviderAWS, Region: "ap-south-1"},
			awsRegion:  "eu-west-1",
			wantRegion: "ap-south-1",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Setenv("AWS_REGION", tt.awsRegion) // registers restore of the original value
			if tt.awsRegion == "" {
				os.Unsetenv("AWS_REGION")
			}

			stack, _, err := GetFallbackStack(tt.defaults)
			if tt.wantErr {
				assert.Error(t, err)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, DefaultBeta, stack.Name)
			assert.Equal(t, tt.wantRegion, stack.Region)
		})
	}
}

func TestManager_LoadNonexistentStack(t *testing.T) {
	// Create a temporary directory for testing
	tmpDir := t.TempDir()

	mockClient := &mockFabricClient{}
	ec := &mockElicitationsController{supported: true}
	manager, err := NewManager(mockClient, tmpDir, "test-project", ec)
	require.NoError(t, err, "NewManager failed")

	// Try to load a stack that doesn't exist
	_, err = manager.Load(t.Context(), "nonexistent")
	assert.Error(t, err, "Load() should return error for nonexistent stack")
}

func TestErrNotExist_Error(t *testing.T) {
	// A stack can be missing simply because the wrong workspace is selected, so
	// the message has to say which workspace it looked in; see issue 2247.
	err := &ErrNotExist{ProjectName: "website-production", StackName: "beta"}
	assert.Equal(t, `stack "beta" does not exist for project "website-production"`, err.Error())
}

func TestManager_CreateInvalidStackName(t *testing.T) {
	// Create a temporary directory for testing
	tmpDir := t.TempDir()

	mockClient := &mockFabricClient{}
	ec := &mockElicitationsController{supported: true}
	manager, err := NewManager(mockClient, tmpDir, "test-project", ec)
	require.NoError(t, err, "NewManager failed")

	// Test with empty name
	params := Parameters{
		Name:     "",
		Provider: client.ProviderAWS,
		Region:   "us-east-1",
	}

	_, err = manager.Create(params)
	assert.Error(t, err, "Create() should return error for empty stack name")

	// Test with invalid characters
	params.Name = "Invalid-Stack-Name"
	_, err = manager.Create(params)
	assert.Error(t, err, "Create() should return error for invalid stack name with uppercase and hyphens")

	// Test with name starting with number
	params.Name = "1invalidname"
	_, err = manager.Create(params)
	assert.Error(t, err, "Create() should return error for stack name starting with number")
}

func TestManager_CreateDuplicateStack(t *testing.T) {
	// Create a temporary directory for testing
	tmpDir := t.TempDir()

	// Change to temp directory so working directory matches target directory
	t.Chdir(tmpDir)

	mockClient := &mockFabricClient{}
	ec := &mockElicitationsController{supported: true}
	manager, err := NewManager(mockClient, tmpDir, "test-project", ec)
	require.NoError(t, err, "NewManager failed")

	params := Parameters{
		Name:     "duplicatestack",
		Provider: client.ProviderAWS,
		Region:   "us-east-1",
		Recipe:   modes.RecipeAffordable,
	}

	// Create the first stack
	_, err = manager.Create(params)
	require.NoError(t, err, "First Create() failed")

	// Try to create the same stack again
	_, err = manager.Create(params)
	assert.Error(t, err, "Create() should return error for duplicate stack name")
}

func TestManager_WorkingDirectoryMatches(t *testing.T) {
	// Create a temporary directory for testing
	tmpDir := t.TempDir()

	// Change to temp directory so working directory matches target directory
	t.Chdir(tmpDir)

	mockClient := &mockFabricClient{}
	ec := &mockElicitationsController{supported: true}
	manager, err := NewManager(mockClient, tmpDir, "test-project", ec)
	require.NoError(t, err, "NewManager() failed")

	// Test that local operations work when working directory matches target directory
	params := Parameters{
		Name:     "teststack",
		Provider: client.ProviderAWS,
		Region:   "us-east-1",
		Variables: map[string]string{
			"AWS_PROFILE": "default",
		},
		Recipe: modes.RecipeAffordable,
	}

	// Create should work
	filename, err := manager.Create(params)
	require.NoError(t, err, "Create() failed when directories match")

	expectedPath := filepath.Join(tmpDir, Directory, "teststack")
	assert.Equal(t, expectedPath, filename, "Expected filename to match")

	// List should work
	stacks, err := manager.List(t.Context())
	require.NoError(t, err, "List() failed when directories match")

	assert.Len(t, stacks, 1, "Expected 1 stack when directories match")

	// Load should work
	loadedParams, err := manager.Load(t.Context(), "teststack")
	require.NoError(t, err, "Load() failed when directories match")

	assert.Equal(t, loadedParams.Name, "teststack", "Expected loaded stack name 'teststack'")
}

func TestManager_TargetDirectoryEmpty(t *testing.T) {
	mockClient := &mockFabricClient{}
	ec := &mockElicitationsController{supported: true}
	manager, err := NewManager(mockClient, "", "test-project", ec)
	require.NoError(t, err, "NewManager() failed")

	// Test that local operations are blocked when working directory differs from target directory
	params := Parameters{
		Name:     "teststack",
		Provider: client.ProviderAWS,
		Region:   "us-east-1",
		Variables: map[string]string{
			"AWS_PROFILE": "default",
		},
		Recipe: modes.RecipeAffordable,
	}

	// Create should fail
	_, err = manager.Create(params)
	require.Error(t, err, "Create() should fail when target directory is empty")
	require.Contains(t, err.Error(), "Create not allowed: target directory", "Expected specific error message about operation not allowed")

	// List should return no stacks (no error)
	stacks, err := manager.List(t.Context())
	require.NoError(t, err, "List() should not fail when target directory is empty")
	assert.Empty(t, stacks, "Expected no stacks when target directory is empty")

	// Load should fail
	_, err = manager.Load(t.Context(), "teststack")
	require.Error(t, err, "Load() should fail when target directory is empty")
	require.Contains(t, err.Error(), "stack \"teststack\" does not exist", "Expected specific error message about operation not allowed")
}

func TestGetStack(t *testing.T) {
	tests := []struct {
		name                 string
		projectName          string
		options              GetStackOpts
		localStack           *Parameters
		expectedError        string
		expectedStack        *Parameters
		expectedEnv          map[string]string
		interactiveResponses map[string]string
	}{
		{
			name:        "stack specified but not found",
			projectName: "foo",
			options: GetStackOpts{
				Default: Parameters{Name: "missingstack"},
			},
			expectedError: "stack \"missingstack\" does not exist",
			expectedEnv:   map[string]string{},
		},
		{
			name:        "local stack specified",
			projectName: "foo",
			options: GetStackOpts{
				Default: Parameters{Name: "localstack"},
			},
			localStack: &Parameters{
				Name:     "localstack",
				Provider: client.ProviderAWS,
				Region:   "us-test-2",
				Variables: map[string]string{
					"DEFANG_PROVIDER": "aws",
					"FOO":             "bar",
				},
			},
			expectedStack: &Parameters{
				Name:      "localstack",
				Provider:  client.ProviderAWS,
				Variables: map[string]string{},
			},
			expectedEnv: map[string]string{
				"DEFANG_PROVIDER": "aws",
				"FOO":             "bar",
			},
		},
		{
			name:        "interactive selection",
			projectName: "foo",
			options: GetStackOpts{
				Interactive: true,
				SelectStackOptions: SelectStackOptions{
					AllowStackCreation: true,
				},
			},
			localStack: &Parameters{
				Name:     "existingstack",
				Provider: client.ProviderGCP,
				Region:   "us-central1",
				Variables: map[string]string{
					"DEFANG_PROVIDER": "gcp",
					"GCP_PROJECT":     "existing-gcp-project",
					"FOO":             "existing-bar",
				},
			},
			interactiveResponses: map[string]string{
				"stack": "existingstack [gcp us-central1]",
			},
			expectedStack: &Parameters{
				Name:     "existingstack",
				Provider: client.ProviderGCP,
				Region:   "us-central1",
				Variables: map[string]string{
					"DEFANG_PROVIDER": "gcp",
					"GCP_PROJECT":     "existing-gcp-project",
					"FOO":             "existing-bar",
				},
			},
			expectedEnv: map[string]string{
				"DEFANG_PROVIDER": "gcp",
				"GCP_PROJECT":     "existing-gcp-project",
				"FOO":             "existing-bar",
			},
		},
		{
			name:        "stack with compose vars updates loader",
			projectName: "foo",
			options: GetStackOpts{
				Default: Parameters{Name: "composestack"},
			},
			localStack: &Parameters{
				Name:     "composestack",
				Provider: client.ProviderAWS,
				Region:   "us-test-2",
				Variables: map[string]string{
					"COMPOSE_PROJECT_NAME": "myproject",
					"COMPOSE_PATH":         "./docker-compose.yml:./docker-compose.override.yml",
				},
			},
			expectedStack: &Parameters{
				Name:     "composestack",
				Provider: client.ProviderAWS,
				Variables: map[string]string{
					"COMPOSE_PROJECT_NAME": "myproject",
					"COMPOSE_PATH":         "./docker-compose.yml:./docker-compose.override.yml",
				},
			},
			expectedEnv: map[string]string{
				"COMPOSE_PROJECT_NAME": "myproject",
				"COMPOSE_PATH":         "./docker-compose.yml:./docker-compose.override.yml",
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Create a temporary directory for testing
			tmpDir := t.TempDir()

			// Change to temp directory so working directory matches target directory
			t.Chdir(tmpDir)
			ctx := t.Context()

			ec := &mockElicitationsController{
				supported:     true,
				enumResponses: tt.interactiveResponses,
			}

			if tt.localStack != nil {
				_, err := CreateInDirectory(tmpDir, *tt.localStack)
				require.NoError(t, err, "Failed to create local stack")
			}

			mockFabric := &mockFabricClient{}

			targetDirectory := "."
			manager, err := NewManager(mockFabric, targetDirectory, tt.projectName, ec)
			require.NoError(t, err, "Failed to create Manager")
			stack, _, err := manager.GetStack(ctx, tt.options)
			if tt.expectedError != "" {
				require.Error(t, err)
				assert.Contains(t, err.Error(), tt.expectedError)
				return
			}
			require.NoError(t, err)
			assert.NotNil(t, stack)
			assert.Equal(t, tt.expectedStack.Name, stack.Name)
			assert.Equal(t, tt.expectedStack.Provider, stack.Provider)

			// Verify environment variables
			for key, expectedValue := range tt.expectedEnv {
				actualValue, exists := stack.Variables[key]
				assert.True(t, exists, "expected env var %s to be set", key)
				assert.Equal(t, expectedValue, actualValue, "env var %s has unexpected value", key)
			}
		})
	}
}
