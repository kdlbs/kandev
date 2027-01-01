import { describe, it, expect } from "vitest";
import { normalizeAgentProfile, toAgentProfilePayload } from "./agent-profile-normalize";
import { agentProfileId as toAgentProfileId } from "@/lib/types/ids";

const sampleEnvVar = { key: "ANTHROPIC_BASE_URL", value: "https://api.example" };
const SAMPLE_ID = "p1";
const SAMPLE_PREFIX = "greywall --";
const WORKSPACE_ID = "workspace-1";
const dynamicProfileId = "dynamic-profile";
const harnessPluginId = "live:fixture-market/harness";

const snakeCaseWirePayload = {
  id: SAMPLE_ID,
  agent_id: "claude",
  name: "default",
  agent_display_name: "Claude Code",
  model: "claude-sonnet-4-5",
  mode: "acp",
  allow_indexing: true,
  auto_approve: false,
  cli_flags: [{ flag: "--verbose", description: "v", enabled: true }],
  env_vars: [sampleEnvVar],
  cli_passthrough: false,
  cursor_mcp_auth_enabled: false,
  cursor_plugins_mcp_enabled: false,
  mcp_selection_mode: "inherit",
  mcp_selected_servers: [],
  copilot_selected_plugins: [],
  enabled: false,
  workspace_id: WORKSPACE_ID,
  user_modified: true,
  created_at: "2026-01-01T00:00:00Z",
  updated_at: "2026-01-02T00:00:00Z",
};

const expectedCamelCaseProfile = {
  id: SAMPLE_ID,
  name: "default",
  agentId: "claude",
  agentDisplayName: "Claude Code",
  model: "claude-sonnet-4-5",
  fallbackModel: "",
  autoFallback: false,
  requireExactModel: false,
  mode: "acp",
  allowIndexing: true,
  autoApprove: false,
  cliFlags: [{ flag: "--verbose", description: "v", enabled: true }],
  envVars: [sampleEnvVar],
  cliPassthrough: false,
  cursorMcpAuthEnabled: false,
  cursorPluginsMcpEnabled: false,
  mcpSelectionMode: "inherit",
  mcpSelectedServers: [],
  copilotSelectedPlugins: [],
  enabled: false,
  providerSupported: false,
  workspaceId: WORKSPACE_ID,
  userModified: true,
  createdAt: "2026-01-01T00:00:00Z",
  updatedAt: "2026-01-02T00:00:00Z",
};

