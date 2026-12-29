package client

import (
	"context"
	"errors"
	"os"

	"github.com/DefangLabs/defang/src/pkg/types"
	defangv1 "github.com/DefangLabs/defang/src/protos/io/defang/v1"
)

// ErrLocalFabric is returned by LocalFabric for calls that need a Defang-hosted backend.
var ErrLocalFabric = errors.New("not available without a Defang account")

// LocalFabric is a FabricClient that never touches the network. It is used when
// there is no stored login, so that tools can work against the user's own cloud
// account only. Backend-only calls fail with ErrLocalFabric; those that only
// record state (PutDeployment, Track) are no-ops. Recipes are expected to be
// served locally by wrapping it with NewLocalRecipes.
type LocalFabric struct {
	// Tenant is the label sent to the CD as DEFANG_ORG; see TenantFromEnv.
	Tenant  types.TenantLabel
	segment segmentTracker
}

// NewLocalFabric returns a LocalFabric for the given tenant label.
func NewLocalFabric(tenant types.TenantLabel) LocalFabric {
	anonID := GetAnonID()
	return LocalFabric{
		Tenant:  tenant,
		segment: newSegmentTracker(anonID, "", types.TenantNameOrID(tenant)),
	}
}

// TenantFromEnv returns the tenant label (DEFANG_ORG) for this run. There is no
// backend to ask any more: DEFANG_ORG overrides it; in GitHub Actions it is the
// GitHub organization or user that owns the repository; otherwise it is empty.
func TenantFromEnv() types.TenantLabel {
	if org := os.Getenv("DEFANG_ORG"); org != "" {
		return types.TenantLabel(org)
	}
	return types.TenantLabel(os.Getenv("GITHUB_REPOSITORY_OWNER"))
}

var _ FabricClient = LocalFabric{}

// CanIUse answers from the CLI itself, there is no backend to ask: the CD image is the one of this CLI
// release (see DefaultCdImage); DEFANG_CD_IMAGE overrides it, and a previously deployed image is pinned
// by the caller from the project's state.
// There are no subscription tiers without a backend, so GPU and scaling are not gated.
func (LocalFabric) CanIUse(_ context.Context, req *defangv1.CanIUseRequest) (*defangv1.CanIUseResponse, error) {
	cdImage := os.Getenv("DEFANG_CD_IMAGE")
	if cdImage == "" {
		cdImage = DefaultCdImage(req.GetProvider())
	}
	return &defangv1.CanIUseResponse{CdImage: cdImage, Gpu: true, AllowScaling: true}, nil
}

// There are no delegated *.defang.app subdomains: they needed a backend that can write the Defang-owned
// defang.app zone. The zone is empty, which providers treat as "do not delegate", so creating the
// delegation is a no-op, and so is deleting it. A service's own `domainname:` is unaffected.
func (LocalFabric) CreateDelegateSubdomainZone(context.Context, *defangv1.DelegateSubdomainZoneRequest) (*defangv1.DelegateSubdomainZoneResponse, error) {
	return &defangv1.DelegateSubdomainZoneResponse{}, nil
}

func (LocalFabric) DeleteSubdomainZone(context.Context, *defangv1.DeleteSubdomainZoneRequest) error {
	return nil
}

func (LocalFabric) Estimate(context.Context, *defangv1.EstimateRequest) (*defangv1.EstimateResponse, error) {
	return nil, ErrLocalFabric
}

func (LocalFabric) GetDelegateSubdomainZone(context.Context, *defangv1.GetDelegateSubdomainZoneRequest) (*defangv1.DelegateSubdomainZoneResponse, error) {
	return &defangv1.DelegateSubdomainZoneResponse{}, nil
}

func (LocalFabric) GetRecipe(context.Context, *defangv1.GetRecipeRequest) (*defangv1.GetRecipeResponse, error) {
	return nil, ErrLocalFabric
}

func (l LocalFabric) GetTenantName() types.TenantLabel { return l.Tenant }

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

func (l LocalFabric) Track(event string, props ...Property) error {
	return l.segment.Track(event, props...)
}
