import { fetchJson, type ApiRequestOptions } from "../client";
import type { AuthMode, AuthUser } from "@/lib/state/slices/auth/types";

export type { AuthMode, AuthUser };

// Mirrors apps/backend/internal/auth/httpapi (see the package doc comment in
// handlers.go for the full route table) and apps/backend/internal/auth/state.go
// (StatePayload). Kept in one file since the whole auth HTTP surface is one
// small package on the backend too.

const AUTH_BASE = "/api/v1/auth";

export type AuthState = {
  mode: AuthMode;
  authenticated: boolean;
  user?: AuthUser;
  org_scopes?: string[];
  sso?: { admin: boolean; mode?: string };
};

export type SsoRoleRule = {
  id?: string;
  group: string;
  role: string;
  unit_id?: string;
};

export type SsoBinding = {
  id: string;
  plugin_id: string;
  provider_id: string;
  issuer: string;
  authorization_endpoint: string;
  canonical_origin: string;
  callback_url: string;
  client_id: string;
  group_claim: string;
  default_role: string;
  admission_domains: string[];
  admission_groups: string[];
  role_rules: SsoRoleRule[];
  required_groups: string[];
  required_groups_sha256: string;
  trust_unverified_email: boolean;
  sync_role: boolean;
  org_id: string;
  scope_kind: string;
  package_digest: string;
  revision: number;
  enabled: boolean;
  suspended: boolean;
  config_sha256: string;
  approved_digest: string;
  coverage_sha256: string;
  coverage_approved: boolean;
  status: "draft" | "inactive" | "ready_for_cutover" | "active" | "suspended" | string;
  recovery_ready: boolean;
  pending_write: boolean;
};

export type SsoControlLink = {
  id: string;
  binding_id: string;
  user_id: string;
  link_generation: number;
  mapped_org_admin: boolean;
  managed_grants: number;
};

export type SsoAccountStatus = {
  available: boolean;
  eligible: boolean;
  connected: boolean;
  cancellable: boolean;
  binding_id?: string;
  provider_id?: string;
  connect_path?: string;
  cancel_path?: string;
  cancel_attempt_id?: string;
  status: "unavailable" | "ineligible" | "eligible" | "connected" | string;
};

export type SsoPolicyPayload = {
  revision: number;
  password: string;
  enabled: boolean;
  admission_domains: string[];
  admission_groups: string[];
  role_rules: SsoRoleRule[];
};

export type SsoDraftPayload = {
  password: string;
  plugin_id: string;
  provider_id: string;
  issuer: string;
  authorization_endpoint: string;
  client_id: string;
  group_claim: string;
  client_secret_ref: string;
  scope_kind: string;
  org_id: string;
  admission_domains: string[];
  admission_groups: string[];
  role_rules: SsoRoleRule[];
};

export type AuthSession = {
  id: string;
  created_at: string;
  last_seen_at: string;
  user_agent: string;
  ip: string;
  hostname: string;
  hostname_resolved_at: string | null;
  current: boolean;
};

export type ApiTokenKind = "personal_access" | "external_agent";
export type ExternalAgentAccess = "read" | "create" | "create_and_start" | "manage";
export type ExternalAgentTokenStatus = "active" | "expired" | "workspace_unavailable";
export type ExternalAgentManagementGrant =
  | "tasks"
  | "sessions"
  | "workspaces"
  | "agent_profiles"
  | "configure_execution"
  | "delete";
export type ExternalAgentWorkspaceScope =
  | { mode: "selected"; workspace_ids: string[] }
  | { mode: "all_accessible" };

type LegacyExternalAgentAccess = Exclude<ExternalAgentAccess, "manage">;
export type NonEmptyExternalAgentManagementGrants = [
  ExternalAgentManagementGrant,
  ...ExternalAgentManagementGrant[],
];

type ExternalAgentTokenRequestLifetime = {
  name: string;
  ttl_hours?: number;
};

export type MintExternalAgentTokenRequest = ExternalAgentTokenRequestLifetime &
  (
    | { workspace_id: string; access: LegacyExternalAgentAccess }
    | {
        workspace_scope: ExternalAgentWorkspaceScope;
        access: LegacyExternalAgentAccess;
        management_grants?: never;
      }
    | {
        workspace_scope: ExternalAgentWorkspaceScope;
        access: "manage";
        management_grants: NonEmptyExternalAgentManagementGrants;
      }
  );

export type ApiToken = {
  id: string;
  user_id: string;
  name: string;
  kind?: ApiTokenKind;
  created_at: string;
  last_used_at?: string | null;
  expires_at?: string | null;
  workspace_id?: string;
  workspace_name?: string;
  workspace_scope?: ExternalAgentWorkspaceScope;
  workspace_names?: string[];
  unavailable_workspace_count?: number;
  access?: ExternalAgentAccess;
  management_grants?: ExternalAgentManagementGrant[];
  can_manage?: boolean;
  status?: ExternalAgentTokenStatus;
};

