import { describe, expect, it } from "vitest";
import { sessionId as toSessionId, taskId as toTaskId, type Message } from "@/lib/types/http";
import { canContinueAfterRecovery } from "./processed-message-filtering";

const failure = {
  id: "usage-limit-failure",
  session_id: toSessionId("usage-limit-session"),
  task_id: toTaskId("usage-limit-task"),
  created_at: "2026-05-30T00:00:00Z",
  type: "status",
  author_type: "agent",
  content: "ACP v2 agent reported a foreground error",
  metadata: { recovery_actions: true, failure_kind: "provider_quota_limited" },
} as Message;

function boot(metadata: Record<string, unknown> = {}): Message {
  return {
    ...failure,
    id: "agent-boot",
    type: "script_execution",
    content: "",
    metadata: { script_type: "agent_boot", is_resuming: true, status: "exited", ...metadata },
  } as Message;
}

function laterMessage(fields: Partial<Message>): Message {
  return { ...failure, id: "later-message", metadata: {}, ...fields } as Message;
}

describe("canContinueAfterRecovery", () => {
  it("allows the final usage-limit failure after a successful resumed boot", () => {
    expect(canContinueAfterRecovery([failure, boot()], failure)).toBe(true);
  });

  it.each<[string, Message[]]>([
    ["without a boot record", []],
    ["after a fresh start", [boot({ is_resuming: false })]],
    [
      "after a fresh start followed by a resumed boot",
      [boot({ id: "fresh-agent-boot", is_resuming: false }), boot()],
    ],
    ["after a failed resume", [boot({ status: "failed" })]],
    ["after a later user message", [boot(), laterMessage({ author_type: "user" })]],
    ["after later agent output", [boot(), laterMessage({ type: "message", content: "Done." })]],
    [
      "after a newer recovery failure",
      [boot(), laterMessage({ type: "status", metadata: { recovery_actions: true } })],
    ],
  ])("rejects continuation %s", (_reason, laterMessages) => {
    expect(canContinueAfterRecovery([failure, ...laterMessages], failure)).toBe(false);
  });

  it("rejects a failure that is absent from the transcript", () => {
    expect(canContinueAfterRecovery([boot()], failure)).toBe(false);
  });
});
