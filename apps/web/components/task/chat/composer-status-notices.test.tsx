import { cleanup, fireEvent, render, screen } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import type { RecoverySummary } from "@/lib/types/http";
import { StateProvider } from "@/components/state-provider";
import type { ChatPanelState } from "./use-chat-panel-state";
import { ComposerStatusNotices } from "./composer-status-notices";

const dockview = vi.hoisted(() => ({ addEnvironmentPanel: vi.fn() }));
const recovery = vi.hoisted(() => ({ handleRecover: vi.fn(async () => true) }));

vi.mock("@/lib/state/dockview-store", () => ({
  useDockviewStore: (selector: (state: { addEnvironmentPanel: () => void }) => unknown) =>
    selector({ addEnvironmentPanel: dockview.addEnvironmentPanel }),
}));
vi.mock("@/hooks/use-responsive-breakpoint", () => ({
  useResponsiveBreakpoint: () => ({ isMobile: false }),
}));
vi.mock("@/components/task/plan-comment-migration-notice", () => ({
  PlanCommentMigrationNotice: () => null,
}));
vi.mock("@/components/task/environment-setup/use-environment-setup-task", () => ({
  useTaskEnvironmentSetup: () => ({ profileId: "profile-1", snapshot: { eligible: true } }),
}));
vi.mock("@/hooks/domains/session/use-session-recovery-actions", () => ({
  useSessionRecoveryActions: () => ({ handleRecover: recovery.handleRecover, busyAction: null }),
}));
vi.mock("./composer-agent-start-hint", () => ({ ComposerAgentStartHint: () => null }));
vi.mock("./dynamic-route-recovery", () => ({ DynamicRouteRecovery: () => null }));
vi.mock("./session-delivery-storage-notice", () => ({
  SessionDeliveryStorageNotice: () => null,
}));

const SESSION_ID = "session-1";
const WARNING_TEST_ID = "env-chat-warning";

afterEach(() => cleanup());

const VERIFIED_PENDING = {
  status: "ready",
  environment: true,
  recorded: true,
  keys: [{ key: "PRIVATE_KEY", change: "changed" }],
  identity: "environment-1:execution-1",
  lastKnownPending: false,
};

function renderNotice(
  sessionOverride?: Record<string, unknown>,
  freshness: Record<string, unknown> = VERIFIED_PENDING,
  saveSignal?: { taskEnvironmentId: string },
  prepareSteps: Array<Record<string, unknown>> = [],
  onSubmit = vi.fn(),
) {
  const panelState = {
    resolvedSessionId: SESSION_ID,
    session: { id: SESSION_ID, task_id: "task-1", ...sessionOverride },
    planCommentMigration: {},
  } as unknown as ChatPanelState;
  render(
    <StateProvider
      initialState={
        {
          tasks: { activeSessionId: SESSION_ID, activeTaskId: "task-1" },
          taskSessions: {
            items: {
              [SESSION_ID]: {
                id: SESSION_ID,
                task_id: "task-1",
                state: "running",
                task_environment_id: "environment-1",
              },
            },
          },
          prepareProgress: {
            bySessionId: {
              [SESSION_ID]: { sessionId: SESSION_ID, status: "completed", steps: prepareSteps },
            },
          },
          environmentFreshnessBySession: { [SESSION_ID]: freshness },
          environmentApplyPending: saveSignal ? { [SESSION_ID]: saveSignal } : {},
        } as never
      }
    >
      <ComposerStatusNotices
        panelState={panelState}
        showAgentStartHint={false}
        executorUnavailable={false}
        isRestarting={false}
        onSubmit={onSubmit}
      />
    </StateProvider>,
  );
}

