package cli

import (
	"context"
	"testing"

	"github.com/DefangLabs/defang/src/pkg/cli/client"
	defangv1 "github.com/DefangLabs/defang/src/protos/io/defang/v1"
)

type mockFabricForCommon struct {
	client.FabricClient
	putDeploymentCalled bool
}

func (m *mockFabricForCommon) PutDeployment(_ context.Context, _ *defangv1.PutDeploymentRequest) error {
	m.putDeploymentCalled = true
	return nil
}

func TestPutDeployment(t *testing.T) {
	fabric := &mockFabricForCommon{}
	err := putDeployment(context.Background(), client.MockProvider{}, fabric, putDeploymentParams{
		Action:      defangv1.DeploymentAction_DEPLOYMENT_ACTION_UP,
		ProjectName: "test-project",
	})
	if err != nil {
		t.Fatalf("expected no error, got: %v", err)
	}
	if !fabric.putDeploymentCalled {
		t.Error("expected PutDeployment to be called")
	}
}
