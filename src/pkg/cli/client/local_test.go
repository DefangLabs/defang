package client

import (
	"context"
	"errors"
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
