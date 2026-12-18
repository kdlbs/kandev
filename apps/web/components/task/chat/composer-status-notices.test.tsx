import { fireEvent, render, screen } from "@testing-library/react";
import { describe, expect, it, vi } from "vitest";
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

function renderNotice() {
  const panelState = {
    resolvedSessionId: SESSION_ID,
    session: { id: SESSION_ID, task_id: "task-1" },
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
          environmentFreshnessBySession: {
            [SESSION_ID]: {
              status: "ready",
              environment: true,
              recorded: true,
              keys: [{ key: "PRIVATE_KEY", change: "changed" }],
              identity: "environment-1:execution-1",
              lastKnownPending: false,
            },
          },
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

    expect(screen.getByTestId("env-chat-warning")).toBeTruthy();
    expect(screen.queryByText("PRIVATE_KEY")).toBeNull();
    fireEvent.click(screen.getByTestId("env-chat-warning-open"));
    expect(dockview.addEnvironmentPanel).toHaveBeenCalledTimes(1);
  });
});
