import { act, renderHook } from "@testing-library/react";
import type { RefObject } from "react";
import { beforeEach, describe, expect, it, vi } from "vitest";
import type {
  ChatInputContainerHandle,
  ChatSubmitPayload,
  ChatSubmitResult,
} from "@/components/task/chat/chat-input-container";
import type { Message } from "@/lib/types/http";
import type { QueuedMessage } from "@/lib/state/slices/session/types";
import {
  createOpeningMessageHandoff,
  readOpeningMessageHandoff,
  writeOpeningMessageHandoff,
} from "./opening-message-handoff";
import { useQuickChatOpeningMessage } from "./use-quick-chat-opening-message";

const OPENING_TEXT = "Inspect the trace";
const OPENING_MESSAGE_ID = "opening-message-1";
const identity = { userId: "user-1", workspaceId: "workspace-1", sessionId: "session-1" };
const openingPayload = {
  message: OPENING_TEXT,
  clientMessageId: OPENING_MESSAGE_ID,
  attachments: [
    {
      type: "resource" as const,
      attachment_id: "trace-1",
      mime_type: "text/plain",
      name: "trace.txt",
      size_bytes: 32,
    },
  ],
};

function renderOpeningMessage(args: {
  sessionState: string;
  inputMode: "direct" | "queue" | "unavailable";
  queueReady: boolean;
  queueOperationActive?: () => boolean;
  queueEntries?: QueuedMessage[];
  messages?: Message[];
  submit?: (payload: ChatSubmitPayload) => ChatSubmitResult;
  input?: Partial<ChatInputContainerHandle>;
  removeQueueEntry?: (entryId: string) => Promise<unknown>;
}) {
  const submit = args.submit ?? vi.fn((_payload: ChatSubmitPayload) => true);
  const inputRef = {
    current: {
      getValue: vi.fn().mockReturnValue(""),
      getAttachments: vi.fn().mockReturnValue([]),
      getTextareaElement: vi.fn().mockReturnValue(document.createElement("div")),
      insertText: vi.fn(),
      restoreStagedAttachments: vi.fn(),
      ...args.input,
    },
  } as unknown as RefObject<ChatInputContainerHandle | null>;
  const removeQueueEntry =
    args.removeQueueEntry ?? vi.fn((_entryId: string) => Promise.resolve(undefined));
  const props = {
    enabled: true,
    identity,
    taskId: "task-1",
    sessionState: args.sessionState,
    inputMode: args.inputMode,
    queueReady: args.queueReady,
    queueLoading: false,
    queueOperationActive: args.queueOperationActive ?? (() => false),
    messagesLoading: false,
    messages: args.messages ?? [],
    queueEntries: args.queueEntries ?? [],
    submit,
    inputRef,
    removeQueueEntry,
  };
  const view = renderHook((currentProps) => useQuickChatOpeningMessage(currentProps), {
    initialProps: props,
  });
  const rerenderWith = (overrides: Partial<typeof props> = {}) =>
    view.rerender({ ...props, ...overrides });
  return { ...view, rerenderWith, inputRef, removeQueueEntry };
}

async function reconcileOpeningMessage(
  view: ReturnType<typeof renderOpeningMessage>,
  submit: (payload: ChatSubmitPayload) => ChatSubmitResult,
) {
  const recordedMessage = {
    id: OPENING_MESSAGE_ID,
    session_id: identity.sessionId,
    task_id: "task-1",
    author_type: "user",
    content: OPENING_TEXT,
    type: "message",
    created_at: "2026-12-16T12:00:00Z",
  } as Message;
  view.rerender({
    enabled: true,
    identity,
    taskId: "task-1",
    sessionState: "STARTING",
    inputMode: "queue",
    queueReady: true,
    queueLoading: false,
    queueOperationActive: () => false,
    messagesLoading: false,
    messages: [recordedMessage],
    queueEntries: [],
    submit,
    inputRef: view.inputRef,
    removeQueueEntry: view.removeQueueEntry,
  });
  await act(async () => {});
  expect(readOpeningMessageHandoff(identity)).toBeNull();
  view.unmount();
}

beforeEach(() => sessionStorage.clear());

describe("opening message admission", () => {
  it("waits through CREATED and admits once through the startup queue", async () => {
    writeOpeningMessageHandoff(identity, createOpeningMessageHandoff(openingPayload, false));
    const submit = vi.fn().mockResolvedValue(true);
    const view = renderOpeningMessage({
      sessionState: "CREATED",
      inputMode: "unavailable",
      queueReady: false,
      submit,
    });
    await act(async () => {});

    expect(submit).not.toHaveBeenCalled();
    expect(view.result.current.handoff?.attempted).toBe(false);

    view.unmount();
    const starting = renderOpeningMessage({
      sessionState: "STARTING",
      inputMode: "queue",
      queueReady: true,
      submit,
    });
    await act(async () => {});

    expect(submit).toHaveBeenCalledTimes(1);
    expect(submit).toHaveBeenCalledWith({
      message: OPENING_TEXT,
      clientMessageId: OPENING_MESSAGE_ID,
      attachments: openingPayload.attachments,
    });
    expect(readOpeningMessageHandoff(identity)?.attempted).toBe(true);

    starting.unmount();
    const restored = renderOpeningMessage({
      sessionState: "STARTING",
      inputMode: "queue",
      queueReady: true,
      submit,
    });
    await act(async () => {});
    expect(submit).toHaveBeenCalledTimes(1);

    await reconcileOpeningMessage(restored, submit);
  });

  it("waits for the initial queue refresh before admitting a startup message", async () => {
    writeOpeningMessageHandoff(identity, createOpeningMessageHandoff(openingPayload, false));
    let queueOperationActive = true;
    const submit = vi.fn().mockResolvedValue(true);
    const view = renderOpeningMessage({
      sessionState: "STARTING",
      inputMode: "queue",
      queueReady: true,
      queueOperationActive: () => queueOperationActive,
      submit,
    });
    await act(async () => {});

    expect(submit).not.toHaveBeenCalled();
    expect(view.result.current.handoff?.attempted).toBe(false);

    queueOperationActive = false;
    await act(async () => view.rerenderWith());

    expect(submit).toHaveBeenCalledTimes(1);
    expect(view.result.current.handoff?.attempted).toBe(true);
    view.unmount();
  });
});

