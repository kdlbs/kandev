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

/**
 * Reasons a compat check resolved the way it did. Surfaced via the
 * `[executor-compat]` debug logger so triage of the task-create dialog's
 * "No compatible agent profiles" state is greppable.
 *   executor-local: executor doesn't need per-agent creds → allowed
 *   no-spec:        agent isn't in the remote-auth catalog → blocked
 *   no-methods:     spec exists but declares no methods (e.g. mock) → allowed
 *   files-match:    a non-env method id is listed in remote_credentials → allowed
 *   env-secret:     an env method's secret id is set in remote_auth_secrets → allowed
 *   plugin-owned:   plugin profile selects no credentials at all → allowed
 *   no-creds:       spec methods exist but neither files nor env are wired → blocked
 */
type CompatReason =
  | "executor-local"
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
  agent: { agent_name: string },
  executorProfile: Pick<ExecutorProfile, "config" | "executor_type">,
  authSpecs: RemoteAuthSpec[],
): { ok: boolean; reason: CompatReason } {
  if (!executorRequiresAgentCredentials(executorProfile.executor_type)) {
    return { ok: true, reason: "executor-local" };
  }
  const spec = authSpecs.find((s) => s.id === agent.agent_name);
  if (!spec) return { ok: false, reason: "no-spec" };
  const methods = spec.methods ?? [];
  if (methods.length === 0) return { ok: true, reason: "no-methods" };

  const credentials = decodeCredentialMethods(executorProfile.config);
  if (methods.some((m) => m.type !== "env" && credentials.value.includes(m.method_id))) {
    return { ok: true, reason: "files-match" };
  }

  const secrets = decodeSecretBindings(executorProfile.config);
  if (methods.some((m) => m.type === "env" && Boolean(secrets.value[m.method_id]))) {
    return { ok: true, reason: "env-secret" };
  }
  if (isPluginOwnedProfile(executorProfile, credentials, secrets)) {
    return { ok: true, reason: "plugin-owned" };
  }
  return { ok: false, reason: "no-creds" };
}

/**
 * For local/worktree executors, agents need no extra credentials → always supported.
 * For remote executors (Docker/Sprites), the executor profile must carry either:
 *   - a non-env auth method ID for the agent's spec in `remote_credentials`, or
 *   - a non-null secret keyed by an env method ID in `remote_auth_secrets`.
 * Agents without a remote-auth spec (Copilot/Amp/TUI) cannot
 * carry credentials on remote executors → blocked. A spec with zero methods
 * means "no credentials needed" (mock-agent for tests) → allowed.
 * A `plugin_remote` profile with no selected methods and no non-empty secret
 * bindings lets the provider own authentication → allowed.
 *
 * Spec IDs are registry-type strings ("claude-acp", "codex-acp", …) which the
 * frontend exposes as `AgentProfileOption.agent_name`. `agent_id` is a DB UUID
 * and is unrelated to the catalog.
 *
 * Per-call decisions are logged to the `[executor-compat]` debug namespace so
 * "agent missing from dialog" reports can be diagnosed by enabling debug logs
 * and reading the reason (no-spec / no-creds / …).
 */
export function isAgentConfiguredOnExecutor(
  agent: { agent_name: string },
  executorProfile: Pick<ExecutorProfile, "config" | "executor_type">,
  authSpecs: RemoteAuthSpec[],
): boolean {
  const result = evalAgentCompat(agent, executorProfile, authSpecs);
  debug("check", {
    agent: agent.agent_name,
    executor_type: executorProfile.executor_type ?? "-",
    spec_count: authSpecs.length,
    ok: result.ok,
    reason: result.reason,
  });
  return result.ok;
}
