package client

import (
	"context"
	"errors"
	"testing"

	defangv1 "github.com/DefangLabs/defang/src/protos/io/defang/v1"
)

func TestLocalFabric(t *testing.T) {
	var f FabricClient = LocalFabric{}
	ctx := context.Background()

	t.Setenv("DEFANG_CD_IMAGE", "")
	resp, err := f.CanIUse(ctx, nil)
	if err != nil || resp.CdImage != "" {
		t.Errorf("CanIUse() = %v, %v; want empty image without a provider", resp, err)
	}
	for provider, want := range map[defangv1.Provider]string{
		defangv1.Provider_AWS:          "public.ecr.aws/defang-io/cd:" + CdVersion + "-aws",
		defangv1.Provider_GCP:          "us-central1-docker.pkg.dev/defang-io/public/cd:" + CdVersion + "-gcp",
		defangv1.Provider_AZURE:        "defang.azurecr.io/cd:" + CdVersion + "-azure",
		defangv1.Provider_SCALEWAY:     "rg.fr-par.scw.cloud/defang/cd:" + CdVersion + "-scaleway",
		defangv1.Provider_DIGITALOCEAN: "", // no pulumi-defang CD image: DEFANG_CD_IMAGE is required
	} {
		if resp, err := f.CanIUse(ctx, &defangv1.CanIUseRequest{Provider: provider}); err != nil || resp.CdImage != want {
			t.Errorf("CanIUse(%v) = %v, %v; want image %q", provider, resp, err, want)
		}
	}
	t.Setenv("DEFANG_CD_IMAGE", "example.com/cd:test")
	if resp, _ := f.CanIUse(ctx, nil); resp.CdImage != "example.com/cd:test" {
		t.Errorf("CanIUse() image = %q; want DEFANG_CD_IMAGE", resp.CdImage)
	}
	if _, err := f.GetDelegateSubdomainZone(ctx, nil); !errors.Is(err, ErrLocalFabric) {
		t.Errorf("GetDelegateSubdomainZone() error = %v; want ErrLocalFabric", err)
	}
	if err := f.PutDeployment(ctx, nil); err != nil {
		t.Errorf("PutDeployment() error = %v; want nil", err)
	}
	if f.GetTenantName() != "" {
		t.Errorf("GetTenantName() = %q; want empty", f.GetTenantName())
	}
}
