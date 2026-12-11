import { describe, expect, it } from "vitest";
import { renderHook } from "@testing-library/react";
import { useSessionNoticeStatusMessages } from "@/components/task/chat/use-session-notice-status-messages";
import { sessionNoticeMessageId } from "@/lib/session-notices";
import {
  sessionId as toSessionId,
  taskId as toTaskId,
  type Message,
  type MessageType,
  type TaskSession,
} from "@/lib/types/http";
import { useProcessedMessages } from "./use-processed-messages";

function makeMessage(id: string, type: MessageType): Message {
  return {
    id,
    session_id: toSessionId("s1"),
    task_id: toTaskId("t1"),
    author_type: "agent",
    content: "",
    type,
    created_at: "2026-12-09T10:00:00Z",
  };
}

describe("session notice placement", () => {
  it("keeps the status row between same-turn activity on both sides", () => {
    const firstTool = {
      ...makeMessage("tool-1", "tool_read"),
      turn_id: "turn-1",
      created_at: "2026-12-09T10:00:00Z",
    };
    const key = "condition:copilot-acp:skill_budget";
    const session = {
      id: toSessionId("s1"),
      task_id: toTaskId("t1"),
      session_notices: [
        {
          key,
          first_at: "2026-12-09T10:02:00Z",
          revision: 1,
          agent_type: "copilot-acp",
          condition: "skill_budget",
          severity: "warning",
          description: "3 of 4 skills exceeded the 450-character budget.",
        },
      ],
    } as TaskSession;
    const secondTool = {
      ...makeMessage("tool-2", "tool_read"),
      turn_id: "turn-1",
      created_at: "2026-12-09T10:04:00Z",
    };
    const { result } = renderHook(() => {
      const localStatusMessages = useSessionNoticeStatusMessages(session);
      return useProcessedMessages([firstTool, secondTool], "t1", "s1", null, {
        localStatusMessages,
      });
    });

    const renderedIds = result.current.groupedItems.flatMap((item) => {
      if (item.type === "message") return [item.message.id];
      if (item.type === "turn_group") return item.messages.map((message) => message.id);
      return [];
    });
    expect(renderedIds).toEqual(["tool-1", sessionNoticeMessageId("s1", key), "tool-2"]);
    expect(result.current.allMessages.map((message) => message.id)).toEqual(["tool-1", "tool-2"]);
  });
});
