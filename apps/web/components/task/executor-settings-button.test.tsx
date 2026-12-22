import { cleanup, fireEvent, render, screen } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import { SpriteFocusContext } from "./sprite-focus-context";
import type { SessionPrepareState } from "@/lib/state/slices/session-runtime/types";

// Constants declared before mocks so the mocked factories can reference them without
// hoisting-related TDZ pitfalls.
const SESSION_ID = "session-1";
const TASK_ID = "task-1";
const CLOUD_ICON_TEST_ID = "executor-status-cloud-icon";
const STEP_CREATE_SANDBOX = "Creating cloud sandbox";
const PREPARE_STATUS_TESTID = "executor-prepare-status";
const SETTINGS_BUTTON_TESTID = "executor-settings-button";
const RESET_ENV_TESTID = "executor-settings-reset";
const POD_NAME = "kandev-pod-1";
const BRANCH_PUSH_HINT =
  "Push your branch to its remote in the confirmation dialog to preserve committed work before resetting.";
const SPRITES_ENV = { executor_type: "sprites", sandbox_id: "kandev-abc" };
const SPRITES_WORKTREE_ENV = { ...SPRITES_ENV, worktree_path: "/tmp/worktree" };
const DOCKER_ENV = { executor_type: "local_docker", container_id: "abcdef" };
const KUBERNETES_ENV = {
  executor_type: "k8s",
  executor_id: "executor-1",
  executor_profile_id: "profile-1",
};
const mockStoreApi = vi.hoisted(() => ({ current: { getState: () => ({}) } }));

type MockEnv = {
  executor_type: string;
  sandbox_id?: string;
  container_id?: string;
  worktree_path?: string;
  executor_id?: string;
  executor_profile_id?: string;
};

let mockPrepareState: SessionPrepareState | null = null;
let mockSessionState: string | null = null;
let mockRecoverySummary: Record<string, unknown> | null = null;
let mockEnv: MockEnv | null = null;
let mockTouchDrawer = false;
let mockKubernetesSession = {
  session_id: "session-1",
  task_id: "task-1",
  pod_name: POD_NAME,
  pod_phase: "Running",
  container_state: "running",
  restarts: 0,
  workspace_kind: "empty_dir",
  failure_reason: undefined as string | undefined,
};

const renderButton = (remoteExecutorType?: string) => {
  render(
    <ExecutorSettingsButton
      taskId={TASK_ID}
      sessionId={SESSION_ID}
      remoteExecutorType={remoteExecutorType}
    />,
  );
};

const openSettingsButton = () => fireEvent.click(screen.getByTestId(SETTINGS_BUTTON_TESTID));

const flushTicks = () => Promise.resolve().then(() => Promise.resolve());

afterEach(() => {
  cleanup();
  mockStoreApi.current = { getState: () => ({}) };
  mockPrepareState = null;
  mockSessionState = null;
  mockRecoverySummary = null;
  mockEnv = null;
  mockTouchDrawer = false;
  mockKubernetesSession = {
    session_id: "session-1",
    task_id: "task-1",
    pod_name: POD_NAME,
    pod_phase: "Running",
    container_state: "running",
    restarts: 0,
    workspace_kind: "empty_dir",
    failure_reason: undefined,
  };
});

vi.mock("@/components/state-provider", () => ({
  useAppStore: (selector: (state: Record<string, unknown>) => unknown) =>
    selector({
      prepareProgress: {
        bySessionId: mockPrepareState ? { [mockPrepareState.sessionId]: mockPrepareState } : {},
      },
      taskSessions: {
        items:
          mockSessionState || mockRecoverySummary
            ? {
                [SESSION_ID]: {
                  id: SESSION_ID,
                  task_id: TASK_ID,
                  state: mockSessionState,
                  recovery_summary: mockRecoverySummary,
                },
              }
            : {},
      },
      userSettings: { systemMetricsDisplay: { showInTopbar: false } },
      system: { metrics: null },
      kanbanMulti: { snapshots: [] },
      kanban: { tasks: [] },
      connection: { status: "connected" },
    }),
  useOptionalAppStoreApi: () => mockStoreApi.current,
}));

