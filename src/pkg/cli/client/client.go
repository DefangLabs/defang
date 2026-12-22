package client

import (
	"context"
	"io/fs"

	"github.com/DefangLabs/defang/src/pkg/types"
	defangv1 "github.com/DefangLabs/defang/src/protos/io/defang/v1"
)

type FabricClient interface {
	CanIUse(context.Context, *defangv1.CanIUseRequest) (*defangv1.CanIUseResponse, error)
	CreateDelegateSubdomainZone(context.Context, *defangv1.DelegateSubdomainZoneRequest) (*defangv1.DelegateSubdomainZoneResponse, error)
	DeleteSubdomainZone(context.Context, *defangv1.DeleteSubdomainZoneRequest) error
	Estimate(context.Context, *defangv1.EstimateRequest) (*defangv1.EstimateResponse, error)
	GetDelegateSubdomainZone(context.Context, *defangv1.GetDelegateSubdomainZoneRequest) (*defangv1.DelegateSubdomainZoneResponse, error)
	GetRecipe(context.Context, *defangv1.GetRecipeRequest) (*defangv1.GetRecipeResponse, error)
	GetTenantName() types.TenantLabel
	ListDeployments(context.Context, *defangv1.ListDeploymentsRequest) (*defangv1.ListDeploymentsResponse, error)
	ListRecipes(context.Context) (*defangv1.ListRecipesResponse, error)
	Preview(context.Context, *defangv1.PreviewRequest) (*defangv1.PreviewResponse, error)
	PutDeployment(context.Context, *defangv1.PutDeploymentRequest) error
	PutRecipe(context.Context, *defangv1.PutRecipeRequest) error
	Track(string, ...Property) error
}

type Property struct {
	Name  string
	Value any
}

// ErrNotExist is returned by GetProjectUpdate when the project has not been deployed yet.
var ErrNotExist = fs.ErrNotExist

type ErrNotImplemented string

func (n ErrNotImplemented) Error() string {
	return string(n)
}
