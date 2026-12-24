import { sessionId, taskId, type TaskSession } from "./types/http";
import { describe, expect, it } from "vitest";
import {
  hasRemoteRecovery,
  mergeRecoverySummary,
  normalizeRecoveryEstimate,
  normalizeRecoverySummary,
  shouldAcceptRecoverySummary,
} from "./session-recovery-summary";

const estimate = {
  workspace_lifetime: "resource",
  output_recovery: "journaled",
  offline_cancellation: "supported",
  offline_budget_minutes: 30,
} as const;
const current = {
  ...estimate,
  task_id: "task",
  session_id: "session",
  generation: 2,
  revision: 9,
  connection: "connected",
  history_integrity: "verified",
  turn_disposition: "running",
  safe_action: "none",
} as const;

describe("recovery snapshots", () => {
  it("uses only a matching remote projection when the execution row is missing", () => {
    const session: TaskSession = {
      id: sessionId("session"),
      task_id: taskId("task"),
      state: "WAITING_FOR_INPUT",
      started_at: "",
      updated_at: "",
      recovery_summary: normalizeRecoverySummary(current),
    };
    expect(hasRemoteRecovery(session)).toBe(true);
    const failed = {
      ...session,
      state: "FAILED" as const,
      metadata: { agent_start_attempt_id: "current" },
      recovery_summary: normalizeRecoverySummary({ ...current, launch_attempt_id: "previous" }),
    };
    expect(hasRemoteRecovery(failed)).toBe(false);
    expect(hasRemoteRecovery({ ...failed, metadata: { agent_start_attempt_id: "previous" } })).toBe(
      true,
    );
    expect(hasRemoteRecovery({ ...session, task_id: taskId("other") })).toBe(false);
    expect(hasRemoteRecovery({ ...session, id: sessionId("other") })).toBe(false);
    expect(hasRemoteRecovery({ ...session, execution_runtime: "standalone" })).toBe(false);
  });
  it("rejects malformed identities and unknown states without discarding the last valid summary", () => {
    for (const patch of [
      { task_id: " " },
      { generation: 0 },
      { revision: 1.5 },
      { safe_action: "retry" },
      { connection: "invalid" },
    ]) {
      expect(normalizeRecoverySummary({ ...current, ...patch })).toBeNull();
    }
    expect(mergeRecoverySummary(current, { ...current, generation: 0 })).toBe(current);
    expect(normalizeRecoveryEstimate({ ...estimate, output_recovery: "guaranteed" })).toBeNull();
  });
  it("omits private fields and invalid optional evidence", () => {
    expect(normalizeRecoveryEstimate({ ...estimate, path: "private" })).toEqual(estimate);
    expect(
      normalizeRecoverySummary({
        ...current,
        last_confirmed_sync_at: "invalid",
        offline_budget_minutes: 1441,
        path: "private",
      }),
    ).toEqual({ ...current, offline_budget_minutes: undefined });
  });
  it("accepts preparation status and preserves its launch identity", () => {
    expect(
      normalizeRecoverySummary({
        ...current,
        connection: "preparing",
        launch_attempt_id: "start-attempt-1",
      }),
    ).toMatchObject({
      connection: "preparing",
      launch_attempt_id: "start-attempt-1",
    });
  });
  it.each([
    [{ generation: 1, revision: 99 }, false],
    [{ revision: 9 }, false],
    [{ revision: 10 }, true],
    [{ generation: 3, revision: 1 }, true],
    [{ session_id: "other", revision: 10 }, false],
    [{ task_id: "other", revision: 10 }, false],
  ] as const)("orders updates by identity, generation and revision %o", (patch, accepted) => {
    const next = { ...current, ...patch };
    expect(shouldAcceptRecoverySummary(current, next)).toBe(accepted);
    expect(mergeRecoverySummary(current, next)).toEqual(accepted ? next : current);
  });
  it("distinguishes omitted and explicitly cleared snapshots", () => {
    expect(mergeRecoverySummary(undefined, current)).toEqual(current);
    expect(mergeRecoverySummary(current, undefined)).toBe(current);
    expect(mergeRecoverySummary(current, null)).toBeNull();
  });
});

describe("progress summary fields", () => {
  it("keeps the closed progress fields and ignores unknown or malformed values", () => {
    const progress = normalizeRecoverySummary({
      ...current,
      connection: "reconnecting",
      stage: "waking",
      reason: "provider_asleep",
      last_progress_at: "2026-12-23T10:00:00.500Z",
      recheck_allowed: true,
    });
    expect(progress).toMatchObject({
      stage: "waking",
      reason: "provider_asleep",
      last_progress_at: "2026-12-23T10:00:00.500Z",
      recheck_allowed: true,
    });
    const malformed = normalizeRecoverySummary({
      ...current,
      stage: "provider-secret",
      reason: "Bearer secret",
      last_progress_at: "not-a-time",
      recheck_allowed: "true",
    });
    expect(malformed).toEqual(current);
    expect(normalizeRecoverySummary(current)).not.toHaveProperty("recheck_allowed");
  });
});
