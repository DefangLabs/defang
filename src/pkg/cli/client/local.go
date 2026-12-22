package client

import (
	"context"
	"errors"
	"os"

	"github.com/DefangLabs/defang/src/pkg/types"
	defangv1 "github.com/DefangLabs/defang/src/protos/io/defang/v1"
	"github.com/DefangLabs/defang/src/protos/io/defang/v1/defangv1connect"
)

// ErrLocalFabric is returned by LocalFabric for calls that need a Defang-hosted backend.
var ErrLocalFabric = errors.New("not available without a Defang account")

// LocalFabric is a FabricClient that never touches the network. It is used when
// there is no stored login, so that tools can work against the user's own cloud
// account only. Backend-only calls fail with ErrLocalFabric; those that only
// record state (PutDeployment, Track) are no-ops. Recipes are expected to be
// served locally by wrapping it with NewLocalRecipes.
type LocalFabric struct{}

var _ FabricClient = LocalFabric{}

func (LocalFabric) AgreeToS(context.Context) error { return nil }

// CanIUse only knows the CD image from DEFANG_CD_IMAGE; there is no backend to ask for the latest one.
func (LocalFabric) CanIUse(context.Context, *defangv1.CanIUseRequest) (*defangv1.CanIUseResponse, error) {
	return &defangv1.CanIUseResponse{CdImage: os.Getenv("DEFANG_CD_IMAGE")}, nil
}

func (LocalFabric) CheckLoginAndToS(context.Context) error { return nil }

func (LocalFabric) CreateDelegateSubdomainZone(context.Context, *defangv1.DelegateSubdomainZoneRequest) (*defangv1.DelegateSubdomainZoneResponse, error) {
	return nil, ErrLocalFabric
}

func (LocalFabric) DeleteSubdomainZone(context.Context, *defangv1.DeleteSubdomainZoneRequest) error {
	return nil
}

func (LocalFabric) Estimate(context.Context, *defangv1.EstimateRequest) (*defangv1.EstimateResponse, error) {
	return nil, ErrLocalFabric
}

func (LocalFabric) GetDelegateSubdomainZone(context.Context, *defangv1.GetDelegateSubdomainZoneRequest) (*defangv1.DelegateSubdomainZoneResponse, error) {
	return nil, ErrLocalFabric
}

func (LocalFabric) GetFabricClient() defangv1connect.FabricControllerClient { return nil }

func (LocalFabric) GetRecipe(context.Context, *defangv1.GetRecipeRequest) (*defangv1.GetRecipeResponse, error) {
	return nil, ErrLocalFabric
}

func (LocalFabric) GetRequestedTenant() types.TenantNameOrID { return types.TenantUnset }

func (LocalFabric) GetTenantName() types.TenantLabel { return "" }

func (LocalFabric) ListDeployments(context.Context, *defangv1.ListDeploymentsRequest) (*defangv1.ListDeploymentsResponse, error) {
	return &defangv1.ListDeploymentsResponse{}, nil
}

func (LocalFabric) ListRecipes(context.Context) (*defangv1.ListRecipesResponse, error) {
	return nil, ErrLocalFabric
}

func (LocalFabric) Preview(context.Context, *defangv1.PreviewRequest) (*defangv1.PreviewResponse, error) {
	return nil, ErrLocalFabric
}

func (LocalFabric) PutDeployment(context.Context, *defangv1.PutDeploymentRequest) error { return nil }

func (LocalFabric) PutRecipe(context.Context, *defangv1.PutRecipeRequest) error {
	return ErrLocalFabric
}

func (LocalFabric) RevokeToken(context.Context) error { return nil }

func (LocalFabric) Token(context.Context, *defangv1.TokenRequest) (*defangv1.TokenResponse, error) {
	return nil, ErrLocalFabric
}

func (LocalFabric) Track(string, ...Property) error { return nil }

func (LocalFabric) WhoAmI(context.Context) (*defangv1.WhoAmIResponse, error) {
	return nil, ErrLocalFabric
}
