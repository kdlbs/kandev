import { describe, expect, it } from "vitest";
import type { RenderItem } from "@/hooks/use-processed-messages";
import type { Message } from "@/lib/types/http";
import { rowMemberIds } from "./message-row-members";

function message(id: string, metadata: Record<string, unknown> = {}, type = "tool_call"): Message {
  return { id, type, metadata } as unknown as Message;
}

function row(value: Message): RenderItem {
  return { type: "message", message: value };
}

const AGENT = row(message("agent", { tool_call_id: "agent-call" }));
const NO_CHILDREN = new Map<string, Message[]>();

describe("rowMemberIds", () => {
  it("gives the outermost agent row every hidden message on the located path", () => {
    const path = ["agent", "nested-agent", "finding"];
    expect(rowMemberIds(AGENT, NO_CHILDREN, path)).toBe("nested-agent finding");
    expect(rowMemberIds(row(message("other")), NO_CHILDREN, path)).toBeUndefined();
  });

  it("includes loaded messages of nested agents and tolerates a parent cycle", () => {
    const children = new Map([
      ["agent-call", [message("nested-agent", { tool_call_id: "nested-call" })]],
      ["nested-call", [message("finding"), message("loop", { tool_call_id: "agent-call" })]],
    ]);
    expect(rowMemberIds(AGENT, children)).toBe("nested-agent finding loop");
  });

  it("lists the messages of an activity group", () => {
    const group = {
      type: "turn_group",
      id: "g",
      turnId: null,
      messages: [message("a"), message("b")],
    };
    expect(rowMemberIds(group as unknown as RenderItem, NO_CHILDREN)).toBe("a b");
  });
});
