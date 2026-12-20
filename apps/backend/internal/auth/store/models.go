// Package store persists authentication state: login identities (OIDC-ready),
// browser sessions, personal access tokens, and invites. Only SHA-256 digests
// of credentials are stored — never the secrets themselves.
package store

import "time"

// ProviderLocal is the built-in email+password identity provider. Additional
// providers (OIDC issuers) reuse the same table with their issuer URL as the
// provider and the subject claim as Subject.
const ProviderLocal = "local"

const (
	CredentialProvenanceLegacy        = "legacy"
	CredentialProvenanceLocalPassword = "local_password"
	CredentialProvenanceSSO           = "sso"
)

// LoginIdentity links a user to a credential provider.
// json tags drive the API wire shape (these structs are serialized directly
// by the auth handlers); credential digests are marked `json:"-"` so they are
// never sent to clients.
type LoginIdentity struct {
	ID           string    `db:"id" json:"id"`
	UserID       string    `db:"user_id" json:"user_id"`
	Provider     string    `db:"provider" json:"provider"`
	Subject      string    `db:"subject" json:"subject"`
	PasswordHash string    `db:"password_hash" json:"-"`
	CreatedAt    time.Time `db:"created_at" json:"created_at"`
	UpdatedAt    time.Time `db:"updated_at" json:"updated_at"`
}

// Session is a browser session backed by the session cookie (base name
// kandev_session; effective name derived from the request host).
type Session struct {
	ID                   string    `db:"id" json:"id"`
	UserID               string    `db:"user_id" json:"user_id"`
	TokenHash            string    `db:"token_sha256" json:"-"`
	SSOBrowserSHA256     string    `db:"sso_browser_sha256" json:"-"`
	SSOGeneration        int64     `db:"sso_generation" json:"-"`
	CredentialProvenance string    `db:"credential_provenance" json:"-"`
	CreatedAt            time.Time `db:"created_at" json:"created_at"`
	ExpiresAt            time.Time `db:"expires_at" json:"expires_at"`
	LastSeenAt           time.Time `db:"last_seen_at" json:"last_seen_at"`
	UserAgent            string    `db:"user_agent" json:"user_agent"`
	IP                   string    `db:"ip" json:"ip"`
}

// API token kinds. Personal access tokens act as the account everywhere a
// bearer is accepted; external agent tokens are bound to one workspace and
// accepted only by /api/v1/external.
const (
	APITokenKindPersonalAccess = "personal_access"
	APITokenKindExternalAgent  = "external_agent"
)

// External agent token access levels, ordered from least to most privileged.
const (
	ExternalAgentAccessRead           = "read"
	ExternalAgentAccessCreate         = "create"
	ExternalAgentAccessCreateAndStart = "create_and_start"
	ExternalAgentAccessManage         = "manage"
)

const (
	ExternalAgentWorkspaceModeSelected      = "selected"
	ExternalAgentWorkspaceModeAllAccessible = "all_accessible"

	ExternalAgentGrantTasks              = "tasks"
	ExternalAgentGrantSessions           = "sessions"
	ExternalAgentGrantWorkspaces         = "workspaces"
	ExternalAgentGrantAgentProfiles      = "agent_profiles"
	ExternalAgentGrantConfigureExecution = "configure_execution"
	ExternalAgentGrantDelete             = "delete"
)

// ExternalAgentWorkspaceScope is the normalized workspace reach carried by
// an external agent token. Selected IDs are sorted and unique before storage.
type ExternalAgentWorkspaceScope struct {
	Mode         string   `json:"mode"`
	WorkspaceIDs []string `json:"workspace_ids,omitempty"`
}

// ExternalAgentGrant is the permission contract stored beside the
// digest row so older binaries can continue scanning auth_api_tokens.
type ExternalAgentGrant struct {
	WorkspaceScope   ExternalAgentWorkspaceScope `json:"workspace_scope"`
	Access           string                      `json:"access"`
	ManagementGrants []string                    `json:"management_grants"`
	LegacyBinding    bool                        `json:"-"`
}

// External agent token states reported by the account list.
const (
	ExternalAgentStatusActive               = "active"
	ExternalAgentStatusExpired              = "expired"
	ExternalAgentStatusWorkspaceUnavailable = "workspace_unavailable"
)

// APIToken is an opaque bearer credential record. The service projects
// external grant metadata from auth_external_agent_grants.
type APIToken struct {
	ID                        string                       `db:"id" json:"id"`
	UserID                    string                       `db:"user_id" json:"user_id"`
	Name                      string                       `db:"name" json:"name"`
	Prefix                    string                       `db:"prefix" json:"prefix"`
	TokenHash                 string                       `db:"token_sha256" json:"-"`
	CreatedAt                 time.Time                    `db:"created_at" json:"created_at"`
	LastUsedAt                *time.Time                   `db:"last_used_at" json:"last_used_at"`
	ExpiresAt                 *time.Time                   `db:"expires_at" json:"expires_at"`
	WorkspaceID               *string                      `db:"-" json:"workspace_id,omitempty"`
	Access                    *string                      `db:"-" json:"access,omitempty"`
	Kind                      string                       `db:"-" json:"kind"`
	Status                    string                       `db:"-" json:"status,omitempty"`
	WorkspaceName             string                       `db:"-" json:"workspace_name,omitempty"`
	WorkspaceScope            *ExternalAgentWorkspaceScope `db:"-" json:"workspace_scope,omitempty"`
	ManagementGrants          *[]string                    `db:"-" json:"management_grants,omitempty"`
	WorkspaceNames            *[]string                    `db:"-" json:"workspace_names,omitempty"`
	UnavailableWorkspaceCount *int                         `db:"-" json:"unavailable_workspace_count,omitempty"`
	CanManage                 *bool                        `db:"-" json:"can_manage,omitempty"`
}

// Invite is a tokenized invitation URL minted by an admin.
type Invite struct {
	ID        string `db:"id" json:"id"`
	TokenHash string `db:"token_sha256" json:"-"`
	Email     string `db:"email" json:"email"`
	Role      string `db:"role" json:"role"`
	// OrgID is the organization the accepted account will join.
	OrgID     string     `db:"org_id" json:"org_id,omitempty"`
	CreatedBy string     `db:"created_by" json:"created_by"`
	CreatedAt time.Time  `db:"created_at" json:"created_at"`
	ExpiresAt time.Time  `db:"expires_at" json:"expires_at"`
	UsedBy    *string    `db:"used_by" json:"used_by"`
	UsedAt    *time.Time `db:"used_at" json:"used_at"`
}
