package client

import (
	"context"
	"testing"

	defangv1 "github.com/DefangLabs/defang/src/protos/io/defang/v1"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// delegatingFabric is a backend that would happily allocate defang.app zones;
// it records the calls so the tests can show LocalDomains never makes them.
type delegatingFabric struct {
	MockFabricClient
	calls []string
}

func (f *delegatingFabric) GetDelegateSubdomainZone(context.Context, *defangv1.GetDelegateSubdomainZoneRequest) (*defangv1.DelegateSubdomainZoneResponse, error) {
	f.calls = append(f.calls, "GetDelegateSubdomainZone")
	return &defangv1.DelegateSubdomainZoneResponse{Zone: "proj.tenant.defang.app"}, nil
}

func (f *delegatingFabric) CreateDelegateSubdomainZone(context.Context, *defangv1.DelegateSubdomainZoneRequest) (*defangv1.DelegateSubdomainZoneResponse, error) {
	f.calls = append(f.calls, "CreateDelegateSubdomainZone")
	return &defangv1.DelegateSubdomainZoneResponse{}, nil
}

func (f *delegatingFabric) DeleteSubdomainZone(context.Context, *defangv1.DeleteSubdomainZoneRequest) error {
	f.calls = append(f.calls, "DeleteSubdomainZone")
	return nil
}

func TestLocalDomains(t *testing.T) {
	inner := &delegatingFabric{}
	l := NewLocalDomains(inner)

	t.Run("no zone is delegated", func(t *testing.T) {
		resp, err := l.GetDelegateSubdomainZone(t.Context(), &defangv1.GetDelegateSubdomainZoneRequest{Project: "proj", Stack: "beta"})
		require.NoError(t, err)
		assert.Empty(t, resp.Zone)
	})

	t.Run("creating and deleting the delegation are no-ops", func(t *testing.T) {
		resp, err := l.CreateDelegateSubdomainZone(t.Context(), &defangv1.DelegateSubdomainZoneRequest{
			Project:           "proj",
			NameServerRecords: []string{"ns-1.example.com"},
		})
		require.NoError(t, err)
		assert.NotNil(t, resp)
		assert.Empty(t, resp.Zone)

		require.NoError(t, l.DeleteSubdomainZone(t.Context(), &defangv1.DeleteSubdomainZoneRequest{Project: "proj"}))
	})

	t.Run("the backend is never asked", func(t *testing.T) {
		assert.Empty(t, inner.calls)
	})

	t.Run("other methods still reach the backend", func(t *testing.T) {
		var _ FabricClient = l // the wrapper is a drop-in FabricClient
		assert.Same(t, inner, l.FabricClient)
	})
}
