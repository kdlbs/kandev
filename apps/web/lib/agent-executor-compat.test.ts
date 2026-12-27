import { describe, expect, it } from "vitest";
import {
  executorRequiresAgentCredentials,
  isAgentConfiguredOnExecutor,
  shouldFilterHandoffByHostHealth,
} from "./agent-executor-compat";
import type { ExecutorProfile, ExecutorType } from "@/lib/types/http";
import type { RemoteAuthSpec } from "@/lib/api/domains/settings-api";

describe("shouldFilterHandoffByHostHealth", () => {
  it.each(["local", "local_pc", "worktree"])("returns true for %s", (executor_type) => {
    expect(shouldFilterHandoffByHostHealth({ executor_type: executor_type as ExecutorType })).toBe(
      true,
    );
  });

  it.each(["local_docker", "remote_docker", "ssh", "remote_vps", "k8s"])(
    "returns false for %s",
    (executor_type) => {
      expect(
        shouldFilterHandoffByHostHealth({ executor_type: executor_type as ExecutorType }),
      ).toBe(false);
    },
  );

  it("does not apply a host-health filter while the executor is unknown", () => {
    expect(shouldFilterHandoffByHostHealth(null)).toBe(false);
  });

  it("requires remote agent credentials for Kubernetes profiles", () => {
    expect(executorRequiresAgentCredentials("k8s")).toBe(true);
  });

  it("requires remote agent credentials for plugin executor profiles", () => {
    expect(executorRequiresAgentCredentials("plugin_remote")).toBe(true);
  });
});

const CLAUDE_SPEC: RemoteAuthSpec = {
  id: "claude-acp",
  display_name: "Claude",
  methods: [
    { method_id: "agent:claude-acp:files:0", type: "files", label: "Claude files" },
    {
      method_id: "agent:claude-acp:env:ANTHROPIC_API_KEY",
      type: "env",
      env_var: "ANTHROPIC_API_KEY",
    },
  ],
};

const CODEX_SPEC: RemoteAuthSpec = {
  id: "codex-acp",
  display_name: "Codex",
  methods: [{ method_id: "agent:codex-acp:files:0", type: "files", label: "Codex files" }],
};

const METHODLESS_SPEC: RemoteAuthSpec = {
  id: "mock-agent",
  display_name: "Mock",
  methods: [],
};

const AUTH_SPECS = [CLAUDE_SPEC, CODEX_SPEC, METHODLESS_SPEC];

const CLAUDE = { agent_name: "claude-acp" };

function pluginProfile(
  config: Record<string, string> = {},
): Pick<ExecutorProfile, "config" | "executor_type"> {
  return { executor_type: "plugin_remote", config };
}

describe("isAgentConfiguredOnExecutor on plugin remote profiles", () => {
  // @covers AC-EXECUTORS-PLUGIN-001.9
  it("allows a catalogued agent on an empty plugin profile", () => {
    expect(isAgentConfiguredOnExecutor(CLAUDE, pluginProfile(), AUTH_SPECS)).toBe(true);
  });

  it.each([
    ["blank fields", { remote_credentials: "", remote_auth_secrets: "" }],
    ["serialized empty collections", { remote_credentials: "[]", remote_auth_secrets: "{}" }],
    [
      "null and empty secret bindings",
      {
        remote_auth_secrets:
          '{"agent:claude-acp:env:ANTHROPIC_API_KEY":null,"agent:codex-acp:env:OPENAI_API_KEY":""}',
      },
    ],
    [
      "unrelated plugin settings",
      {
        auth_mode: "managed",
        agent_config_bundles: '["bundle-1"]',
        git_user_name: "Ada",
        git_user_email: "ada@example.com",
      },
    ],
  ])("allows a catalogued agent with %s", (_label, config) => {
    expect(isAgentConfiguredOnExecutor(CLAUDE, pluginProfile(config), AUTH_SPECS)).toBe(true);
  });

  it("blocks when any file method is selected, even for another agent", () => {
    expect(
      isAgentConfiguredOnExecutor(
        CLAUDE,
        pluginProfile({ remote_credentials: '["agent:codex-acp:files:0"]' }),
        AUTH_SPECS,
      ),
    ).toBe(false);
    expect(
      isAgentConfiguredOnExecutor(
        CLAUDE,
        pluginProfile({ remote_credentials: '["git-auth"]' }),
        AUTH_SPECS,
      ),
    ).toBe(false);
  });

  it("blocks when any non-empty secret is bound, even for another agent", () => {
    expect(
      isAgentConfiguredOnExecutor(
        CLAUDE,
        pluginProfile({
          remote_auth_secrets:
            '{"agent:claude-acp:env:ANTHROPIC_API_KEY":null,"agent:codex-acp:env:OPENAI_API_KEY":"secret-1"}',
        }),
        AUTH_SPECS,
      ),
    ).toBe(false);
    expect(
      isAgentConfiguredOnExecutor(
        CLAUDE,
        pluginProfile({ remote_auth_secrets: '{"gh_cli_env":"secret-1"}' }),
        AUTH_SPECS,
      ),
    ).toBe(false);
  });

  it("still allows matching file and env selections", () => {
    expect(
      isAgentConfiguredOnExecutor(
        CLAUDE,
        pluginProfile({ remote_credentials: '["agent:claude-acp:files:0"]' }),
        AUTH_SPECS,
      ),
    ).toBe(true);
    expect(
      isAgentConfiguredOnExecutor(
        CLAUDE,
        pluginProfile({
          remote_auth_secrets: '{"agent:claude-acp:env:ANTHROPIC_API_KEY":"secret-1"}',
        }),
        AUTH_SPECS,
      ),
    ).toBe(true);
  });

  it("keeps uncatalogued agents ineligible on an empty plugin profile", () => {
    expect(
      isAgentConfiguredOnExecutor({ agent_name: "copilot" }, pluginProfile(), AUTH_SPECS),
    ).toBe(false);
  });

  it("keeps methodless catalogued agents eligible on an empty plugin profile", () => {
    expect(
      isAgentConfiguredOnExecutor({ agent_name: "mock-agent" }, pluginProfile(), AUTH_SPECS),
    ).toBe(true);
  });
});

