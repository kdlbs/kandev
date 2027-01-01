import { act, cleanup, renderHook, waitFor } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { createAppStore } from "@/lib/state/store";
import {
  sessionId as toSessionId,
  taskId as toTaskId,
  type Message,
  type TaskSession,
} from "@/lib/types/http";
import {
  useLateClarificationMessage,
  type LateClarificationSnapshot,
} from "./use-late-clarification-message";
import { deriveSessionInputMode } from "./domains/session/session-input-mode";

const admissionMock = vi.hoisted(() => vi.fn());
const resolvedSessionMock = vi.hoisted(() => vi.fn());
const fetchTaskSessionMock = vi.hoisted(() => vi.fn());
const listTaskSessionMessagesMock = vi.hoisted(() => vi.fn());
const closeLateAnswerMock = vi.hoisted(() => vi.fn());
const storeRef = vi.hoisted(() => ({ current: null as ReturnType<typeof createAppStore> | null }));
const TASK_ID = "task-late-answer";
const SESSION_ID = "session-late-answer";
const QUESTION_ID = "question-1";
const CREATED_AT = "2026-09-19T00:00:00Z";
const KEPT_ANSWER = "Keep this answer";
const CLOSE_RETRY_PENDING_ID = "pending-close-retry";
const TARGET_PENDING_ID = "pending-target-session";

vi.mock("react-i18next", () => ({
  useTranslation: () => ({ t: (key: string) => key }),
}));

vi.mock("@/components/state-provider", () => ({
  useAppStoreApi: () => storeRef.current,
}));

vi.mock("@/hooks/use-message-handler", () => ({
  useMessageHandler: (params: { resolvedSessionId: string | null }) => {
    resolvedSessionMock(params.resolvedSessionId);
    return { handleSendMessageWithOutcome: admissionMock };
  },
}));

vi.mock("@/lib/api/domains/session-api", () => ({
  fetchTaskSession: fetchTaskSessionMock,
  listTaskSessionMessages: listTaskSessionMessagesMock,
}));

vi.mock("@/lib/api/domains/inbox-api", () => ({
  closeAnsweredUnansweredClarification: closeLateAnswerMock,
}));

function deferred<T>() {
  let resolve!: (value: T) => void;
  let reject!: (reason?: unknown) => void;
  const promise = new Promise<T>((resolvePromise, rejectPromise) => {
    resolve = resolvePromise;
    reject = rejectPromise;
  });
  return { promise, resolve, reject };
}

function sourceMessage(pendingId: string): Message {
  return {
    id: `message-${pendingId}`,
    task_id: toTaskId(TASK_ID),
    session_id: toSessionId(SESSION_ID),
    author_type: "agent",
    type: "clarification_request",
    content: "Choose one",
    created_at: CREATED_AT,
    metadata: {
      pending_id: pendingId,
      question_id: QUESTION_ID,
      question_index: 0,
      question_total: 1,
      status: "expired",
      question: {
        id: QUESTION_ID,
        prompt: "Choose one",
        options: [{ option_id: "option-1", label: "Option one" }],
      },
    },
  } as unknown as Message;
}

function sourceSession(overrides: Partial<TaskSession> = {}): TaskSession {
  return {
    id: toSessionId(SESSION_ID),
    task_id: toTaskId(TASK_ID),
    state: "RUNNING",
    foreground_activity: "background",
    supports_steering: false,
    started_at: CREATED_AT,
    updated_at: CREATED_AT,
    ...overrides,
  } as TaskSession;
}

function resetStore() {
  storeRef.current = createAppStore();
}

beforeEach(() => {
  resetStore();
  admissionMock.mockReset();
  admissionMock.mockImplementation(async () => {
    const session = storeRef.current!.getState().taskSessions.items[SESSION_ID];
    return deriveSessionInputMode(session) === "queue" ? "queued" : "sent";
  });
  resolvedSessionMock.mockReset();
  fetchTaskSessionMock.mockReset();
  listTaskSessionMessagesMock.mockReset();
  closeLateAnswerMock.mockReset();
});