// eslint-disable-next-line max-lines-per-function -- keeps the canonical wire-shape matrix together.
describe("normalizeAgentProfile", () => {
  it("converts snake_case wire payload to canonical camelCase", () => {
    const result = normalizeAgentProfile(snakeCaseWirePayload);
    expect(result).toEqual(expectedCamelCaseProfile);
  });

  it("falls back to safe defaults for missing fields", () => {
    const result = normalizeAgentProfile({ id: "x", name: "y" });
    expect(result.cliFlags).toEqual([]);
    expect(result.envVars).toEqual([]);
    expect(result.cliPassthrough).toBe(false);
    expect(result.allowIndexing).toBe(false);
    expect(result.autoApprove).toBe(false);
    expect(result.agentDisplayName).toBe("");
    // Legacy payloads without the flag are treated as enabled.
    expect(result.enabled).toBe(true);
    expect(result.cursorMcpAuthEnabled).toBe(true);
  });

  it("preserves the office workspace scope when it is present", () => {
    expect(normalizeAgentProfile({ id: "x", workspace_id: WORKSPACE_ID }).workspaceId).toBe(
      WORKSPACE_ID,
    );
  });

  it("accepts already-camelCase input", () => {
    const result = normalizeAgentProfile({
      id: SAMPLE_ID,
      name: "default",
      agentId: "codex",
      cliPassthrough: true,
    });
    expect(result.agentId).toBe("codex");
    expect(result.cliPassthrough).toBe(true);
  });

  it("preserves the Cursor MCP auth preference through the wire round trip", () => {
    const result = normalizeAgentProfile({
      id: SAMPLE_ID,
      name: "default",
      cursor_mcp_auth_enabled: false,
    });

    expect(result.cursorMcpAuthEnabled).toBe(false);
    expect(toAgentProfilePayload(result).cursor_mcp_auth_enabled).toBe(false);
  });

  it("preserves MCP selection mode and server IDs through the wire round trip", () => {
    const result = normalizeAgentProfile({
      id: SAMPLE_ID,
      name: "default",
      mcp_selection_mode: "selected",
      mcp_selected_servers: ["plugin-atlassian-jira", "filesystem"],
    });

    expect((result as { mcpSelectionMode?: string }).mcpSelectionMode).toBe("selected");
    expect((result as { mcpSelectedServers?: string[] }).mcpSelectedServers).toEqual([
      "plugin-atlassian-jira",
      "filesystem",
    ]);
    const payload = toAgentProfilePayload(result) as Record<string, unknown>;
    expect(payload.mcp_selection_mode).toBe("selected");
    expect(payload.mcp_selected_servers).toEqual(["plugin-atlassian-jira", "filesystem"]);
  });

  it("defaults legacy profiles to inherited MCP selection with no selected IDs", () => {
    const result = normalizeAgentProfile({ id: SAMPLE_ID, name: "default" });

    expect((result as { mcpSelectionMode?: string }).mcpSelectionMode).toBe("inherit");
    expect((result as { mcpSelectedServers?: string[] }).mcpSelectedServers).toEqual([]);
  });

  it("maps command_prefix to commandPrefix", () => {
    const result = normalizeAgentProfile({
      id: SAMPLE_ID,
      name: "default",
      command_prefix: SAMPLE_PREFIX,
    });
    expect(result.commandPrefix).toBe(SAMPLE_PREFIX);
  });

  it("maps the OpenAI-compatible provider fields both ways", () => {
    const result = normalizeAgentProfile({
      id: SAMPLE_ID,
      name: "default",
      provider_kind: "openai_compatible",
      provider_base_url: "http://localhost:20128/v1",
      provider_api_key_secret_id: "sec-1",
      provider_supported: true,
    });
    expect(result.providerKind).toBe("openai_compatible");
    expect(result.providerBaseUrl).toBe("http://localhost:20128/v1");
    expect(result.providerApiKeySecretId).toBe("sec-1");
    expect(result.providerSupported).toBe(true);

    const payload = toAgentProfilePayload(result);
    expect(payload.provider_kind).toBe("openai_compatible");
    expect(payload.provider_base_url).toBe("http://localhost:20128/v1");
    expect(payload.provider_api_key_secret_id).toBe("sec-1");
    // provider_supported is computed server-side; it must never be sent back.
    expect(payload).not.toHaveProperty("provider_supported");
  });

  it("accepts already-camelCase commandPrefix", () => {
    const result = normalizeAgentProfile({
      id: SAMPLE_ID,
      name: "default",
      commandPrefix: SAMPLE_PREFIX,
    });
    expect(result.commandPrefix).toBe(SAMPLE_PREFIX);
  });

  it("leaves commandPrefix undefined when absent", () => {
    const result = normalizeAgentProfile({ id: "x", name: "y" });
    expect(result.commandPrefix).toBeUndefined();
  });

  it("ignores a non-string command_prefix instead of propagating the raw value", () => {
    const nullResult = normalizeAgentProfile({ id: "x", name: "y", command_prefix: null });
    expect(nullResult.commandPrefix).toBeUndefined();

    const numberResult = normalizeAgentProfile({ id: "x", name: "y", command_prefix: 42 });
    expect(numberResult.commandPrefix).toBeUndefined();

    const objectResult = normalizeAgentProfile({
      id: "x",
      name: "y",
      commandPrefix: { flag: "greywall" },
    });
    expect(objectResult.commandPrefix).toBeUndefined();
  });

  it("maps fallback_model/auto_fallback from the wire shape", () => {
    const result = normalizeAgentProfile({
      id: SAMPLE_ID,
      name: "default",
      fallback_model: "gpt-5",
      auto_fallback: true,
      require_exact_model: true,
    });
    expect(result.fallbackModel).toBe("gpt-5");
    expect(result.autoFallback).toBe(true);
    expect(result.requireExactModel).toBe(true);
  });

  it("defaults fallbackModel to empty and autoFallback to false when absent", () => {
    const result = normalizeAgentProfile({ id: SAMPLE_ID, name: "default" });
    expect(result.fallbackModel).toBe("");
    expect(result.autoFallback).toBe(false);
    expect(result.requireExactModel).toBe(false);
  });

  it("normalizes a dynamic profile document and preserves candidate order", () => {
    const result = normalizeAgentProfile({
      id: dynamicProfileId,
      kind: "dynamic",
      dynamic: {
        version: 4,
        candidates: [
          {
            position: 0,
            execution_profile_id: "primary",
            enabled: true,
            policies: {
              version: 1,
              transient: {
                retry: { enabled: true, max_retries: 2, initial_interval_seconds: 5 },
                wait_for_reset: { enabled: true, max_wait_seconds: 300 },
                on_exhausted: "skip",
              },
              hard: {
                retry: { enabled: false, max_retries: 0, initial_interval_seconds: 0 },
                wait_for_reset: { enabled: false, max_wait_seconds: 0 },
                on_exhausted: "stop",
              },
              unclassified: { enabled: false, consecutive_failure_threshold: 0 },
            },
          },
        ],
      },
    });
    expect(result.kind).toBe("dynamic");
    expect(result.dynamic).toEqual({
      version: 4,
      midTurnFailoverEnabled: false,
      failedRouteAutoRetryEnabled: false,
      failedRouteAutoRetryMax: 1,
      candidates: [
        {
          position: 0,
          executionProfileId: "primary",
          enabled: true,
          policies: {
            version: 1,
            transient: {
              retry: { enabled: true, maxRetries: 2, initialIntervalSeconds: 5 },
              waitForReset: { enabled: true, maxWaitSeconds: 300 },
              onExhausted: "skip",
            },
            hard: {
              retry: { enabled: false, maxRetries: 0, initialIntervalSeconds: 0 },
              waitForReset: { enabled: false, maxWaitSeconds: 0 },
              onExhausted: "stop",
            },
            unclassified: { enabled: false, consecutiveFailureThreshold: 0 },
          },
        },
      ],
    });
  });

  it("preserves the API-configured unclassified policy through read and save", () => {
    const profile = normalizeAgentProfile({
      id: dynamicProfileId,
      kind: "dynamic",
      dynamic: {
        version: 1,
        candidates: [
          {
            position: 0,
            execution_profile_id: "primary",
            enabled: true,
            policies: {
              version: 1,
              transient: { on_exhausted: "skip" },
              hard: { on_exhausted: "skip" },
              unclassified: { enabled: true, consecutive_failure_threshold: 4 },
            },
          },
        ],
      },
    });

    expect(profile.dynamic?.candidates[0]?.policies).toMatchObject({
      unclassified: { enabled: true, consecutiveFailureThreshold: 4 },
    });
    expect(toAgentProfilePayload(profile).dynamic).toMatchObject({
      candidates: [
        {
          policies: {
            unclassified: { enabled: true, consecutive_failure_threshold: 4 },
          },
        },
      ],
    });
  });

  it("normalizes legacy dynamic rules into both error classes", () => {
    const result = normalizeAgentProfile({
      id: dynamicProfileId,
      kind: "dynamic",
      dynamic: {
        version: 1,
        candidates: [
          {
            position: 0,
            execution_profile_id: "primary",
            enabled: true,
            rules: { on_provider_error: "retry_same", quota_limited: "stop" },
          },
        ],
      },
    });
    const candidate = result.dynamic?.candidates[0];
    expect(candidate?.policies.transient.retry.maxRetries).toBe(1);
    expect(candidate?.policies.hard.onExhausted).toBe("stop");
  });
});

