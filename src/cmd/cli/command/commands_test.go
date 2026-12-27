package command

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"google.golang.org/protobuf/proto"
	"os"
	"strings"
	"testing"

	"github.com/DefangLabs/defang/src/pkg/cli"
	"github.com/DefangLabs/defang/src/pkg/cli/client"
	"github.com/DefangLabs/defang/src/pkg/cli/client/byoc/aws"
	awsdriver "github.com/DefangLabs/defang/src/pkg/clouds/aws"
	"github.com/DefangLabs/defang/src/pkg/stacks"
	defangv1 "github.com/DefangLabs/defang/src/protos/io/defang/v1"
	"github.com/aws/aws-sdk-go-v2/service/ssm"
	"github.com/spf13/cobra"
)

type MockSsmClient struct {
	awsdriver.SsmParametersAPI
}

func (m *MockSsmClient) PutParameter(ctx context.Context, params *ssm.PutParameterInput, optFns ...func(*ssm.Options)) (*ssm.PutParameterOutput, error) {
	return &ssm.PutParameterOutput{}, nil
}

func (m *MockSsmClient) DeleteParameters(ctx context.Context, params *ssm.DeleteParametersInput, optFns ...func(*ssm.Options)) (*ssm.DeleteParametersOutput, error) {
	return &ssm.DeleteParametersOutput{
		DeletedParameters: []string{"var"},
	}, nil
}

func TestMain(m *testing.M) {
	SetupCommands("0.0.0-test")
	os.Exit(m.Run())
}

func testCommand(t *testing.T, args []string) error {
	t.Helper()
	RootCmd.SetArgs(args)
	return RootCmd.ExecuteContext(context.Background()) // t.Context() only works for first test?
}

type FakeStdin struct {
	*bytes.Reader
}

func (f *FakeStdin) Fd() uintptr {
	return os.Stdin.Fd()
}

type FakeStdout struct {
	*bytes.Buffer
}

func (f *FakeStdout) Fd() uintptr {
	return os.Stdout.Fd()
}

type mockStackManager struct {
	t                *testing.T
	expectedProvider client.ProviderID
	expectedRegion   string
	listResult       []stacks.ListItem
	listError        error
	loadResults      map[string]*stacks.Parameters
	loadError        error
	createError      error
	createResult     *stacks.Parameters
}

func NewMockStackManager(t *testing.T, expectedProvider client.ProviderID, expectedRegion string) *mockStackManager {
	return &mockStackManager{
		t:                t,
		expectedProvider: expectedProvider,
		expectedRegion:   expectedRegion,
		listResult:       []stacks.ListItem{},
	}
}

func (m *mockStackManager) List(ctx context.Context) ([]stacks.ListItem, error) {
	if m.listError != nil {
		return nil, m.listError
	}
	return m.listResult, nil
}

func (m *mockStackManager) Load(ctx context.Context, name string) (*stacks.Parameters, error) {
	params, err := m.LoadLocal(name)
	if err == nil {
		return params, nil
	}

	// If loadError was set, return it directly
	if m.loadError != nil {
		return nil, m.loadError
	}

	return nil, fmt.Errorf("unable to find stack %q", name)
}

func (m *mockStackManager) LoadLocal(name string) (*stacks.Parameters, error) {
	if m.loadError != nil {
		return nil, m.loadError
	}

	// Check for specific stack name first
	if m.loadResults != nil {
		if result, exists := m.loadResults[name]; exists {
			return result, nil
		}
	}
	return nil, fmt.Errorf("stack %q not found", name)
}

func (m *mockStackManager) GetRemote(ctx context.Context, name string) (*stacks.Parameters, error) {
	// TODO: separate remote and local loadResults in the mock
	if m.loadError != nil {
		return nil, m.loadError
	}

	// Check for specific stack name first
	if m.loadResults != nil {
		if result, exists := m.loadResults[name]; exists {
			return result, nil
		}
	}
	return nil, fmt.Errorf("stack %q not found", name)
}

func (m *mockStackManager) TargetDirectory(context.Context) string {
	return "."
}

func (m *mockStackManager) Create(params stacks.Parameters) (string, error) {
	if m.createError != nil {
		return "", m.createError
	}
	if m.createResult != nil {
		if m.loadResults == nil {
			m.loadResults = make(map[string]*stacks.Parameters)
		}
		m.loadResults[params.Name] = m.createResult
	}
	return params.Name, nil
}

