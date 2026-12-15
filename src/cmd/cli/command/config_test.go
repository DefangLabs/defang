package command

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/DefangLabs/defang/src/pkg/auth"
	"github.com/DefangLabs/defang/src/pkg/cli/client"
	"github.com/DefangLabs/defang/src/pkg/session"
	defangv1 "github.com/DefangLabs/defang/src/protos/io/defang/v1"
	"github.com/DefangLabs/defang/src/protos/io/defang/v1/defangv1connect"
)

func resetConfigSetFlags() {
	configSetCmd.Flags().Set("env", "false")
	configSetCmd.Flags().Set("random", "false")
	configSetCmd.Flags().Set("env-file", "")
	RootCmd.PersistentFlags().Set("dry-run", "false")
}

// fakeConfigProvider is a minimal in-memory provider (any other method panics).
type fakeConfigProvider struct {
	client.Provider
}

func (fakeConfigProvider) Authenticate(context.Context, bool) error { return nil }
func (fakeConfigProvider) AccountInfo(context.Context) (*client.AccountInfo, error) {
	return &client.AccountInfo{Provider: client.ProviderAWS}, nil
}
func (fakeConfigProvider) ListConfig(context.Context, *defangv1.ListConfigsRequest) (*defangv1.Secrets, error) {
	return &defangv1.Secrets{}, nil
}
func (fakeConfigProvider) PutConfig(context.Context, *defangv1.PutConfigRequest) error { return nil }
func (fakeConfigProvider) GetStackName() string                                        { return "beta" }
func (fakeConfigProvider) SetCanIUseConfig(*defangv1.CanIUseResponse)                  {}

