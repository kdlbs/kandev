import { it, expect } from "vitest";
import type { Message, Turn } from "@/lib/types/http";
import type { RenderItem } from "@/hooks/use-processed-messages";
import { completedTurns } from "./completed-turns";
const startedAt = "2026-01-01T00:00:00Z";
const turn: Turn = {
  task_id: "task" as Turn["task_id"],
  started_at: startedAt,
  created_at: startedAt,
  updated_at: startedAt,
  metadata: { reply_outcome: "none" },
  id: "t",
  session_id: "s" as Turn["session_id"],
  completed_at: "2026-01-01T00:02:05Z",
};
const row = (id: string, author = "agent"): RenderItem => ({
  type: "message",
  message: {
    id,
    author_type: author,
    type: "message",
    session_id: "s",
    turn_id: "t",
    created_at: startedAt,
    content: id,
  } as Message,
});
const prompt = row("prompt", "user"),
  progress = row("progress"),
  reply = row("answer");
const group: RenderItem = {
  type: "turn_group",
  turnId: "t",
  id: "group",
  messages: [
    {
      id: "cmd",
      task_id: turn.task_id,
      author_type: "agent",
      content: "pnpm test",
      created_at: turn.completed_at,
      type: "tool_execute",
      turn_id: turn.id,
      session_id: turn.session_id,
      metadata: { status: "complete" },
    } as Message,
  ],
};
const items = [prompt, progress, group, reply];
it("requires both complete turn coverage and affirmative fold eligibility for summaries", () => {
  const projected = {
    type: "activity_group" as const,
    id: "group",
    turn_id: "t",
    count: 300,
    tool_count: 300,
    running: false,
    failed: false,
    cancelled: false,
    fold_eligible: true,
    latest_action: "tool_read",
    last_id: "last",
    epoch: "epoch",
    revision: "1",
  };
  const summary = { ...group, projected, messages: [], completeCoverage: true };
  expect(completedTurns([prompt, summary, reply], [turn], null).size).toBe(1);
  expect(
    completedTurns([prompt, { ...summary, completeCoverage: false }, reply], [turn], null).size,
  ).toBe(0);
  expect(
    completedTurns(
      [
        prompt,
        {
          ...summary,
          projected: { ...projected, fold_eligible: false, failed: true, cancelled: true },
        },
        reply,
      ],
      [turn],
      null,
    ).size,
  ).toBe(0);
});
it("folds only intermediate work of a complete, unambiguous response", () => {
  expect(completedTurns(items, [turn], null).get(1)).toMatchObject({ end: 3, seconds: 125 });
  expect(completedTurns(items, [turn], "t").size).toBe(0);
  expect(completedTurns(items, [{ ...turn, completed_at: undefined }], null).size).toBe(0);
  for (const rows of [
    [prompt, reply],
    [progress, group, reply],
    [prompt, progress, group],
    [prompt, progress, prompt, reply],
  ])
    expect(completedTurns(rows, [turn], null).size).toBe(0);
});
it("keeps session preparation visible before folded work", () => {
  const prepare: RenderItem = { type: "prepare_progress", id: "prepare", sessionId: "s" };
  const spans = completedTurns([prompt, prepare, group, reply], [turn], null);
  expect([...spans.keys()]).toEqual([2]);
});
it.each(["running", "error", "cancelled", "pending"])("keeps %s work visible", (status) => {
  const unsafe = { ...group, messages: [{ ...group.messages[0], metadata: { status } }] };
  expect(completedTurns([prompt, unsafe, reply], [turn], null).size).toBe(0);
});
it("keeps interrupted work and permission requests outside summaries", () => {
  const interrupted = { ...turn, metadata: { interrupted: true } };
  expect(completedTurns(items, [interrupted], null).size).toBe(0);
  const tool = { ...group.messages[0], metadata: { status: "complete", tool_call_id: "request" } };
  const guarded = [prompt, { ...group, messages: [tool] }, reply];
  expect(completedTurns(guarded, [turn], null, [], new Set(["request"])).size).toBe(0);
});
it.each([
  ["images", { content_blocks: [{ type: "image", data: "image-data" }] }],
  ["diffs", { diff: { hunks: ["@@ -1 +1 @@"] } }],
  ["todos", { todos: ["Review the change"] }],
])("keeps agent messages with %s outside completed summaries", (_name, metadata) => {
  const rich = row("rich");
  if (rich.type !== "message") throw new Error("Missing message row");
  const richMessage = { ...rich, message: { ...rich.message, metadata } };
  expect(completedTurns([prompt, richMessage, group, reply], [turn], null).size).toBe(0);
});
it("can disclose work without inventing a missing duration", () => {
  if (prompt.type !== "message") throw new Error("Missing prompt");
  const untimed = { ...prompt, message: { ...prompt.message, created_at: "" } };
  expect(completedTurns([untimed, group, reply], [turn], null).get(1)?.seconds).toBeNull();
});
