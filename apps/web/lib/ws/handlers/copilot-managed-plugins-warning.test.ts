import { describe, expect, it, vi } from "vitest";
import type { StoreApi } from "zustand";
import type { AppState } from "@/lib/state/store";
import type { TaskSession } from "@/lib/types/http";
import { registerCopilotManagedPluginsWarningHandlers } from "./copilot-managed-plugins-warning";

const ACTION = "session.copilot_managed_plugins_warning";
const FIRST_WARNING_AT = "2026-11-30T10:00:05Z";
const LATER_WARNING_AT = "2026-11-30T10:00:09Z";

function makeSession(overrides: Partial<TaskSession> = {}): TaskSession {
  return {
    id: "session-1",
    task_id: "task-1",
    state: "WAITING_FOR_INPUT",
    started_at: "2026-11-30T10:00:00Z",
    updated_at: "2026-11-30T10:00:00Z",
    ...overrides,
  } as TaskSession;
}

function makeStore(session: TaskSession | undefined, setTaskSession = vi.fn()): StoreApi<AppState> {
  return {
    getState: () =>
      ({
        taskSessions: { items: session ? { [session.id]: session } : {} },
        setTaskSession,
      }) as unknown as AppState,
    setState: vi.fn(),
    subscribe: vi.fn(),
    destroy: vi.fn(),
    getInitialState: vi.fn(),
  } as unknown as StoreApi<AppState>;
}

describe("session.copilot_managed_plugins_warning handler", () => {
  it("stores the first committed timestamp on the session", () => {
    const setTaskSession = vi.fn();
    const store = makeStore(makeSession(), setTaskSession);
    const handler = registerCopilotManagedPluginsWarningHandlers(store)[ACTION]!;

    handler({
      id: "event-1",
      type: "notification",
      action: ACTION,
      payload: {
        task_id: "task-1",
        session_id: "session-1",
        copilot_managed_plugins_warning_at: FIRST_WARNING_AT,
      },
    } as never);

    expect(setTaskSession).toHaveBeenCalledWith({
      ...makeSession(),
      copilot_managed_plugins_warning_at: FIRST_WARNING_AT,
    });
  });

  it("keeps the earliest value when a delayed update arrives", () => {
    const setTaskSession = vi.fn();
    const store = makeStore(
      makeSession({ copilot_managed_plugins_warning_at: FIRST_WARNING_AT }),
      setTaskSession,
    );
    const handler = registerCopilotManagedPluginsWarningHandlers(store)[ACTION]!;

    handler({
      id: "event-2",
      type: "notification",
      action: ACTION,
      payload: {
        task_id: "task-1",
        session_id: "session-1",
        copilot_managed_plugins_warning_at: LATER_WARNING_AT,
      },
    } as never);

    expect(setTaskSession).not.toHaveBeenCalled();
  });

  it("ignores a warning for a session the client has not loaded", () => {
    const setTaskSession = vi.fn();
    const store = makeStore(undefined, setTaskSession);
    const handler = registerCopilotManagedPluginsWarningHandlers(store)[ACTION]!;

    handler({
      id: "event-1",
      type: "notification",
      action: ACTION,
      payload: { session_id: "missing", copilot_managed_plugins_warning_at: FIRST_WARNING_AT },
    } as never);

    expect(setTaskSession).not.toHaveBeenCalled();
  });
});
