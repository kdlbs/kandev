// Kanban-side AgentProfile normalizer (ADR 0005, Wave E):
// converts the snake_case payloads served by `/api/v1/agents` and
// `/api/v1/agent-profiles/:id` into the canonical camelCase
// `AgentProfile` shape.
//
// Wired via thin wrappers around the server actions / WS payloads in
// `app/actions/agents.ts` and `lib/ws/handlers/agents.ts`.

import type { Agent, ProfileEnvVar } from "@/lib/types/http";
import type {
  AgentProfile,
  DynamicAgentPolicy,
  AgentProfileKind,
  AgentProfilePayload,
  CLIFlag,
  DynamicErrorPolicy,
  DynamicPolicyOutcome,
  DynamicAgentProfile,
  DynamicUnclassifiedPolicy,
  MCPSelectionMode,
  DynamicTiersActivation,
} from "@/lib/types/agent-profile";
import { agentProfileId, workspaceId as toWorkspaceId } from "@/lib/types/ids";

type RawProfile = Partial<AgentProfilePayload> & Partial<AgentProfile> & Record<string, unknown>;

type RawMcpSelection = {
  mcpSelectionMode?: unknown;
  mcp_selection_mode?: unknown;
  mcpSelectedServers?: unknown;
  mcp_selected_servers?: unknown;
};

type NormalizedMcpSelection = {
  mcpSelectionMode: MCPSelectionMode;
  mcpSelectedServers: string[];
};

function pickString(raw: RawProfile, camel: string, snake: string, fallback = ""): string {
  const value = raw[camel] ?? raw[snake];
  return typeof value === "string" ? value : fallback;
}

function pickBool(raw: RawProfile, camel: string, snake: string, fallback = false): boolean {
  const value = raw[camel] ?? raw[snake];
  return typeof value === "boolean" ? value : fallback;
}

function pickOptionalString(raw: RawProfile, camel: string, snake: string): string | undefined {
  const value = raw[camel] ?? raw[snake];
  return typeof value === "string" ? value : undefined;
}

function pickOptionalBool(raw: RawProfile, camel: string, snake: string): boolean | undefined {
  const value = raw[camel] ?? raw[snake];
  return typeof value === "boolean" ? value : undefined;
}

function pickFlags(raw: RawProfile): CLIFlag[] {
  const value = raw.cliFlags ?? raw.cli_flags;
  return Array.isArray(value) ? (value as CLIFlag[]) : [];
}

function pickStringList(raw: RawProfile, camel: string, snake: string): string[] {
  const value = raw[camel] ?? raw[snake];
  if (!Array.isArray(value)) return [];
  const seen = new Set<string>();
  const result: string[] = [];
  for (const entry of value) {
    if (typeof entry !== "string" || entry.trim() === "" || seen.has(entry)) continue;
    seen.add(entry);
    result.push(entry);
  }
  return result;
}

function pickEnvVars(raw: RawProfile): ProfileEnvVar[] {
  const value = raw.envVars ?? raw.env_vars;
  return Array.isArray(value) ? (value as ProfileEnvVar[]) : [];
}

function normalizeMcpSelection(raw: RawProfile): NormalizedMcpSelection {
  const selection = raw as RawProfile & RawMcpSelection;
  const mode = selection.mcpSelectionMode ?? selection.mcp_selection_mode;
  const rawServers = selection.mcpSelectedServers ?? selection.mcp_selected_servers;
  const servers = Array.isArray(rawServers)
    ? rawServers.filter(
        (server): server is string => typeof server === "string" && server.trim() !== "",
      )
    : [];
  return {
    mcpSelectionMode: mode === "selected" ? "selected" : "inherit",
    mcpSelectedServers: [...new Set(servers)],
  };
}

function pickConfigOptions(raw: RawProfile): Record<string, string> | undefined {
  const value = raw.configOptions ?? raw.config_options;
  if (!value || typeof value !== "object" || Array.isArray(value)) return undefined;
  const entries = Object.entries(value).filter(
    (entry): entry is [string, string] =>
      typeof entry[0] === "string" && typeof entry[1] === "string" && entry[0] !== "",
  );
  return entries.length > 0 ? Object.fromEntries(entries) : undefined;
}