export type Invite = {
  id: string;
  email?: string;
  role: string;
  created_by: string;
  expires_at: string;
  accepted_at?: string | null;
};

export type InvitePreview = {
  email?: string;
  role: string;
  expires_at: string;
};

function post<T>(path: string, body?: unknown, options?: ApiRequestOptions): Promise<T> {
  return fetchJson<T>(`${AUTH_BASE}${path}`, {
    ...options,
    init: {
      method: "POST",
      ...(body !== undefined ? { body: JSON.stringify(body) } : {}),
      ...(options?.init ?? {}),
    },
  });
}

function patch<T>(path: string, body: unknown, options?: ApiRequestOptions): Promise<T> {
  return fetchJson<T>(`${AUTH_BASE}${path}`, {
    ...options,
    init: { method: "PATCH", body: JSON.stringify(body), ...(options?.init ?? {}) },
  });
}

function del<T>(path: string, options?: ApiRequestOptions): Promise<T> {
  return fetchJson<T>(`${AUTH_BASE}${path}`, {
    ...options,
    init: { method: "DELETE", ...(options?.init ?? {}) },
  });
}

// --- session lifecycle ---

export function fetchAuthState(options?: ApiRequestOptions): Promise<AuthState> {
  return fetchJson<AuthState>(`${AUTH_BASE}/me`, options);
}

export function setup(
  body: { email: string; password: string; display_name: string },
  options?: ApiRequestOptions,
): Promise<{ user: AuthUser }> {
  return post("/setup", body, options);
}

export function login(
  body: { email: string; password: string },
  options?: ApiRequestOptions,
): Promise<{ user: AuthUser }> {
  return post("/login", body, options);
}

export function logout(options?: ApiRequestOptions): Promise<void> {
  return post("/logout", undefined, options);
}

export function changePassword(
  body: { current_password: string; new_password: string },
  options?: ApiRequestOptions,
): Promise<void> {
  return patch("/password", body, options);
}

// --- sessions ---

export function listSessions(options?: ApiRequestOptions): Promise<{ sessions: AuthSession[] }> {
  return fetchJson<{ sessions: AuthSession[] }>(`${AUTH_BASE}/sessions`, options);
}

export function revokeSession(id: string, options?: ApiRequestOptions): Promise<void> {
  return del(`/sessions/${id}`, options);
}

// --- personal access tokens ---

export function listTokens(options?: ApiRequestOptions): Promise<{ tokens: ApiToken[] }> {
  return fetchJson<{ tokens: ApiToken[] }>(`${AUTH_BASE}/tokens`, options);
}

export function mintToken(
  body: { name: string; ttl_hours?: number },
  options?: ApiRequestOptions,
): Promise<{ token: string; record: ApiToken }> {
  return post("/tokens", body, options);
}

export function mintExternalAgentToken(
  body: MintExternalAgentTokenRequest,
  options?: ApiRequestOptions,
): Promise<{ token: string; record: ApiToken }> {
  return post("/external-agent-tokens", body, options);
}

export function revokeToken(id: string, options?: ApiRequestOptions): Promise<void> {
  return del(`/tokens/${id}`, options);
}

// --- invites ---

export function listInvites(options?: ApiRequestOptions): Promise<{ invites: Invite[] }> {
  return fetchJson<{ invites: Invite[] }>(`${AUTH_BASE}/invites`, options);
}

export function createInvite(
  body: { email?: string; role: string; ttl_hours?: number },
  options?: ApiRequestOptions,
): Promise<{ invite: Invite; url: string }> {
  return post("/invites", body, options);
}

export function deleteInvite(id: string, options?: ApiRequestOptions): Promise<void> {
  return del(`/invites/${id}`, options);
}

export function previewInvite(token: string, options?: ApiRequestOptions): Promise<InvitePreview> {
  return fetchJson<InvitePreview>(
    `${AUTH_BASE}/invites/preview?token=${encodeURIComponent(token)}`,
    options,
  );
}

export function acceptInvite(
  body: { token: string; email: string; password: string; display_name: string },
  options?: ApiRequestOptions,
): Promise<{ user: AuthUser }> {
  return post("/invites/accept", body, options);
}

// --- admin user management ---

export function listUsers(options?: ApiRequestOptions): Promise<{ users: AuthUser[] }> {
  return fetchJson<{ users: AuthUser[] }>("/api/v1/users", options);
}

export function createUser(
  body: { email: string; password: string; display_name: string; role: string },
  options?: ApiRequestOptions,
): Promise<{ user: AuthUser }> {
  return fetchJson<{ user: AuthUser }>("/api/v1/users", {
    ...options,
    init: { method: "POST", body: JSON.stringify(body), ...(options?.init ?? {}) },
  });
}