afterEach(() => {
  cleanup();
  vi.clearAllMocks();
});

describe("useLateClarificationMessage", () => {
  it("retains a failed draft and client identity across unmount and remount", async () => {
    const source = sourceMessage("pending-remount");
    const state = storeRef.current!.getState();
    state.setTaskSession(sourceSession());
    state.mergeMessages(source.session_id, [source]);
    const firstDelivery = deferred<"sent">();
    admissionMock.mockReturnValueOnce(firstDelivery.promise).mockResolvedValueOnce("queued");
    const snapshot: LateClarificationSnapshot = {
      messages: [source],
      answers: [{ question_id: QUESTION_ID, selected_options: ["option-1"] }],
    };

    const first = renderHook(() =>
      // eslint-disable-next-line react-hooks/rules-of-hooks -- renderHook callback is the hook under test.
      useLateClarificationMessage(source),
    );
    let firstSend!: Promise<"sent" | "queued">;
    await act(async () => {
      firstSend = first.result.current.send(snapshot);
      await waitFor(() => expect(admissionMock).toHaveBeenCalledTimes(1));
    });
    const firstClientMessageId = admissionMock.mock.calls[0][0].clientMessageId;
    first.unmount();
    firstDelivery.reject(new Error("transport unavailable"));
    await expect(firstSend).rejects.toThrow("transport unavailable");

    const remounted = renderHook(() =>
      // eslint-disable-next-line react-hooks/rules-of-hooks -- renderHook callback is the hook under test.
      useLateClarificationMessage(source),
    );
    expect(remounted.result.current.state).toMatchObject({
      status: "error",
      snapshot,
    });

    await act(async () => {
      await remounted.result.current.send(snapshot);
    });
    expect(admissionMock.mock.calls[1][0].clientMessageId).toBe(firstClientMessageId);
    expect(remounted.result.current.state.status).toBe("queued");
  });

  it("shares a delayed failure from the active form with the transcript form", async () => {
    const source = sourceMessage("pending-shared");
    const state = storeRef.current!.getState();
    state.setTaskSession(sourceSession());
    state.mergeMessages(source.session_id, [source]);
    const delivery = deferred<"sent">();
    admissionMock.mockReturnValueOnce(delivery.promise);
    const snapshot: LateClarificationSnapshot = {
      messages: [source],
      answers: [{ question_id: QUESTION_ID, custom_text: KEPT_ANSWER }],
    };

    const active = renderHook(() => useLateClarificationMessage(source));
    const transcript = renderHook(() => useLateClarificationMessage(source));
    let send!: Promise<"sent" | "queued">;
    await act(async () => {
      send = active.result.current.send(snapshot);
      await waitFor(() => expect(transcript.result.current.state.status).toBe("sending"));
    });
    delivery.reject(new Error("late delivery failed"));
    await expect(send).rejects.toThrow("late delivery failed");
    await waitFor(() => expect(transcript.result.current.state.status).toBe("error"));
    expect(transcript.result.current.state.snapshot?.answers).toEqual(snapshot.answers);
  });
});

