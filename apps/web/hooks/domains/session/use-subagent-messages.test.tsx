import type { ReactNode } from "react";
import { act, cleanup, renderHook, waitFor } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { StateProvider, useAppStoreApi } from "@/components/state-provider";
import type { Message } from "@/lib/types/http";
import { sessionId, taskId } from "@/lib/types/ids";
import { useSubagentMessages } from "./use-subagent-messages";

const { listSubagentMessages } = vi.hoisted(() => ({ listSubagentMessages: vi.fn() }));

vi.mock("@/lib/api/domains/subagent-api", () => ({
  listSubagents: vi.fn(),
  listSubagentMessages: (...args: unknown[]) => listSubagentMessages(...args),
}));

const updates = vi.hoisted(() => ({
  listener: undefined as ((event: unknown) => void) | undefined,
  recover: undefined as (() => Promise<boolean>) | undefined,
}));
vi.mock("@/lib/ws/connection", () => ({
  getWebSocketClient: () => ({
    on: (action: string, listener: (event: unknown) => void) => {
      if (action === "session.message.updated") updates.listener = listener;
      return () => {};
    },
    registerCoreSessionRecovery: (_sessionId: string, recover: () => Promise<boolean>) => {
      updates.recover = recover;
      return () => {};
    },
  }),
}));

const SESSION_ID = "session-1";
const CALL_ID = "call-1\npart-two";
const BASE_TIME = "2026-12-30T10:00:00Z";

function time(minute: number): string {
  return `2026-12-30T10:${String(minute).padStart(2, "0")}:00Z`;
}

function message(id: string, overrides: Partial<Message> = {}): Message {
  return {
    id,
    task_id: taskId("task-1"),
    session_id: sessionId(SESSION_ID),
    author_type: "agent",
    content: id,
    type: "message",
    created_at: BASE_TIME,
    updated_at: BASE_TIME,
    metadata: { parent_tool_call_id: CALL_ID },
    ...overrides,
  };
}

function cardMessage(): Message {
  return {
    ...message("card-1"),
    content: "Launch card",
    metadata: { tool_call_id: CALL_ID },
  };
}

function deferred<T>() {
  let resolve!: (value: T) => void;
  let reject!: (reason?: unknown) => void;
  const promise = new Promise<T>((done, fail) => {
    resolve = done;
    reject = fail;
  });
  return { promise, resolve, reject };
}

function wrapper({ children }: { children: ReactNode }) {
  return <StateProvider>{children}</StateProvider>;
}

beforeEach(() => {
  vi.resetAllMocks();
});

afterEach(cleanup);

describe("useSubagentMessages initial page", () => {
  it("loads the newest page and returns messages oldest first", async () => {
    const card = cardMessage();
    const newer = message("m3", { created_at: time(3) });
    const older = message("m2", { created_at: time(2) });
    listSubagentMessages.mockResolvedValueOnce({
      card,
      messages: [newer, older],
      total: 2,
      has_more: true,
      cursor: "m2",
    });
    const { result } = renderHook(
      () => ({ messages: useSubagentMessages(SESSION_ID, CALL_ID), store: useAppStoreApi() }),
      { wrapper },
    );

    expect(result.current.messages.isLoading).toBe(true);
    await waitFor(() =>
      expect(listSubagentMessages).toHaveBeenCalledWith(SESSION_ID, CALL_ID, { limit: 50 }),
    );
    await waitFor(() => expect(result.current.messages.isLoading).toBe(false));
    expect(result.current.messages.messages.map((row) => row.id)).toEqual(["m2", "m3"]);
    expect(result.current.messages.card).toEqual(card);
    expect(result.current.messages.hasMore).toBe(true);
    expect(result.current.messages.loadError).toBe(false);
  });
});