vi.mock("@/lib/api/domains/task-environment-api", () => ({
  fetchTaskEnvironmentLive: vi.fn().mockImplementation(async () => ({
    environment: mockEnv ?? { executor_type: "" },
    container: null,
  })),
  resetTaskEnvironment: vi.fn().mockResolvedValue({ success: true }),
}));

vi.mock("@/lib/api/domains/kubernetes-api", () => ({
  getKubernetesTaskSession: vi.fn().mockImplementation(async () => mockKubernetesSession),
}));

vi.mock("@/hooks/use-compact-task-chrome", () => ({
  useTouchDrawer: () => mockTouchDrawer,
}));

vi.mock("@/hooks/domains/session/use-reset-git-summary", () => ({
  useResetGitSummary: () => ({ uncommittedFiles: null, hasCommitsToPush: null }),
}));

vi.mock("./task-reset-env-confirm-dialog", () => ({
  TaskResetEnvConfirmDialog: () => null,
}));

vi.mock("@kandev/ui/tooltip", () => ({
  Tooltip: ({ children }: { children: React.ReactNode }) => <>{children}</>,
  TooltipContent: ({ children }: { children: React.ReactNode }) => <>{children}</>,
  TooltipTrigger: ({ children }: { children: React.ReactNode }) => <>{children}</>,
}));

import { ExecutorSettingsButton } from "./executor-settings-button";

describe("ExecutorSettingsButton icon states", () => {
  it("shows the cloud icon when the executor type is sprites", async () => {
    mockEnv = SPRITES_ENV;

    renderButton();
    await flushTicks();
    await flushTicks();

    expect(await screen.findByTestId(CLOUD_ICON_TEST_ID)).toBeTruthy();
  });

  it("shows the container icon for both docker variants", async () => {
    mockEnv = DOCKER_ENV;

    renderButton();
    await flushTicks();

    expect(await screen.findByTestId("executor-status-container-icon")).toBeTruthy();
  });

  it("keeps the cloud icon while the session environment query is loading", async () => {
    mockEnv = null;

    renderButton("sprites");
    await flushTicks();
    await flushTicks();

    expect(screen.getByTestId(CLOUD_ICON_TEST_ID)).toBeTruthy();
    expect(screen.queryByTestId("executor-status-box-icon")).toBeNull();
  });

  it("swaps to a spinner while the prepare progress is preparing", async () => {
    mockEnv = SPRITES_ENV;
    mockPrepareState = {
      sessionId: SESSION_ID,
      status: "preparing",
      steps: [{ name: STEP_CREATE_SANDBOX, status: "running" }],
    };

    renderButton();

    expect(screen.getByTestId("executor-settings-button-spinner")).toBeTruthy();
    expect(screen.queryByTestId(CLOUD_ICON_TEST_ID)).toBeNull();
  });
});

