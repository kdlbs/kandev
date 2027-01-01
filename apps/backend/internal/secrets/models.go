package secrets

import (
	"encoding/json"
	"time"
)

// SecretScope identifies the ownership boundary for a secret.
type SecretScope string

const (
	// ScopeGlobal is visible to the current user in every workspace. When
	// authentication is disabled it is install-global.
	ScopeGlobal SecretScope = "global"
	// ScopeWorkspace is visible only inside its owning workspace.
	ScopeWorkspace SecretScope = "workspace"
)

// SecretOwnerKind identifies account, workspace, or organization ownership.
// Personal secrets retain their historical per-account behavior.
type SecretOwnerKind string

const (
	// OwnerKindUser is a personal secret managed by its creating account.
	OwnerKindUser SecretOwnerKind = "user"
	// OwnerKindOrg is centrally managed by the authenticated organization.
	OwnerKindOrg SecretOwnerKind = "org"
	// OwnerKindWorkspace is a Shared secret managed by the workspace manager.
	OwnerKindWorkspace SecretOwnerKind = "workspace"
)

// SharedSecretUsePolicy decides which workspace roles may use a workspace-owned
// secret at runtime. It never grants management authority.
type SharedSecretUsePolicy string

const (
	// UsePolicyOwner allows only the current workspace owner to use the secret.
	UsePolicyOwner SharedSecretUsePolicy = "owner"
	// UsePolicyCollaborators allows the owner, maintainers and collaborators
	// to use the secret. Viewers are never eligible.
	UsePolicyCollaborators SharedSecretUsePolicy = "collaborators"
)

// normalizeOwnerKind maps an empty stored owner kind to the personal default.
func normalizeOwnerKind(kind SecretOwnerKind) SecretOwnerKind {
	if kind == "" {
		return OwnerKindUser
	}
	return kind
}

// normalizeUsePolicy maps an empty stored policy to the owner-only default.
func normalizeUsePolicy(policy SharedSecretUsePolicy) SharedSecretUsePolicy {
	if policy == "" {
		return UsePolicyOwner
	}
	return policy
}

// SecretListOptions controls a metadata-only secret listing.
type SecretListOptions struct {
	OwnerKind     SecretOwnerKind
	IncludeOrg    bool
	Scope         SecretScope
	WorkspaceID   string
	IncludeGlobal bool
}

// Secret represents stored secret metadata (without the value).
type Secret struct {
	TeamManaged         bool                  `json:"team_managed" db:"team_managed"`
	OrgID               string                `json:"-" db:"org_id"`
	AccessPolicy        OrgSecretAccessPolicy `json:"access_policy,omitempty" db:"access_policy"`
	AllowedWorkspaceIDs []string              `json:"allowed_workspace_ids,omitempty" db:"-"`
	ID                  string                `json:"id" db:"id"`
	OwnerUserID         string                `json:"-" db:"-"`
	Name                string                `json:"name" db:"name"`
	Scope               SecretScope           `json:"scope" db:"scope"`
	OwnerKind           SecretOwnerKind       `json:"owner_kind" db:"owner_kind"`
	UsePolicy           SharedSecretUsePolicy `json:"use_policy" db:"use_policy"`
	WorkspaceID         string                `json:"workspace_id,omitempty" db:"workspace_id"`
	CreatedAt           time.Time             `json:"created_at" db:"created_at"`
	UpdatedAt           time.Time             `json:"updated_at" db:"updated_at"`
}

// SecretWithValue is used for create/update operations.
type SecretWithValue struct {
	Secret
	Value string `json:"value,omitempty"`
}

// SecretListItem is returned by list endpoints — never contains the value.
type SecretListItem struct {
	TeamManaged         bool                  `json:"team_managed" db:"team_managed"`
	OrgID               string                `json:"-" db:"org_id"`
	AccessPolicy        OrgSecretAccessPolicy `json:"access_policy,omitempty" db:"access_policy"`
	AllowedWorkspaceIDs []string              `json:"allowed_workspace_ids,omitempty" db:"-"`
	ID                  string                `json:"id" db:"id"`
	Name                string                `json:"name" db:"name"`
	Scope               SecretScope           `json:"scope" db:"scope"`
	OwnerKind           SecretOwnerKind       `json:"owner_kind" db:"owner_kind"`
	UsePolicy           SharedSecretUsePolicy `json:"use_policy" db:"use_policy"`
	WorkspaceID         string                `json:"workspace_id,omitempty" db:"workspace_id"`
	HasValue            bool                  `json:"has_value" db:"has_value"`
	CanManage           bool                  `json:"can_manage"`
	CreatedAt           time.Time             `json:"created_at" db:"created_at"`
	UpdatedAt           time.Time             `json:"updated_at" db:"updated_at"`
}

// CreateSecretRequest is the request body for creating a secret.
type CreateSecretRequest struct {
	TeamManaged         bool                  `json:"team_managed"`
	AccessPolicy        OrgSecretAccessPolicy `json:"access_policy,omitempty" db:"access_policy"`
	AllowedWorkspaceIDs []string              `json:"allowed_workspace_ids,omitempty" db:"-"`
	Name                string                `json:"name"`
	Value               string                `json:"value"`
	Scope               SecretScope           `json:"scope,omitempty"`
	OwnerKind           SecretOwnerKind       `json:"owner_kind,omitempty"`
	UsePolicy           SharedSecretUsePolicy `json:"use_policy,omitempty"`
	WorkspaceID         string                `json:"workspace_id,omitempty"`
}

