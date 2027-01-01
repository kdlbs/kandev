import { describe, expect, it } from "vitest";
import type { RecoverySummary, TaskSession } from "@/lib/types/http";
import { sessionId as makeSessionId, taskId as makeTaskId } from "@/lib/types/ids";
import {
  RECOVERY_NEXT_STEP_AFTER_MS,
  RECOVERY_SLOW_AFTER_MS,
  deriveRecoveryProgressFlow,
  isSessionGitReadPaused,
  hasUnconfirmedQueueDelivery,
  isSessionSubmissionBlocked,
  recoveryIndicatorForSession,
  recoveryProgressSignature,
  recoveryRefusalMessageKey,
} from "./session-recovery-flow";

const START = new Date("2026-12-23T10:00:00Z").getTime();

function summary(overrides: Partial<RecoverySummary> = {}): RecoverySummary {
  return {
    task_id: makeTaskId("task-1"),
    session_id: makeSessionId("session-1"),
    generation: 2,
    revision: 4,
    workspace_lifetime: "resource",
    output_recovery: "journaled",
    offline_cancellation: "supported",
    connection: "reconnecting",
    history_integrity: "verified",
    turn_disposition: "unknown",
    safe_action: "none",
    stage: "checking",
    recheck_allowed: true,
    last_progress_at: new Date(START).toISOString(),
    ...overrides,
  };
}

function session(
  overrides: Partial<TaskSession> = {},
): Pick<TaskSession, "id" | "task_id" | "state" | "metadata" | "error_message"> &
  Partial<Pick<TaskSession, "recovery_summary" | "session_recovery_blocks">> {
  return {
    id: makeSessionId("session-1"),
    task_id: makeTaskId("task-1"),
    state: "WAITING_FOR_INPUT",
    metadata: {},
    error_message: "",
    ...overrides,
  };
}

describe("recovery progress flow", () => {
  it("advances from progress to slow at 15 seconds and next-step at 60 seconds", () => {
    const initial = deriveRecoveryProgressFlow(summary(), { now: START });
    expect(initial.phase).toBe("progress");
    expect(initial.messageKey).toBe("task:recoveryStageChecking");
    expect(initial.nextStepKey).toBeNull();

    const slow = deriveRecoveryProgressFlow(summary(), { now: START + RECOVERY_SLOW_AFTER_MS });
    expect(slow.phase).toBe("slow");
    expect(slow.messageKey).toBe("task:recoverySlowChecking");
    expect(slow.showSpinner).toBe(true);

    const stalled = deriveRecoveryProgressFlow(summary(), {
      now: START + RECOVERY_NEXT_STEP_AFTER_MS,
    });
    expect(stalled.phase).toBe("blocked");
    expect(stalled.warning).toBe(true);
    expect(stalled.showSpinner).toBe(false);
    expect(stalled.nextStepKey).toBe("task:recoveryNextStepCheckAgain");
    expect(stalled.showCheckAgain).toBe(true);
  });

  it("shows a definitive blocker immediately without offering an unsafe recheck", () => {
    const blocked = deriveRecoveryProgressFlow(
      summary({ reason: "owner_mismatch", recheck_allowed: false }),
      { now: START },
    );
    expect(blocked.phase).toBe("blocked");
    expect(blocked.messageKey).toBe("task:recoveryReasonOwnerMismatch");
    expect(blocked.nextStepKey).toBe("task:recoveryNextStepOwner");
    expect(blocked.showCheckAgain).toBe(false);
    expect(blocked.showSpinner).toBe(false);
    expect(blocked.indicator).toBe("attention");
  });

  it("does not offer Check again without positive server support", () => {
    const oldServer = deriveRecoveryProgressFlow(
      summary({ stage: undefined, recheck_allowed: undefined }),
      { now: START + RECOVERY_NEXT_STEP_AFTER_MS },
    );
    expect(oldServer.showCheckAgain).toBe(false);
    expect(oldServer.nextStepKey).toBe("task:recoveryNextStepWait");
  });

  it("offers Resume only for an eligible stopped recovery and clears indicators when verified", () => {
    const stopped = deriveRecoveryProgressFlow(
      summary({ connection: "stopped", history_integrity: "unverified", safe_action: "resume" }),
      { now: START },
    );
    expect(stopped.phase).toBe("stopped");
    expect(stopped.indicator).toBe("attention");

    const healthy = deriveRecoveryProgressFlow(
      summary({
        connection: "connected",
        history_integrity: "verified",
        turn_disposition: "running",
      }),
      { now: START },
    );
    expect(healthy.phase).toBe("healthy");
    expect(healthy.indicator).toBeNull();
    expect(healthy.warning).toBe(false);
  });
});

