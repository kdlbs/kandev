import { afterEach, describe, expect, it, vi } from "vitest";
import { createAppStore } from "@/lib/state/store";
import { subscribeEnvironmentRefresh } from "@/lib/state/task-environment-refresh";
import { registerSessionEnvironmentReloadHandlers } from "@/lib/ws/handlers/session-environment-reload";
import { currentEnvironmentReload } from "./environment-reload";

const SESSION_ID = "session-1";
const EXECUTION_ID = "execution-1";
const EVENT = "session.environment_reload";

function storeWithSession() {
  const store = createAppStore({
    taskSessions: {
      items: {
        [SESSION_ID]: { id: SESSION_ID, task_id: "task-1", agent_execution_id: EXECUTION_ID },
      },
    },
  } as never);
  return { store, handle: registerSessionEnvironmentReloadHandlers(store)[EVENT]! };
}

function reloadEvent(payload: Record<string, unknown>) {
  return { type: "notification", action: EVENT, payload } as never;
}

describe("environment reload state", () => {
  it("records progress and failure for the session's current execution", () => {
    const { store, handle } = storeWithSession();
    const base = { task_id: "task-1", session_id: SESSION_ID, agent_execution_id: EXECUTION_ID };

    handle(reloadEvent({ ...base, state: "running" }));
    expect(store.getState().environmentReloadBySession[SESSION_ID]).toEqual({
      state: "running",
      executionId: EXECUTION_ID,
    });
    handle(reloadEvent({ ...base, state: "failed", code: "conflict", key: "NPM_TOKEN" }));
    expect(store.getState().environmentReloadBySession[SESSION_ID]).toEqual({
      state: "failed",
      executionId: EXECUTION_ID,
      code: "conflict",
      key: "NPM_TOKEN",
    });
  });

  it.each([
    ["another session", { session_id: "session-2" }],
    ["another task", { task_id: "task-2" }],
    ["an old execution", { agent_execution_id: "execution-0" }],
  ])("ignores events for %s", (_, override) => {
    const { store, handle } = storeWithSession();
    handle(
      reloadEvent({
        task_id: "task-1",
        session_id: SESSION_ID,
        agent_execution_id: EXECUTION_ID,
        state: "running",
        ...override,
      }),
    );
    expect(store.getState().environmentReloadBySession).toEqual({});
  });

  it("drops an outcome once the session moves to another execution", () => {
    const outcome = { state: "failed", executionId: EXECUTION_ID, code: "busy" } as const;
    expect(currentEnvironmentReload(outcome, EXECUTION_ID)).toBe(outcome);
    expect(currentEnvironmentReload(outcome, "execution-2")).toBeUndefined();
    expect(currentEnvironmentReload(outcome, undefined)).toBeUndefined();
  });
});

describe("environment refresh after reload", () => {
  afterEach(() => vi.useRealTimers());

  function subscribe() {
    const listeners = new Map<string, (message: { payload: unknown }) => void>();
    const client = {
      on: (action: string, listener: (message: { payload: unknown }) => void) => {
        listeners.set(action, listener);
        return () => listeners.delete(action);
      },
    };
    const reload = vi.fn();
    subscribeEnvironmentRefresh(client as never, { sessionId: SESSION_ID }, reload);
    return { emit: (payload: unknown) => listeners.get(EVENT)!({ payload }), reload };
  }

  it("refreshes freshness once a reload of this session finishes", () => {
    vi.useFakeTimers();
    const { emit, reload } = subscribe();

    emit({ session_id: SESSION_ID, state: "running" });
    emit({ session_id: "session-2", state: "succeeded" });
    vi.runAllTimers();
    expect(reload).not.toHaveBeenCalled();

    emit({ session_id: SESSION_ID, state: "succeeded" });
    vi.runAllTimers();
    expect(reload).toHaveBeenCalledTimes(1);
    emit({ session_id: SESSION_ID, state: "failed" });
    vi.runAllTimers();
    expect(reload).toHaveBeenCalledTimes(2);
  });
});