// UpdateSecretRequest is the request body for updating a secret. UsePolicy is
// valid only for a workspace-owned secret.
type UpdateSecretRequest struct {
	AccessPolicy        *OrgSecretAccessPolicy `json:"access_policy,omitempty"`
	AllowedWorkspaceIDs *[]string              `json:"allowed_workspace_ids,omitempty"`
	Name                *string                `json:"name,omitempty"`
	Value               *string                `json:"value,omitempty"`
	UsePolicy           *SharedSecretUsePolicy `json:"use_policy,omitempty"`
}

// SharedSecretUse records one release of a workspace- or org-owned value into a
// task environment. It never contains the value.
type SharedSecretUse struct {
	OrgID           string          `json:"-" db:"org_id"`
	OwnerKind       SecretOwnerKind `json:"owner_kind" db:"owner_kind"`
	ID              string          `json:"id" db:"id"`
	SecretID        string          `json:"secret_id" db:"secret_id"`
	WorkspaceID     string          `json:"workspace_id" db:"workspace_id"`
	TaskID          string          `json:"task_id" db:"task_id"`
	SessionID       string          `json:"session_id" db:"session_id"`
	AutomationRunID string          `json:"automation_run_id,omitempty" db:"automation_run_id"`
	ActorUserID     string          `json:"actor_user_id" db:"actor_user_id"`
	ActorName       string          `json:"actor_name,omitempty" db:"-"`
	EnvKey          string          `json:"env_key" db:"env_key"`
	GrantAuthorized bool            `json:"grant_authorized,omitempty" db:"grant_authorized"`
	TaskTitle       string          `json:"task_title,omitempty" db:"-"`
	UsedAt          time.Time       `json:"used_at" db:"used_at"`
}

// LLMProxySecretHandle is an admin-bound workspace credential reference. The
// metadata is listable to eligible members; the value never leaves backend
// egress through an ordinary secret API.
type LLMProxySecretHandle struct {
	ID          string    `json:"id" db:"id"`
	WorkspaceID string    `json:"workspace_id" db:"workspace_id"`
	Name        string    `json:"name" db:"name"`
	RouteID     string    `json:"route_id" db:"route_id"`
	AuthKind    string    `json:"auth_kind" db:"auth_kind"`
	CreatedBy   string    `json:"created_by,omitempty" db:"created_by_user_id"`
	CreatedAt   time.Time `json:"created_at" db:"created_at"`
	UpdatedAt   time.Time `json:"updated_at" db:"updated_at"`
}

// CreateLLMProxySecretHandleRequest is the create/bind payload. The route and
// auth kind are server-validated against the closed registry.
type CreateLLMProxySecretHandleRequest struct {
	Name     string `json:"name"`
	Value    string `json:"value"`
	RouteID  string `json:"route_id"`
	AuthKind string `json:"auth_kind,omitempty"`
}

// RevealSecretResponse is returned by the reveal endpoint.
type RevealSecretResponse struct {
	Value string `json:"value"`
}

// CopySecretRequest is the request body for copy/move operations. Name uses
// presence semantics: a JSON-omitted name means "use the source secret's
// name"; an explicit null, empty, or whitespace-only name is a validation
// error.
type CopySecretRequest struct {
	Scope       SecretScope `json:"target_scope"`
	WorkspaceID string      `json:"target_workspace_id"`
	Name        *string     `json:"name,omitempty"`

	nameSet  bool
	nameNull bool
}

// UnmarshalJSON implements presence-aware decoding so handlers can distinguish
// an omitted name (default to the source name) from an explicit null (a
// validation error). Go's standard decoding collapses both to a nil pointer,
// so this is the only way to honor the contract. Every field, including the
// presence markers, is reset on each decode so a reused request struct cannot
// leak state between messages.
func (r *CopySecretRequest) UnmarshalJSON(data []byte) error {
	// Reset every field (including the presence markers) BEFORE parsing so a
	// failed decode can never leave stale state from an earlier message, and
	// assign the receiver only after EVERY sub-decode succeeds so a semantic
	// failure (e.g. `name: 123`) cannot leave a partially populated receiver.
	r.Scope = ""
	r.WorkspaceID = ""
	r.Name = nil
	r.nameSet = false
	r.nameNull = false
	var aux struct {
		Scope       SecretScope     `json:"target_scope"`
		WorkspaceID string          `json:"target_workspace_id"`
		Name        json.RawMessage `json:"name"`
	}
	if err := json.Unmarshal(data, &aux); err != nil {
		return err
	}
	var name *string
	nameSet := len(aux.Name) > 0
	nameNull := false
	if nameSet {
		if string(aux.Name) == "null" {
			nameNull = true
		} else {
			var value string
			if err := json.Unmarshal(aux.Name, &value); err != nil {
				return err
			}
			name = &value
		}
	}
	r.Scope = aux.Scope
	r.WorkspaceID = aux.WorkspaceID
	r.Name = name
	r.nameSet = nameSet
	r.nameNull = nameNull
	return nil
}
