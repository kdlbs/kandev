import { createElement, type ReactNode } from "react";
import { act, renderHook, waitFor } from "@testing-library/react";
import { beforeEach, describe, expect, it, vi } from "vitest";
import { sessionId, taskId, type Message } from "@/lib/types/http";
import { createAppStore } from "@/lib/state/store";
import { timelineMessages, pendingReaderMessages } from "@/lib/state/slices/session/timeline";
import { StateProvider, useAppStoreApi } from "@/components/state-provider";
import { projectChatRows, useNativeHistory } from "@/components/task/chat/projected-chat";
import { SessionTimeline, sharedMemberPage, useSessionTimeline } from "./use-session-timeline";
import type { TimelineWindow } from "@/lib/api/domains/session-api";
import { createMessagesHandlerRegistration } from "@/lib/ws/handlers/messages";
import { groupActivityMessages, describeActivity } from "@/hooks/chat-activity";
import {
  filterVisibleMessages,
  buildToolCallIds,
  buildChildrenByParentToolCallId,
  buildSubagentChildIds,
} from "@/hooks/processed-message-filtering";
import fixture from "../../../../backend/internal/task/service/testdata/timeline.json";
import * as api from "@/lib/api/domains/session-api";

const CREATED_AT = "2026-12-23T00:00:00Z";

const request = vi.hoisted(() => vi.fn());

vi.mock("@/lib/ws/connection", () => ({
  getWebSocketClient: () => ({
    request,
    subscribeSessionWithReady: () => ({ ready: Promise.resolve(), unsubscribe: vi.fn() }),
    getSessionSubscriptionReadiness: () => Promise.resolve(),
    registerCoreSessionRecovery: () => vi.fn(),
    subscribeSession: () => vi.fn(),
    subscribe: () => vi.fn(),
  }),
}));

beforeEach(() => request.mockReset());

const sid = sessionId("session");
function message(id: string, content = id): Message {
  return {
    id,
    session_id: sid,
    task_id: taskId("task"),
    turn_id: "turn",
    author_type: "agent",
    type: "message",
    content,
    created_at: CREATED_AT,
  };
}
function snapshot(...messages: Message[]): TimelineWindow {
  return {
    projection: "timeline_v1",
    rows: messages.map((m) => ({ id: m.id, type: "message", turn_id: "turn", message: m })),
    pending_actions: [],
    context: {},
    turns: [],
    has_more: false,
  };
}

function connectedWrapper({ children }: { children: ReactNode }) {
  return createElement(
    StateProvider,
    { initialState: { connection: { status: "connected", error: null } } } as never,
    children,
  );
}