const TRANSIENT_CODES = new Set([
  "network_unavailable",
  "provider_unavailable",
  "provider_overloaded",
  "model_capacity",
  "rate_limited",
  "agent_transport_lost",
]);

const HARD_CODES = new Set([
  "auth_required",
  "missing_credentials",
  "subscription_required",
  "quota_limited",
  "model_unavailable",
  "provider_not_configured",
]);

function defaultDynamicErrorPolicy(): DynamicErrorPolicy {
  return {
    retry: { enabled: false, maxRetries: 0, initialIntervalSeconds: 0 },
    waitForReset: { enabled: false, maxWaitSeconds: 0 },
    onExhausted: "skip",
  };
}

function policyForLegacyAction(action: string): DynamicErrorPolicy {
  const policy = defaultDynamicErrorPolicy();
  if (action === "retry_same") {
    policy.retry = { enabled: true, maxRetries: 1, initialIntervalSeconds: 5 };
    policy.onExhausted = "stop";
  } else if (action === "stop") {
    policy.onExhausted = "stop";
  }
  return policy;
}

function legacyRulesToPolicy(rules: Record<string, string>): DynamicAgentPolicy {
  const generic = rules.on_provider_error;
  const result: DynamicAgentPolicy = {
    version: 1,
    transient: policyForLegacyAction(generic ?? "try_next"),
    hard: policyForLegacyAction(generic ?? "try_next"),
    unclassified: { enabled: false, consecutiveFailureThreshold: 0 },
  };
  for (const [code, action] of Object.entries(rules)) {
    if (code === "on_provider_error") continue;
    if (TRANSIENT_CODES.has(code)) result.transient = policyForLegacyAction(action);
    if (HARD_CODES.has(code)) result.hard = policyForLegacyAction(action);
  }
  return result;
}

function objectValue(value: unknown): Record<string, unknown> | undefined {
  return value && typeof value === "object" && !Array.isArray(value)
    ? (value as Record<string, unknown>)
    : undefined;
}

function numberValue(value: unknown, fallback: number): number {
  return typeof value === "number" && Number.isFinite(value) ? value : fallback;
}

function normalizeDynamicRetryPolicy(source: Record<string, unknown>): DynamicErrorPolicy["retry"] {
  const retry = objectValue(source.retry) ?? {};
  const retrySnake = objectValue(source.retry_policy) ?? {};
  return {
    enabled: (retry.enabled ?? retrySnake.enabled) === true,
    maxRetries: numberValue(
      retry.maxRetries ?? retry.max_retries ?? retrySnake.maxRetries ?? retrySnake.max_retries,
      0,
    ),
    initialIntervalSeconds: numberValue(
      retry.initialIntervalSeconds ??
        retry.initial_interval_seconds ??
        retrySnake.initialIntervalSeconds ??
        retrySnake.initial_interval_seconds,
      0,
    ),
  };
}

function normalizeDynamicWaitPolicy(
  source: Record<string, unknown>,
): DynamicErrorPolicy["waitForReset"] {
  const wait = objectValue(source.waitForReset) ?? objectValue(source.wait_for_reset) ?? {};
  return {
    enabled: wait.enabled === true,
    maxWaitSeconds: numberValue(wait.maxWaitSeconds ?? wait.max_wait_seconds, 0),
  };
}

function normalizeDynamicErrorPolicy(raw: unknown): DynamicErrorPolicy {
  const source = objectValue(raw) ?? {};
  const outcome = source.onExhausted ?? source.on_exhausted;
  return {
    retry: normalizeDynamicRetryPolicy(source),
    waitForReset: normalizeDynamicWaitPolicy(source),
    onExhausted: outcome === "stop" ? "stop" : "skip",
  };
}

function normalizeDynamicUnclassifiedPolicy(raw: unknown): DynamicUnclassifiedPolicy {
  const source = objectValue(raw) ?? {};
  return {
    enabled: source.enabled === true,
    consecutiveFailureThreshold: numberValue(
      source.consecutiveFailureThreshold ?? source.consecutive_failure_threshold,
      0,
    ),
  };
}

function normalizeDynamicPolicy(
  raw: unknown,
  legacyRules: Record<string, string>,
): DynamicAgentPolicy {
  const source = objectValue(raw);
  if (!source) return legacyRulesToPolicy(legacyRules);
  return {
    ...(objectValue(source.selection) ? { selection: objectValue(source.selection)! } : {}),
    version: numberValue(source.version, 1),
    transient: normalizeDynamicErrorPolicy(source.transient),
    hard: normalizeDynamicErrorPolicy(source.hard),
    unclassified: normalizeDynamicUnclassifiedPolicy(source.unclassified),
  };
}