export function updateUser(
  id: string,
  body: { role?: string; status?: string },
  options?: ApiRequestOptions,
): Promise<{ user: AuthUser }> {
  return fetchJson<{ user: AuthUser }>(`/api/v1/users/${id}`, {
    ...options,
    init: { method: "PATCH", body: JSON.stringify(body), ...(options?.init ?? {}) },
  });
}

// --- single sign-on controls and member connection ---

const SSO_BASE = "/api/v1/sso";

function ssoAction<T>(
  method: "POST" | "PUT",
  path: string,
  body: unknown,
  options?: ApiRequestOptions,
): Promise<T> {
  return fetchJson<T>(`${SSO_BASE}${path}`, {
    ...options,
    init: { method, body: JSON.stringify(body), ...(options?.init ?? {}) },
  });
}

export function listSsoBindings(
  options?: ApiRequestOptions,
): Promise<{ bindings: SsoBinding[] | null }> {
  return fetchJson<{ bindings: SsoBinding[] | null }>(`${SSO_BASE}/admin/bindings`, options);
}

export function createSsoDraft(
  body: SsoDraftPayload,
  options?: ApiRequestOptions,
): Promise<{ binding: SsoBinding }> {
  return ssoAction("POST", "/admin/bindings", body, options);
}

export function updateSsoPolicy(
  bindingId: string,
  body: SsoPolicyPayload,
  options?: ApiRequestOptions,
): Promise<{ binding: SsoBinding }> {
  return ssoAction("PUT", `/admin/bindings/${encodeURIComponent(bindingId)}/policy`, body, options);
}

export function reapproveSsoBinding(
  bindingId: string,
  body: {
    revision: number;
    password: string;
    coverage_sha256: string;
    coverage_confirmed: boolean;
  },
  options?: ApiRequestOptions,
): Promise<{ binding: SsoBinding }> {
  return ssoAction(
    "POST",
    `/admin/bindings/${encodeURIComponent(bindingId)}/reapprove`,
    body,
    options,
  );
}

export function checkSsoRecovery(
  bindingId: string,
  password: string,
  options?: ApiRequestOptions,
): Promise<{ ready: boolean; scope_kind: string; org_id?: string }> {
  return ssoAction(
    "POST",
    `/admin/bindings/${encodeURIComponent(bindingId)}/recovery-check`,
    {
      password,
    },
    options,
  );
}

export function listSsoLinks(
  bindingId: string,
  options?: ApiRequestOptions,
): Promise<{ links: SsoControlLink[] | null }> {
  return fetchJson<{ links: SsoControlLink[] | null }>(
    `${SSO_BASE}/admin/bindings/${encodeURIComponent(bindingId)}/links`,
    options,
  );
}

export function revokeSsoLink(
  bindingId: string,
  linkId: string,
  password: string,
  options?: ApiRequestOptions,
): Promise<{ link: SsoControlLink }> {
  return ssoAction(
    "POST",
    `/admin/bindings/${encodeURIComponent(bindingId)}/links/${encodeURIComponent(linkId)}/revoke`,
    { password },
    options,
  );
}

export function clearSsoLinkGrants(
  bindingId: string,
  linkId: string,
  password: string,
  options?: ApiRequestOptions,
): Promise<{ link: SsoControlLink }> {
  return ssoAction(
    "POST",
    `/admin/bindings/${encodeURIComponent(bindingId)}/links/${encodeURIComponent(linkId)}/clear-grants`,
    { password },
    options,
  );
}

export function retireSsoBinding(
  bindingId: string,
  revision: number,
  password: string,
  options?: ApiRequestOptions,
): Promise<{ binding: SsoBinding }> {
  return ssoAction(
    "POST",
    `/admin/bindings/${encodeURIComponent(bindingId)}/retire`,
    {
      revision,
      password,
    },
    options,
  );
}

export function recoverSsoBindingWrite(
  bindingId: string,
  revision: number,
  password: string,
  options?: ApiRequestOptions,
): Promise<{ binding: SsoBinding }> {
  return ssoAction(
    "POST",
    `/admin/bindings/${encodeURIComponent(bindingId)}/recover-write`,
    {
      revision,
      password,
    },
    options,
  );
}

export function fetchSsoAccountStatus(options?: ApiRequestOptions): Promise<SsoAccountStatus> {
  return fetchJson<SsoAccountStatus>(`${SSO_BASE}/account`, options);
}

export async function cancelSsoConnection(
  path: string,
  attemptId: string,
  options?: ApiRequestOptions,
): Promise<{ cancelled: boolean; intent?: string }> {
  return fetchJson<{ cancelled: boolean; intent?: string }>(path, {
    ...options,
    init: {
      method: "POST",
      body: JSON.stringify({ attempt_id: attemptId }),
      ...(options?.init ?? {}),
    },
  });
}
