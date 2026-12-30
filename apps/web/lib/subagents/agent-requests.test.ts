import { describe, expect, it } from "vitest";
import type { Message } from "@/lib/types/http";
import type { SubagentRun } from "@/lib/types/subagent-run";
import { placeAgentRequests } from "./agent-requests";

const REQUEST = "permission_request";

function item(id: string, type: string, metadata: Record<string, unknown> = {}) {
  return { type: "message", message: { id, type, metadata } as unknown as Message };
}

function request(id: string, parent?: string, metadata: Record<string, unknown> = {}) {
  return item(id, REQUEST, {
    tool_call_id: `${id}-tool`,
    parent_tool_call_id: parent,
    ...metadata,
  });
}

function run(id: string, parent?: string) {
  return { tool_call_id: id, parent_tool_call_id: parent } as SubagentRun;
}

const ids = (items: Array<{ message: Message }>) => items.map((entry) => entry.message.id);

describe("placeAgentRequests", () => {
  const first = item("row-1", "tool_call", { tool_call_id: "agent-1" });
  const second = item("row-2", "tool_call", { tool_call_id: "agent-2" });

  it("moves a request directly below the row of its agent", () => {
    const items = [first, second, request("ask", "agent-1")];
    expect(ids(placeAgentRequests(items, []))).toEqual(["row-1", "ask", "row-2"]);
  });

  it("places a nested agent's request below the outermost agent", () => {
    const items = [first, second, request("ask", "nested")];
    const runs = [run("nested", "middle"), run("middle", "agent-1")];
    expect(ids(placeAgentRequests(items, runs))).toEqual(["row-1", "ask", "row-2"]);
  });

  it("keeps a request in place when no loaded row owns it", () => {
    const items = [first, request("ask", "loop-a"), second];
    const runs = [run("loop-a", "loop-b"), run("loop-b", "loop-a")];
    expect(ids(placeAgentRequests(items, runs))).toEqual(["row-1", "ask", "row-2"]);
  });

  it("returns the same list when no agent waits", () => {
    const items = [
      first,
      second,
      request("main-agent"),
      request("settled", "agent-1", { status: "approved" }),
      request("automatic", "agent-1", { permission_presentation: "automatic" }),
    ];
    expect(placeAgentRequests(items, [])).toBe(items);
  });
});
