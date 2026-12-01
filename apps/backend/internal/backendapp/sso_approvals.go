package backendapp

import (
	"github.com/kandev/kandev/internal/auth"
	authhttpapi "github.com/kandev/kandev/internal/auth/httpapi"
	authstore "github.com/kandev/kandev/internal/auth/store"
	"github.com/kandev/kandev/internal/org"
	"github.com/kandev/kandev/internal/plugins"
)

func registerSSOApprovals(p routeParams) {
	var tenant auth.SSOTenantGuard
	if p.services.Org != nil && p.services.Org.Enabled() {
		tenant = org.ActiveInAuthTransaction
	}
	catalog := func() []authhttpapi.SSODeclaration { return installedSSODeclarations(p.services.Plugins) }
	authhttpapi.RegisterSSOApprovalRoutes(p.router, p.authSvc, catalog, p.ssoOrigin, tenant)
}

func installedSSODeclarations(service *plugins.Service) []authhttpapi.SSODeclaration {
	if service == nil {
		return nil
	}
	var result []authhttpapi.SSODeclaration
	for _, record := range service.List() {
		if record.Status != plugins.StatusActive || record.AgentToolPolicyVersion == "" {
			continue
		}
		for _, provider := range record.AuthAdapterProviders() {
			result = append(result, authhttpapi.SSODeclaration{
				SSOProviderKey: authstore.SSOProviderKey{PluginID: record.ID, ProviderID: provider.ID},
				Label:          provider.DisplayName, Revision: record.AgentToolPolicyVersion,
			})
		}
	}
	return result
}
