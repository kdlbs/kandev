package auth

import (
	"context"

	"github.com/kandev/kandev/internal/auth/authn"
	"github.com/kandev/kandev/internal/authz"
	usermodels "github.com/kandev/kandev/internal/user/models"
)

// StatePayload is the auth snapshot shared by GET /api/v1/auth/me and the
// boot payload's initialState["auth"]. The frontend auth store slice hydrates
// from exactly this shape.
type StatePayload struct {
	// Mode is "disabled" | "setup" | "enabled".
	Mode string `json:"mode"`
	// Authenticated is true when the request carried a valid session or PAT.
	// Always true in disabled mode (synthetic single-user identity).
	Authenticated bool             `json:"authenticated"`
	User          *usermodels.User `json:"user,omitempty"`
	// OrgScopes lists the caller's organization scopes, from the account role
	// or mapped by single sign-on. It is a UI hint; every route still checks.
	OrgScopes []string `json:"org_scopes,omitempty"`
	// SSOProviders lists the external login buttons the pre-auth login page
	// renders (OIDC/SAML, contributed by auth-capable plugins). Populated by
	// the boot-payload assembler for anonymous visitors on an auth-enabled
	// instance; empty otherwise.
	SSOProviders []SSOProvider `json:"ssoProviders,omitempty"`
	// SSO carries host-computed Single sign-on capabilities. Admin is true
	// only for an independent local operator under the persisted predicate.
	SSO *SSOCapabilities `json:"sso,omitempty"`
}

// SSOProvider is one external login option shown on the login screen. Clicking
// it navigates the browser to InitiateURL (the plugin's login-initiate webhook,
// which 302-redirects to the IdP).
type SSOProvider struct {
	ID          string `json:"id"`
	DisplayName string `json:"displayName"`
	InitiateURL string `json:"initiateUrl"`
}

// StateFor builds the StatePayload for a request identity (nil identity =
// unauthenticated visitor).
func (s *Service) StateFor(ctx context.Context, identity *authn.Identity) StatePayload {
	payload := StatePayload{
		Mode: string(s.Mode()),
	}
	if identity == nil {
		return payload
	}
	payload.Authenticated = true
	payload.OrgScopes = authz.SubjectOrgScopes(authz.SubjectFromIdentity(*identity)).Strings()
	if s.Mode() == ModeEnabled && s.SSOMode() != "" {
		payload.SSO = &SSOCapabilities{
			Admin: s.SSOAdminCapability(ctx, *identity),
			Mode:  string(s.SSOMode()),
		}
	}
	if identity.Synthetic {
		// Disabled mode: report the implicit single user without exposing the
		// placeholder email through the payload.
		payload.User = &usermodels.User{
			ID:     identity.UserID,
			Role:   usermodels.RoleAdmin,
			Status: usermodels.StatusActive,
		}
		return payload
	}
	if user, err := s.users.GetUser(ctx, identity.UserID); err == nil {
		payload.User = user
	}
	return payload
}
