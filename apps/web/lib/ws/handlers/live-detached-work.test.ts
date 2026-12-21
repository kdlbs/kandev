import { describe, expect, it, vi } from "vitest";
import type { StoreApi } from "zustand";
import type { AppState } from "@/lib/state/store";
import { createMessagesHandlerRegistration } from "./messages";

const TEST_TIMESTAMP = "2026-08-02T00:00:00.000Z";
const SESSION_ID = "session-1";
const OTHER_SESSION_ID = "session-2";
const ADD_ACTION = "session.message.added";
const UPDATE_ACTION = "session.message.updated";
const PARENT_TOOL_CALL_ID = "parent";
const CHILD_TOOL_CALL_ID = "nested";
const STATUS_RUNNING = "running";
const STATUS_UNKNOWN = "unknown";
const LATE_CHILD_ID = "late-child";
const LATE_PARENT_ID = "late-parent";

type StoredMessage = {
  id?: string;
  session_id?: string;
  metadata?: Record<string, unknown>;
  [key: string]: unknown;
};

const DETACHED_CARD_METADATA = {
  tool_call_id: PARENT_TOOL_CALL_ID,
  status: STATUS_RUNNING,
  normalized: {
    kind: "subagent_task",
    background_work: { kind: "subagent", detached: true, ended: false },
    subagent_task: { status: STATUS_RUNNING },
  },
};

function childToolMetadata(): Record<string, unknown> {
  return {
    tool_call_id: CHILD_TOOL_CALL_ID,
    parent_tool_call_id: PARENT_TOOL_CALL_ID,
    status: STATUS_RUNNING,
  };
}

function cardMessage(metadata: Record<string, unknown> = DETACHED_CARD_METADATA): StoredMessage {
  return {
    id: "parent-message",
    session_id: SESSION_ID,
    task_id: "task-1",
    type: "tool_call",
    metadata,
  };
}

function payload(
  messageId: string,
  metadata: Record<string, unknown>,
  overrides: Record<string, unknown> = {},
) {
  return {
    task_id: "task-1",
    session_id: SESSION_ID,
    message_id: messageId,
    turn_id: "turn-1",
    author_type: "agent" as const,
    author_id: "agent-1",
    content: "Terminal",
    type: "tool_call",
    created_at: TEST_TIMESTAMP,
    updated_at: "2026-08-02T00:00:01.000Z",
    metadata,
    ...overrides,
  };
}

function frame(
  action: string,
  messageId: string,
  metadata: Record<string, unknown>,
  overrides: Record<string, unknown> = {},
) {
  return {
    id: `${action}-${messageId}`,
    type: "notification",
    action,
    payload: payload(messageId, metadata, overrides),
    timestamp: TEST_TIMESTAMP,
  };
}

function makeStore(initial: Record<string, StoredMessage[]> = {}, mutateState = false) {
  const sessions = structuredClone(initial);
  const updateMessage = vi.fn();
  const updateMessages = vi.fn((updates: StoredMessage[]) => {
    if (!mutateState) return;
    for (const update of updates) {
      const sessionID = String(update.session_id);
      const list = (sessions[sessionID] ??= []);
      const index = list.findIndex((candidate) => candidate.id === update.id);
      if (index >= 0) list[index] = update;
      else list.push(update);
    }
  });
  const addMessage = vi.fn((message: StoredMessage) => {
    if (!mutateState) return;
    const sessionID = String(message.session_id);
    (sessions[sessionID] ??= []).push(message);
  });
  const state = {
    updateMessage,
    updateMessages,
    addMessage,
    removeMessage: vi.fn(),
    setTaskSessionPendingAction: vi.fn(),
    messages: { bySession: sessions },
    turns: {
      bySession: {
        [SESSION_ID]: [{ id: "turn-1", completed_at: TEST_TIMESTAMP }],
      },
    },
  };
  return {
    store: { getState: () => state } as unknown as StoreApi<AppState>,
    addMessage,
    updateMessages,
  };
}

describe("late detached background messages", () => {
  it.each([
    [ADD_ACTION, true],
    [UPDATE_ACTION, true],
    [ADD_ACTION, false],
    [UPDATE_ACTION, false],
  ] as const)("keeps a running %s tool open (detached card self=%s)", (action, detachedSelf) => {
    const initial: Record<string, StoredMessage[]> = detachedSelf
      ? {}
      : { [SESSION_ID]: [cardMessage()] };
    const { store, addMessage, updateMessages } = makeStore(initial, true);
    const registration = createMessagesHandlerRegistration(store);
    const metadata = detachedSelf ? DETACHED_CARD_METADATA : childToolMetadata();

    registration.handlers[action]!(frame(action, "late", metadata) as never);
    registration.scheduler.flush();

    const settled =
      action === ADD_ACTION
        ? addMessage.mock.calls[0]?.[0]
        : updateMessages.mock.calls[0]?.[0]?.[0];
    expect(settled?.metadata?.status).toBe(STATUS_RUNNING);
    registration.dispose();
  });

  it("checks queued parent updates in the same frame for a late child tool", () => {
    const { store, updateMessages } = makeStore();
    const registration = createMessagesHandlerRegistration(store);

    registration.handlers[UPDATE_ACTION]!(
      frame(UPDATE_ACTION, LATE_CHILD_ID, childToolMetadata()) as never,
    );
    registration.handlers[UPDATE_ACTION]!(
      frame(UPDATE_ACTION, LATE_PARENT_ID, DETACHED_CARD_METADATA) as never,
    );
    registration.scheduler.flush();

    const updated = updateMessages.mock.calls[0]?.[0] ?? [];
    expect(updated.find((message) => message.id === LATE_CHILD_ID)?.metadata?.status).toBe(
      STATUS_RUNNING,
    );
    expect(updated.find((message) => message.id === LATE_PARENT_ID)?.metadata?.status).toBe(
      STATUS_RUNNING,
    );
    registration.dispose();
  });

  it("keeps an added child open when its parent update was flushed from the queue", () => {
    const { store, addMessage, updateMessages } = makeStore({}, true);
    const registration = createMessagesHandlerRegistration(store);

    registration.handlers[UPDATE_ACTION]!(
      frame(UPDATE_ACTION, LATE_PARENT_ID, DETACHED_CARD_METADATA) as never,
    );
    registration.handlers[ADD_ACTION]!(
      frame(ADD_ACTION, LATE_CHILD_ID, childToolMetadata()) as never,
    );

    expect(updateMessages).toHaveBeenCalledTimes(1);
    expect(addMessage.mock.calls[0]?.[0]?.metadata?.status).toBe(STATUS_RUNNING);
    registration.dispose();
  });
});