describe("Copilot plugin selection normalization", () => {
  it("dedupes and sorts saved plugin identities", () => {
    const profile = normalizeAgentProfile({
      ...snakeCaseWirePayload,
      copilot_selected_plugins: [
        harnessPluginId,
        "installed:copilot-plugins/spark",
        harnessPluginId,
        "",
      ],
    });
    expect(profile.copilotSelectedPlugins).toEqual([
      "installed:copilot-plugins/spark",
      harnessPluginId,
    ]);
    expect(toAgentProfilePayload(profile).copilot_selected_plugins).toEqual([
      "installed:copilot-plugins/spark",
      harnessPluginId,
    ]);
  });

  it("omits the field when the draft does not carry it", () => {
    const payload = toAgentProfilePayload({ id: toAgentProfileId(SAMPLE_ID), name: "x" });
    expect(payload.copilot_selected_plugins).toBeUndefined();
  });
});

describe("toAgentProfilePayload", () => {
  it("converts canonical camelCase back to snake_case wire shape", () => {
    const payload = toAgentProfilePayload({
      id: toAgentProfileId(SAMPLE_ID),
      agentId: "claude",
      name: "default",
      cliPassthrough: false,
      cliFlags: [],
      envVars: [sampleEnvVar],
    });
    expect(payload).toEqual({
      id: SAMPLE_ID,
      agent_id: "claude",
      name: "default",
      cli_passthrough: false,
      cli_flags: [],
      env_vars: [sampleEnvVar],
    });
  });

  it("omits undefined fields rather than emitting nullish keys", () => {
    const payload = toAgentProfilePayload({ id: toAgentProfileId(SAMPLE_ID), name: "x" });
    expect(payload).toEqual({ id: SAMPLE_ID, name: "x" });
    expect("agent_id" in payload).toBe(false);
  });

  it("maps commandPrefix to command_prefix", () => {
    const payload = toAgentProfilePayload({
      id: toAgentProfileId(SAMPLE_ID),
      name: "default",
      commandPrefix: SAMPLE_PREFIX,
    });
    expect(payload).toEqual({ id: SAMPLE_ID, name: "default", command_prefix: SAMPLE_PREFIX });
  });

  it("maps fallbackModel/autoFallback/requireExactModel to snake_case", () => {
    const payload = toAgentProfilePayload({
      id: toAgentProfileId(SAMPLE_ID),
      name: "default",
      fallbackModel: "gpt-5",
      autoFallback: true,
      requireExactModel: true,
    });
    expect(payload).toEqual({
      id: SAMPLE_ID,
      name: "default",
      fallback_model: "gpt-5",
      auto_fallback: true,
      require_exact_model: true,
    });
  });

  it("maps enabled and omits it when undefined", () => {
    const disabled = toAgentProfilePayload({ id: toAgentProfileId(SAMPLE_ID), enabled: false });
    expect(disabled.enabled).toBe(false);
    const omitted = toAgentProfilePayload({ id: toAgentProfileId(SAMPLE_ID) });
    expect("enabled" in omitted).toBe(false);
  });
});