describe("ComposerStatusNotices environment freshness", () => {
  it("shows a generic warning and opens Environment without exposing key names", () => {
    renderNotice();

    expect(screen.getByTestId(WARNING_TEST_ID)).toBeTruthy();
    expect(screen.queryByText("PRIVATE_KEY")).toBeNull();
    fireEvent.click(screen.getByTestId("env-chat-warning-open"));
    expect(dockview.addEnvironmentPanel).toHaveBeenCalledTimes(1);
  });

  it("does not offer Dismiss for a verified difference", () => {
    renderNotice();

    expect(screen.getByTestId(WARNING_TEST_ID).getAttribute("data-state")).toBe("pending");
    expect(screen.queryByTestId("env-chat-warning-dismiss")).toBeNull();
  });

  // @covers AC-WORKSPACES-TASK-ENV-MANAGER-010.6
  it("describes an unverified save and dismisses it for the current environment", () => {
    renderNotice(
      undefined,
      { ...VERIFIED_PENDING, recorded: false, keys: [] },
      { taskEnvironmentId: "environment-1" },
    );

    const warning = screen.getByTestId(WARNING_TEST_ID);
    expect(warning.getAttribute("data-state")).toBe("saved");
    expect(warning.textContent).toContain("You changed environment settings");
    fireEvent.click(screen.getByTestId("env-chat-warning-dismiss"));
    expect(screen.queryByTestId(WARNING_TEST_ID)).toBeNull();
  });
});

describe("ComposerStatusNotices active recovery", () => {
  it("renders one composer recovery notice for the selected session", () => {
    const summary: RecoverySummary = {
      task_id: "task-1",
      session_id: SESSION_ID,
      generation: 1,
      revision: 1,
      workspace_lifetime: "resource",
      output_recovery: "journaled",
      offline_cancellation: "supported",
      connection: "reconnecting",
      history_integrity: "unverified",
      turn_disposition: "unknown",
      safe_action: "none",
      stage: "waking",
      recheck_allowed: true,
    };
    renderNotice({ state: "WAITING_FOR_INPUT", recovery_summary: summary });
    expect(screen.getAllByTestId("remote-continuity-summary")).toHaveLength(1);
    expect(screen.getByTestId("remote-continuity-summary").getAttribute("data-send-blocked")).toBe(
      "true",
    );
  });
});

describe("ComposerStatusNotices provider wait", () => {
  it("shows why messages wait", () => {
    renderNotice({
      state: "WAITING_FOR_INPUT",
      metadata: {
        fixed_profile_resource_wait: {
          incarnation_id: "one",
          scope: "credential",
          code: "quota_limited",
          reset_at: "2999-01-01T00:00:00Z",
        },
      },
    });

    expect(screen.getByTestId("provider-wait-notice").getAttribute("data-kind")).toBe("quota");
  });
});

describe("ComposerStatusNotices prepare script failure", () => {
  it("shows the failure once and sends the fix request through the normal submit path", () => {
    const onSubmit = vi.fn();
    renderNotice(
      { state: "RUNNING", task_environment_id: "environment-1" },
      VERIFIED_PENDING,
      undefined,
      [
        {
          name: "Prepare script",
          kind: "prepare_script",
          status: "failed",
          output: "tool missing",
        },
      ],
      onSubmit,
    );

    expect(screen.getAllByTestId("prepare-script-failure-notice")).toHaveLength(1);
    expect(screen.getByTestId("prepare-script-failure-notice").textContent).toContain(
      "tool missing",
    );
    fireEvent.click(screen.getByTestId("prepare-failure-ask-agent"));
    expect(onSubmit).toHaveBeenCalledWith({
      message: expect.stringContaining("prepare script failed"),
    });
  });

  it("hides the ask action when the task has no setup capability", () => {
    renderNotice({ state: "RUNNING" }, VERIFIED_PENDING, undefined, [
      { name: "Prepare script", kind: "prepare_script", status: "failed", output: "tool missing" },
    ]);
    expect(screen.queryByTestId("prepare-failure-ask-agent")).toBeNull();
  });

  it("retries a stopped environment setup through session recovery", () => {
    recovery.handleRecover.mockClear();
    renderNotice({ state: "FAILED" }, VERIFIED_PENDING, undefined, [
      { name: "Required setup", kind: "prepare_script", status: "failed", output: "exit 1" },
    ]);
    fireEvent.click(screen.getByTestId("prepare-failure-retry"));
    expect(recovery.handleRecover).toHaveBeenCalledWith("resume");
  });
});