describe("timeline entry", () => {
  it("keeps a long turn's start known when the newest window no longer reaches it", async () => {
    const store = createAppStore();
    const view = new SessionTimeline(store, sid);
    const prompt = { ...message("prompt"), author_type: "user" as const };
    const cover = (start_complete: boolean) => ({
      turn: { first: "a", last: "a", start_complete, end_complete: true, contiguous: true },
    });
    await view.refresh(async () => snapshot(prompt, message("a")));
    await view.refresh(async () => ({
      ...snapshot(message("a"), message("b")),
      has_more: true,
      before: "a",
      timeline_coverage: cover(false),
    }));
    expect(view.current()?.rows.map((row) => row.id)).toEqual(["prompt", "a", "b"]);
    expect(view.current()?.timeline_coverage?.turn.start_complete).toBe(true);
    view.close();
  });
  it("reads back to the loaded rows when a burst outgrows the newest window", async () => {
    const store = createAppStore();
    const view = new SessionTimeline(store, sid);
    await view.refresh(async () => snapshot(message("prompt")));
    const gap = vi
      .spyOn(api, "readTimelinePage")
      .mockResolvedValueOnce(snapshot(message("prompt"), message("a")));
    try {
      await view.refresh(async () => ({ ...snapshot(message("b")), has_more: true, before: "b" }));
      expect(gap.mock.calls[0][1]).toEqual({ before: "b" });
      expect(view.current()?.rows.map((row) => row.id)).toEqual(["prompt", "a", "b"]);
      expect(view.current()?.has_more).toBe(false);
    } finally {
      gap.mockRestore();
      view.close();
    }
  });
  it("keeps pagination cursor and visit identity independent from raw history", async () => {
    const store = createAppStore();
    const view = new SessionTimeline(store, sid);
    await view.refresh(async () => ({ ...snapshot(message("c")), before: "c", has_more: true }));
    const older = vi
      .spyOn(api, "readTimelinePage")
      .mockResolvedValueOnce({ ...snapshot(message("b")), has_more: true, before: "b" })
      .mockResolvedValueOnce({ ...snapshot(message("a")), before: "a" });
    try {
      expect(await view.older()).toBe(2);
      expect(view.current()?.rows.map((r) => r.id)).toEqual(["a", "b", "c"]);
      expect(older.mock.calls.map((c) => c[1])).toEqual([{ before: "c" }, { before: "b" }]);
      expect(store.getState().messages.bySession[sid]).toBeUndefined();
      const late = Promise.withResolvers<TimelineWindow>();
      const request = view.refresh(() => late.promise);
      view.close();
      late.resolve(snapshot(message("obsolete")));
      await request;
      expect(view.current()?.rows.map((r) => r.id)).toEqual(["a", "b", "c"]);
    } finally {
      older.mockRestore();
      view.close();
    }
  });
  it("consumer context distinguishes pending input from a single live row", async () => {
    const store = createAppStore();
    const view = new SessionTimeline(store, sid);
    const data = snapshot(message("answer"));
    data.pending_actions = [{ ...message("perm"), type: "permission_request" }];
    data.context = { setup: { ...message("script"), type: "script_execution" } };
    store.getState().addMessage(message("live"));
    await view.refresh(async () => data);
    expect(timelineMessages(store.getState().messages, sid)?.map((m) => m.id)).toEqual(
      expect.arrayContaining(["script", "answer", "perm"]),
    );
    expect(store.getState().messages.metaBySession[sid]?.historyInitialized).not.toBe(true);
    await expect(
      view.refresh(async () => {
        throw new Error("offline");
      }),
    ).rejects.toThrow("offline");
    expect(view.current()?.rows[0].id).toBe("answer");
    view.close();
  });
});
describe("timeline updates and inspection", () => {
  it("keeps a second mounted panel subscribed and drops a late snapshot on final release", async () => {
    const store = createAppStore();
    const view = new SessionTimeline(store, sid);
    const first = view.retain();
    const last = view.retain();
    first();
    await view.refresh(async () => snapshot(message("kept")));
    const late = Promise.withResolvers<TimelineWindow>();
    const refresh = view.refresh(() => late.promise);
    last();
    late.resolve(snapshot(message("late")));
    await refresh;
    expect(view.current()?.messages.map((m) => m.id)).toEqual(["kept"]);
    expect(view.controller.signal.aborted).toBe(true);
  });
  it("live reconciliation keeps newer prose and deletes over a slow response", async () => {
    const store = createAppStore();
    const view = new SessionTimeline(store, sid);
    await view.refresh(async () => snapshot(message("a"), message("b")));
    const registration = createMessagesHandlerRegistration(store);
    const read = Promise.withResolvers<TimelineWindow>();
    const pending = view.refresh(() => read.promise);
    registration.handlers["session.message.added"]?.({
      id: "new",
      timestamp: CREATED_AT,
      payload: { ...message("c"), message_id: "c" },
      action: "session.message.added",
      type: "notification",
    });
    registration.handlers["session.message.deleted"]?.({
      id: "deleted",
      timestamp: CREATED_AT,
      payload: { ...message("a"), message_id: "a" },
      action: "session.message.deleted",
      type: "notification",
    });
    read.resolve(snapshot(message("a"), message("b")));
    await pending;
    expect(view.current()?.rows.map((row) => row.id)).toEqual(["b", "c"]);
    view.close();
    registration.dispose();
  });
  it("coalesces continuous dirty reads without trailing debounce starvation", async () => {
    vi.useFakeTimers();
    const store = createAppStore();
    const view = new SessionTimeline(store, sid);
    const refresh = vi.fn(async () => snapshot(message("answer")));
    try {
      await view.refresh(refresh);
      for (let i = 0; i < 600; i++) {
        view.changed({ ...message(`${i}`), type: "tool_read" });
        await vi.advanceTimersByTimeAsync(50);
        if (i % 20 === 19) expect(refresh.mock.calls.length).toBeGreaterThan(i / 20);
      }
      expect(refresh.mock.calls.length).toBeLessThanOrEqual(121);
    } finally {
      view.close();
      vi.useRealTimers();
    }
  });
});