func TestNewProvider(t *testing.T) {
	t.Setenv("AWS_REGION", "us-test-1")

	mockCtrl := &canIUseFabric{}
	oldRootCmd, oldClient := RootCmd, global.Client
	global.Stack = stacks.Parameters{}
	t.Cleanup(func() {
		RootCmd = oldRootCmd
		global.Client = oldClient
		global.Stack = stacks.Parameters{}
	})
	global.Client = mockCtrl

	ctx := t.Context()

	t.Run("auto provider should return ErrNoProvider", func(t *testing.T) {
		_, err := cli.NewProvider(ctx, client.ProviderAuto, client.MockFabricClient{}, "")
		if !errors.Is(err, cli.ErrNoProvider) {
			t.Errorf("Expected ErrNoProvider, got %v", err)
		}
	})

	t.Run("Should set cd image from canIUse response", func(t *testing.T) {
		t.Chdir("../../../../src/testdata/sanity")

		global.Stack = stacks.Parameters{
			Name: "beta",
		}
		// Set up RootCmd with required flags for getStack function
		RootCmd = &cobra.Command{Use: "defang"}
		RootCmd.PersistentFlags().StringVarP(&global.Stack.Name, "stack", "s", global.Stack.Name, "stack name")
		RootCmd.PersistentFlags().VarP(&global.Stack.Provider, "provider", "P", "provider")
		RootCmd.PersistentFlags().StringP("project-name", "p", "", "project name")
		RootCmd.PersistentFlags().StringArrayP("file", "f", []string{}, "compose file path(s)")

		// Parse the flags to initialize the flag system
		RootCmd.ParseFlags([]string{})

		prevSts := awsdriver.NewStsFromConfig
		awsdriver.NewStsFromConfig = func(cfg aws.Config) awsdriver.StsClientAPI { return &awsdriver.MockStsClientAPI{} }
		const cdImageTag = "site/registry/repo:tag@sha256:digest"
		mockCtrl.canIUseResponse.CdImage = cdImageTag
		t.Cleanup(func() {
			awsdriver.NewStsFromConfig = prevSts
			mockCtrl.canIUseResponse.CdImage = ""
			global.Stack = stacks.Parameters{}
		})

		p, _ := cli.NewProvider(ctx, client.ProviderAWS, client.MockFabricClient{}, "")
		err := canIUseProvider(ctx, p, "project", 0, true)
		if err != nil {
			t.Errorf("CanIUseProvider() failed: %v", err)
		}

		if awsProvider, ok := p.(*aws.ByocAws); !ok {
			t.Errorf("Expected provider to be of type *aws.ByocAws, got %T", p)
		} else {
			if awsProvider.CDImage != cdImageTag {
				t.Errorf("Expected cd image tag to be %s, got: %s", cdImageTag, awsProvider.CDImage)
			}
		}
	})

	t.Run("Can override cd image from environment variable", func(t *testing.T) {
		t.Chdir("../../../../src/testdata/sanity")
		prevSts := awsdriver.NewStsFromConfig
		awsdriver.NewStsFromConfig = func(cfg aws.Config) awsdriver.StsClientAPI { return &awsdriver.MockStsClientAPI{} }
		const cdImageTag = "site/registry/repo:tag@sha256:digest"
		const overrideImageTag = "site/override/replaced:tag@sha256:otherdigest"
		t.Setenv("DEFANG_CD_IMAGE", overrideImageTag)
		mockCtrl.canIUseResponse.CdImage = cdImageTag
		global.Stack = stacks.Parameters{
			Name: "beta",
		}
		t.Cleanup(func() {
			awsdriver.NewStsFromConfig = prevSts
			mockCtrl.canIUseResponse.CdImage = ""
			global.Stack = stacks.Parameters{}
		})

		p, _ := cli.NewProvider(ctx, client.ProviderAWS, client.MockFabricClient{}, "")
		err := canIUseProvider(ctx, p, "project", 0, true)
		if err != nil {
			t.Errorf("CanIUseProvider() failed: %v", err)
		}

		if awsProvider, ok := p.(*aws.ByocAws); !ok {
			t.Errorf("Expected provider to be of type *aws.ByocAws, got %T", p)
		} else {
			if awsProvider.CDImage != overrideImageTag {
				t.Errorf("Expected cd image tag to be %s, got: %s", cdImageTag, awsProvider.CDImage)
			}
		}
	})
}

type fakeAuthenticateProvider struct {
	client.MockProvider
	err            error
	gotInteractive bool
	calledInteract bool
}

func (f *fakeAuthenticateProvider) Authenticate(ctx context.Context, interactive bool) error {
	f.calledInteract = true
	f.gotInteractive = interactive
	return f.err
}