describe("ExecutorSettingsButton prepare status", () => {
  it("renders the preparing section with current step copy", async () => {
    mockPrepareState = {
      sessionId: SESSION_ID,
      status: "preparing",
      steps: [
        { name: STEP_CREATE_SANDBOX, status: "completed" },
        { name: "Uploading agent controller", status: "running" },
        { name: "Waiting for agent controller", status: "pending" },
      ],
    };

    renderButton();
    openSettingsButton();

    expect(await screen.findByTestId(PREPARE_STATUS_TESTID)).toHaveProperty(
      "dataset.phase",
      "preparing",
    );
    expect(screen.getByText(/Step 2 of 3: Uploading agent controller/)).toBeTruthy();
  });

  it("renders the fallback warning callout when the missing-sandbox notice is present", async () => {
    mockPrepareState = {
      sessionId: SESSION_ID,
      status: "preparing",
      steps: [
        {
          name: "Reconnecting cloud sandbox",
          status: "skipped",
          warning:
            "Previous sandbox is no longer available; provisioning a fresh one for this branch.",
        },
        { name: STEP_CREATE_SANDBOX, status: "running" },
      ],
    };

    renderButton();
    openSettingsButton();

    const status = await screen.findByTestId(PREPARE_STATUS_TESTID);
    expect(status.dataset.phase).toBe("preparing_fallback");
    expect(screen.getByTestId("executor-prepare-fallback-warning")).toBeTruthy();
  });

  it("renders the Resuming session row when session is STARTING with no prepare events", async () => {
    mockSessionState = "STARTING";

    renderButton();
    expect(screen.getByTestId("executor-settings-button-spinner")).toBeTruthy();
    openSettingsButton();

    const status = await screen.findByTestId(PREPARE_STATUS_TESTID);
    expect(status.dataset.phase).toBe("resuming");
    expect(screen.getByText("Resuming session")).toBeTruthy();
    expect(screen.getByText(/Reconnecting to the existing environment/)).toBeTruthy();
  });

  it("hides the prepare-status section once preparation completes", async () => {
    // The READY badge next to the executor name conveys ready-state; this dedicated
    // "Environment ready · 12s" row is redundant in the tooltip.
    mockPrepareState = {
      sessionId: SESSION_ID,
      status: "completed",
      steps: [{ name: STEP_CREATE_SANDBOX, status: "completed" }],
      durationMs: 12500,
    };

    renderButton();
    openSettingsButton();

    expect(screen.queryByTestId(PREPARE_STATUS_TESTID)).toBeNull();
    expect(screen.queryByText(/Environment ready/)).toBeNull();
  });
});

describe("ExecutorSettingsButton remote continuity facts", () => {
  const connectedSummary = {
    task_id: TASK_ID,
    session_id: SESSION_ID,
    generation: 1,
    revision: 1,
    workspace_lifetime: "resource",
    output_recovery: "journaled",
    offline_cancellation: "supported",
    connection: "connected",
    history_integrity: "verified",
    turn_disposition: "running",
    safe_action: "none",
    last_confirmed_sync_at: "2026-12-17T12:00:00.000Z",
  };

  it("shows the active session recovery facts in the environment disclosure", async () => {
    mockEnv = SPRITES_ENV;
    mockRecoverySummary = connectedSummary;

    renderButton();
    openSettingsButton();

    const facts = await screen.findByTestId("remote-continuity-facts");
    expect(facts.textContent ?? "").toContain("Connected");
    expect(facts.textContent ?? "").toContain("Last saved");
    expect(facts.textContent ?? "").toContain("Files stay until the workspace is removed");
    expect(facts.querySelector('[data-testid="remote-continuity-detail-connection"]')).toBeNull();
    expect(facts.compareDocumentPosition(screen.getByTestId(RESET_ENV_TESTID))).toBe(
      Node.DOCUMENT_POSITION_FOLLOWING,
    );
  });

  it("opens recovery facts and announces progress outside the disclosure", async () => {
    mockEnv = SPRITES_ENV;
    mockRecoverySummary = {
      ...connectedSummary,
      connection: "reconnecting",
      stage: "checking",
      last_progress_at: new Date().toISOString(),
    };
    renderButton();
    const trigger = screen.getByTestId(SETTINGS_BUTTON_TESTID);
    expect(screen.getByTestId("executor-recovery-progress").textContent).toBe(
      "Checking saved messages",
    );
    trigger.focus();
    fireEvent.click(trigger);
    const facts = await screen.findByTestId("remote-continuity-facts");
    expect(
      facts.querySelector('[data-testid="remote-continuity-detail-stage"]')?.textContent,
    ).toContain("Checking saved messages");
  });

  it.each([false, true])("keeps pending retry available for touch=%s", async (touch) => {
    mockTouchDrawer = touch;
    mockEnv = SPRITES_ENV;
    const retry = vi.fn();
    render(
      <SpriteFocusContext.Provider value={{ sessionId: SESSION_ID, phase: "pending", retry }}>
        <ExecutorSettingsButton taskId={TASK_ID} sessionId={SESSION_ID} />
      </SpriteFocusContext.Provider>,
    );
    fireEvent.click(screen.getByTestId(SETTINGS_BUTTON_TESTID));
    const button = await screen.findByRole("button", { name: "Retry" });
    expect(button.getAttribute("tabindex")).not.toBe("-1");
    expect(button.className).toContain("pointer-coarse:min-h-11");
    fireEvent.click(button);
    expect(retry).toHaveBeenCalledOnce();
  });

  it("clears summary facts when the selected session does not match", async () => {
    mockEnv = SPRITES_ENV;
    mockRecoverySummary = { ...connectedSummary, session_id: "session-old" };

    renderButton();
    openSettingsButton();
    await screen.findByTestId(RESET_ENV_TESTID);

    expect(screen.queryByTestId("remote-continuity-facts")).toBeNull();
  });
});

