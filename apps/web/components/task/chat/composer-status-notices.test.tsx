import { cleanup, fireEvent, render, screen } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import type { RecoverySummary } from "@/lib/types/http";
import { StateProvider } from "@/components/state-provider";
import type { ChatPanelState } from "./use-chat-panel-state";
import { ComposerStatusNotices } from "./composer-status-notices";

const dockview = vi.hoisted(() => ({ addEnvironmentPanel: vi.fn() }));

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
