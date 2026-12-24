import { describe, expect, it, vi } from "vitest";
import { sessionId, taskId, type Message } from "@/lib/types/http";
import { createAppStore } from "@/lib/state/store";
import { timelineMessages } from "@/lib/state/slices/session/timeline";
import { SessionTimeline, sharedMemberPage } from "./use-session-timeline";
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
    created_at: "2026-12-23T00:00:00Z",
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

describe("timeline entry", () => {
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
      timestamp: "2026-12-23T00:00:00Z",
      payload: { ...message("c"), message_id: "c" },
      action: "session.message.added",
      type: "notification",
    });
    registration.handlers["session.message.deleted"]?.({
      id: "deleted",
      timestamp: "2026-12-23T00:00:00Z",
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
        buildSubagentChildIds(buildChildrenByParentToolCallId(tools)),
      );
      const items = groupActivityMessages(visible, true);
      expect(items).toHaveLength(1);
      expect(describeActivity(visible)).toMatchObject({ count: run.operationCount, running: true });
    }
  });
});
