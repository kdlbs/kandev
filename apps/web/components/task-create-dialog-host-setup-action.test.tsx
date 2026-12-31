import { cleanup, render, screen } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { TaskHostSetupAction } from "./task-create-dialog-host-setup-action";

const CLAUDE_ACP = "claude-acp";
const SCRATCH_HINT = "A scratch workspace will be created.";

const mocks = vi.hoisted(() => ({
  checks: {} as Record<string, unknown>,
  checkSignIn: vi.fn(async () => undefined),
  state: {} as Record<string, unknown>,
}));

vi.mock("@/components/state-provider", () => ({
  useAppStore: (selector: (state: Record<string, unknown>) => unknown) => selector(mocks.state),
}));
vi.mock("@/hooks/domains/auth/use-is-admin", () => ({ useIsAdmin: () => true }));
vi.mock("@/hooks/domains/settings/use-agent-setup", () => ({
  useAgentSetup: () => ({ checks: mocks.checks, checkSignIn: mocks.checkSignIn }),
}));
vi.mock("@/hooks/domains/settings/use-available-agents", () => ({
  useRefreshAvailableAgents: () => async () => {},
}));
vi.mock("@/components/settings/agent-sign-in-action", () => ({
  AgentSignInAction: ({
    agentName,
    displayName,
    showSignIn,
  }: {
    agentName: string;
    displayName: string;
    showSignIn: boolean;
  }) =>
    showSignIn ? (
      <button
        type="button"
        data-testid={`host-setup-sign-in-${agentName}`}
        aria-label={`Sign in: ${displayName}`}
      >
        Sign in
      </button>
    ) : null,
}));

function hostState(
  overrides: {
    profileAgent?: string;
    configuredAgent?: string;
    setupState?: "sign_in_required" | "ready";
  } = {},
) {
  const profileAgent = overrides.profileAgent ?? CLAUDE_ACP;
  const configuredAgent = overrides.configuredAgent ?? CLAUDE_ACP;
  return {
    agentProfiles: {
      items: [
        {
          id: "profile-1",
          label: "Claude",
          agent_id: "agent-1",
          agent_name: profileAgent,
          kind: "concrete",
          cli_passthrough: false,
        },
      ],
    },
    settingsAgents: {
      items: [
        {
          id: "agent-1",
          name: configuredAgent,
          profiles: [
            {
              id: "profile-1",
              kind: "concrete",
              cliPassthrough: false,
              cliFlags: [],
              envVars: [],
              commandPrefix: "",
              providerKind: "native",
            },
          ],
        },
      ],
    },
    executors: {
      items: [
        {
          id: "exec-1",
          type: "local",
          profiles: [{ id: "exec-profile-1", executor_id: "exec-1", env_vars: [] }],
        },
      ],
    },
    availableAgents: {
      items: [
        {
          name: configuredAgent,
          display_name: "Claude",
          available: true,
          host_setup: {
            state: overrides.setupState ?? "sign_in_required",
            reason_code: "not_signed_in",
          },
          model_config: { runtime_variant: "cli" },
        },
      ],
    },
  };
}

beforeEach(() => {
  vi.clearAllMocks();
  mocks.checks = {};
  mocks.state = hostState();
});

afterEach(cleanup);

