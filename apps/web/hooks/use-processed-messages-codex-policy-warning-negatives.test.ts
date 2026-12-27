import { describe, it, expect } from "vitest";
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

function expectUnpaired(notice: Message, failure: Message) {
  const result = pairCodexPolicyWarningMessages([notice, failure]);
  expect(result.map((message) => message.id)).toEqual([notice.id, failure.id]);
  expect(result[1].metadata?.codex_policy_warning).toBeUndefined();
}

// @covers AC-PLATFORM-TURN-CONTINUITY-005.14
describe("Codex policy warning non-pairs", () => {
  it.each([
    ["previous turn", codexPolicyNotice({ turn_id: "turn-other" }), codexForegroundFailure()],
    ["next turn", codexPolicyNotice(), codexForegroundFailure({ turn_id: "turn-other" })],
    [
      "missing turn",
      codexPolicyNotice({ turn_id: undefined }),
      codexForegroundFailure({ turn_id: undefined }),
    ],
    [
      "other session",
      codexPolicyNotice({ session_id: toSessionId("s2") }),
      codexForegroundFailure(),
    ],
    [
      "missing session",
      codexPolicyNotice({ session_id: toSessionId("") }),
      codexForegroundFailure(),
    ],
    [
      "forged URL",
      codexPolicyNotice({
        content: CODEX_CYBERSECURITY_POLICY_NOTICE.replace(
          "settings/organization/status-and-access",
          "settings/organization/status-and-access-fake",
        ),
      }),
      codexForegroundFailure(),
    ],
    [
      "altered wording",
      codexPolicyNotice({
        content: CODEX_CYBERSECURITY_POLICY_NOTICE.replace("cybersecurity", "security"),
      }),
      codexForegroundFailure(),
    ],
  ])("keeps the original rows for %s", (_name, notice, failure) => {
    expectUnpaired(notice, failure);
  });
});

// @covers AC-PLATFORM-TURN-CONTINUITY-005.14
describe("Codex policy warning metadata non-pairs", () => {
  it.each([
    [
      "extra provider text",
      codexPolicyNotice({ content: `${CODEX_CYBERSECURITY_POLICY_NOTICE} Retry now.` }),
      codexForegroundFailure(),
    ],
    [
      "different apostrophe",
      codexPolicyNotice({
        content: CODEX_CYBERSECURITY_POLICY_NOTICE.replace("you’re", "you're"),
      }),
      codexForegroundFailure(),
    ],
    ["user-authored notice", codexPolicyNotice({ author_type: "user" }), codexForegroundFailure()],
    [
      "other status text",
      codexPolicyNotice(),
      codexForegroundFailure({ content: `${CODEX_FOREGROUND_FAILURE_TEXT}.` }),
    ],
    [
      "non-retained status",
      codexPolicyNotice(),
      codexForegroundFailure({
        metadata: {
          variant: "error",
          failure_scope: "turn",
          runtime_retained: false,
          agent_id: "codex-acp",
        },
      }),
    ],
    [
      "execution-scoped status",
      codexPolicyNotice(),
      codexForegroundFailure({
        metadata: {
          variant: "error",
          failure_scope: "execution",
          runtime_retained: true,
          agent_id: "codex-acp",
        },
      }),
    ],
    [
      "other provider",
      codexPolicyNotice(),
      codexForegroundFailure({
        metadata: {
          variant: "error",
          failure_scope: "turn",
          runtime_retained: true,
          agent_id: "claude-acp",
        },
      }),
    ],
  ])("keeps the original rows for %s", (_name, notice, failure) => {
    expectUnpaired(notice, failure);
  });
});
