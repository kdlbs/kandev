import { describe, it, expect } from "vitest";
import { createAppStore } from "@/lib/state/store";
import {
  pendingReaderMessages,
  timelineMessages,
  timelineWindowMessages,
} from "@/lib/state/slices/session/timeline";
import { sessionId, taskId, type Message } from "@/lib/types/http";
import { SessionTimeline } from "./use-session-timeline";
import { buildTodoItems } from "@/hooks/use-processed-messages";
import { maybeEmitEmptyTurnNotice } from "@/lib/ws/handlers/empty-turn-notice";
import type { TimelineWindow } from "@/lib/types/session-timeline";

const sid = sessionId("projected");
function message(id: string, type: Message["type"]): Message {
  return {
    id,
    type,
    session_id: sid,
    task_id: taskId("task"),
    content: id,
    author_type: "agent",
    created_at: "2026-12-23T00:00:00Z",
  };
}

describe("compact reader parity", () => {
  it.each([true, false])(
    "keeps out-of-window facts separate from mounted rows (live row: %s)",
    async (live) => {
      const store = createAppStore();
      const view = new SessionTimeline(store, sid);
      if (live) store.getState().addMessage(message("live", "tool_read"));
      const prompt = { ...message("first", "message"), author_type: "user" as const };
      const permission = {
        ...message("permission", "permission_request"),
        metadata: { status: "pending" },
      };
      const todo = {
        ...message("todo", "todo"),
        metadata: { todos: [{ text: "Check", done: false }] },
      };
      const answer = message("answer", "message");
      await view.refresh(async () => ({
        projection: "timeline_v1",
        turns: [],
        has_more: true,
        before: "answer",
        rows: [{ type: "message", id: "answer", turn_id: "turn", message: answer }],
        context: { initial_prompt: prompt, setup: message("setup", "script_execution"), todo },
        pending_actions: [permission],
      }));
      const { messages } = store.getState();
      expect(pendingReaderMessages(messages)[sid]).toEqual([permission]);
      expect(timelineWindowMessages(messages, sid)).not.toContainEqual(prompt);
      expect(timelineMessages(messages, sid)).toEqual(
        expect.arrayContaining([prompt, todo, permission]),
      );
      expect(buildTodoItems(timelineMessages(messages, sid) ?? [])).toEqual(buildTodoItems([todo]));
      expect(messages.metaBySession[sid]?.historyInitialized).not.toBe(true);
      view.close();
    },
  );
});

function row(m: Message, turn = "turn"): TimelineWindow["rows"][number] {
  return { type: "message", id: m.id, turn_id: turn, message: { ...m, turn_id: turn } };
}

function windowOf(rows: TimelineWindow["rows"], context: TimelineWindow["context"] = {}) {
  return async (): Promise<TimelineWindow> => ({
    projection: "timeline_v1",
    turns: [],
    has_more: false,
    rows,
    context,
    pending_actions: [],
  });
}

function emptyTurn(store: ReturnType<typeof createAppStore>, turn: string) {
  maybeEmitEmptyTurnNotice(
    store,
    { id: turn, session_id: sid, task_id: "task", had_output: false } as never,
    "2026-12-23T00:00:01Z",
  );
}

const visible = (store: ReturnType<typeof createAppStore>) =>
  timelineWindowMessages(store.getState().messages, sid)?.map((m) => m.id);

const NOTICE_ID = "empty-turn-turn";

describe("compact client writes", () => {
  it("shows an empty-turn notice after its turn and keeps it through a refresh", async () => {
    const store = createAppStore();
    const view = new SessionTimeline(store, sid);
    const prompt = { ...message("prompt", "message"), author_type: "user" as const };
    const later = {
      ...message("later", "message"),
      author_type: "user" as const,
      created_at: "2026-12-23T00:00:02Z",
    };
    const read = windowOf([row(prompt), row(later, "next")]);
    await view.refresh(read);
    emptyTurn(store, "turn");
    expect(visible(store)).toContain(NOTICE_ID);
    await view.refresh(read);
    expect(view.current()?.rows.map((r) => r.id)).toEqual(["prompt", NOTICE_ID, "later"]);
    view.close();
  });

  it("restores a notice raised before the timeline was opened", async () => {
    const store = createAppStore();
    emptyTurn(store, "turn");
    const view = new SessionTimeline(store, sid);
    await view.refresh(windowOf([row(message("answer", "message"))]));
    expect(visible(store)).toContain(NOTICE_ID);
    view.close();
  });

  it("shows a committed message added by a client action before its socket event", async () => {
    const store = createAppStore();
    const view = new SessionTimeline(store, sid);
    await view.refresh(windowOf([row(message("answer", "message"))]));
    store.getState().addMessage({ ...message("sent", "message"), author_type: "user" });
    expect(visible(store)).toContain("sent");
    view.close();
  });
});

describe("compact reader decisions", () => {
  it("names the slash command from context and never adds a notice to a subagent turn", async () => {
    const store = createAppStore();
    const view = new SessionTimeline(store, sid);
    const command = {
      ...message("command", "message"),
      author_type: "user" as const,
      content: "/compact",
      turn_id: "turn",
    };
    const subagent = {
      ...message("subagent", "tool_call"),
      metadata: { normalized: { kind: "subagent_task" } },
    };
    await view.refresh(
      windowOf([row(message("answer", "message")), row(subagent, "delegated")], {
        latest_prompt: command,
      }),
    );
    emptyTurn(store, "turn");
    emptyTurn(store, "delegated");
    const notices = view.current()?.messages.filter((m) => m.metadata?.empty_turn);
    expect(notices?.map((m) => m.id)).toEqual([NOTICE_ID]);
    expect(notices?.[0].content).toContain("compact");
    view.close();
  });
});