describe("isAgentConfiguredOnExecutor with malformed plugin selections", () => {
  it.each([
    ["malformed credentials JSON", { remote_credentials: "{" }],
    ["malformed secrets JSON", { remote_auth_secrets: "{" }],
    ["object-shaped credentials", { remote_credentials: "{}" }],
    ["array-shaped secrets", { remote_auth_secrets: "[]" }],
    [
      "a non-string secret binding",
      { remote_auth_secrets: '{"agent:claude-acp:env:ANTHROPIC_API_KEY":7}' },
    ],
  ])("never grants the exception for %s", (_label, config) => {
    expect(() =>
      isAgentConfiguredOnExecutor(CLAUDE, pluginProfile(config), AUTH_SPECS),
    ).not.toThrow();
    expect(isAgentConfiguredOnExecutor(CLAUDE, pluginProfile(config), AUTH_SPECS)).toBe(false);
  });
});

describe("isAgentConfiguredOnExecutor on other executors", () => {
  it("keeps local executors eligible without an auth spec", () => {
    expect(
      isAgentConfiguredOnExecutor(
        { agent_name: "copilot" },
        { executor_type: "local", config: {} },
        AUTH_SPECS,
      ),
    ).toBe(true);
  });

  it.each(["local_docker", "remote_docker", "sprites", "k8s"] as const)(
    "keeps an empty %s profile ineligible",
    (executor_type) => {
      expect(isAgentConfiguredOnExecutor(CLAUDE, { executor_type, config: {} }, AUTH_SPECS)).toBe(
        false,
      );
    },
  );
});

// @covers AC-AGENTS-REMOTE-AUTH-ADMISSION-002.1
// @covers AC-AGENTS-REMOTE-AUTH-ADMISSION-002.2
// @covers AC-AGENTS-REMOTE-AUTH-ADMISSION-002.3
it("accepts profile credentials and checks every enabled candidate", () => {
  const key = "ANTHROPIC_API_KEY";
  const first = { ...CLAUDE, id: "first", auth_env: [{ key, secret_id: "one" }] };
  const second = { ...first, id: "second", auth_env: [{ key, has_literal: true }] };
  const dynamic = {
    agent_name: "dynamic",
    kind: "dynamic" as const,
    candidate_profile_ids: ["first", "second"],
  };
  const docker = { executor_type: "local_docker" as const, config: {} };
  const configured = {
    ...docker,
    config: {
      remote_credentials: JSON.stringify([CLAUDE_SPEC.methods[0].method_id]),
      remote_auth_secrets: JSON.stringify({ [CLAUDE_SPEC.methods[1].method_id]: "one" }),
    },
  };
  expect(isAgentConfiguredOnExecutor(first, docker, AUTH_SPECS)).toBe(true);
  expect(isAgentConfiguredOnExecutor(second, docker, AUTH_SPECS)).toBe(true);
  expect(isAgentConfiguredOnExecutor(first, configured, AUTH_SPECS)).toBe(true);
  expect(isAgentConfiguredOnExecutor(second, configured, AUTH_SPECS)).toBe(false);
  expect(
    isAgentConfiguredOnExecutor(
      { ...first, auth_env: [{ key, secret_id: "two" }] },
      configured,
      AUTH_SPECS,
    ),
  ).toBe(false);
  expect(
    isAgentConfiguredOnExecutor(
      first,
      { ...docker, config: { remote_credentials: "{" } },
      AUTH_SPECS,
    ),
  ).toBe(false);
  expect(isAgentConfiguredOnExecutor(dynamic, docker, AUTH_SPECS, [first, second])).toBe(true);
  expect(isAgentConfiguredOnExecutor(dynamic, configured, AUTH_SPECS, [first, second])).toBe(false);
  expect(
    isAgentConfiguredOnExecutor({ ...dynamic, candidate_profile_ids: [] }, docker, AUTH_SPECS, [
      first,
    ]),
  ).toBe(false);
  for (const inventory of [
    [first],
    [first, { ...second, enabled: false }],
    [first, { ...dynamic, id: "second" }],
    [first, { ...second, auth_env: [{ key: "OTHER", has_literal: true }] }],
  ]) {
    expect(isAgentConfiguredOnExecutor(dynamic, docker, AUTH_SPECS, inventory)).toBe(false);
  }
});