describe("timeline group membership", () => {
  it("member isolation releases the request only when the last waiter leaves", async () => {
    const reader = vi.fn(
      (signal: AbortSignal) =>
        new Promise<TimelineWindow>((_, reject) =>
          signal.addEventListener("abort", () => reject(signal.reason)),
        ),
    );
    const view = new SessionTimeline(createAppStore(), sid);
    const a = sharedMemberPage(view, "group:epoch", reader);
    const b = sharedMemberPage(view, "group:epoch", reader);
    expect(a.promise).toBe(b.promise);
    a.release();
    expect(reader.mock.calls[0][0].aborted).toBe(false);
    b.release();
    await expect(a.promise).rejects.toMatchObject({ name: "AbortError" });
    expect(reader).toHaveBeenCalledTimes(1);
    view.close();
  });
  it("filters before grouping across hidden boundaries in the shared seed", () => {
    for (const run of fixture.runs) {
      const tools = Array.from(
        { length: run.operationCount },
        (_, i): Message => ({
          ...message(String(i)),
          type: "tool_read",
          metadata: { status: i + 1 === run.activeOrdinal ? "running" : "complete" },
        }),
      );
      const hidden = fixture.hiddenRows.map(
        (row): Message => ({ ...message(row.id, row.content), type: "status" }),
      );
      tools.splice(255, 0, ...hidden);
      const visible = filterVisibleMessages(
        tools,
        buildToolCallIds(tools),
        buildSubagentChildIds(buildChildrenByParentToolCallId(tools), new Set()),
      );
      const items = groupActivityMessages(visible, true);
      expect(items).toHaveLength(1);
      expect(describeActivity(visible)).toMatchObject({ count: run.operationCount, running: true });
    }
  });
});

