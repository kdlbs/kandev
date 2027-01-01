import { describe, expect, it } from "vitest";
import { createAppStore } from "@/lib/state/store";
import type { SessionId, TaskId } from "@/lib/types/ids";
import { applyRecoverySummary, applyRuntimeStorageHealth } from "./session-delivery-storage";
import { normalizeRuntimeStorageHealth } from "@/lib/session-delivery-storage";
import type { RecoverySummary } from "@/lib/types/http";

const TASK_ID = "task" as TaskId;
const SESSION_ID = "session" as SessionId;
const TIMESTAMP = "2026-10-27T10:00:00Z";

function seedSession(store: ReturnType<typeof createAppStore>) {
  store.getState().upsertTaskSessionFromEvent(TASK_ID, {
    id: SESSION_ID,
    task_id: TASK_ID,
    state: "RUNNING",
    started_at: TIMESTAMP,
    updated_at: TIMESTAMP,
  });
}

function storeWithSession() {
  const store = createAppStore();
  seedSession(store);
  return store;
}

const payload = {
  task_id: TASK_ID,
  session_id: SESSION_ID,
  state: "warning",
  location: "local_runtime",
  total_bytes: 1000,
  available_bytes: 100,
  observed_at: TIMESTAMP,
  revision: 1,
  epoch: 5,
};

describe("runtime storage WS handler", () => {
  it("applies a warning snapshot and clears it with a newer normal snapshot", () => {
    const store = createAppStore();
    seedSession(store);
    applyRuntimeStorageHealth(store, payload);
    expect(store.getState().taskSessions.items[SESSION_ID]?.runtime_storage_health?.state).toBe(
      "warning",
    );
    applyRuntimeStorageHealth(store, {
      ...payload,
      state: "normal",
      available_bytes: 200,
      revision: 2,
    });
    expect(store.getState().taskSessions.items[SESSION_ID]?.runtime_storage_health?.state).toBe(
      "normal",
    );
  });

  it("rejects stale revisions, malformed states, and unknown sessions", () => {
    const store = createAppStore();
    seedSession(store);
    applyRuntimeStorageHealth(store, { ...payload, revision: 3 });
    applyRuntimeStorageHealth(store, { ...payload, state: "normal", revision: 2 });
    expect(store.getState().taskSessions.items[SESSION_ID]?.runtime_storage_health?.revision).toBe(
      3,
    );
    applyRuntimeStorageHealth(store, { ...payload, state: "invented", revision: 9 });
    expect(store.getState().taskSessions.items[SESSION_ID]?.runtime_storage_health?.revision).toBe(
      3,
    );
    applyRuntimeStorageHealth(store, { ...payload, session_id: "other" });
    expect(store.getState().taskSessions.items[SESSION_ID]?.runtime_storage_health?.revision).toBe(
      3,
    );
  });

  it("accepts a production millisecond epoch and pressure evidence", () => {
    const production = {
      ...payload,
      epoch: Date.now(),
      write_pressure: true,
      failure_storage: { reason: "disk_quota_exceeded", location: "local_runtime" },
    };
    const health = normalizeRuntimeStorageHealth(production);
    expect(health?.epoch).toBe(production.epoch);
    expect(health?.write_pressure).toBe(true);
    expect(health?.failure_storage?.reason).toBe("disk_quota_exceeded");
    const store = storeWithSession();
    applyRuntimeStorageHealth(store, production);
    expect(store.getState().taskSessions.items[SESSION_ID]?.runtime_storage_health?.epoch).toBe(
      production.epoch,
    );
    expect(
      store.getState().taskSessions.items[SESSION_ID]?.runtime_storage_health?.write_pressure,
    ).toBe(true);
  });

  it("normalizes only safe integer measurements", () => {
    expect(normalizeRuntimeStorageHealth(payload)?.total_bytes).toBe(1000);
    expect(
      normalizeRuntimeStorageHealth({ ...payload, available_bytes: -1 })?.available_bytes,
    ).toBe(undefined);
    expect(normalizeRuntimeStorageHealth({ ...payload, revision: undefined })).toBeNull();
    expect(normalizeRuntimeStorageHealth({ ...payload, epoch: 1.5 })).toBeNull();
  });
});

function recoverySummary(overrides: Partial<RecoverySummary> = {}): RecoverySummary {
  return {
    task_id: TASK_ID,
    session_id: SESSION_ID,
    generation: 2,
    revision: 4,
    workspace_lifetime: "resource",
    output_recovery: "journaled",
    offline_budget_minutes: 15,
    offline_cancellation: "supported",
    connection: "connected",
    last_confirmed_sync_at: TIMESTAMP,
    history_integrity: "verified",
    turn_disposition: "completed",
    safe_action: "none",
    ...overrides,
  };
}

describe("remote continuity recovery summary WS handler", () => {
  it("applies an authorized update and rejects stale generations with larger revisions", () => {
    const store = storeWithSession();
    applyRecoverySummary(store, recoverySummary());
    expect(store.getState().taskSessions.items[SESSION_ID]?.recovery_summary?.connection).toBe(
      "connected",
    );

    applyRecoverySummary(
      store,
      recoverySummary({
        generation: 2,
        revision: 3,
        connection: "reconnecting",
        history_integrity: "incomplete",
      }),
    );
    applyRecoverySummary(
      store,
      recoverySummary({
        generation: 1,
        revision: 999,
        connection: "disconnected",
      }),
    );
    expect(store.getState().taskSessions.items[SESSION_ID]?.recovery_summary).toMatchObject({
      generation: 2,
      revision: 4,
      connection: "connected",
    });

    applyRecoverySummary(
      store,
      recoverySummary({
        generation: 3,
        revision: 1,
        connection: "catching_up",
        history_integrity: "unverified",
      }),
    );
    expect(store.getState().taskSessions.items[SESSION_ID]?.recovery_summary).toMatchObject({
      generation: 3,
      revision: 1,
      connection: "catching_up",
    });
  });

  it("rejects foreign sessions and keeps each task isolated", () => {
    const store = createAppStore();
    const otherTask = "task-2" as TaskId;
    const otherSession = "session-2" as SessionId;
    seedSession(store);
    store.getState().upsertTaskSessionFromEvent(otherTask, {
      id: otherSession,
      task_id: otherTask,
      state: "RUNNING",
      started_at: TIMESTAMP,
      updated_at: TIMESTAMP,
    });
    applyRecoverySummary(store, recoverySummary());
    applyRecoverySummary(
      store,
      recoverySummary({ session_id: "session-missing" as SessionId, connection: "stopped" }),
    );
    applyRecoverySummary(
      store,
      recoverySummary({ task_id: otherTask, session_id: SESSION_ID, connection: "stopped" }),
    );
    expect(store.getState().taskSessions.items[SESSION_ID]?.recovery_summary?.connection).toBe(
      "connected",
    );
    expect(store.getState().taskSessions.items[otherSession]?.recovery_summary).toBeUndefined();
  });
});
