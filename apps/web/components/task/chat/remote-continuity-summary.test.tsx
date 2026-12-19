import { describe, expect, it } from "vitest";
import type { RecoverySummary, TaskSession } from "@/lib/types/http";
import { summarizeRecoveryView } from "./remote-continuity-view";

const baseSummary: RecoverySummary = {
  task_id: "task-1",
  session_id: "session-1",
  generation: 2,
  revision: 4,
  workspace_lifetime: "resource",
  output_recovery: "journaled",
  offline_cancellation: "supported",
  connection: "connected",
  history_integrity: "verified",
  turn_disposition: "running",
  safe_action: "none",
};

function startingSession(
  overrides: Partial<TaskSession> = {},
): Pick<TaskSession, "state" | "metadata" | "error_message"> &
  Partial<Pick<TaskSession, "session_recovery_blocks">> {
  return {
    state: "STARTING",
    metadata: { agent_start_attempt_id: "attempt-1" },
    error_message: "",
    ...overrides,
  };
}

// @covers AC-PLATFORM-REMOTE-CONTINUITY-005.4, AC-PLATFORM-REMOTE-CONTINUITY-005.5
describe("remote continuity view", () => {
  it("defers preparing summaries to the existing startup progress", () => {
    const summary = { ...baseSummary, connection: "preparing" } as RecoverySummary;
    const view = summarizeRecoveryView(startingSession(), summary, true);
    expect(view.shouldRender).toBe(false);
    expect(view.showResume).toBe(false);
    expect(view.showDetails).toBe(false);
  });

  it("suppresses stale stopped, unverified advice and Resume during a fresh launch", () => {
    const stale = {
      ...baseSummary,
      launch_attempt_id: "attempt-old",
      connection: "stopped",
      history_integrity: "unverified",
      safe_action: "resume",
    } as RecoverySummary;
    const view = summarizeRecoveryView(startingSession(), stale, true);
    expect(view.shouldRender).toBe(false);
    expect(view.showResume).toBe(false);
    expect(view.adviceKey).toBeNull();
  });

  it("suppresses a launch-tagged recovery summary before a CREATED session's first launch", () => {
    const freshSession = startingSession({ state: "CREATED", metadata: {} });
    const stale = {
      ...baseSummary,
      launch_attempt_id: "previous-launch",
      connection: "stopped",
      history_integrity: "unverified",
      safe_action: "resume",
    } as RecoverySummary;

    const view = summarizeRecoveryView(freshSession, stale, true);

    expect(view.shouldRender).toBe(false);
    expect(view.showResume).toBe(false);
    expect(view.showDetails).toBe(false);
  });

  it("does not reuse a prior launch's Resume after setup fails before an agent attempt", () => {
    const failedPreparation = startingSession({
      state: "FAILED",
      metadata: {},
      error_message: "Environment preparation failed",
    });
    const stale = {
      ...baseSummary,
      launch_attempt_id: "previous-launch",
      connection: "stopped",
      history_integrity: "unverified",
      safe_action: "resume",
    } as RecoverySummary;

    const view = summarizeRecoveryView(failedPreparation, stale, true);

    expect(view.shouldRender).toBe(false);
    expect(view.showResume).toBe(false);
  });
});

describe("remote continuity attempt association", () => {
  it("keeps a previous attempt summary hidden after the fresh session attaches", () => {
    const stale = {
      ...baseSummary,
      launch_attempt_id: "attempt-old",
      connection: "stopped",
      history_integrity: "unverified",
      safe_action: "resume",
    } as RecoverySummary;
    const attachedSession = startingSession({ state: "WAITING_FOR_INPUT" });
    const staleView = summarizeRecoveryView(attachedSession, stale, true);
    expect(staleView.shouldRender).toBe(false);
    expect(staleView.showResume).toBe(false);

    const current = { ...stale, launch_attempt_id: "attempt-1" };
    const currentView = summarizeRecoveryView(attachedSession, current, true);
    expect(currentView.shouldRender).toBe(true);
    expect(currentView.showResume).toBe(true);
  });

  it("keeps current recovery visible during a start and avoids duplicate Resume", () => {
    const recovering = startingSession({
      metadata: {
        agent_start_attempt_id: "attempt-1",
        agent_delivery_recovery: { phase: "reconnecting" },
      },
    });
    const stale = {
      ...baseSummary,
      launch_attempt_id: "attempt-old",
      connection: "stopped",
      safe_action: "resume",
    } as RecoverySummary;
    const view = summarizeRecoveryView(recovering, stale, true);
    expect(view.shouldRender).toBe(true);
    expect(view.adviceKey).toBe("task:recoveryReconnectingAdvice");
    expect(view.showDetails).toBe(true);
    expect(view.showResume).toBe(false);
  });

  it("preserves explicit data loss while a new agent is starting", () => {
    const lost = {
      ...baseSummary,
      connection: "stopped",
      workspace_lost: true,
      safe_action: "start_fresh",
    } as RecoverySummary;
    const view = summarizeRecoveryView(startingSession(), lost, true);
    expect(view.shouldRender).toBe(true);
    expect(view.adviceKey).toBe("task:recoveryWorkspaceLostAdvice");
    expect(view.showStartFresh).toBe(false);
  });

  it("hides healthy chat status when the cloud is available and uses Connected as fallback", () => {
    const session = startingSession({ state: "RUNNING", metadata: {} });
    expect(summarizeRecoveryView(session, baseSummary, true).shouldRender).toBe(false);
    expect(summarizeRecoveryView(session, baseSummary, false)).toMatchObject({
      shouldRender: true,
      connectedFallback: true,
      showDetails: true,
    });
  });

  it("keeps terminal launch errors visible", () => {
    const failedSession = startingSession({ state: "FAILED", error_message: "Launch failed" });
    expect(summarizeRecoveryView(failedSession, null, true).shouldRender).toBe(true);
  });
});