describe("toAgentProfilePayload dynamic candidates", () => {
  it("serializes dynamic candidates with opaque profile IDs", () => {
    const payload = toAgentProfilePayload({
      id: toAgentProfileId(dynamicProfileId),
      kind: "dynamic",
      dynamic: {
        version: 2,
        candidates: [
          {
            position: 0,
            executionProfileId: toAgentProfileId("primary"),
            enabled: true,
            policies: {
              version: 1,
              transient: {
                retry: { enabled: true, maxRetries: 1, initialIntervalSeconds: 5 },
                waitForReset: { enabled: false, maxWaitSeconds: 0 },
                onExhausted: "stop",
              },
              hard: {
                retry: { enabled: false, maxRetries: 0, initialIntervalSeconds: 0 },
                waitForReset: { enabled: false, maxWaitSeconds: 0 },
                onExhausted: "skip",
              },
              unclassified: { enabled: false, consecutiveFailureThreshold: 0 },
            },
          },
        ],
      },
    });
    expect(payload.dynamic).toEqual({
      version: 2,
      candidates: [
        {
          position: 0,
          execution_profile_id: "primary",
          enabled: true,
          policies: {
            version: 1,
            transient: {
              retry: { enabled: true, max_retries: 1, initial_interval_seconds: 5 },
              wait_for_reset: { enabled: false, max_wait_seconds: 0 },
              on_exhausted: "stop",
            },
            hard: {
              retry: { enabled: false, max_retries: 0, initial_interval_seconds: 0 },
              wait_for_reset: { enabled: false, max_wait_seconds: 0 },
              on_exhausted: "skip",
            },
            unclassified: { enabled: false, consecutive_failure_threshold: 0 },
          },
        },
      ],
    });
  });
});

it("round-trips workspace provider and env sources with explicit write intent", () => {
  const source = normalizeAgentProfile({
    id: "slot-profile",
    name: "Slots",
    provider_api_key_workspace_slot_id: "provider-slot",
    env_vars: [{ key: "TOKEN", workspace_secret_slot_id: "env-slot" }],
  });
  expect(source.providerApiKeyWorkspaceSlotId).toBe("provider-slot");
  expect(toAgentProfilePayload(source)).toMatchObject({
    provider_api_key_workspace_slot_id: "provider-slot",
    provider_api_key_workspace_provided: true,
    env_vars: [{ key: "TOKEN", workspace_secret_slot_id: "env-slot", workspace_provided: true }],
  });
  expect(
    toAgentProfilePayload({
      ...source,
      providerApiKeyWorkspaceSlotId: "",
      providerApiKeyWorkspaceProvided: false,
    }),
  ).toMatchObject({ provider_api_key_workspace_provided: false });
});