describe("useSubagentMessages stream recovery", () => {
  it("shows a request settled by a change that the stream missed", async () => {
    const page = (status: string, minute: number) => ({
      card: cardMessage(),
      messages: [
        message("ask", {
          type: "permission_request",
          updated_at: time(minute),
          metadata: { parent_tool_call_id: CALL_ID, status },
        }),
      ],
      total: 1,
      has_more: false,
      cursor: "",
    });
    listSubagentMessages.mockResolvedValue(page("pending", 1));
    const { result } = renderHook(
      () => ({ messages: useSubagentMessages(SESSION_ID, CALL_ID), store: useAppStoreApi() }),
      { wrapper },
    );
    act(() => result.current.store.getState().setConnectionStatus("connected"));
    await waitFor(() => expect(result.current.messages.messages).toHaveLength(1));

    listSubagentMessages.mockResolvedValue(page("approved", 2));
    await act(async () => expect(await updates.recover?.()).toBe(true));
    expect(result.current.messages.messages[0]?.metadata?.status).toBe("approved");

    listSubagentMessages.mockRejectedValue(new Error("read failed"));
    await act(async () => expect(await updates.recover?.()).toBe(true));
    expect(result.current.messages.loadError).toBe(true);
    expect(result.current.messages.messages).toHaveLength(1);
  });
});

describe("useSubagentMessages reconnect", () => {
  it("reloads the newest page after the connection returns", async () => {
    const page = (ids: string[]) => ({
      card: cardMessage(),
      messages: ids.map((id, index) => message(id, { created_at: time(9 - index) })),
      total: ids.length,
      has_more: false,
      cursor: "",
    });
    listSubagentMessages.mockResolvedValueOnce(page(["m1"]));
    listSubagentMessages.mockResolvedValueOnce(page(["m2", "m1"]));
    const { result } = renderHook(
      () => ({ messages: useSubagentMessages(SESSION_ID, CALL_ID), store: useAppStoreApi() }),
      { wrapper },
    );
    await waitFor(() => expect(result.current.messages.messages).toHaveLength(1));
    act(() => result.current.store.getState().setConnectionStatus("disconnected"));
    act(() => result.current.store.getState().setConnectionStatus("connected"));
    await waitFor(() => expect(result.current.messages.messages).toHaveLength(2));
  });

  it("retries the newest page after a failed reload even when older pages exist", async () => {
    const page = {
      card: cardMessage(),
      messages: [message("m1")],
      total: 1,
      has_more: true,
      cursor: "m1",
    };
    listSubagentMessages
      .mockResolvedValueOnce(page)
      .mockRejectedValueOnce(new Error("reload failed"))
      .mockResolvedValueOnce(page);
    const { result } = renderHook(() => useSubagentMessages(SESSION_ID, CALL_ID), { wrapper });
    await waitFor(() => expect(result.current.messages).toHaveLength(1));
    await act(() => result.current.reload());
    expect(result.current.loadError).toBe(true);
    await act(() => result.current.retry());
    expect(listSubagentMessages).toHaveBeenLastCalledWith(SESSION_ID, CALL_ID, { limit: 50 });
    expect(result.current.loadError).toBe(false);
  });
});

describe("useSubagentMessages live updates", () => {
  it("applies updates to the card and to messages the session store never loaded", async () => {
    listSubagentMessages.mockResolvedValue({
      card: cardMessage(),
      messages: [message("m1")],
      total: 1,
      has_more: false,
      cursor: "",
    });
    const { result } = renderHook(
      () => ({ messages: useSubagentMessages(SESSION_ID, CALL_ID), store: useAppStoreApi() }),
      { wrapper },
    );
    act(() => result.current.store.getState().setConnectionStatus("connected"));
    await waitFor(() => expect(result.current.messages.messages).toHaveLength(1));
    const update = (id: string, metadata: Record<string, unknown>) =>
      updates.listener?.({
        payload: {
          session_id: SESSION_ID,
          task_id: "task-1",
          message_id: id,
          author_type: "agent",
          content: `${id} done`,
          type: "tool_call",
          created_at: BASE_TIME,
          updated_at: time(5),
          metadata,
        },
      });
    act(() => {
      update("card-1", { tool_call_id: CALL_ID });
      update("m1", { parent_tool_call_id: CALL_ID });
      update("other", { parent_tool_call_id: "another-call" });
    });
    expect(result.current.messages.card?.content).toBe("card-1 done");
    expect(result.current.messages.messages.map((row) => row.content)).toEqual(["m1 done"]);
  });
});

