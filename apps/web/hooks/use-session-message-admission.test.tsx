import { act, cleanup, renderHook } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { sessionId, taskId, type TaskSession } from "@/lib/types/http";
import { useSessionMessageAdmission } from "./use-session-message-admission";

const fetchTaskSessionMock = vi.hoisted(() => vi.fn());
const listTaskSessionMessagesMock = vi.hoisted(() => vi.fn());
const storeRef = vi.hoisted(() => ({ current: null as TestStore | null }));

vi.mock("@/components/state-provider", () => ({
  useAppStoreApi: () => ({ getState: () => storeRef.current }),
}));
vi.mock("@/lib/api/domains/session-api", () => ({
  fetchTaskSession: fetchTaskSessionMock,
  listTaskSessionMessages: listTaskSessionMessagesMock,
}));
vi.mock("@/lib/state/slices/session/hydration-epochs", () => ({
  captureTaskSessionHydrationEpoch: () => 1,
}));
vi.mock("@/lib/session-state", () => ({ isStaleSessionStateEvent: () => false }));

const TASK_ID = "task-message-admission";
const SESSION_ID = "session-message-admission";

type TestStore = {
  taskSessions: { items: Record<string, TaskSession> };
  messages: { bySession: Record<string, never[]> };
  setTaskSession: (session: TaskSession) => void;
  mergeMessages: (id: string, messages: never[]) => void;
};

function makeSession(): TaskSession {
  return {
    id: sessionId(SESSION_ID),
    task_id: taskId(TASK_ID),
    state: "IDLE",
    started_at: "2026-12-01T00:00:00Z",
    updated_at: "2026-12-01T00:00:00Z",
  } as TaskSession;
}

function resetStore() {
  const next: TestStore = {
    taskSessions: { items: {} },
    messages: { bySession: { [SESSION_ID]: [] } },
    setTaskSession: (session) => {
      next.taskSessions.items[session.id] = session;
    },
    mergeMessages: (id, messages) => {
      next.messages.bySession[id] = messages;
    },
  };
  storeRef.current = next;
}

beforeEach(() => {
  resetStore();
  fetchTaskSessionMock.mockReset().mockResolvedValue({ session: makeSession() });
  listTaskSessionMessagesMock.mockReset();
});

afterEach(() => {
  cleanup();
  vi.clearAllMocks();
});

describe("useSessionMessageAdmission", () => {
  it("retries an uncertain admission with the same client id and ignores repeated accepted selection", async () => {
    const handler = vi
      .fn()
      .mockRejectedValueOnce(new Error("transport response was lost"))
      .mockResolvedValueOnce("sent");
    const hook = renderHook(() =>
      useSessionMessageAdmission({
        key: `test:${TASK_ID}:revision-1`,
        taskId: TASK_ID,
        sessionId: SESSION_ID,
        handler,
        unavailableMessage: "Session unavailable",
        failureMessage: "Could not admit message",
      }),
    );

    const send = { message: "Please fix the pull request." };
    await expect(act(async () => hook.result.current.send(send))).rejects.toThrow(
      "transport response was lost",
    );
    expect(hook.result.current.state.status).toBe("error");
    const firstClientMessageId = handler.mock.calls[0][0].clientMessageId;

    await act(async () => {
      await hook.result.current.send(send);
    });
    expect(handler).toHaveBeenCalledTimes(2);
    expect(handler.mock.calls[1][0].clientMessageId).toBe(firstClientMessageId);
    expect(hook.result.current.state.status).toBe("sent");

    await act(async () => {
      await hook.result.current.send(send);
    });
    expect(handler).toHaveBeenCalledTimes(2);
  });
});
