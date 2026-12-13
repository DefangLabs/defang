package client

import (
	"context"

	defangv1 "github.com/DefangLabs/defang/src/protos/io/defang/v1"
)

// LocalDomains is a FabricClient that no longer allocates delegated subdomains
// (<project>.<tenant>.defang.app). Those need a backend that can write the
// Defang-owned defang.app zone, and every provider already gives a service a
// working HTTPS hostname of its own (Cloud Run, Container Apps, Scaleway, and on
// AWS CloudFront in front of the ALB). So no zone is ever delegated: the zone
// is empty, creating the delegation is a no-op, and so is deleting it. A
// service's own `domainname:` is unaffected. All other methods are delegated to
// the embedded FabricClient.
type LocalDomains struct {
	FabricClient
}

// NewLocalDomains wraps inner.
func NewLocalDomains(inner FabricClient) LocalDomains {
	return LocalDomains{FabricClient: inner}
}

// GetDelegateSubdomainZone returns an empty zone: there is no delegated
// subdomain. Providers treat an empty zone as "do not delegate".
func (LocalDomains) GetDelegateSubdomainZone(context.Context, *defangv1.GetDelegateSubdomainZoneRequest) (*defangv1.DelegateSubdomainZoneResponse, error) {
	return &defangv1.DelegateSubdomainZoneResponse{}, nil
}

// CreateDelegateSubdomainZone does nothing: there are no name servers to
// register, because no zone was delegated.
func (LocalDomains) CreateDelegateSubdomainZone(context.Context, *defangv1.DelegateSubdomainZoneRequest) (*defangv1.DelegateSubdomainZoneResponse, error) {
	return &defangv1.DelegateSubdomainZoneResponse{}, nil
}

// DeleteSubdomainZone does nothing: there is no delegated zone to delete.
func (LocalDomains) DeleteSubdomainZone(context.Context, *defangv1.DeleteSubdomainZoneRequest) error {
	return nil
}
