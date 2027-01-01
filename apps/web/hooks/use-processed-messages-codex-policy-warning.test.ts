import { describe, it, expect } from "vitest";
import { renderHook } from "@testing-library/react";
import {
  sessionId as toSessionId,
  taskId as toTaskId,
  type Message,
  type MessageType,
} from "@/lib/types/http";
import {
  CODEX_CYBERSECURITY_POLICY_NOTICE,
  CODEX_FOREGROUND_FAILURE_TEXT,
  pairCodexPolicyWarningMessages,
} from "@/lib/codex-policy-warning";
import { useProcessedMessages, type RenderItem } from "./use-processed-messages";

function makeMessage(
  id: string,
  type: MessageType,
  metadata?: Record<string, unknown>,
  content = "",
): Message {
  return {
    id,
    session_id: toSessionId("s1"),
    task_id: toTaskId("t1"),
    author_type: "agent",
    content,
    type,
    metadata,
    created_at: "",
  };
}

function codexPolicyNotice(overrides: Partial<Message> = {}): Message {
  return {
    ...makeMessage("codex-notice", "message", undefined, CODEX_CYBERSECURITY_POLICY_NOTICE),
    author_type: "agent",
    turn_id: "turn-codex",
    ...overrides,
  };
}

function codexForegroundFailure(overrides: Partial<Message> = {}): Message {
  return {
    ...makeMessage(
      "codex-failure",
      "status",
      {
        variant: "error",
        failure_scope: "turn",
        runtime_retained: true,
        recovery_actions: false,
        agent_id: "codex-acp",
      },
      CODEX_FOREGROUND_FAILURE_TEXT,
    ),
    author_type: "agent",
    turn_id: "turn-codex",
    ...overrides,
  };
}

function renderedMessages(items: RenderItem[]): Message[] {
  return items.flatMap((item) => {
    if (item.type === "message") return [item.message];
    if (item.type === "turn_group") return item.messages;
    return [];
  });
}

// @covers AC-PLATFORM-TURN-CONTINUITY-005.14
describe("Codex policy warning pairing", () => {
  it("collapses exact trimmed consecutive rows without mutating stored messages", () => {
    const notice = codexPolicyNotice({ content: `  ${CODEX_CYBERSECURITY_POLICY_NOTICE}\n` });
    const failure = codexForegroundFailure();
    const stored = [notice, failure];
    const { result } = renderHook(() => useProcessedMessages(stored, "t1", "s1", null));

    const rendered = renderedMessages(result.current.groupedItems);
    expect(rendered.map((message) => message.id)).toEqual([failure.id]);
    expect(rendered[0]).not.toBe(failure);
    expect(rendered[0].metadata).toMatchObject({
      codex_policy_warning: true,
      variant: "error",
      failure_scope: "turn",
      runtime_retained: true,
      agent_id: "codex-acp",
    });
    expect(rendered[0].content).toBe(CODEX_FOREGROUND_FAILURE_TEXT);
    expect(notice.metadata?.codex_policy_warning).toBeUndefined();
    expect(failure.metadata?.codex_policy_warning).toBeUndefined();
  });

  it("recomputes pairing when a predecessor page loads and preserves row identity", () => {
    const notice = codexPolicyNotice();
    const failure = codexForegroundFailure();
    const hook = renderHook(
      ({ messages }: { messages: Message[] }) => useProcessedMessages(messages, "t1", "s1", null),
      { initialProps: { messages: [failure] } },
    );

    const unpaired = renderedMessages(hook.result.current.groupedItems);
    expect(unpaired.map((message) => message.id)).toEqual([failure.id]);
    expect(unpaired[0]).toBe(failure);
    expect(unpaired[0].metadata?.codex_policy_warning).toBeUndefined();

    hook.rerender({ messages: [notice, failure] });
    const paired = renderedMessages(hook.result.current.groupedItems);
    expect(paired.map((message) => message.id)).toEqual([failure.id]);
    expect(paired[0]).not.toBe(failure);
    expect(paired[0].metadata?.codex_policy_warning).toBe(true);
  });
});

// @covers AC-PLATFORM-TURN-CONTINUITY-005.14
describe("Codex policy warning ordering", () => {
  it("requires the agent message and status to be consecutive", () => {
    const notice = codexPolicyNotice();
    const failure = codexForegroundFailure();
    const between = makeMessage("between", "message", undefined, "separate agent reply");
    expect(pairCodexPolicyWarningMessages([notice, between, failure]).map((m) => m.id)).toEqual([
      notice.id,
      between.id,
      failure.id,
    ]);
    expect(pairCodexPolicyWarningMessages([failure, notice]).map((m) => m.id)).toEqual([
      failure.id,
      notice.id,
    ]);
  });

  it("keeps a mismatched adjacent turn intact next to an exact pair", () => {
    const notice = codexPolicyNotice();
    const failure = codexForegroundFailure();
    const forgedNotice = codexPolicyNotice({
      id: "forged-notice",
      content: CODEX_CYBERSECURITY_POLICY_NOTICE.replace(
        "before retrying.",
        "before retrying. Changed",
      ),
    });
    const forgedFailure = codexForegroundFailure({ id: "forged-failure" });
    const paired = pairCodexPolicyWarningMessages([forgedNotice, forgedFailure, notice, failure]);
    expect(paired.map((message) => message.id)).toEqual([
      forgedNotice.id,
      forgedFailure.id,
      failure.id,
    ]);
    expect(paired[1].metadata?.codex_policy_warning).toBeUndefined();
    expect(paired[2].metadata?.codex_policy_warning).toBe(true);
  });
});
