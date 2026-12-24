package cli

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/DefangLabs/defang/src/pkg/cli/client"
	"github.com/DefangLabs/defang/src/pkg/stacks"
	"github.com/DefangLabs/defang/src/pkg/term"
	defangv1 "github.com/DefangLabs/defang/src/protos/io/defang/v1"
)

type mockUpdateProvider struct {
	client.Provider
	update *defangv1.ProjectUpdate
	err    error
}

func (m mockUpdateProvider) Authenticate(context.Context, bool) error { return nil }

func (m mockUpdateProvider) GetProjectUpdate(context.Context, string) (*defangv1.ProjectUpdate, error) {
	return m.update, m.err
}

func TestDeploymentsList(t *testing.T) {
	providers := map[string]mockUpdateProvider{
		"beta":    {update: &defangv1.ProjectUpdate{Etag: "etag1", Recipe: &defangv1.Recipe{Name: "production"}}},
		"empty":   {err: client.ErrNotExist},
		"nocreds": {err: errors.New("no credentials")},
	}
	orig := newProviderForDeployments
	t.Cleanup(func() { newProviderForDeployments = orig })
	newProviderForDeployments = func(_ context.Context, _ client.ProviderID, _ client.FabricClient, stack string) (client.Provider, error) {
		return providers[stack], nil
	}
	items := []stacks.ListItem{
		{Name: "beta", Provider: client.ProviderAWS, Region: "us-test-2", Account: "1234567890"},
		{Name: "empty", Provider: client.ProviderGCP},
		{Name: "nocreds", Provider: client.ProviderAzure},
	}

	t.Run("no deployments", func(t *testing.T) {
		stdout, _ := term.SetupTestTerm(t)
		err := DeploymentsList(t.Context(), nil, ListDeploymentsParams{ProjectName: "p", StackName: "empty", Stacks: items, Limit: 10})
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(stdout.String(), `No deployments found for project "p"`) {
			t.Errorf("unexpected output: %s", stdout.String())
		}
	})

	t.Run("latest deployment per stack, skipping failures", func(t *testing.T) {
		stdout, _ := term.SetupTestTerm(t)
		err := DeploymentsList(t.Context(), nil, ListDeploymentsParams{ProjectName: "p", Stacks: items, Limit: 10})
		if err != nil {
			t.Fatal(err)
		}
		out := stdout.String()
		for _, want := range []string{"beta", "aws", "1234567890", "us-test-2", "etag1", "production"} {
			if !strings.Contains(out, want) {
				t.Errorf("expected %q in output: %s", want, out)
			}
		}
		if !strings.Contains(out, `Skipping stack "nocreds"`) || strings.Contains(out, "azure  ") {
			t.Errorf("expected nocreds to be skipped with a warning: %s", out)
		}
	})
}