describe("timeline reconciliation", () => {
  const group = (id: string) => ({
    type: "activity_group" as const,
    id: `turn-group-${id}`,
    turn_id: "turn",
    count: 1,
    tool_count: 1,
    epoch: "1",
    revision: "1",
    last_id: id,
    latest_action: "tool_read",
    running: false,
    failed: false,
    cancelled: false,
    fold_eligible: true,
  });
  const children = { ...group("child"), epoch: "children" };

  it("does not restore a message deleted while its older page was pending", async () => {
    const view = new SessionTimeline(createAppStore(), sid);
    await view.refresh(async () => ({ ...snapshot(message("c")), before: "c", has_more: true }));
    const page = Promise.withResolvers<TimelineWindow>();
    const read = vi.spyOn(api, "readTimelinePage").mockReturnValue(page.promise);
    try {
      const request = view.older();
      view.removed("b");
      page.resolve({ ...snapshot(message("a"), message("b")), has_more: false });
      await request;
      expect(view.current()?.rows.map((r) => r.id)).toEqual(["a", "c"]);
    } finally {
      read.mockRestore();
      view.close();
    }
  });

  it("places an older page at the cursor and keeps the turns it returned", async () => {
    const store = createAppStore();
    store.setState((state) => ({
      taskSessions: {
        ...state.taskSessions,
        items: { [sid]: { id: sid, task_id: taskId("task"), state: "RUNNING" } as never },
      },
    }));
    const view = new SessionTimeline(store, sid);
    await view.refresh(async () => ({ ...snapshot(message("z")), before: "z", has_more: true }));
    const read = vi
      .spyOn(api, "readTimelinePage")
      .mockResolvedValueOnce({ ...snapshot(message("target")), path: ["target"] })
      .mockResolvedValueOnce({
        ...snapshot(message("middle")),
        turns: [{ id: "old-turn", session_id: sid, task_id: taskId("task") } as never],
      });
    try {
      await view.around("target");
      await view.older();
      expect(view.current()?.rows.map((r) => r.id)).toEqual(["target", "middle", "z"]);
      expect(store.getState().turns.bySession[sid]?.map((t) => t.id)).toContain("old-turn");
    } finally {
      read.mockRestore();
      view.close();
    }
  });

  it("keeps subagent history on a live update and drops pending authority when closed", async () => {
    const store = createAppStore();
    const view = new SessionTimeline(store, sid);
    const window = snapshot(message("agent"));
    window.rows[0] = { ...window.rows[0], children } as TimelineWindow["rows"][number];
    await view.refresh(async () => window);
    view.changed(message("agent", "progress"));
    expect(view.current()?.rows[0]).toMatchObject({ children: { epoch: "children" } });
    expect(pendingReaderMessages(store.getState().messages)[sid]).toEqual([]);
    view.close();
    expect(pendingReaderMessages(store.getState().messages)[sid]).toBeUndefined();
  });

  it("keeps a background tool between the summary and later prose", async () => {
    const view = new SessionTimeline(createAppStore(), sid);
    const background = { ...message("background"), type: "tool_execute" as const };
    await view.refresh(async () => {
      const window = snapshot(background, message("after"));
      window.rows.unshift(group("run"));
      return window;
    });
    const items = projectChatRows(
      [
        { type: "turn_group", id: "local", turnId: "turn", messages: [background] },
        { type: "message", message: message("after") },
      ],
      view.current()!,
    );
    expect(items.map((item) => ("id" in item ? item.id : item.type))).toEqual([
      "turn-group-run",
      "local",
      "message",
    ]);
    view.close();
  });
});

describe("timeline client entry", () => {
  it("keeps the raw history contract when the projection is not understood", async () => {
    const id = sessionId("older-server");
    request.mockResolvedValue({
      messages: [
        {
          id: "raw",
          session_id: id,
          task_id: "task",
          type: "message",
          author_type: "agent",
          content: "raw row",
          created_at: CREATED_AT,
        },
      ],
      has_more: false,
    });

    const { result } = renderHook(() => useNativeHistory(id, true, undefined), {
      wrapper: connectedWrapper,
    });

    await waitFor(() => expect(result.current.messages.map((item) => item.id)).toEqual(["raw"]));
    expect(result.current.timeline).toBeUndefined();
    expect(result.current.historyInitialized).toBe(true);
    const projections = request.mock.calls.map(([, payload]) => payload.projection);
    expect(projections.filter(Boolean)).toEqual(["timeline_v1"]);
  });

  it("reads again when the previous read was lost with its connection", async () => {
    const id = sessionId("reconnecting");
    const window = (messageId: string) => ({
      projection: "timeline_v1",
      rows: [
        {
          id: messageId,
          type: "message",
          turn_id: "turn",
          message: {
            id: messageId,
            session_id: id,
            task_id: "task",
            turn_id: "turn",
            type: "message",
            author_type: "agent",
            content: messageId,
            created_at: CREATED_AT,
          },
        },
      ],
      pending_actions: [],
      context: {},
      turns: [],
      has_more: false,
    });
    request
      .mockReturnValueOnce(new Promise(() => {}))
      .mockResolvedValue(window("sent-while-disconnected"));
    const { result } = renderHook(
      () => ({ store: useAppStoreApi(), timeline: useSessionTimeline(id, true) }),
      { wrapper: connectedWrapper },
    );
    await waitFor(() => expect(request).toHaveBeenCalledTimes(1));

    act(() => result.current.store.getState().setConnectionStatus("disconnected"));
    act(() => result.current.store.getState().setConnectionStatus("connected"));

    await waitFor(() =>
      expect(result.current.timeline.data?.rows.map((row) => row.id)).toEqual([
        "sent-while-disconnected",
      ]),
    );
  });
});
