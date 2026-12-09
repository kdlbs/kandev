import { describe, expect, it } from "vitest";
import { renderHook } from "@testing-library/react";
import {
  sessionId as toSessionId,
  taskId as toTaskId,
  type Message,
  type MessageType,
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

describe("skill budget local status placement", () => {
  it("keeps the status row between same-turn activity on both sides", () => {
    const firstTool = {
      ...makeMessage("tool-1", "tool_read"),
      turn_id: "turn-1",
      created_at: "2026-12-09T10:00:00Z",
    };
    const warning = {
      ...makeMessage("s1:copilot-skill-budget-warning", "status"),
      metadata: { kind: "copilot_skill_budget_warning" },
      content: "3 of 4 skills exceeded the 450-character budget.",
      created_at: "2026-12-09T10:02:00Z",
    };
    const secondTool = {
      ...makeMessage("tool-2", "tool_read"),
      turn_id: "turn-1",
      created_at: "2026-12-09T10:04:00Z",
    };
    const { result } = renderHook(() =>
      useProcessedMessages([firstTool, secondTool], "t1", "s1", null, {
        localStatusMessages: [warning],
      }),
    );

    const renderedIds = result.current.groupedItems.flatMap((item) => {
      if (item.type === "message") return [item.message.id];
      if (item.type === "turn_group") return item.messages.map((message) => message.id);
      return [];
    });
    expect(renderedIds).toEqual(["tool-1", "s1:copilot-skill-budget-warning", "tool-2"]);
    expect(result.current.allMessages.map((message) => message.id)).toEqual(["tool-1", "tool-2"]);
  });
});
