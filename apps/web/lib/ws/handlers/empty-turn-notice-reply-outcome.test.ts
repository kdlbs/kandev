import { describe, it, expect } from "vitest";
import {
  computeEmptyTurnNotice,
  readReplyOutcome,
  type EmptyTurnNoticeInput,
} from "./empty-turn-notice";
import type { Message } from "@/lib/types/http";
import { sessionId, taskId } from "@/lib/types/http";

const MOCK_SMART = "Mock Smart";
const NEUTRAL_TEXT = "The agent finished without a reply.";
const FILTERED_TEXT = "A content filter blocked the response.";

function userMessage(turnId: string, content: string): Message {
  return {
    id: `user-${turnId}`,
    session_id: sessionId("sess-1"),
    task_id: taskId("task-1"),
    turn_id: turnId,
    author_type: "user",
    content,
    type: "message",
    created_at: "2026-05-30T00:00:00Z",
  };
}

function baseInput(overrides: Partial<EmptyTurnNoticeInput> = {}): EmptyTurnNoticeInput {
  return {
    sessionId: "sess-1",
    taskId: "task-1",
    turnId: "turn-1",
    hadOutput: false,
    isEphemeralSurface: false,
    messages: [userMessage("turn-1", "/pr-fixup please")],
    availableCommands: [],
    now: "2026-05-30T00:00:01Z",
    ...overrides,
  };
}

describe("readReplyOutcome", () => {
  it.each<[Record<string, unknown> | undefined, string | undefined]>([
    [{ reply_outcome: "empty" }, "empty"],
    [{ reply_outcome: "content_filtered" }, "content_filtered"],
    [{ reply_outcome: "none" }, "none"],
    [{ reply_outcome: "unknown" }, undefined],
    [{}, undefined],
    [undefined, undefined],
  ])("reads %o as %o", (metadata, expected) => {
    expect(readReplyOutcome(metadata)).toBe(expected);
  });
});

describe("computeEmptyTurnNotice durable outcomes", () => {
  it("restores a neutral row from a committed empty outcome without had_output", () => {
    const notice = computeEmptyTurnNotice(
      baseInput({
        hadOutput: undefined,
        replyOutcome: "empty",
        metadata: { reply_outcome: "empty" },
        messages: [userMessage("turn-1", "Summarize the changes")],
      }),
    );
    expect(notice?.content).toBe(NEUTRAL_TEXT);
    expect(notice?.metadata?.variant).toBe("neutral");
  });

  it("prefers an explicit content filter over the slash hint", () => {
    const notice = computeEmptyTurnNotice(
      baseInput({
        hadOutput: false,
        replyOutcome: "content_filtered",
        messages: [userMessage("turn-1", "/pr-fixup")],
      }),
    );
    expect(notice?.content).toBe(FILTERED_TEXT);
    expect(notice?.metadata?.variant).toBe("warning");
    expect(notice?.content).not.toContain("leading slash");
  });

  it("suppresses both variants when the committed outcome is none", () => {
    expect(
      computeEmptyTurnNotice(
        baseInput({
          hadOutput: false,
          replyOutcome: "none",
          metadata: { reply_outcome: "none" },
        }),
      ),
    ).toBeNull();
  });

  it("suppresses a failed turn in both its live and reloaded forms", () => {
    expect(
      computeEmptyTurnNotice(
        baseInput({
          metadata: { error_terminated: true },
        }),
      ),
    ).toBeNull();

    expect(
      computeEmptyTurnNotice(
        baseInput({
          replyOutcome: "none",
          metadata: { error_terminated: true, reply_outcome: "none" },
        }),
      ),
    ).toBeNull();
  });

  it("keeps a live configuration receipt when the outcome is none", () => {
    const notice = computeEmptyTurnNotice(
      baseInput({
        hadOutput: false,
        replyOutcome: "none",
        metadata: { reply_outcome: "none" },
        messages: [userMessage("turn-1", "/model Mock Smart")],
        configuration_result: {
          status: "applied",
          config_id: "model",
          requested: MOCK_SMART,
          effective: MOCK_SMART,
          confirmed: true,
        },
      }),
    );
    expect(notice?.metadata?.variant).toBe("configuration_command_feedback");
  });
});