function normalizeTiersActivation(value: unknown): DynamicTiersActivation | undefined {
  if (value === "active" || value === "dormant" || value === "unknown" || value === "legacy") {
    return value;
  }
  return undefined;
}

function pickDynamic(raw: RawProfile): DynamicAgentProfile | undefined {
  const value = raw.dynamic;
  if (!value || typeof value !== "object" || Array.isArray(value)) return undefined;
  const document = value as Record<string, unknown>;
  const version = typeof document.version === "number" ? document.version : 0;
  const candidates = Array.isArray(document.candidates) ? document.candidates : [];
  const midTurnFailover = document.midTurnFailoverEnabled ?? document.midturn_failover_enabled;
  const tiersActivation = normalizeTiersActivation(
    document.tiersActivation ?? document.tiers_activation,
  );
  const autoRetry =
    document.failedRouteAutoRetryEnabled ?? document.failed_route_auto_retry_enabled;
  const autoRetryMax = document.failedRouteAutoRetryMax ?? document.failed_route_auto_retry_max;
  return {
    version,
    midTurnFailoverEnabled: midTurnFailover === true,
    failedRouteAutoRetryEnabled: autoRetry === true,
    failedRouteAutoRetryMax: typeof autoRetryMax === "number" ? autoRetryMax : 1,
    ...(tiersActivation ? { tiersActivation } : {}),
    candidates: candidates.flatMap((candidate) => {
      if (!candidate || typeof candidate !== "object" || Array.isArray(candidate)) return [];
      const item = candidate as Record<string, unknown>;
      const executionProfileId = item.executionProfileId ?? item.execution_profile_id;
      const position = item.position;
      if (typeof executionProfileId !== "string" || typeof position !== "number") return [];
      const rules = item.rules;
      const legacyRules =
        rules && typeof rules === "object" && !Array.isArray(rules)
          ? Object.fromEntries(
              Object.entries(rules).filter(
                (entry): entry is [string, string] =>
                  typeof entry[0] === "string" && typeof entry[1] === "string",
              ),
            )
          : {};
      return [
        {
          position,
          executionProfileId: agentProfileId(executionProfileId),
          enabled: typeof item.enabled === "boolean" ? item.enabled : true,
          policies: normalizeDynamicPolicy(item.policies ?? item.policy, legacyRules),
        },
      ];
    }),
  };
}

/**
 * Convert a kanban snake_case payload (or a partially-camelCased one) into
 * the canonical `AgentProfile`. Office-orchestration fields are left
 * undefined — kanban rows do not carry them.
 */