describe("useSubagentMessages older pages", () => {
  it("loads older pages with the before cursor and keeps oldest-first order", async () => {
    const newer = message("m3", { created_at: time(3) });
    const older = message("m2", { created_at: time(2) });
    const oldest = message("m1", { created_at: time(1) });
    listSubagentMessages
      .mockResolvedValueOnce({
        card: cardMessage(),
        messages: [newer, older],
        total: 2,
        has_more: true,
        cursor: "m2",
      })
      .mockResolvedValueOnce({
        card: cardMessage(),
        messages: [oldest],
        total: 1,
        has_more: false,
        cursor: "m1",
      });
    const { result } = renderHook(
      () => ({ messages: useSubagentMessages(SESSION_ID, CALL_ID), store: useAppStoreApi() }),
      { wrapper },
    );
    await waitFor(() => expect(result.current.messages.messages).toHaveLength(2));

    await act(async () => {
      await result.current.messages.loadOlder();
    });

    expect(listSubagentMessages).toHaveBeenLastCalledWith(SESSION_ID, CALL_ID, {
      before: "m2",
      limit: 50,
    });
    expect(result.current.messages.messages.map((row) => row.id)).toEqual(["m1", "m2", "m3"]);
    expect(result.current.messages.hasMore).toBe(false);
  });
});

describe("useSubagentMessages live merge", () => {
  it("merges live child messages, deduplicates by ID and keeps the most recently updated row", async () => {
    const newer = message("m3", { created_at: time(3) });
    const older = message("m2", {
      content: "server m2",
      created_at: time(2),
      updated_at: time(2),
    });
    listSubagentMessages.mockResolvedValueOnce({
      card: cardMessage(),
      messages: [newer, older],
      total: 2,
      has_more: false,
      cursor: "m2",
    });
    const { result } = renderHook(
      () => ({ messages: useSubagentMessages(SESSION_ID, CALL_ID), store: useAppStoreApi() }),
      { wrapper },
    );
    await waitFor(() => expect(result.current.messages.messages).toHaveLength(2));

    const liveOlder = message("m1", { created_at: time(1) });
    const updatedMiddle = message("m2", {
      content: "live updated m2",
      created_at: time(2),
      updated_at: time(6),
    });
    const liveNewest = message("m4", { created_at: time(4) });
    const foreign = message("foreign", {
      created_at: time(5),
      metadata: { parent_tool_call_id: "other-call" },
    });
    act(() => {
      const state = result.current.store.getState();
      state.addMessage(liveOlder);
      state.addMessage(updatedMiddle);
      state.addMessage(liveNewest);
      state.addMessage(foreign);
    });

    await waitFor(() => expect(result.current.messages.messages).toHaveLength(4));
    expect(result.current.messages.messages.map((row) => row.id)).toEqual(["m1", "m2", "m3", "m4"]);
    expect(result.current.messages.messages.find((row) => row.id === "m2")?.content).toBe(
      "live updated m2",
    );
  });
});

describe("useSubagentMessages failed older page", () => {
  it("keeps loaded messages after a failed older page and retries the same cursor", async () => {
    const newer = message("m3", { created_at: time(3) });
    const older = message("m2", { created_at: time(2) });
    const oldest = message("m1", { created_at: time(1) });
    listSubagentMessages
      .mockResolvedValueOnce({
        card: cardMessage(),
        messages: [newer, older],
        total: 2,
        has_more: true,
        cursor: "m2",
      })
      .mockRejectedValueOnce(new Error("page failed"))
      .mockResolvedValueOnce({
        card: cardMessage(),
        messages: [oldest],
        total: 1,
        has_more: false,
        cursor: "m1",
      });
    const { result } = renderHook(
      () => ({ messages: useSubagentMessages(SESSION_ID, CALL_ID), store: useAppStoreApi() }),
      { wrapper },
    );
    await waitFor(() => expect(result.current.messages.messages).toHaveLength(2));

    await act(async () => {
      await result.current.messages.loadOlder();
    });
    expect(result.current.messages.messages.map((row) => row.id)).toEqual(["m2", "m3"]);
    expect(result.current.messages.hasMore).toBe(true);
    expect(result.current.messages.loadError).toBe(true);
    expect(result.current.messages.isLoadingOlder).toBe(false);

    await act(async () => {
      await result.current.messages.retry();
    });
    expect(listSubagentMessages).toHaveBeenLastCalledWith(SESSION_ID, CALL_ID, {
      before: "m2",
      limit: 50,
    });
    expect(result.current.messages.messages.map((row) => row.id)).toEqual(["m1", "m2", "m3"]);
    expect(result.current.messages.loadError).toBe(false);
  });
});

