import { act, cleanup, renderHook, waitFor } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { createAppStore } from "@/lib/state/store";
import { sessionId, taskId, type TaskSessionState } from "@/lib/types/http";
import { useSessionResumption } from "./use-session-resumption";

const mocks = vi.hoisted(() => ({ request: vi.fn() }));
let store = createAppStore();

vi.mock("@/lib/ws/connection", () => ({
  getWebSocketClient: () => ({ request: mocks.request, send: vi.fn() }),
}));
vi.mock("@/components/state-provider", async () => {
  const { useStore } = await import("zustand");
  return {
    useAppStore: (selector: (state: ReturnType<typeof store.getState>) => unknown) =>
      useStore(store, selector),
    useAppStoreApi: () => store,
  };
});

const SESSION = "session-1";
const TASK = "task-1";
let clock = Date.parse("2026-10-10T08:00:00Z");

function saveSession(phase: string, state: TaskSessionState) {
  store.getState().setTaskSession({
    id: sessionId(SESSION),
    task_id: taskId(TASK),
    state,
    started_at: "2026-10-10T08:00:00Z",
    updated_at: new Date((clock += 1000)).toISOString(),
    metadata: { startup_recovery: { id: "round", phase, try: 2, total: 3 } },
  });
}

function answerStatus(active: boolean, state: TaskSessionState) {
  mocks.request.mockImplementation(async (action: string) => {
    if (action !== "task.session.status")
      return { success: true, activation_disposition: "restoring" };
    return {
      session_id: SESSION,
      task_id: TASK,
      state,
      is_agent_running: false,
      is_resumable: true,
      needs_resume: true,
      startup_recovery_active: active,
      updated_at: new Date((clock += 1000)).toISOString(),
    };
  });
}

const launches = () => mocks.request.mock.calls.filter(([action]) => action === "session.launch");
const savedRound = () => store.getState().taskSessions.items[SESSION].metadata?.startup_recovery;

function openTask(navigation: "navigate" | "reload", preventAutoStart = false) {
  vi.spyOn(performance, "getEntriesByType").mockReturnValue([
    { type: navigation } as unknown as PerformanceEntry,
  ]);
  store.setState((state) => ({
    connection: { ...state.connection, status: "connected" },
    userSettings: { ...state.userSettings, preventAutoStartAgentOnOpen: preventAutoStart },
  }));
  return renderHook(() => useSessionResumption(TASK, SESSION, false));
}

beforeEach(() => {
  store = createAppStore();
});
afterEach(() => {
  cleanup();
  mocks.request.mockReset();
  vi.restoreAllMocks();
});

describe("startup recovery round in the task view", () => {
  // @covers AC-PLATFORM-BACKLOG-RESUME-002.3
  it("releases an orphaned row when automatic start is off", async () => {
    saveSession("retrying", "WAITING_FOR_INPUT");
    answerStatus(false, "WAITING_FOR_INPUT");
    openTask("navigate", true);
    await waitFor(() => expect(savedRound()).toBeFalsy());
    expect(launches()).toHaveLength(0);
  });

  // @covers AC-PLATFORM-BACKLOG-RESUME-002.5
  it.each(["reload", "navigate"] as const)("does not resume after Cancel on %s", async (type) => {
    saveSession("cancelled", "WAITING_FOR_INPUT");
    answerStatus(false, "WAITING_FOR_INPUT");
    const { result } = openTask(type);
    await waitFor(() => expect(result.current.sessionStatus).not.toBeNull());
    await waitFor(() => expect(result.current.resumptionState).toBe("idle"));
    expect(launches()).toHaveLength(0);
    expect(savedRound()).toMatchObject({ phase: "cancelled" });
  });

  // @covers AC-PLATFORM-BACKLOG-RESUME-002.3
  it.each([
    ["restored", "WAITING_FOR_INPUT", "resumed"],
    ["exhausted", "FAILED", "idle"],
  ] as const)("joins a live round and settles when it is %s", async (phase, state, expected) => {
    saveSession("retrying", "STARTING");
    answerStatus(true, "STARTING");
    const { result } = openTask("reload");
    await waitFor(() => expect(result.current.resumptionState).toBe("resuming"));
    expect(launches()).toHaveLength(0);
    act(() => saveSession(phase, state));
    await waitFor(() => expect(result.current.resumptionState).toBe(expected));
  });

  // @covers AC-PLATFORM-BACKLOG-RESUME-002.3
  it("keeps a settled round settled when the status answer arrives late", async () => {
    saveSession("retrying", "STARTING");
    let release = () => {};
    const gate = new Promise<void>((resolve) => (release = resolve));
    answerStatus(true, "STARTING");
    const answer = mocks.request.getMockImplementation()!;
    mocks.request.mockImplementation(async (action: string) => {
      await gate;
      return answer(action);
    });
    const { result } = openTask("reload");
    await waitFor(() => expect(mocks.request).toHaveBeenCalled());
    act(() => saveSession("restored", "WAITING_FOR_INPUT"));
    await waitFor(() => expect(result.current.resumptionState).toBe("resumed"));
    await act(async () => release());
    await waitFor(() => expect(result.current.sessionStatus).not.toBeNull());
    expect(result.current.resumptionState).toBe("resumed");
  });

  // @covers AC-PLATFORM-BACKLOG-RESUME-002.7
  it("waits for the round after a manual Resume answers restoring", async () => {
    saveSession("cancelled", "WAITING_FOR_INPUT");
    answerStatus(false, "WAITING_FOR_INPUT");
    const { result } = openTask("reload");
    await waitFor(() => expect(result.current.sessionStatus).not.toBeNull());
    await act(async () => {
      const resume = result.current.resumeSession();
      saveSession("retrying", "STARTING");
      await resume;
    });
    expect(result.current.resumptionState).toBe("resuming");
    act(() => saveSession("restored", "WAITING_FOR_INPUT"));
    await waitFor(() => expect(result.current.resumptionState).toBe("resumed"));
  });
});