describe("failed opening edits", () => {
  it("restores a failed opening into an empty composer and cancels its matching queue entry", async () => {
    writeOpeningMessageHandoff(identity, {
      ...createOpeningMessageHandoff(openingPayload, true),
      status: "failed",
    });
    const queueEntry = {
      id: OPENING_MESSAGE_ID,
      session_id: identity.sessionId,
      task_id: "task-1",
      content: OPENING_TEXT,
      plan_mode: false,
      queued_at: "2026-12-16T12:00:00Z",
      metadata: { client_queue_id: OPENING_MESSAGE_ID },
    } as QueuedMessage;
    const removeQueueEntry = vi.fn().mockResolvedValue(undefined);
    const submit = vi.fn().mockResolvedValue(false);
    const input = {
      getValue: vi.fn().mockReturnValue(""),
      getAttachments: vi.fn().mockReturnValue([]),
      insertText: vi.fn(),
      restoreStagedAttachments: vi.fn(),
    };
    const view = renderOpeningMessage({
      sessionState: "WAITING_FOR_INPUT",
      inputMode: "direct",
      queueReady: true,
      queueEntries: [queueEntry],
      submit,
      input,
      removeQueueEntry,
    });
    await act(async () => {});

    expect(view.result.current.handoff?.status).toBe("failed");
    await act(async () => view.result.current.edit());

    expect(input.insertText).toHaveBeenCalledWith(OPENING_TEXT, 0, 0);
    expect(input.restoreStagedAttachments).toHaveBeenCalledWith(openingPayload.attachments);
    expect(removeQueueEntry).toHaveBeenCalledWith(OPENING_MESSAGE_ID);
    expect(readOpeningMessageHandoff(identity)).toBeNull();
  });

  it("waits for a stopped-session composer to mount before restoring the failed opening", async () => {
    writeOpeningMessageHandoff(identity, {
      ...createOpeningMessageHandoff(openingPayload, true),
      status: "failed",
    });
    const input = {
      getValue: vi.fn().mockReturnValue(""),
      getAttachments: vi.fn().mockReturnValue([]),
      getTextareaElement: vi.fn().mockReturnValue(null),
      insertText: vi.fn(),
      restoreStagedAttachments: vi.fn(),
    };
    const view = renderOpeningMessage({
      sessionState: "FAILED",
      inputMode: "unavailable",
      queueReady: false,
      input,
    });
    await act(async () => {});

    await act(async () => view.result.current.edit());

    expect(view.result.current.showComposerForStoppedSession).toBe(true);
    expect(input.insertText).not.toHaveBeenCalled();
    expect(readOpeningMessageHandoff(identity)?.status).toBe("failed");

    input.getTextareaElement.mockReturnValue(document.createElement("div"));
    await act(async () => view.rerenderWith());
    await act(async () => view.result.current.onComposerMounted());

    expect(input.insertText).toHaveBeenCalledWith(OPENING_TEXT, 0, 0);
    expect(input.restoreStagedAttachments).toHaveBeenCalledWith(openingPayload.attachments);
    expect(readOpeningMessageHandoff(identity)).toBeNull();
    expect(view.result.current.showComposerForStoppedSession).toBe(true);
  });
});

describe("terminal opening message recovery", () => {
  it("admits an untouched opening message when the session still accepts a new turn", async () => {
    writeOpeningMessageHandoff(identity, createOpeningMessageHandoff(openingPayload, false));
    const submit = vi.fn().mockResolvedValue(true);
    const view = renderOpeningMessage({
      sessionState: "COMPLETED",
      inputMode: "direct",
      queueReady: true,
      submit,
    });
    await act(async () => {});

    expect(submit).toHaveBeenCalledTimes(1);
    expect(submit).toHaveBeenCalledWith({
      message: OPENING_TEXT,
      clientMessageId: OPENING_MESSAGE_ID,
      attachments: openingPayload.attachments,
    });
    expect(readOpeningMessageHandoff(identity)?.attempted).toBe(true);

    view.unmount();
  });

  it("does not retry an attempted opening message when a terminal session has no receipt", async () => {
    writeOpeningMessageHandoff(identity, createOpeningMessageHandoff(openingPayload, true));
    const submit = vi.fn().mockResolvedValue(true);
    const view = renderOpeningMessage({
      sessionState: "COMPLETED",
      inputMode: "direct",
      queueReady: true,
      submit,
    });
    await act(async () => {});

    expect(submit).not.toHaveBeenCalled();
    expect(view.result.current.handoff?.status).toBe("failed");
    expect(readOpeningMessageHandoff(identity)?.attempted).toBe(true);

    view.unmount();
  });
});