describe("useSubagentMessages agent switching", () => {
  it("never shows the previous agent after switching and ignores its late response", async () => {
    const firstResponse = deferred<{
      card: Message;
      messages: Message[];
      total: number;
      has_more: boolean;
      cursor: string;
    }>();
    listSubagentMessages.mockReturnValueOnce(firstResponse.promise);
    const { result, rerender } = renderHook(
      ({ callId }: { callId: string }) => ({
        messages: useSubagentMessages(SESSION_ID, callId),
        store: useAppStoreApi(),
      }),
      { wrapper, initialProps: { callId: "call-a" } },
    );
    await waitFor(() => expect(listSubagentMessages).toHaveBeenCalledTimes(1));
    await act(async () => {
      firstResponse.resolve({
        card: { ...cardMessage(), id: "card-a" },
        messages: [message("m-a", { metadata: { parent_tool_call_id: "call-a" } })],
        total: 1,
        has_more: false,
        cursor: "m-a",
      });
    });
    await waitFor(() =>
      expect(result.current.messages.messages.map((row) => row.id)).toEqual(["m-a"]),
    );

    const secondResponse = deferred<{
      card: Message;
      messages: Message[];
      total: number;
      has_more: boolean;
      cursor: string;
    }>();
    listSubagentMessages.mockReturnValueOnce(secondResponse.promise);
    rerender({ callId: "call-b" });
    expect(result.current.messages.messages).toEqual([]);
    expect(result.current.messages.card).toBeNull();
    await act(async () => {
      secondResponse.resolve({
        card: { ...cardMessage(), id: "card-b" },
        messages: [message("m-b", { metadata: { parent_tool_call_id: "call-b" } })],
        total: 1,
        has_more: false,
        cursor: "m-b",
      });
    });
    await waitFor(() =>
      expect(result.current.messages.messages.map((row) => row.id)).toEqual(["m-b"]),
    );
    expect(result.current.messages.card?.id).toBe("card-b");
  });
});

describe("useSubagentMessages late responses", () => {
  it("ignores an earlier agent's response that resolves after the current one", async () => {
    const firstResponse = deferred<{
      card: Message;
      messages: Message[];
      total: number;
      has_more: boolean;
      cursor: string;
    }>();
    const secondResponse = deferred<{
      card: Message;
      messages: Message[];
      total: number;
      has_more: boolean;
      cursor: string;
    }>();
    listSubagentMessages
      .mockReturnValueOnce(firstResponse.promise)
      .mockReturnValueOnce(secondResponse.promise);
    const { result, rerender } = renderHook(
      ({ callId }: { callId: string }) => ({
        messages: useSubagentMessages(SESSION_ID, callId),
        store: useAppStoreApi(),
      }),
      { wrapper, initialProps: { callId: "call-a" } },
    );
    await waitFor(() => expect(listSubagentMessages).toHaveBeenCalledTimes(1));
    rerender({ callId: "call-b" });
    await waitFor(() => expect(listSubagentMessages).toHaveBeenCalledTimes(2));
    await act(async () => {
      secondResponse.resolve({
        card: { ...cardMessage(), id: "card-b" },
        messages: [message("m-b", { metadata: { parent_tool_call_id: "call-b" } })],
        total: 1,
        has_more: false,
        cursor: "m-b",
      });
    });
    await waitFor(() =>
      expect(result.current.messages.messages.map((row) => row.id)).toEqual(["m-b"]),
    );
    await act(async () => {
      firstResponse.resolve({
        card: { ...cardMessage(), id: "card-a" },
        messages: [message("m-a", { metadata: { parent_tool_call_id: "call-a" } })],
        total: 1,
        has_more: false,
        cursor: "m-a",
      });
    });
    expect(result.current.messages.messages.map((row) => row.id)).toEqual(["m-b"]);
    expect(result.current.messages.card?.id).toBe("card-b");
  });
});
