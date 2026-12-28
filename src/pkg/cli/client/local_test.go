package client

import (
	"context"
	"testing"
)

func TestLocalFabric(t *testing.T) {
	var f FabricClient = LocalFabric{}
	ctx := context.Background()

	t.Setenv("DEFANG_CD_IMAGE", "")
	resp, err := f.CanIUse(ctx, nil)
	if err != nil || resp.CdImage != "" {
		t.Errorf("CanIUse() = %v, %v; want empty image", resp, err)
	}
	t.Setenv("DEFANG_CD_IMAGE", "example.com/cd:test")
	if resp, _ := f.CanIUse(ctx, nil); resp.CdImage != "example.com/cd:test" {
		t.Errorf("CanIUse() image = %q; want DEFANG_CD_IMAGE", resp.CdImage)
	}
	// No delegated subdomains: an empty zone means "do not delegate", and nothing is created or deleted.
	if zone, err := f.GetDelegateSubdomainZone(ctx, nil); err != nil || zone.GetZone() != "" {
		t.Errorf("GetDelegateSubdomainZone() = %v, %v; want an empty zone", zone, err)
	}
	if _, err := f.CreateDelegateSubdomainZone(ctx, nil); err != nil {
		t.Errorf("CreateDelegateSubdomainZone() error = %v; want nil", err)
	}
	if err := f.DeleteSubdomainZone(ctx, nil); err != nil {
		t.Errorf("DeleteSubdomainZone() error = %v; want nil", err)
	}
	if err := f.PutDeployment(ctx, nil); err != nil {
		t.Errorf("PutDeployment() error = %v; want nil", err)
	}
	if f.GetTenantName() != "" {
		t.Errorf("GetTenantName() = %q; want empty", f.GetTenantName())
	}
}
