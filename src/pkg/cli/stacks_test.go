package cli

import (
	"context"
	"errors"
	"iter"
	"slices"
	"testing"

	"github.com/DefangLabs/defang/src/pkg/cli/client"
	"github.com/DefangLabs/defang/src/pkg/cli/client/byoc/state"
	"github.com/DefangLabs/defang/src/pkg/elicitations"
	"github.com/DefangLabs/defang/src/pkg/modes"
	"github.com/DefangLabs/defang/src/pkg/stacks"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
)

type mockElicitationsController struct {
	mock.Mock
}

func (m *mockElicitationsController) RequestString(ctx context.Context, message, field string, opts ...func(*elicitations.Options)) (string, error) {
	args := m.Called(ctx, message, field)
	return args.String(0), args.Error(1)
}

func (m *mockElicitationsController) RequestEnum(ctx context.Context, message, field string, options []string) (string, error) {
	args := m.Called(ctx, message, field, options)
	return args.String(0), args.Error(1)
}

func (m *mockElicitationsController) SetSupported(supported bool) {
	m.Called(supported)
}

func (m *mockElicitationsController) IsSupported() bool {
	args := m.Called()
	return args.Bool(0)
}

// mockCdListProvider is a mock client.Provider that only implements CdList.
type mockCdListProvider struct {
	client.MockProvider
	infos []state.Info
	err   error
}

func (m *mockCdListProvider) CdList(_ context.Context, _ bool) (iter.Seq[state.Info], error) {
	return slices.Values(m.infos), m.err
}

func TestRemoveStack(t *testing.T) {
	ctx := context.Background()

	noActiveDeployment := &mockCdListProvider{}
	activeDeployment := &mockCdListProvider{
		infos: []state.Info{{Project: "my-project", Stack: "mystack"}},
	}

	t.Run("list deployments error", func(t *testing.T) {
		ec := &mockElicitationsController{}
		provider := &mockCdListProvider{err: errors.New("network error")}

		err := RemoveStack(ctx, provider, ec, "my-project", "mystack", false)
		assert.ErrorContains(t, err, "network error")
		ec.AssertExpectations(t)
	})

	t.Run("no deployments deletes without confirmation", func(t *testing.T) {
		t.Chdir(t.TempDir())
		_, err := stacks.CreateInDirectory(".", stacks.Parameters{Name: "mystack", Provider: client.ProviderAWS, Region: "us-east-1", Recipe: modes.RecipeAffordable})
		assert.NoError(t, err)

		ec := &mockElicitationsController{}

		err = RemoveStack(ctx, noActiveDeployment, ec, "my-project", "mystack", false)
		assert.NoError(t, err)
		ec.AssertExpectations(t)
	})

	t.Run("last deployment is down, deletes without confirmation", func(t *testing.T) {
		t.Chdir(t.TempDir())
		_, err := stacks.CreateInDirectory(".", stacks.Parameters{Name: "mystack", Provider: client.ProviderAWS, Region: "us-east-1", Recipe: modes.RecipeAffordable})
		assert.NoError(t, err)

		ec := &mockElicitationsController{}

		err = RemoveStack(ctx, noActiveDeployment, ec, "my-project", "mystack", false)
		assert.NoError(t, err)
		ec.AssertExpectations(t)
	})

	t.Run("last deployment is up, non-interactive returns error", func(t *testing.T) {
		ec := &mockElicitationsController{}
		ec.On("IsSupported").Return(false)

		err := RemoveStack(ctx, activeDeployment, ec, "my-project", "mystack", false)
		assert.ErrorContains(t, err, "re-run in interactive mode")
		ec.AssertExpectations(t)
	})

	t.Run("last deployment is up, user declines", func(t *testing.T) {
		ec := &mockElicitationsController{}
		ec.On("IsSupported").Return(true)
		ec.On("RequestEnum", ctx, mock.AnythingOfType("string"), "confirm", []string{"yes", "no"}).Return("no", nil)

		err := RemoveStack(ctx, activeDeployment, ec, "my-project", "mystack", false)
		assert.ErrorContains(t, err, "cancelled")
		ec.AssertExpectations(t)
	})

	t.Run("last deployment is up, user confirms", func(t *testing.T) {
		t.Chdir(t.TempDir())
		_, err := stacks.CreateInDirectory(".", stacks.Parameters{Name: "mystack", Provider: client.ProviderAWS, Region: "us-east-1", Recipe: modes.RecipeAffordable})
		assert.NoError(t, err)

		ec := &mockElicitationsController{}
		ec.On("IsSupported").Return(true)
		ec.On("RequestEnum", ctx, mock.AnythingOfType("string"), "confirm", []string{"yes", "no"}).Return("yes", nil)

		err = RemoveStack(ctx, activeDeployment, ec, "my-project", "mystack", false)
		assert.NoError(t, err)
		ec.AssertExpectations(t)
	})

	t.Run("force with active deployment skips confirmation and deletes", func(t *testing.T) {
		t.Chdir(t.TempDir())
		_, err := stacks.CreateInDirectory(".", stacks.Parameters{Name: "mystack", Provider: client.ProviderAWS, Region: "us-east-1", Recipe: modes.RecipeAffordable})
		assert.NoError(t, err)

		ec := &mockElicitationsController{}

		err = RemoveStack(ctx, activeDeployment, ec, "my-project", "mystack", true)
		assert.NoError(t, err)
		ec.AssertExpectations(t) // no elicitation calls expected
	})

}