export function normalizeAgentProfile(raw: unknown): AgentProfile {
  const profile = (raw ?? {}) as RawProfile;
  const kind = pickString(profile, "kind", "kind");
  const dynamic = pickDynamic(profile);
  const mcpSelection = normalizeMcpSelection(profile);
  return {
    id: agentProfileId(pickString(profile, "id", "id")),
    ...(kind === "dynamic" || kind === "concrete" ? { kind: kind as AgentProfileKind } : {}),
    name: pickString(profile, "name", "name"),
    agentId: pickString(profile, "agentId", "agent_id"),
    agentDisplayName: pickString(profile, "agentDisplayName", "agent_display_name"),
    model: pickString(profile, "model", "model"),
    fallbackModel: pickString(profile, "fallbackModel", "fallback_model"),
    autoFallback: pickBool(profile, "autoFallback", "auto_fallback"),
    requireExactModel: pickBool(profile, "requireExactModel", "require_exact_model"),
    mode: (profile.mode as string | undefined) ?? undefined,
    configOptions: pickConfigOptions(profile),
    allowIndexing: pickBool(profile, "allowIndexing", "allow_indexing"),
    autoApprove: pickBool(profile, "autoApprove", "auto_approve"),
    cliFlags: pickFlags(profile),
    commandPrefix: pickOptionalString(profile, "commandPrefix", "command_prefix"),
    providerKind: pickOptionalString(profile, "providerKind", "provider_kind"),
    providerBaseUrl: pickOptionalString(profile, "providerBaseUrl", "provider_base_url"),
    providerApiKeySecretId: pickOptionalString(
      profile,
      "providerApiKeySecretId",
      "provider_api_key_secret_id",
    ),
    providerApiKeyWorkspaceSlotId: pickOptionalString(
      profile,
      "providerApiKeyWorkspaceSlotId",
      "provider_api_key_workspace_slot_id",
    ),
    providerApiKeyWorkspaceProvided: (profile.providerApiKeyWorkspaceProvided ??
      profile.provider_api_key_workspace_provided) as boolean | undefined,
    providerSupported: pickBool(profile, "providerSupported", "provider_supported"),
    envVars: pickEnvVars(profile),
    cliPassthrough: pickBool(profile, "cliPassthrough", "cli_passthrough"),
    // Absent on legacy payloads → enabled by default.
    cursorMcpAuthEnabled: pickBool(
      profile,
      "cursorMcpAuthEnabled",
      "cursor_mcp_auth_enabled",
      true,
    ),
    cursorPluginsMcpEnabled: pickBool(
      profile,
      "cursorPluginsMcpEnabled",
      "cursor_plugins_mcp_enabled",
      true,
    ),
    ...mcpSelection,
    copilotSelectedPlugins: pickStringList(
      profile,
      "copilotSelectedPlugins",
      "copilot_selected_plugins",
    ).sort(),
    // Absent on legacy payloads → enabled by default.
    enabled: pickBool(profile, "enabled", "enabled", true),
    accountBlockHeld: pickOptionalBool(profile, "accountBlockHeld", "account_block_held"),
    workspaceId: (() => {
      const value = pickOptionalString(profile, "workspaceId", "workspace_id");
      return value ? toWorkspaceId(value) : undefined;
    })(),
    userModified: (profile.userModified ?? profile.user_modified) as boolean | undefined,
    createdAt: pickString(profile, "createdAt", "created_at"),
    updatedAt: pickString(profile, "updatedAt", "updated_at"),
    ...(dynamic ? { dynamic } : {}),
  };
}

/** Normalize all profiles on an agent returned by a boot, HTTP, or WS boundary. */
export function normalizeAgentProfiles(agent: Agent): Agent {
  return {
    ...agent,
    profiles: Array.isArray(agent.profiles)
      ? agent.profiles.map((profile) => normalizeAgentProfile(profile))
      : [],
  };
}

function setPayloadField<K extends keyof AgentProfilePayload>(
  payload: Partial<AgentProfilePayload>,
  key: K,
  value: AgentProfilePayload[K] | undefined,
) {
  if (value !== undefined) {
    payload[key] = value;
  }
}

function setProviderPayloadFields(
  payload: Partial<AgentProfilePayload>,
  profile: Partial<AgentProfile>,
) {
  setPayloadField(payload, "provider_kind", profile.providerKind);
  setPayloadField(payload, "provider_base_url", profile.providerBaseUrl);
  setPayloadField(payload, "provider_api_key_secret_id", profile.providerApiKeySecretId);
  setPayloadField(
    payload,
    "provider_api_key_workspace_slot_id",
    profile.providerApiKeyWorkspaceSlotId,
  );
  setPayloadField(
    payload,
    "provider_api_key_workspace_provided",
    profile.providerApiKeyWorkspaceProvided ??
      (profile.providerApiKeyWorkspaceSlotId ? true : undefined),
  );
}

function dynamicRecoveryWireFields(dynamic: NonNullable<AgentProfile["dynamic"]>) {
  return {
    ...(dynamic.midTurnFailoverEnabled === undefined
      ? {}
      : { midturn_failover_enabled: dynamic.midTurnFailoverEnabled }),
    ...(dynamic.failedRouteAutoRetryEnabled === undefined
      ? {}
      : { failed_route_auto_retry_enabled: dynamic.failedRouteAutoRetryEnabled }),
    ...(dynamic.failedRouteAutoRetryMax === undefined
      ? {}
      : { failed_route_auto_retry_max: dynamic.failedRouteAutoRetryMax }),
    ...(dynamic.tiersActivation === undefined ? {} : { tiers_activation: dynamic.tiersActivation }),
    ...(dynamic.tiersActivation === "active" ? { activate_tiers: true } : {}),
  };
}