func TestAuthenticateProvider(t *testing.T) {
	oldNonInteractive := global.NonInteractive
	t.Cleanup(func() { global.NonInteractive = oldNonInteractive })

	t.Run("propagates non-interactive flag and succeeds", func(t *testing.T) {
		global.NonInteractive = true
		p := &fakeAuthenticateProvider{}
		if err := authenticateProvider(t.Context(), p); err != nil {
			t.Fatalf("authenticateProvider() failed: %v", err)
		}
		if !p.calledInteract {
			t.Fatal("expected Authenticate to be called")
		}
		if p.gotInteractive {
			t.Error("expected interactive=false when global.NonInteractive is true")
		}
	})

	t.Run("propagates interactive flag", func(t *testing.T) {
		global.NonInteractive = false
		p := &fakeAuthenticateProvider{}
		if err := authenticateProvider(t.Context(), p); err != nil {
			t.Fatalf("authenticateProvider() failed: %v", err)
		}
		if !p.gotInteractive {
			t.Error("expected interactive=true when global.NonInteractive is false")
		}
	})

	t.Run("wraps the underlying error", func(t *testing.T) {
		wantErr := errors.New("no valid credentials found")
		p := &fakeAuthenticateProvider{err: wantErr}
		err := authenticateProvider(t.Context(), p)
		if !errors.Is(err, wantErr) {
			t.Fatalf("authenticateProvider() error = %v, want wrapped %v", err, wantErr)
		}
	})
}

func TestErrIfStackAndProvider(t *testing.T) {
	// RootCmd is wired up by TestMain via SetupCommands, so exercise its real flags.
	stackFlag := RootCmd.PersistentFlags().Lookup("stack")
	providerFlag := RootCmd.PersistentFlags().Lookup("provider")
	if stackFlag == nil || providerFlag == nil {
		t.Fatal("expected --stack and --provider to be registered on RootCmd")
	}
	origStack, origProvider := global.Stack.Name, global.Stack.Provider
	t.Cleanup(func() {
		global.Stack.Name, global.Stack.Provider = origStack, origProvider
		stackFlag.Changed, providerFlag.Changed = false, false
	})

	tests := []struct {
		name    string
		args    []string
		wantErr bool
	}{
		{name: "neither flag", args: []string{}},
		{name: "only stack", args: []string{"--stack", "prod"}},
		{name: "only provider", args: []string{"--provider", "aws"}},
		{name: "stack and provider", args: []string{"--stack", "prod", "--provider", "aws"}, wantErr: true},
		{name: "short flags", args: []string{"-s", "prod", "-P", "aws"}, wantErr: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			stackFlag.Changed, providerFlag.Changed = false, false
			if err := RootCmd.ParseFlags(tt.args); err != nil {
				t.Fatalf("ParseFlags() failed: %v", err)
			}

			err := errIfStackAndProvider(RootCmd)
			if tt.wantErr != (err != nil) {
				t.Errorf("errIfStackAndProvider() error = %v, wantErr %v", err, tt.wantErr)
			}
		})
	}
}

func TestProviderFlagDeprecated(t *testing.T) {
	var out bytes.Buffer
	origProvider := global.Stack.Provider
	RootCmd.SetOut(&out)
	t.Cleanup(func() {
		RootCmd.SetOut(nil)
		global.Stack.Provider = origProvider
		RootCmd.Flag("provider").Changed = false
	})

	if err := RootCmd.ParseFlags([]string{"--provider", "aws"}); err != nil {
		t.Fatalf("ParseFlags() failed: %v", err)
	}
	if !strings.Contains(out.String(), "--provider has been deprecated") {
		t.Errorf("expected a deprecation warning for --provider, got %q", out.String())
	}
}

// canIUseFabric is a FabricClient that answers CanIUse with a configurable response.
type canIUseFabric struct {
	client.LocalFabric
	canIUseResponse defangv1.CanIUseResponse
}

func (f *canIUseFabric) CanIUse(context.Context, *defangv1.CanIUseRequest) (*defangv1.CanIUseResponse, error) {
	return proto.Clone(&f.canIUseResponse).(*defangv1.CanIUseResponse), nil
}

func TestWorkspaceFlagOverridesTenant(t *testing.T) {
	t.Setenv("DEFANG_ORG", "from-env")
	t.Setenv("GITHUB_REPOSITORY_OWNER", "from-gha")
	if got := client.TenantFromEnv(); got != "from-env" {
		t.Fatalf("expected DEFANG_ORG to win over the GitHub org, got %q", got)
	}
	f := RootCmd.PersistentFlags().Lookup("workspace")
	if f == nil || f.Deprecated != "" {
		t.Fatalf("expected --workspace to be a live flag, got %+v", f)
	}
}
