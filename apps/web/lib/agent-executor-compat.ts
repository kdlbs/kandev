import type { AgentProfileOption } from "@/lib/state/slices/settings/types";
import type { ExecutorProfile } from "@/lib/types/http";
import type { RemoteAuthSpec } from "@/lib/api/domains/settings-api";
import { createDebugLogger } from "@/lib/debug/log";

const debug = createDebugLogger("executor-compat");

const REMOTE_EXECUTOR_TYPES = new Set([
  "local_docker",
  "remote_docker",
  "sprites",
  "k8s",
  "plugin_remote",
]);
const HOST_AGENT_EXECUTOR_TYPES = new Set(["local", "local_pc", "worktree"]);

/**
 * Host capability probes are authoritative only for executors that launch the
 * agent on this Kandev host. Remote and container executors resolve the agent
 * runtime in their own environment, so a host probe must not hide those
 * profiles from handoff.
 */
export function shouldFilterHandoffByHostHealth(
  executorProfile: Pick<ExecutorProfile, "executor_type"> | null | undefined,
): boolean {
  return Boolean(
    executorProfile && HOST_AGENT_EXECUTOR_TYPES.has(executorProfile.executor_type ?? ""),
  );
}

export function executorRequiresAgentCredentials(executorType?: string | null): boolean {
  if (!executorType) return false;
  return REMOTE_EXECUTOR_TYPES.has(executorType);
}

type DecodedSelection<T> = {
  /** False only for malformed JSON or an unexpected shape, never for an empty value. */
  valid: boolean;
  /** Decoded value, or the empty fallback when absent, blank, or invalid. */
  value: T;
};

function decodeSelection<T>(
  raw: string | undefined,
  empty: T,
  hasShape: (value: unknown) => value is T,
): DecodedSelection<T> {
  if (raw === undefined || raw.trim() === "") return { valid: true, value: empty };
  try {
    const parsed: unknown = JSON.parse(raw);
    return hasShape(parsed) ? { valid: true, value: parsed } : { valid: false, value: empty };
  } catch {
    return { valid: false, value: empty };
  }
}

function isStringArray(value: unknown): value is string[] {
  return Array.isArray(value) && value.every((entry) => typeof entry === "string");
}

function isSecretBindingRecord(value: unknown): value is Record<string, string | null> {
  if (value === null || typeof value !== "object" || Array.isArray(value)) return false;
  return Object.values(value).every((entry) => entry === null || typeof entry === "string");
}

function decodeCredentialMethods(config?: Record<string, string>): DecodedSelection<string[]> {
  return decodeSelection(config?.remote_credentials, [], isStringArray);
}

function decodeSecretBindings(
  config?: Record<string, string>,
): DecodedSelection<Record<string, string | null>> {
  return decodeSelection(config?.remote_auth_secrets, {}, isSecretBindingRecord);
}

type Profile = Pick<
  AgentProfileOption,
  "agent_name" | "kind" | "auth_env" | "candidate_profile_ids" | "enabled"
>;
type Candidate = Profile & { id: string };
type Compatibility = { ok: boolean; reason: CompatReason };

type CompatReason =
  | "dynamic"
  | "invalid-auth"
  | "profile-env"
  | "executor-owned"
  | "no-spec"
  | "no-methods"
  | "files-match"
  | "env-secret"
  | "plugin-owned"
  | "no-creds";

/**
 * A plugin profile with no selected credential method and no non-empty agent
 * secret binding across the entire profile lets the provider own authentication.
 * Absent or cleared fields count as empty; malformed selections never qualify.
 */
function isPluginOwnedProfile(
  executorProfile: Pick<ExecutorProfile, "executor_type">,
  credentials: DecodedSelection<string[]>,
  secrets: DecodedSelection<Record<string, string | null>>,
): boolean {
  if (executorProfile.executor_type !== "plugin_remote") return false;
  const hasSecret = Object.values(secrets.value).some(
    (secretId) => typeof secretId === "string" && secretId.trim() !== "",
  );
  return credentials.valid && credentials.value.length === 0 && secrets.valid && !hasSecret;
}

function evalAgentCompat(
  agent: Profile,
  executorProfile: Pick<ExecutorProfile, "config" | "executor_type">,
  authSpecs: RemoteAuthSpec[],
): Compatibility {
  const mode = executorProfile.config?.auth_mode;
  if (mode === "executor") return { ok: true, reason: "executor-owned" };
  if (mode !== undefined && mode !== "managed") return { ok: false, reason: "invalid-auth" };
  const spec = authSpecs.find((s) => s.id === agent.agent_name);
  if (!spec) return { ok: false, reason: "no-spec" };
  const methods = spec.methods ?? [];
  if (methods.length === 0) return { ok: true, reason: "no-methods" };

  const credentials = decodeCredentialMethods(executorProfile.config);
  const secrets = decodeSecretBindings(executorProfile.config);
  if (!credentials.valid || !secrets.valid) return { ok: false, reason: "invalid-auth" };
  const env = checkEnvMethods(agent, methods, secrets.value);
  if (env) return env;
  if (methods.some((m) => m.type !== "env" && credentials.value.includes(m.method_id))) {
    return { ok: true, reason: "files-match" };
  }
  if (isPluginOwnedProfile(executorProfile, credentials, secrets)) {
    return { ok: true, reason: "plugin-owned" };
  }
  return { ok: false, reason: "no-creds" };
}

function checkEnvMethods(
  agent: Profile,
  methods: RemoteAuthSpec["methods"],
  secrets: Record<string, string | null>,
): Compatibility | undefined {
  let route: Compatibility | undefined;
  for (const method of methods) {
    if (method.type !== "env") continue;
    const secret = secrets[method.method_id];
    const binding = agent.auth_env?.find((entry) => entry.key === method.env_var);
    if (secret && (secret.trim() !== secret || (binding && binding.secret_id !== secret))) {
      return { ok: false, reason: "invalid-auth" };
    }
    if (binding) route = { ok: true, reason: "profile-env" };
    else if (secret) route = { ok: true, reason: "env-secret" };
  }
  return route;
}

/** Any enabled route may take over later. Never share credentials between candidates. */
export function isAgentConfiguredOnExecutor(
  agent: Profile,
  executorProfile: Pick<ExecutorProfile, "config" | "executor_type">,
  authSpecs: RemoteAuthSpec[],
  profiles: readonly Candidate[] = [],
): boolean {
  if (!executorRequiresAgentCredentials(executorProfile.executor_type)) return true;
  let result: Compatibility;
  if (agent.kind === "dynamic" || agent.agent_name === "dynamic") {
    const ids = agent.candidate_profile_ids;
    const ok = Boolean(
      ids?.length &&
      ids.every((id) => {
        const candidate = profiles.find((profile) => profile.id === id);
        return (
          candidate &&
          candidate.enabled !== false &&
          candidate.kind !== "dynamic" &&
          candidate.agent_name !== "dynamic" &&
          evalAgentCompat(candidate, executorProfile, authSpecs).ok
        );
      }),
    );
    result = { ok, reason: "dynamic" };
  } else {
    result = evalAgentCompat(agent, executorProfile, authSpecs);
  }
  debug("check", {
    agent: agent.agent_name,
    executor_type: executorProfile.executor_type ?? "-",
    spec_count: authSpecs.length,
    ok: result.ok,
    reason: result.reason,
  });
  return result.ok;
}