describe("ExecutorSettingsButton reset tooltip", () => {
  it("does not mention branch push in tooltip when no worktree path exists", async () => {
    mockEnv = SPRITES_ENV;

    renderButton();
    openSettingsButton();

    // Wait for env to load (cloud icon only renders once executor_type resolves)
    // and for HoverCardContent to open (reset button lives inside the popover).
    await screen.findByTestId(CLOUD_ICON_TEST_ID);
    await screen.findByTestId(RESET_ENV_TESTID);

    expect(screen.queryByText(BRANCH_PUSH_HINT)).toBeNull();
  });

  it("mentions branch push in tooltip when a worktree path exists", async () => {
    mockEnv = SPRITES_WORKTREE_ENV;

    renderButton();
    openSettingsButton();

    expect(await screen.findByText(BRANCH_PUSH_HINT)).toBeTruthy();
  });
});

describe("ExecutorSettingsButton Kubernetes disclosure", () => {
  it("shows Pod details and safe controls without generic reset", async () => {
    mockEnv = KUBERNETES_ENV;

    renderButton();
    openSettingsButton();

    expect(await screen.findByText(POD_NAME)).toBeTruthy();
    const actions = screen.getByTestId("executor-settings-kubernetes-actions");
    expect(screen.getByTestId("kubernetes-environment-summary").contains(actions)).toBe(true);
    const refresh = screen.getByTestId("executor-settings-refresh");
    expect(refresh.getAttribute("aria-label")).toBe("Refresh");
    expect(refresh.className).toContain("h-10");
    expect(refresh.className).toContain("w-10");
    const settings = screen.getByTestId("executor-settings-link");
    expect(settings.getAttribute("href")).toBe("/settings/executors/profile-1");
    expect(settings.getAttribute("aria-label")).toBe("Executor settings");
    expect(screen.queryByTestId(RESET_ENV_TESTID)).toBeNull();
  });

  it("opens the same disclosure in a touch Drawer with touch-sized controls", async () => {
    mockEnv = KUBERNETES_ENV;
    mockTouchDrawer = true;

    renderButton();
    const trigger = screen.getByRole("button", { name: /executor settings/i });
    expect(trigger.className).toContain("h-12");
    expect(trigger.className).toContain("w-12");
    fireEvent.click(trigger);

    expect(await screen.findByTestId("executor-settings-drawer")).toBeTruthy();
    expect(await screen.findByText(POD_NAME)).toBeTruthy();
    expect(screen.getByTestId("executor-settings-refresh").className).toContain("h-12");
    expect(screen.getByTestId("executor-settings-refresh").className).toContain("w-12");
    expect(screen.getByTestId("executor-settings-link").className).toContain("h-12");
    expect(screen.getByTestId("executor-settings-link").className).toContain("w-12");
  });

  it("uses the Pod-off package when the exact Kubernetes row reports failure", async () => {
    mockEnv = KUBERNETES_ENV;
    mockKubernetesSession = {
      ...mockKubernetesSession,
      pod_phase: "Failed",
      container_state: "terminated",
      failure_reason: "ImagePullBackOff",
    };

    renderButton();

    const icon = await screen.findByTestId("executor-status-kubernetes-icon");
    expect(icon.classList.contains("tabler-icon-package-off")).toBe(true);
  });
});
