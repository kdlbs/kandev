package backendapp

import (
	"github.com/kandev/kandev/internal/auth"
	authhttpapi "github.com/kandev/kandev/internal/auth/httpapi"
	authstore "github.com/kandev/kandev/internal/auth/store"
	"github.com/kandev/kandev/internal/org"
	"github.com/kandev/kandev/internal/plugins"
	"github.com/kandev/kandev/internal/plugins/pkgtar"
	pluginstore "github.com/kandev/kandev/internal/plugins/store"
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
		result = append(result, ssoDeclarationsForRecord(record)...)
	}
	return result
}

func ssoDeclarationsForRecord(record *pluginstore.Record) []authhttpapi.SSODeclaration {
	if record.Status != plugins.StatusActive || !record.Capabilities.Auth ||
		record.PackageSHA256 == "" || record.AgentToolPolicyVersion == "" {
		return nil
	}
	verified, err := pkgtar.VerifyResident(record.InstallPath, record.ChecksumsSHA256)
	if err != nil || verified.ID != record.ID || verified.Version != record.Version {
		return nil
	}
	providers := verified.AuthAdapterProviders()
	result := make([]authhttpapi.SSODeclaration, 0, len(providers))
	for _, provider := range providers {
		result = append(result, authhttpapi.SSODeclaration{
			SSOProviderKey: authstore.SSOProviderKey{PluginID: record.ID, ProviderID: provider.ID},
			Label:          provider.DisplayName, Revision: record.AgentToolPolicyVersion,
		})
	}
	return result
}
