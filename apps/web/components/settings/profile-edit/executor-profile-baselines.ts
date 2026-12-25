import type { NetworkPolicyRule } from "@/lib/api/domains/settings-api";
import type { ExecutorProfile, ExecutorType, ProfileEnvVar } from "@/lib/types/http";
import type { GitIdentityMode, GitIdentityState } from "./remote-credentials-card";

const SPRITES_TOKEN_KEY = "SPRITES_API_TOKEN";

/** The exact executor-profile agent authentication wire values. */
export type AgentAuthMode = "managed" | "executor";

export const AUTH_MODE_CONFIG_KEY = "auth_mode";

export type AuthModeState = {
  mode: AgentAuthMode | null;
  invalid: boolean;
};

/**
 * Reads an explicit agent auth mode and keeps a present malformed value
 * distinct from an omitted key. The backend rejects the malformed value at
 * launch, so the editor must not present it as automatic.
 */
export function parseAuthModeState(config?: Record<string, string>): AuthModeState {
  const raw = config?.[AUTH_MODE_CONFIG_KEY];
  if (raw === "managed" || raw === "executor") return { mode: raw, invalid: false };
  if (raw === undefined) return { mode: null, invalid: false };
  return { mode: null, invalid: true };
}

/** Reads an exact explicit agent auth mode; malformed values read as automatic. */
export function parseAuthMode(config?: Record<string, string>): AgentAuthMode | null {
  return parseAuthModeState(config).mode;
}

/** Draft sentinel that keeps a stored malformed value distinguishable. */
export type AuthModeDraftValue = AgentAuthMode | "invalid" | null;

export function parseAuthModeDraft(config?: Record<string, string>): AuthModeDraftValue {
  const state = parseAuthModeState(config);
  return state.invalid ? "invalid" : state.mode;
}

/** The explicit choice a newly created profile of this type starts with. */
export function defaultAuthMode(executorType: ExecutorType): AgentAuthMode {
  return executorType === "ssh" ? "executor" : "managed";
}

/**
 * Resolves automatic mode from the profile form. Selected `agent:` credential
 * methods and nonblank `agent:` secret bindings prove managed intent; Git
 * credentials, portable bundles, unrelated environment, and the Sprites
 * service token do not. An absent or malformed selection counts as empty.
 */
export function automaticAuthMode(
  executorType: ExecutorType,
  selectedIds: unknown,
  agentEnvVars: unknown,
): AgentAuthMode {
  return hasManagedAuthIntent(selectedIds, agentEnvVars)
    ? "managed"
    : defaultAuthMode(executorType);
}

export function hasManagedAuthIntent(selectedIds: unknown, agentEnvVars: unknown): boolean {
  const methods = Array.isArray(selectedIds)
    ? selectedIds.filter((value): value is string => typeof value === "string")
    : [];
  if (methods.some(isAgentAuthMethodId)) return true;
  return Object.entries(readSecretBindings(agentEnvVars)).some(
    ([methodId, secretId]) =>
      isAgentAuthMethodId(methodId) && typeof secretId === "string" && secretId.trim() !== "",
  );
}

function isAgentAuthMethodId(value: string): boolean {
  return value.trim().startsWith("agent:");
}

function readSecretBindings(value: unknown): Record<string, unknown> {
  if (!value || typeof value !== "object" || Array.isArray(value)) return {};
  return value as Record<string, unknown>;
}

export function deriveSpritesSecretId(envVars?: ProfileEnvVar[]): string | null {
  const row = envVars?.find((envVar) => envVar.key === SPRITES_TOKEN_KEY && envVar.secret_id);
  return row?.secret_id ?? null;
}

export function parseNetworkPolicyRules(config?: Record<string, string>): NetworkPolicyRule[] {
  return parseJsonSetting(config?.sprites_network_policy_rules, []);
}

// Keep the account in the editor selection for dirty tracking only. Stored
// credential IDs can never opt into sharing the host login.
export const spriteLoginPrefix = "sprites-host:";

export function splitSpriteLogin(ids: string[]) {
  const account = ids.find((id) => id.startsWith(spriteLoginPrefix));
  return {
    login: account?.slice(spriteLoginPrefix.length),
    methods: ids.filter((id) => !id.startsWith(spriteLoginPrefix)),
  };
}

export function parseRemoteCredentials(config?: Record<string, string>): string[] {
  const ids = parseJsonSetting<string[]>(config?.remote_credentials, []);
  const { methods } = splitSpriteLogin(
    Array.isArray(ids) ? ids.filter((id) => typeof id === "string") : [],
  );
  if (config?.sprites_github_login) methods.push(spriteLoginPrefix + config.sprites_github_login);
  return methods;
}

export function parseAgentConfigBundles(config?: Record<string, string>): string[] {
  return parseJsonSetting(config?.agent_config_bundles, []);
}

export function parseRemoteAuthSecrets(
  config?: Record<string, string>,
): Record<string, string | null> {
  return parseJsonSetting(config?.remote_auth_secrets, {});
}

export function getGitIdentityBaseline(
  profile: ExecutorProfile,
  localGitIdentity: GitIdentityState,
): {
  mode: GitIdentityMode;
  userName: string;
  userEmail: string;
} {
  const storedName = profile.config?.git_user_name ?? "";
  const storedEmail = profile.config?.git_user_email ?? "";
  if (storedName.trim() || storedEmail.trim()) {
    return { mode: "override", userName: storedName, userEmail: storedEmail };
  }
  if (localGitIdentity.detected) {
    return {
      mode: "local",
      userName: localGitIdentity.userName,
      userEmail: localGitIdentity.userEmail,
    };
  }
  return { mode: "override", userName: "", userEmail: "" };
}

function parseJsonSetting<T>(raw: string | undefined, fallback: T): T {
  if (!raw) return fallback;
  try {
    return JSON.parse(raw) as T;
  } catch {
    return fallback;
  }
}

export function hasSpriteGitHubToken(rows: { key: string }[]) {
  return rows.some(({ key }) => ["GH_TOKEN", "GITHUB_TOKEN"].includes(key.trim().toUpperCase()));
}
