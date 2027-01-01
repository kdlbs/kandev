import { afterEach, expect, it, vi } from "vitest";
import { cleanup, render, screen } from "@testing-library/react";
import { SessionRecoveryFeedback } from "./ensure-session-error";
import { TaskPageRecoveryFeedback } from "./task-page-feedback";

const startupBar = vi.hoisted(() => ({ visible: false }));
vi.mock("@/components/task/chat/startup-recovery-bar", () => ({
  useStartupRecoveryBar: () => startupBar.visible,
}));
vi.mock("@/components/task/chat/session-bootstrap-recovery-card", () => ({
  SessionBootstrapRecoveryCard: () => <div data-testid="bootstrap-recovery-card" />,
}));

afterEach(() => {
  cleanup();
  startupBar.visible = false;
});
const feedback = {
  error: "Session recovery failed",
  notice: null,
  onRetry: vi.fn(),
  recoveryFailure: {
    outcome: "recovery_failed" as const,
    resumeError: "Resume transport failed",
    restoreError: "Restore failed",
  },
};
// @covers AC-AGENTS-AGENT-RESUME-RUNTIME-RECOVERY-006.1
it("does not render a second recovery surface when Chat owns automatic feedback", () => {
  render(<SessionRecoveryFeedback {...feedback} ownedByChat />);
  expect(screen.queryByTestId("session-recovery-error")).toBeNull();
});
it("keeps the fallback when no composer owns recovery", () => {
  render(<SessionRecoveryFeedback {...feedback} ownedByChat={false} />);
  expect(screen.getByTestId("session-recovery-error")).toBeTruthy();
});
it("keeps status checking separate from a stopped agent", () => {
  render(
    <SessionRecoveryFeedback
      {...feedback}
      error={null}
      ownedByChat
      recoveryFailure={{ outcome: "status_unavailable", kind: "request", statusError: "Offline" }}
    />,
  );
  expect(screen.getByTestId("session-status-unavailable")).toBeTruthy();
});

it("keeps a failed status read reachable beside the startup row", () => {
  startupBar.visible = true;
  render(
    <TaskPageRecoveryFeedback
      ownedByChat
      taskId="task-1"
      sessionId="session-1"
      resumption={
        {
          ...feedback,
          error: null,
          recoveryFailure: {
            outcome: "status_unavailable",
            kind: "request",
            statusError: "Offline",
          },
        } as never
      }
      bootstrapRecoveryError={null}
      workspaceId={null}
      isPassthrough={false}
    />,
  );
  expect(screen.getByTestId("session-status-unavailable")).toBeTruthy();
});

it("shows fresh Sprite setup recovery before a passthrough runtime exists", () => {
  render(
    <TaskPageRecoveryFeedback
      ownedByChat
      taskId="task-1"
      sessionId="session-1"
      resumption={{} as never}
      bootstrapRecoveryError={{
        scope: "session",
        session_id: "session-1",
        stamp: "failure-1",
        occurred_at: "2026-12-21T00:00:00Z",
        phase: "bootstrap",
        preview: "The agent could not start.",
        causes: [
          {
            operation: "start",
            code: "unknown",
            reason: "sprite_controller_digest_mismatch",
          },
        ],
      }}
      workspaceId="workspace-1"
      isPassthrough={false}
    />,
  );

  expect(screen.getByTestId("bootstrap-recovery-card")).toBeTruthy();
});

it("leaves agent initialization failures on the existing stopped-session path", () => {
  render(
    <TaskPageRecoveryFeedback
      ownedByChat
      taskId="task-1"
      sessionId="session-1"
      resumption={{} as never}
      bootstrapRecoveryError={{
        scope: "session",
        session_id: "session-1",
        stamp: "failure-1",
        occurred_at: "2026-12-21T00:00:00Z",
        phase: "bootstrap",
        preview: "The agent could not start.",
      }}
      workspaceId="workspace-1"
      isPassthrough={false}
    />,
  );

  expect(screen.queryByTestId("bootstrap-recovery-card")).toBeNull();
});

it.each(["resuming", "idle"])("keeps Sprite focus in the header during %s", (resumptionState) => {
  const { container } = render(
    <TaskPageRecoveryFeedback
      taskId="task-1"
      sessionId="session-1"
      ownedByChat={false}
      bootstrapRecoveryError={null}
      workspaceId={null}
      isPassthrough={false}
      resumption={
        {
          sessionStatus: {
            executor_type: "sprites",
            session_id: "session-1",
            remote_state: "cold",
          },
          resumptionState,
          noticeKind: "sprite_pending",
          notice: "Checking after restart",
        } as never
      }
    />,
  );
  expect(container.textContent).toBe("");
});