/**
 * Inverse of `normalizeAgentProfile` — convert the canonical shape back to
 * a snake_case wire payload for `POST/PATCH` to the kanban endpoints.
 */
export function toAgentProfilePayload(
  profile: Partial<AgentProfile>,
): Partial<AgentProfilePayload> {
  const payload: Partial<AgentProfilePayload> = {};
  setPayloadField(payload, "id", profile.id);
  setPayloadField(payload, "kind", profile.kind);
  setPayloadField(payload, "name", profile.name);
  setPayloadField(payload, "agent_id", profile.agentId);
  setPayloadField(payload, "agent_display_name", profile.agentDisplayName);
  setPayloadField(payload, "model", profile.model);
  setPayloadField(payload, "fallback_model", profile.fallbackModel);
  setPayloadField(payload, "auto_fallback", profile.autoFallback);
  setPayloadField(payload, "require_exact_model", profile.requireExactModel);
  setPayloadField(payload, "mode", profile.mode);
  setPayloadField(payload, "config_options", profile.configOptions);
  setPayloadField(payload, "allow_indexing", profile.allowIndexing);
  setPayloadField(payload, "auto_approve", profile.autoApprove);
  setPayloadField(payload, "cli_flags", profile.cliFlags);
  setPayloadField(payload, "command_prefix", profile.commandPrefix);
  setProviderPayloadFields(payload, profile);
  setPayloadField(
    payload,
    "env_vars",
    profile.envVars?.map((value) =>
      value.workspace_secret_slot_id ? { ...value, workspace_provided: true } : value,
    ),
  );
  setPayloadField(payload, "cli_passthrough", profile.cliPassthrough);
  setPayloadField(payload, "cursor_mcp_auth_enabled", profile.cursorMcpAuthEnabled);
  setPayloadField(payload, "cursor_plugins_mcp_enabled", profile.cursorPluginsMcpEnabled);
  setPayloadField(payload, "mcp_selection_mode", profile.mcpSelectionMode);
  setPayloadField(payload, "mcp_selected_servers", profile.mcpSelectedServers);
  setPayloadField(
    payload,
    "copilot_selected_plugins",
    profile.copilotSelectedPlugins === undefined
      ? undefined
      : [...profile.copilotSelectedPlugins].sort(),
  );
  setPayloadField(payload, "enabled", profile.enabled);
  setPayloadField(payload, "user_modified", profile.userModified);
  setPayloadField(payload, "created_at", profile.createdAt);
  setPayloadField(payload, "updated_at", profile.updatedAt);
  if (profile.dynamic) {
    payload.dynamic = {
      version: profile.dynamic.version,
      ...dynamicRecoveryWireFields(profile.dynamic),
      candidates: profile.dynamic.candidates.map((candidate) => {
        const policy = candidate.policies ?? legacyRulesToPolicy(candidate.rules ?? {});
        return {
          position: candidate.position,
          execution_profile_id: candidate.executionProfileId,
          enabled: candidate.enabled,
          policies: {
            ...(policy.selection ? { selection: policy.selection } : {}),
            version: policy.version,
            transient: {
              retry: {
                enabled: policy.transient.retry.enabled,
                max_retries: policy.transient.retry.maxRetries,
                initial_interval_seconds: policy.transient.retry.initialIntervalSeconds,
              },
              wait_for_reset: {
                enabled: policy.transient.waitForReset.enabled,
                max_wait_seconds: policy.transient.waitForReset.maxWaitSeconds,
              },
              on_exhausted: policy.transient.onExhausted as DynamicPolicyOutcome,
            },
            hard: {
              retry: {
                enabled: policy.hard.retry.enabled,
                max_retries: policy.hard.retry.maxRetries,
                initial_interval_seconds: policy.hard.retry.initialIntervalSeconds,
              },
              wait_for_reset: {
                enabled: policy.hard.waitForReset.enabled,
                max_wait_seconds: policy.hard.waitForReset.maxWaitSeconds,
              },
              on_exhausted: policy.hard.onExhausted as DynamicPolicyOutcome,
            },
            unclassified: {
              enabled: policy.unclassified.enabled,
              consecutive_failure_threshold: policy.unclassified.consecutiveFailureThreshold,
            },
          },
        };
      }),
    };
  }
  return payload;
}