describe("useLateClarificationMessage source session refresh", () => {
  it("refreshes a cached source session before deriving admission mode", async () => {
    const source = sourceMessage("pending-stale");
    const state = storeRef.current!.getState();
    state.setTaskSession(sourceSession());
    state.mergeMessages(source.session_id, [source], { historyInitialized: true });
    fetchTaskSessionMock.mockResolvedValue({
      session: { ...sourceSession(), state: "RUNNING" },
    });
    let stateAtAdmission: string | undefined;
    admissionMock.mockImplementation(async () => {
      stateAtAdmission = storeRef.current!.getState().taskSessions.items[source.session_id]?.state;
      return "queued";
    });
    const snapshot: LateClarificationSnapshot = {
      messages: [source],
      answers: [{ question_id: QUESTION_ID, selected_options: ["option-1"] }],
    };

    const hook = renderHook(() => useLateClarificationMessage(source));
    await act(async () => {
      await hook.result.current.send(snapshot);
    });

    expect(fetchTaskSessionMock).toHaveBeenCalledWith(SESSION_ID, { cache: "no-store" });
    expect(listTaskSessionMessagesMock).not.toHaveBeenCalled();
    expect(stateAtAdmission).toBe("RUNNING");
    expect(hook.result.current.state.status).toBe("queued");
  });

  it("hydrates a source session and transcript before Inbox admission", async () => {
    const source = sourceMessage("pending-inbox");
    const session = sourceSession();
    fetchTaskSessionMock.mockResolvedValue({ session });
    listTaskSessionMessagesMock.mockResolvedValue({
      messages: [source],
      has_more: false,
      cursor: "",
    });
    admissionMock.mockResolvedValue("sent");
    const snapshot: LateClarificationSnapshot = {
      messages: [source],
      answers: [{ question_id: QUESTION_ID, selected_options: ["option-1"] }],
    };

    const hook = renderHook(() => useLateClarificationMessage(source));
    await act(async () => {
      await hook.result.current.send(snapshot);
    });

    expect(fetchTaskSessionMock).toHaveBeenCalledWith(source.session_id, { cache: "no-store" });
    expect(listTaskSessionMessagesMock).toHaveBeenCalledWith(
      source.session_id,
      { limit: 100, sort: "asc" },
      { cache: "no-store" },
    );
    expect(storeRef.current!.getState().taskSessions.items[source.session_id]).toEqual(session);
    expect(storeRef.current!.getState().messages.bySession[source.session_id]).toEqual([source]);
    expect(admissionMock).toHaveBeenCalledWith(
      expect.objectContaining({ clientMessageId: expect.any(String) }),
    );
    expect(hook.result.current.state.status).toBe("sent");
  });
});

describe("late clarification refresh with live session updates", () => {
  it.each([
    { name: "newer state", state: "IDLE" as const, liveUpdatedAt: "2026-09-19T00:00:01Z" },
    {
      name: "same-timestamp activity",
      state: "RUNNING" as const,
      liveUpdatedAt: CREATED_AT,
    },
  ])(
    "preserves a $name event that arrives during the refresh",
    async ({ name, state, liveUpdatedAt }) => {
      const store = storeRef.current!;
      const fetched = sourceSession({ state });
      store.getState().setTaskSession(fetched);
      const source = sourceMessage(`pending-${name}`);
      store.getState().mergeMessages(SESSION_ID, [source], { historyInitialized: true });
      let finishRefresh!: (response: { session: TaskSession }) => void;
      fetchTaskSessionMock.mockReturnValue(
        new Promise<{ session: TaskSession }>((resolve) => {
          finishRefresh = resolve;
        }),
      );
      const snapshot: LateClarificationSnapshot = {
        messages: [source],
        answers: [{ question_id: QUESTION_ID, custom_text: KEPT_ANSWER }],
      };
      const hook = renderHook(() => useLateClarificationMessage(source));
      let send!: Promise<"sent" | "queued">;
      await act(async () => {
        send = hook.result.current.send(snapshot);
      });
      expect(fetchTaskSessionMock).toHaveBeenCalledTimes(1);
      expect(admissionMock).not.toHaveBeenCalled();

      await act(async () => {
        store.getState().upsertTaskSessionFromEvent(
          toTaskId(TASK_ID),
          sourceSession({
            foreground_activity: "generating",
            updated_at: liveUpdatedAt,
          }),
        );
        finishRefresh({ session: fetched });
        await expect(send).resolves.toBe("queued");
      });

      expect(store.getState().taskSessions.items[SESSION_ID]).toMatchObject({
        state: "RUNNING",
        foreground_activity: "generating",
        updated_at: liveUpdatedAt,
      });
      expect(listTaskSessionMessagesMock).not.toHaveBeenCalled();
      expect(hook.result.current.state.status).toBe("queued");
    },
  );
});