describe("TaskHostSetupAction", () => {
  it("shows one footer sign-in note and button, hiding the workspace hint", () => {
    render(
      <TaskHostSetupAction
        triggerId="agent-trigger"
        profile={{
          id: "profile-1",
          label: "Claude",
          agent_id: "agent-1",
          agent_name: CLAUDE_ACP,
          kind: "concrete",
          cli_passthrough: false,
        }}
        agentProfileId="profile-1"
        executorProfileId="exec-profile-1"
        repositories={[]}
        executorHint={SCRATCH_HINT}
        executorSourceNotice="Clone source notice"
        className="md:self-center"
      />,
    );

    expect(screen.getByTestId("task-agent-host-setup")).toBeTruthy();
    expect(screen.getByTestId("task-agent-host-setup-message").textContent).toBe(
      "Claude is not signed in.",
    );
    expect(screen.getAllByRole("button", { name: "Sign in: Claude" })).toHaveLength(1);
    expect(screen.queryByText(SCRATCH_HINT)).toBeNull();
    expect(screen.getByText("Clone source notice")).toBeTruthy();
  });

  it("keeps the supporting notice when the selected profile is not a host setup agent", () => {
    mocks.state = hostState({ profileAgent: "mock-agent", configuredAgent: "mock-agent" });
    render(
      <TaskHostSetupAction
        triggerId="agent-trigger"
        profile={{
          id: "profile-1",
          label: "Mock",
          agent_id: "agent-1",
          agent_name: "mock-agent",
          kind: "concrete",
          cli_passthrough: false,
        }}
        agentProfileId="profile-1"
        executorProfileId="exec-profile-1"
        repositories={[]}
        executorHint={SCRATCH_HINT}
        executorSourceNotice="Clone source notice"
      />,
    );

    expect(screen.queryByTestId("task-agent-host-setup")).toBeNull();
    expect(screen.getByText(SCRATCH_HINT)).toBeTruthy();
    expect(screen.getByText("Clone source notice")).toBeTruthy();
  });

  it("keeps the workspace hint once host sign-in is confirmed", () => {
    mocks.state = hostState({ setupState: "ready" });
    render(
      <TaskHostSetupAction
        triggerId="agent-trigger"
        profile={{
          id: "profile-1",
          label: "Claude",
          agent_id: "agent-1",
          agent_name: CLAUDE_ACP,
          kind: "concrete",
          cli_passthrough: false,
        }}
        agentProfileId="profile-1"
        executorProfileId="exec-profile-1"
        repositories={[]}
        executorHint={SCRATCH_HINT}
        executorSourceNotice="Clone source notice"
      />,
    );

    expect(screen.queryByTestId("task-agent-host-setup")).toBeNull();
    expect(screen.getByText(SCRATCH_HINT)).toBeTruthy();
    expect(screen.getByText("Clone source notice")).toBeTruthy();
  });
});

describe("TaskHostSetupAction for agents without a host check", () => {
  const AGENT = "antigravity-acp";

  function renderSignedOut({ executorType = "local", envKey = "" } = {}) {
    const state = hostState({ profileAgent: AGENT, configuredAgent: AGENT });
    state.availableAgents.items[0].model_config = {
      runtime_variant: "cli",
      status: "auth_required",
    } as { runtime_variant: string };
    state.executors.items[0].type = executorType;
    state.settingsAgents.items[0].profiles[0].envVars = (
      envKey ? [{ key: envKey }] : []
    ) as never[];
    mocks.state = state;
    render(
      <TaskHostSetupAction
        triggerId="agent-trigger"
        profile={state.agentProfiles.items[0] as never}
        agentProfileId="profile-1"
        executorProfileId="exec-profile-1"
        repositories={[]}
        executorHint={SCRATCH_HINT}
      />,
    );
  }

  it("offers Sign in when the capability probe reports a missing login", () => {
    renderSignedOut();

    expect(screen.getByTestId(`host-setup-sign-in-${AGENT}`)).toBeTruthy();
    expect(screen.queryByText(SCRATCH_HINT)).toBeNull();
  });

  it.each([
    ["a remote executor", { executorType: "ssh" }],
    ["a profile with its own API key", { envKey: "GEMINI_API_KEY" }],
  ])("offers nothing for %s", (_, options) => {
    renderSignedOut(options);

    expect(screen.queryByTestId(`host-setup-sign-in-${AGENT}`)).toBeNull();
    expect(screen.getByText(SCRATCH_HINT)).toBeTruthy();
  });
});

describe("TaskHostSetupAction while retrying an unverified check", () => {
  it.each(["checking", "failed"])("does not claim a missing sign-in when %s", (status) => {
    mocks.checks = {
      [CLAUDE_ACP]: { status, setup: { state: "unverified", reason_code: "probe_failed" } },
    };
    render(
      <TaskHostSetupAction
        triggerId="agent-trigger"
        profile={hostState().agentProfiles.items[0] as never}
        agentProfileId="profile-1"
        executorProfileId="exec-profile-1"
        repositories={[]}
      />,
    );

    expect(screen.getByTestId("task-agent-host-setup-message").textContent).toBe(
      "Unable to verify sign-in",
    );
    expect(screen.queryByTestId(`host-setup-sign-in-${CLAUDE_ACP}`)).toBeNull();
  });
});
