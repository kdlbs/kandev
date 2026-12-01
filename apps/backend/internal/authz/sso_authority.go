package authz

import "github.com/kandev/kandev/internal/auth/authn"

// HasSSOAuthority uses applied authentication and tenancy, never a pending
// settings override. The operator tier does not require an organization role.
func HasSSOAuthority(identity authn.Identity, authEnabled, organizationsEnabled bool) bool {
	if !authEnabled {
		return !organizationsEnabled && identity.Synthetic
	}
	if identity.Synthetic || identity.UserID == "" {
		return false
	}
	if organizationsEnabled {
		return identity.Instance
	}
	return orgRoleScopes[NormalizeOrgRole(string(identity.Role))].Has(ScopeOrgSettingsManage)
}