describe("recovery session decisions", () => {
  it("keeps timing anchored to genuine progress rather than repeated revisions", () => {
    const first = recoveryProgressSignature(summary({ revision: 4 }));
    const repeatedPoll = recoveryProgressSignature(summary({ revision: 9 }));
    expect(first).toBe(repeatedPoll);

    const progressed = recoveryProgressSignature(
      summary({
        revision: 10,
        stage: "waking",
        last_progress_at: new Date(START + 5_000).toISOString(),
      }),
    );
    expect(progressed).not.toBe(first);
  });

  it("blocks dispatch and automatic Git reads for the affected session only", () => {
    const affected = session({ recovery_summary: summary() });
    const sibling = session({
      id: makeSessionId("session-2"),
      recovery_summary: summary({
        session_id: makeSessionId("session-2"),
        connection: "connected",
        history_integrity: "verified",
        stage: undefined,
        recheck_allowed: undefined,
        last_progress_at: undefined,
      }),
    });
    expect(isSessionSubmissionBlocked(affected)).toBe(true);
    expect(isSessionGitReadPaused(affected)).toBe(true);
    expect(isSessionSubmissionBlocked(sibling)).toBe(false);
    expect(isSessionGitReadPaused(sibling)).toBe(false);
  });

  it("labels progress and attention indicators with the session name", () => {
    const current = new Date().toISOString();
    expect(recoveryIndicatorForSession(session(), summary({ last_progress_at: current }))).toBe(
      "progress",
    );
    expect(
      recoveryIndicatorForSession(session(), summary({ reason: "provider_unavailable" })),
    ).toBe("attention");
    expect(
      recoveryIndicatorForSession(
        session(),
        summary({ connection: "connected", history_integrity: "verified", stage: undefined }),
      ),
    ).toBeNull();
  });
});

it("shows only the active uncertain queue reason", () => {
  const block = {
    id: "claim",
    incarnation_id: "incarnation",
    expected_generation: 1,
    updated_at: new Date(START).toISOString(),
    consumer_reference: "queue_dispatch",
    reason: "unknown_queue_dispatch_outcome",
  };
  expect(hasUnconfirmedQueueDelivery({ session_recovery_blocks: [block] })).toBe(true);
  expect(hasUnconfirmedQueueDelivery({ session_recovery_blocks: [] })).toBe(false);
  expect(hasUnconfirmedQueueDelivery(undefined)).toBe(false);
  expect(
    hasUnconfirmedQueueDelivery({ session_recovery_blocks: [{ ...block, reason: "other" }] }),
  ).toBe(false);
  expect(
    hasUnconfirmedQueueDelivery({
      session_recovery_blocks: [{ ...block, consumer_reference: "agent_delivery" }],
    }),
  ).toBe(false);
});

// @covers AC-PLATFORM-REMOTE-CONTINUITY-005.12
describe("recoveryRefusalMessageKey", () => {
  const key = (overrides: Partial<RecoverySummary>, elapsed = 0) =>
    recoveryRefusalMessageKey(session({ recovery_summary: summary(overrides) }), {
      now: START + elapsed,
    });

  it("names the cause in the recovery notice's precedence", () => {
    expect(key({ reason: "owner_mismatch" })).toBe("task:recoveryReasonOwnerMismatch");
    expect(key({ reason: "owner_mismatch", workspace_lost: true })).toBe(
      "task:recoveryWorkspaceLostAdvice",
    );
    expect(key({ connection: "stopped", send_blocked: true })).toBe(
      "task:recoveryOutputUnavailableAdvice",
    );
    expect(key({}, RECOVERY_NEXT_STEP_AFTER_MS)).toBe("task:recoveryStalledChecking");
  });

  it("stays silent while recovery is healthy or still in progress", () => {
    expect(key({})).toBeNull();
    expect(key({}, RECOVERY_SLOW_AFTER_MS)).toBeNull();
    expect(key({ connection: "catching_up" })).toBeNull();
    expect(key({ connection: "connected", output_recovery: "unavailable" })).toBeNull();
    expect(recoveryRefusalMessageKey(session())).toBeNull();
  });
});