describe("late clarification refresh ordering and retry", () => {
  it("accepts fresh activity when the live event preceded the refresh", async () => {
    const store = storeRef.current!;
    store
      .getState()
      .upsertTaskSessionFromEvent(
        toTaskId(TASK_ID),
        sourceSession({ foreground_activity: "generating" }),
      );
    const source = sourceMessage("pending-before-refresh");
    store.getState().mergeMessages(SESSION_ID, [source], { historyInitialized: true });
    fetchTaskSessionMock.mockResolvedValue({ session: sourceSession() });
    const snapshot: LateClarificationSnapshot = {
      messages: [source],
      answers: [{ question_id: QUESTION_ID, custom_text: KEPT_ANSWER }],
    };
    const hook = renderHook(() => useLateClarificationMessage(source));

    await act(async () => {
      await expect(hook.result.current.send(snapshot)).resolves.toBe("queued");
    });

    expect(store.getState().taskSessions.items[SESSION_ID].foreground_activity).toBe("background");
    expect(hook.result.current.state.status).toBe("queued");
  });

  it("retains the answer after a refresh error and permits retry", async () => {
    const store = storeRef.current!;
    store
      .getState()
      .setTaskSession(sourceSession({ state: "RUNNING", foreground_activity: "background" }));
    const source = sourceMessage("pending-refresh-error");
    store.getState().mergeMessages(SESSION_ID, [source], { historyInitialized: true });
    const snapshot: LateClarificationSnapshot = {
      messages: [source],
      answers: [{ question_id: QUESTION_ID, custom_text: KEPT_ANSWER }],
    };
    const error = new Error("Refresh unavailable");
    fetchTaskSessionMock.mockRejectedValueOnce(error).mockResolvedValueOnce({
      session: sourceSession({ state: "RUNNING", foreground_activity: "background" }),
    });
    const hook = renderHook(() => useLateClarificationMessage(source));

    await act(async () => {
      await expect(hook.result.current.send(snapshot)).rejects.toThrow(error);
    });

    expect(admissionMock).not.toHaveBeenCalled();
    expect(hook.result.current.state).toMatchObject({ status: "error", error, snapshot });

    await act(async () => {
      await expect(hook.result.current.send(snapshot)).resolves.toBe("queued");
    });

    expect(fetchTaskSessionMock).toHaveBeenCalledTimes(2);
    expect(admissionMock).toHaveBeenCalledTimes(1);
    expect(hook.result.current.state.status).toBe("queued");
  });
});

