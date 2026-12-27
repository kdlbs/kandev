import { describe, expect, it } from "vitest";
import type { AgentProfile } from "@/lib/types/agent-profile";
import type { Agent, AvailableAgent, Executor, Repository } from "@/lib/types/http";
import type { AgentProfileOption } from "@/lib/state/slices/settings/types";
import { matchesTaskHostSetupContext } from "./task-host-setup-context";

const PROFILE_ID = "claude-profile";
const EXECUTOR_PROFILE_ID = "worktree-profile";

function args(
  overrides: {
    profile?: Partial<AgentProfile>;
    executorType?: string;
    executorEnvVars?: Array<{ key: string }>;
    available?: boolean;
    setupState?: "ready" | "sign_in_required" | "unverified";
    selectedRepositories?: Array<{ repositoryId?: string; localPath?: string }>;
    repositoryBindings?: Array<{ key: string; secret_id: string }>;
    includeSelectedRepository?: boolean;
  } = {},
) {
  const option: AgentProfileOption = {
    id: PROFILE_ID,
    label: "Claude Code • Default",
    agent_id: "agent-claude",
    agent_name: "claude-acp",
    kind: "concrete",
    cli_passthrough: false,
  };
  const profile = {
    id: PROFILE_ID,
    kind: "concrete",
    cliPassthrough: false,
    cliFlags: [],
    envVars: [],
    ...overrides.profile,
  } as AgentProfile;
  const configuredAgent = {
    id: "agent-claude",
    name: "claude-acp",
    profiles: [profile],
  } as unknown as Agent;
  const executor = {
    id: "executor",
    name: "Local",
    type: overrides.executorType ?? "local",
    status: "available",
    is_system: true,
    profiles: [
      {
        id: EXECUTOR_PROFILE_ID,
        executor_id: "executor",
        name: "Worktree",
        env_vars: overrides.executorEnvVars ?? [],
        prepare_script: "",
        cleanup_script: "",
        created_at: "",
        updated_at: "",
      },
    ],
    created_at: "",
    updated_at: "",
  } as unknown as Executor;
  const availableAgent = {
    name: "claude-acp",
    available: overrides.available ?? true,
    host_setup: {
      state: overrides.setupState ?? "sign_in_required",
      reason_code: overrides.setupState ?? "sign_in_required",
      scope: "kandev_server",
    },
  } as unknown as AvailableAgent;
  const repositories =
    overrides.includeSelectedRepository === false
      ? []
      : [
          {
            id: "repo-1",
            secret_bindings: overrides.repositoryBindings ?? [],
          } as unknown as Repository,
        ];

  return {
    profileId: PROFILE_ID,
    executorProfileId: EXECUTOR_PROFILE_ID,
    profiles: [option],
    configuredAgents: [configuredAgent],
    executors: [executor],
    availableAgents: [availableAgent],
    selectedRepositories: overrides.selectedRepositories ?? [],
    repositories,
  };
}

describe("matchesTaskHostSetupContext", () => {
  it("accepts a concrete default-credential profile on the local host executor", () => {
    expect(matchesTaskHostSetupContext(args())).toBe(true);
  });

  it.each(["local_pc", "worktree"])("accepts the %s host executor", (executorType) => {
    expect(matchesTaskHostSetupContext(args({ executorType }))).toBe(true);
  });

  it.each(["ssh", "local_docker", "remote_docker", "plugin_remote"])(
    "rejects host readiness for the %s executor",
    (executorType) => {
      expect(matchesTaskHostSetupContext(args({ executorType }))).toBe(false);
    },
  );

  it("rejects a profile that changes its provider, runtime, or credential store", () => {
    expect(
      matchesTaskHostSetupContext(args({ profile: { providerKind: "openai_compatible" } })),
    ).toBe(false);
    expect(matchesTaskHostSetupContext(args({ profile: { commandPrefix: "sandbox --" } }))).toBe(
      false,
    );
    expect(
      matchesTaskHostSetupContext(args({ profile: { envVars: [{ key: "CLAUDE_CONFIG_DIR" }] } })),
    ).toBe(false);
    expect(
      matchesTaskHostSetupContext(
        args({ profile: { envVars: [{ key: "CLAUDE_CODE_OAUTH_TOKEN" }] } }),
      ),
    ).toBe(false);
  });

  it("rejects executor credential overrides and incomplete host evidence", () => {
    expect(matchesTaskHostSetupContext(args({ executorEnvVars: [{ key: "HOME" }] }))).toBe(false);
    expect(
      matchesTaskHostSetupContext(args({ executorEnvVars: [{ key: "CLAUDE_CODE_OAUTH_TOKEN" }] })),
    ).toBe(false);
    expect(matchesTaskHostSetupContext(args({ available: false }))).toBe(false);
    expect(matchesTaskHostSetupContext(args({ setupState: "unverified" }))).toBe(true);
  });

  it.each([
    "CLAUDE_CODE_USE_BEDROCK",
    "CLAUDE_CODE_USE_VERTEX",
    "CLAUDE_CODE_USE_FOUNDRY",
    "CODEX_PATH",
  ])("rejects host readiness when the profile routes Claude through %s", (key) => {
    expect(matchesTaskHostSetupContext(args({ profile: { envVars: [{ key }] } }))).toBe(false);
  });

  it("rejects host readiness when a selected repository contributes credentials", () => {
    expect(
      matchesTaskHostSetupContext(
        args({
          selectedRepositories: [{ repositoryId: "repo-1" }],
          repositoryBindings: [{ key: "ANTHROPIC_API_KEY", secret_id: "secret-1" }],
        }),
      ),
    ).toBe(false);
  });

  it("rejects host readiness when selected repository credential evidence is unavailable", () => {
    expect(
      matchesTaskHostSetupContext(
        args({
          selectedRepositories: [{ repositoryId: "repo-missing" }],
          includeSelectedRepository: false,
        }),
      ),
    ).toBe(false);
  });

  it("rejects host readiness for an unmatched local path", () => {
    expect(
      matchesTaskHostSetupContext(
        args({
          selectedRepositories: [{ localPath: "/work/repo/" }],
          includeSelectedRepository: false,
        }),
      ),
    ).toBe(false);
  });
});