func TestConfigSetFlagConflicts(t *testing.T) {
	origNewProvider := session.NewProvider
	session.NewProvider = func(context.Context, client.ProviderID, client.FabricClient, string) (client.Provider, error) {
		return fakeConfigProvider{}, nil
	}
	t.Cleanup(func() { session.NewProvider = origNewProvider })

	mockService := &mockFabricService{}
	_, handler := defangv1connect.NewFabricControllerHandler(mockService)
	t.Chdir("../../../../src/testdata/sanity")

	// Set up environment variables for --env tests
	t.Setenv("KEY1", "value1")
	t.Setenv("KEY2", "value2")

	// Create a temp env file for --env-file tests
	tempDir := t.TempDir()
	envFilePath := filepath.Join(tempDir, "test.env")
	if err := os.WriteFile(envFilePath, []byte("TEST_KEY=test_value\nANOTHER_KEY=another_value\nTHIRD_KEY=third_value\n"), 0644); err != nil {
		t.Fatalf("failed to create test env file: %v", err)
	}
	badEnvFilePath := filepath.Join(tempDir, "bad.env")
	if err := os.WriteFile(badEnvFilePath, []byte("MY-KEY=s3cr3t-in-file\nDB_PASSWORD=hunter2\n"), 0644); err != nil {
		t.Fatalf("failed to create bad env file: %v", err)
	}
	longValue := strings.Repeat("s3cr3t", 50) // longer than a file name may be

	userinfoServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/userinfo" {
			t.Fatalf("unexpected path %q", r.URL.Path)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{
			"allTenants":[{"id":"default","name":"Default Workspace"}],
			"userinfo":{"email":"cli@example.com","name":"CLI Tester"}
		}`))
	}))
	t.Cleanup(userinfoServer.Close)

	openAuthClient := auth.OpenAuthClient
	t.Cleanup(func() {
		auth.OpenAuthClient = openAuthClient
	})
	auth.OpenAuthClient = auth.NewClient("testclient", userinfoServer.URL)

	server := httptest.NewServer(handler)
	t.Cleanup(server.Close)

	testCases := []struct {
		name        string
		args        []string
		expectedErr string
		secret      string // must not appear in the error, which is sent to telemetry
	}{
		{
			name:        "cannot use --random with --env",
			args:        []string{"config", "set", "KEY1", "KEY2", "-e", "--random", "--provider=aws", "--project-name=app"},
			expectedErr: "cannot use --random with --env",
		},
		{
			name:        "cannot use --random with --env-file",
			args:        []string{"config", "set", "KEY1", "--random", "--env-file=" + envFilePath, "--provider=aws", "--project-name=app"},
			expectedErr: "cannot use --random with --env-file",
		},
		{
			name:        "cannot use --env with --env-file",
			args:        []string{"config", "set", "KEY1", "-e", "--env-file=" + envFilePath, "--provider=aws", "--project-name=app"},
			expectedErr: "cannot use --env with --env-file",
		},
		{
			name:        "no args with no flags",
			args:        []string{"config", "set", "--provider=aws", "--project-name=app"},
			expectedErr: "provide CONFIG argument or use --env-file to read from a file",
		},
		{
			name:        "too many args with no flags",
			args:        []string{"config", "set", "KEY1", "KEY2", "KEY3", "--provider=aws", "--project-name=app"},
			expectedErr: "too many arguments; provide a single CONFIG or use --env, --random, or --env-file",
		},
		{
			name:        "no args with --random",
			args:        []string{"config", "set", "--random", "--provider=aws", "--project-name=app"},
			expectedErr: "provide CONFIG argument or use --env-file to read from a file",
		},
		{
			name:        "no args with --env",
			args:        []string{"config", "set", "--env", "--provider=aws", "--project-name=app"},
			expectedErr: "provide CONFIG argument or use --env-file to read from a file",
		},
		{
			name:        "no args with --env-file",
			args:        []string{"config", "set", "--env-file", "--provider=aws", "--project-name=app"},
			expectedErr: "failed to read env file \"--provider=aws\": open --provider=aws: no such file or directory",
		},
		{
			name:        "some KEY=VALUE and some keys without =",
			args:        []string{"config", "set", "KEY1=somevalue", "KEY2", "--provider=aws", "--project-name=app"},
			expectedErr: "when setting multiple configs, all must be in KEY=VALUE format",
		},
		{
			name:        "--env-file with config not in file",
			args:        []string{"config", "set", "--env-file=" + envFilePath, "NONEXISTENT_KEY", "--provider=aws", "--project-name=app"},
			expectedErr: "config \"NONEXISTENT_KEY\" not found in env file",
		},
		{
			name:        "--env with config not in environment",
			args:        []string{"config", "set", "--env", "NONEXISTENT_KEY", "--provider=aws", "--project-name=app"},
			expectedErr: "environment variable \"NONEXISTENT_KEY\" not found",
		},
		{
			name: "valid use of --env",
			args: []string{"config", "set", "KEY1", "KEY2", "--env", "--provider=aws", "--project-name=app"},
		},
		{
			name: "valid use of --random",
			args: []string{"config", "set", "KEY1", "KEY2", "--random", "--provider=aws", "--project-name=app"},
		},
		{
			name: "valid use of --env-file",
			args: []string{"config", "set", "--env-file=" + envFilePath, "--provider=aws", "--project-name=app"},
		},
		{
			name: "valid use of --env-file with specific configs",
			args: []string{"config", "set", "--env-file=" + envFilePath, "TEST_KEY", "ANOTHER_KEY", "--provider=aws", "--project-name=app"},
		},
		{
			name: "no = in KEY=VALUE format; interactive mode",
			args: []string{"config", "set", "KEY1", "--provider=aws", "--project-name=app"},
		},
		{
			name: "valid use of KEY=VALUE format",
			args: []string{"config", "set", "KEY1=somevalue", "--provider=aws", "--project-name=app"},
		},
		{
			name:        "value given as a second arg instead of KEY=VALUE",
			args:        []string{"config", "set", "KEY1", "s3cr3t-not-a-file", "--provider=aws", "--project-name=app"},
			expectedErr: "expected the second argument to be a file containing the value, but couldn't read it (no such file or directory); to set the value directly, use: defang config set KEY1=VALUE",
			secret:      "s3cr3t",
		},
		{
			name:        "long value given as a second arg instead of KEY=VALUE",
			args:        []string{"config", "set", "KEY1", longValue, "--provider=aws", "--project-name=app"},
			expectedErr: "to set the value directly, use: defang config set KEY1=VALUE",
			secret:      "s3cr3t",
		},
		{
			name:        "malformed env file",
			args:        []string{"config", "set", "--env-file=" + badEnvFilePath, "--provider=aws", "--project-name=app"},
			expectedErr: "failed to parse env file",
			secret:      "s3cr3t",
		},
		{
			name: "valid use of KEY=VALUE format with multiple args",
			args: []string{"config", "set", "KEY1=somevalue", "KEY2=anothervalue", "--provider=aws", "--project-name=app"},
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			t.Cleanup(resetConfigSetFlags)

			err := testCommand(t, tc.args, server.URL)

			if tc.expectedErr != "" {
				if err == nil {
					t.Errorf("expected error but got none")
				} else if !strings.Contains(err.Error(), tc.expectedErr) {
					t.Errorf("expected error message to contain %q, got %q", tc.expectedErr, err.Error())
				}
				if tc.secret != "" && err != nil && strings.Contains(err.Error(), tc.secret) {
					t.Errorf("error message leaks the value: %q", err.Error())
				}
			} else {
				if err != nil {
					t.Errorf("unexpected error: %v", err)
				}
			}
		})
	}
}