describe("useLateClarificationMessage unanswered close retry", () => {
  it("retries closing an unanswered question without admitting a second message", async () => {
    const source = sourceMessage(CLOSE_RETRY_PENDING_ID);
    const state = storeRef.current!.getState();
    state.setTaskSession(sourceSession());
    state.mergeMessages(source.session_id, [source]);
    admissionMock.mockResolvedValue("sent");
    closeLateAnswerMock
      .mockRejectedValueOnce(new Error("close unavailable"))
      .mockResolvedValueOnce(undefined);
    const snapshot: LateClarificationSnapshot = {
      messages: [source],
      answers: [{ question_id: QUESTION_ID, custom_text: "Keep the deployment as is" }],
    };
    const closeOptions = { closeUnansweredPendingId: CLOSE_RETRY_PENDING_ID };
    const hook = renderHook(() => useLateClarificationMessage(source));

    await expect(act(async () => hook.result.current.send(snapshot, closeOptions))).rejects.toThrow(
      "close unavailable",
    );
    const firstMessageID = admissionMock.mock.calls[0][0].clientMessageId;
    expect(firstMessageID.startsWith(`late:${CLOSE_RETRY_PENDING_ID}:`)).toBe(true);
    expect(firstMessageID.slice(`late:${CLOSE_RETRY_PENDING_ID}:`.length)).toMatch(
      /^[0-9a-f]{8}-[0-9a-f]{4}-[1-8][0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$/i,
    );
    expect(closeLateAnswerMock).toHaveBeenNthCalledWith(
      1,
      CLOSE_RETRY_PENDING_ID,
      firstMessageID,
      source.session_id,
    );

    await act(async () => {
      await hook.result.current.send(snapshot, closeOptions);
    });

    expect(admissionMock).toHaveBeenCalledTimes(1);
    expect(closeLateAnswerMock).toHaveBeenNthCalledWith(
      2,
      CLOSE_RETRY_PENDING_ID,
      firstMessageID,
      source.session_id,
    );
    expect(hook.result.current.state.status).toBe("sent");
  });

  it("creates a new bound admission when an Inbox answer follows an admitted chat answer", async () => {
    const pendingId = "pending-chat-then-inbox";
    const source = sourceMessage(pendingId);
    const state = storeRef.current!.getState();
    state.setTaskSession(sourceSession());
    state.mergeMessages(source.session_id, [source]);
    admissionMock.mockResolvedValueOnce("sent").mockResolvedValueOnce("queued");
    closeLateAnswerMock.mockResolvedValue(undefined);
    const chatSnapshot: LateClarificationSnapshot = {
      messages: [source],
      answers: [{ question_id: QUESTION_ID, custom_text: "Chat answer" }],
    };
    const inboxSnapshot: LateClarificationSnapshot = {
      messages: [source],
      answers: [{ question_id: QUESTION_ID, custom_text: "Inbox answer" }],
    };
    const hook = renderHook(() => useLateClarificationMessage(source));

    await act(async () => {
      await hook.result.current.send(chatSnapshot);
    });
    await act(async () => {
      await hook.result.current.send(inboxSnapshot, {
        closeUnansweredPendingId: pendingId,
      });
    });

    expect(admissionMock).toHaveBeenCalledTimes(2);
    const firstMessageID = admissionMock.mock.calls[0][0].clientMessageId;
    const secondMessageID = admissionMock.mock.calls[1][0].clientMessageId;
    expect(firstMessageID).toMatch(new RegExp(`^late:${pendingId}:`));
    expect(secondMessageID).toMatch(new RegExp(`^late:${pendingId}:`));
    expect(secondMessageID).not.toBe(firstMessageID);
    expect(closeLateAnswerMock).toHaveBeenCalledWith(pendingId, secondMessageID, source.session_id);
    expect(hook.result.current.state.status).toBe("queued");
  });
});

describe("useLateClarificationMessage target session", () => {
  it("admits and closes an unanswered answer on the selected task session", async () => {
    const source = sourceMessage(TARGET_PENDING_ID);
    const targetSessionId = toSessionId("session-target");
    const targetSession = { ...sourceSession(), id: targetSessionId };
    fetchTaskSessionMock.mockResolvedValue({ session: targetSession });
    const state = storeRef.current!.getState();
    state.mergeMessages(targetSessionId, []);
    admissionMock.mockResolvedValue("sent");
    closeLateAnswerMock.mockResolvedValue(undefined);
    const snapshot: LateClarificationSnapshot = {
      messages: [source],
      answers: [{ question_id: QUESTION_ID, selected_options: ["option-1"] }],
    };
    const hook = renderHook(() => useLateClarificationMessage(source, targetSessionId));

    await act(async () => {
      await hook.result.current.send(snapshot, {
        closeUnansweredPendingId: TARGET_PENDING_ID,
      });
    });

    expect(resolvedSessionMock).toHaveBeenLastCalledWith(targetSessionId);
    expect(fetchTaskSessionMock).toHaveBeenCalledWith(targetSessionId, { cache: "no-store" });
    expect(closeLateAnswerMock).toHaveBeenCalledWith(
      TARGET_PENDING_ID,
      admissionMock.mock.calls[0][0].clientMessageId,
      targetSessionId,
    );
  });
});
