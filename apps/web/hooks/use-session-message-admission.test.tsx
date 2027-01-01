import { act, cleanup, renderHook, waitFor } from "@testing-library/react";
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
const SESSION_UNAVAILABLE = "Session unavailable";
const ADMISSION_FAILURE = "Could not admit message";

type MessageHandler = Parameters<typeof useSessionMessageAdmission>[0]["handler"];

type TestStore = {
  taskSessions: { items: Record<string, TaskSession> };
  messages: {
    bySession: Record<string, never[]>;
    metaBySession: Record<string, { historyInitialized?: boolean }>;
  };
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
    messages: {
      bySession: { [SESSION_ID]: [] },
      metaBySession: { [SESSION_ID]: { historyInitialized: true } },
    },
    setTaskSession: (session) => {
      next.taskSessions.items[session.id] = session;
    },
    mergeMessages: (id, messages) => {
      next.messages.bySession[id] = messages;
      next.messages.metaBySession[id] = { historyInitialized: true };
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

describe("useSessionMessageAdmission delivery", () => {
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
        unavailableMessage: SESSION_UNAVAILABLE,
        failureMessage: ADMISSION_FAILURE,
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

  it("loads history when a live message has created only a partial session transcript", async () => {
    storeRef.current!.messages.metaBySession[SESSION_ID] = { historyInitialized: false };
    listTaskSessionMessagesMock.mockResolvedValue({ messages: [], has_more: false });
    const handler = vi.fn().mockResolvedValue("sent");
    const hook = renderHook(() =>
      useSessionMessageAdmission({
        key: `test:${TASK_ID}:partial-history`,
        taskId: TASK_ID,
        sessionId: SESSION_ID,
        handler,
        unavailableMessage: SESSION_UNAVAILABLE,
        failureMessage: ADMISSION_FAILURE,
      }),
    );

    await act(async () => {
      await hook.result.current.send({ message: "Please fix this." });
    });

    expect(listTaskSessionMessagesMock).toHaveBeenCalledWith(
      SESSION_ID,
      { limit: 100, sort: "asc" },
      { cache: "no-store" },
    );
    expect(handler).toHaveBeenCalledOnce();
  });
});

describe("useSessionMessageAdmission pull request targets", () => {
  function renderAdmission(key: string, handler: MessageHandler) {
    return renderHook(
      ({ activity }: { activity: string }) =>
        useSessionMessageAdmission({
          key: `test:${TASK_ID}:${key}`,
          taskId: TASK_ID,
          sessionId: SESSION_ID,
          handler,
          unavailableMessage: SESSION_UNAVAILABLE,
          failureMessage: ADMISSION_FAILURE,
          requirePrimary: true,
          activity,
        }),
      { initialProps: { activity: "turn-1" } },
    );
  }
  const send = { message: "Please fix this." };

  it("sends nothing to a live session that is no longer primary", async () => {
    fetchTaskSessionMock.mockResolvedValue({ session: { ...makeSession(), is_primary: false } });
    const handler = vi.fn<MessageHandler>().mockResolvedValue("sent");
    const hook = renderAdmission("demoted", handler);

    await expect(act(async () => hook.result.current.send(send))).rejects.toMatchObject({
      code: "primary-session-changed",
    });
    expect(handler).not.toHaveBeenCalled();
  });

  it("keeps an accepted message across a remount and expires it after activity", async () => {
    fetchTaskSessionMock.mockResolvedValue({ session: { ...makeSession(), is_primary: true } });
    const handler = vi.fn<MessageHandler>().mockResolvedValue("sent");
    const first = renderAdmission("activity", handler);
    await act(async () => {
      await first.result.current.send(send);
    });
    first.unmount();

    const second = renderAdmission("activity", handler);
    expect(second.result.current.state.status).toBe("sent");
    second.rerender({ activity: "turn-2" });
    expect(second.result.current.state.status).toBe("idle");
    await act(async () => {
      await second.result.current.send(send);
    });
    expect(handler).toHaveBeenCalledTimes(2);
    expect(handler.mock.calls[1][0].clientMessageId).not.toBe(
      handler.mock.calls[0][0].clientMessageId,
    );
  });

  it("keeps the message id of an unconfirmed send after activity", async () => {
    fetchTaskSessionMock.mockResolvedValue({ session: { ...makeSession(), is_primary: true } });
    const handler = vi
      .fn<MessageHandler>()
      .mockRejectedValueOnce(new Error("response lost"))
      .mockResolvedValueOnce("sent");
    const hook = renderAdmission("uncertain", handler);
    await expect(act(async () => hook.result.current.send(send))).rejects.toThrow("response lost");
    hook.rerender({ activity: "turn-2" });
    expect(hook.result.current.state.status).toBe("error");
    await act(async () => {
      await hook.result.current.send(send);
    });
    expect(handler.mock.calls[1][0].clientMessageId).toBe(handler.mock.calls[0][0].clientMessageId);
    expect(hook.result.current.state.status).toBe("sent");
  });
});

describe("useSessionMessageAdmission accepted actions", () => {
  it("keeps an admitted close action pending when another caller omits the action", async () => {
    const afterAccepted = vi
      .fn()
      .mockRejectedValueOnce(new Error("close failed"))
      .mockResolvedValueOnce(undefined);
    const handler = vi.fn().mockResolvedValue("sent");
    const hook = renderHook(() =>
      useSessionMessageAdmission({
        key: `test:${TASK_ID}:close-action`,
        taskId: TASK_ID,
        sessionId: SESSION_ID,
        handler,
        unavailableMessage: SESSION_UNAVAILABLE,
        failureMessage: ADMISSION_FAILURE,
      }),
    );

    await expect(
      act(async () =>
        hook.result.current.send({
          message: "The late answer.",
          restartAfterAccepted: false,
          afterAcceptedId: "pending-question",
          afterAccepted,
        }),
      ),
    ).rejects.toThrow("close failed");

    await act(async () => {
      await hook.result.current.send({
        message: "Retry from transcript.",
        restartAfterAccepted: false,
      });
    });

    expect(handler).toHaveBeenCalledOnce();
    expect(afterAccepted).toHaveBeenCalledTimes(2);
    expect(hook.result.current.state.status).toBe("sent");
  });

  it("runs an after-accept action requested by a concurrent caller", async () => {
    let accept!: (value: "sent") => void;
    const handler = vi.fn(
      () =>
        new Promise<"sent">((resolve) => {
          accept = resolve;
        }),
    );
    const afterAccepted = vi.fn();
    const hook = renderHook(() =>
      useSessionMessageAdmission({
        key: `test:${TASK_ID}:concurrent-close-action`,
        taskId: TASK_ID,
        sessionId: SESSION_ID,
        handler,
        unavailableMessage: SESSION_UNAVAILABLE,
        failureMessage: ADMISSION_FAILURE,
      }),
    );

    let first!: Promise<unknown>;
    let second!: Promise<unknown>;
    await act(async () => {
      first = hook.result.current.send({
        message: "The late answer.",
        restartAfterAccepted: false,
      });
      await Promise.resolve();
      second = hook.result.current.send({
        message: "The late answer.",
        restartAfterAccepted: false,
        afterAcceptedId: "pending-question",
        afterAccepted,
      });
    });
    await waitFor(() => expect(accept).toBeTypeOf("function"));
    await act(async () => {
      accept("sent");
      await Promise.all([first, second]);
    });

    expect(handler).toHaveBeenCalledOnce();
    expect(afterAccepted).toHaveBeenCalledOnce();
  });
});
