import { fetchJson, type ApiRequestOptions } from "../client";
import type {
  AuthMode,
  AuthUser,
  LocalLoginMode,
  SsoProvider,
} from "@/lib/state/slices/auth/types";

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
  localLogin?: LocalLoginMode;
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

export type ApiToken = {
  id: string;
  user_id: string;
  name: string;
  created_at: string;
  last_used_at?: string | null;
  expires_at?: string | null;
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

export type LinkedSignInIdentity = {
  id: string;
  plugin_id: string;
  provider_id: string;
  linked_at: string;
};

export type SignInMethods = {
  password_set: boolean;
  identities: LinkedSignInIdentity[];
  offers?: SsoProvider[];
};

export function listSignInMethods(options?: ApiRequestOptions): Promise<SignInMethods> {
  return fetchJson<SignInMethods>(`${AUTH_BASE}/identities`, options);
}

export function connectSignInIdentity(
  pluginId: string,
  providerId: string,
): Promise<{ url: string }> {
  return post("/identities/links", { pluginId, providerId });
}

export function disconnectSignInIdentity(id: string): Promise<void> {
  return del(`/identities/${encodeURIComponent(id)}`);
}

export function setInitialPassword(password: string): Promise<void> {
  return post("/password/initial", { password });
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

export type SsoRole = "admin" | "member" | "guest";
export type SsoPins = { issuer: string; authorization_endpoint: string };
export type SsoProviderPolicy = SsoPins & {
  plugin_id: string;
  provider_id: string;
  display_name: string;
  org_id: string;
  setup_default_org: boolean;
  enabled: boolean;
  default_role: Exclude<SsoRole, "admin"> | "deny";
  allowed_domains: string[] | null;
  role_rules: { group: string; role: SsoRole }[] | null;
  sync_role: boolean;
  trust_unverified_email: boolean;
  revision: number;
  redirect_uri: string;
};

export type LocalLoginSettings = {
  value: LocalLoginMode;
  effective: LocalLoginMode;
  envForced: boolean;
};

const localLoginPath = `${AUTH_BASE}/sso/local-login`;

export function getLocalLoginSettings(signal: AbortSignal): Promise<LocalLoginSettings> {
  return fetchJson<LocalLoginSettings>(localLoginPath, { init: { signal } });
}

export function saveLocalLoginSettings(value: LocalLoginMode): Promise<LocalLoginSettings> {
  return fetchJson<LocalLoginSettings>(localLoginPath, {
    init: { method: "PUT", body: JSON.stringify({ value }) },
  });
}

const ssoProvidersPath = "/sso/providers";
const ssoPolicyPath = (policy: SsoProviderPolicy) =>
  `${ssoProvidersPath}/${encodeURIComponent(policy.plugin_id)}/${encodeURIComponent(policy.provider_id)}`;

export async function listSsoProviders(signal: AbortSignal): Promise<SsoProviderPolicy[]> {
  const { providers } = await fetchJson<{ providers: SsoProviderPolicy[] }>(
    `${AUTH_BASE}${ssoProvidersPath}`,
    { init: { signal } },
  );
  return providers;
}

export function saveSsoProvider(
  policy: SsoProviderPolicy,
  confirmed?: true,
): Promise<SsoProviderPolicy> {
  return fetchJson<SsoProviderPolicy>(`${AUTH_BASE}${ssoPolicyPath(policy)}`, {
    init: { method: "PUT", body: JSON.stringify({ ...policy, confirm_provider_loss: confirmed }) },
  });
}

export function replaceSsoPins(
  policy: SsoProviderPolicy,
  pins: SsoPins,
): Promise<SsoProviderPolicy> {
  return post(`${ssoPolicyPath(policy)}/repin`, {
    ...pins,
    revision: policy.revision,
    confirm_link_removal: true,
  });
}