describe("late detached background settlement boundaries", () => {
  it("settles a child when a queued parent update ends the detached card", () => {
    const endedParent = {
      ...DETACHED_CARD_METADATA,
      normalized: {
        ...DETACHED_CARD_METADATA.normalized,
        background_work: { kind: "subagent", detached: true, ended: true },
      },
    };
    const { store, updateMessages } = makeStore({ [SESSION_ID]: [cardMessage()] });
    const registration = createMessagesHandlerRegistration(store);

    registration.handlers[UPDATE_ACTION]!(
      frame(UPDATE_ACTION, LATE_CHILD_ID, childToolMetadata()) as never,
    );
    registration.handlers[UPDATE_ACTION]!(
      frame(UPDATE_ACTION, LATE_PARENT_ID, endedParent) as never,
    );
    registration.scheduler.flush();

    const updated = updateMessages.mock.calls[0]?.[0] ?? [];
    expect(updated.find((message) => message.id === LATE_CHILD_ID)?.metadata?.status).toBe(
      "complete",
    );
    registration.dispose();
  });

  it("does not borrow a parent from another session or a non-direct card", () => {
    const otherSessionCard = cardMessage();
    otherSessionCard.session_id = OTHER_SESSION_ID;
    const { store, addMessage } = makeStore({
      [OTHER_SESSION_ID]: [otherSessionCard],
      [SESSION_ID]: [
        cardMessage({
          ...DETACHED_CARD_METADATA,
          tool_call_id: "grandparent",
        }),
      ],
    });
    const registration = createMessagesHandlerRegistration(store);

    registration.handlers[ADD_ACTION]!(
      frame(ADD_ACTION, LATE_CHILD_ID, childToolMetadata()) as never,
    );

    expect(addMessage.mock.calls[0]?.[0]?.metadata?.status).toBe("complete");
    registration.dispose();
  });

  it("preserves foreground settlement and terminal or unknown statuses", () => {
    const { store, addMessage } = makeStore();
    const registration = createMessagesHandlerRegistration(store);

    for (const [id, status] of [
      ["foreground", STATUS_RUNNING],
      [LATE_CHILD_ID, STATUS_UNKNOWN],
      ["failed", "failed"],
      ["terminal", "complete"],
    ] as const) {
      registration.handlers[ADD_ACTION]!(
        frame(ADD_ACTION, id, { tool_call_id: id, status }) as never,
      );
    }

    expect(addMessage.mock.calls.map(([message]) => message.metadata?.status)).toEqual([
      "complete",
      STATUS_UNKNOWN,
      "failed",
      "complete",
    ]);
    registration.dispose();
  });
});

describe("late detached background session isolation", () => {
  it.each([
    [true, true],
    [true, false],
    [false, true],
    [false, false],
  ] as const)(
    "partitions same-frame incoming updates (localLive=%s childFirst=%s)",
    (localLive, childFirst) => {
      const initial: Record<string, StoredMessage[]> = localLive
        ? { [SESSION_ID]: [cardMessage()] }
        : {};
      const { store, updateMessages } = makeStore(initial);
      const registration = createMessagesHandlerRegistration(store);
      const child = frame(UPDATE_ACTION, LATE_CHILD_ID, childToolMetadata());
      const foreign = frame(
        UPDATE_ACTION,
        LATE_PARENT_ID,
        { ...DETACHED_CARD_METADATA, status: localLive ? STATUS_UNKNOWN : STATUS_RUNNING },
        { session_id: OTHER_SESSION_ID },
      );

      for (const incomingFrame of childFirst ? [child, foreign] : [foreign, child]) {
        registration.handlers[UPDATE_ACTION]!(incomingFrame as never);
      }
      registration.scheduler.flush();

      const updated = updateMessages.mock.calls[0]?.[0] ?? [];
      expect(updated.find((message) => message.id === LATE_CHILD_ID)?.metadata?.status).toBe(
        localLive ? STATUS_RUNNING : "complete",
      );
      registration.dispose();
    },
  );
});
