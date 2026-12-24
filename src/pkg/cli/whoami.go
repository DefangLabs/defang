package cli

import (
	"context"

	"github.com/DefangLabs/defang/src/pkg/cli/client"
	"github.com/DefangLabs/defang/src/pkg/term"
	"github.com/DefangLabs/defang/src/pkg/types"
)

type ShowAccountData struct {
	Provider client.ProviderID `json:"provider"`
	Region   string            `json:"region"`
	Tenant   types.TenantLabel `json:"tenant,omitempty"`
}

// Whoami shows the cloud account that Defang would deploy to.
func Whoami(ctx context.Context, fabric client.FabricClient, maybeProvider client.Provider) ShowAccountData {
	showData := ShowAccountData{Tenant: fabric.GetTenantName()}
	if maybeProvider != nil {
		if err := maybeProvider.Authenticate(ctx, false); err != nil { // Do not interactively login for whoami
			term.Debug("Unable to authenticate provider:", err)
		}
		if account, err := maybeProvider.AccountInfo(ctx); err == nil {
			showData.Provider = account.Provider
			showData.Region = account.Region
		}
	}
	return showData
}
