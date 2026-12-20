import { describeActivity } from "./chat-activity";
import { expect, it } from "vitest";
import { type Message, sessionId, taskId } from "@/lib/types/http";
import { buildGroupedRenderItems } from "./use-processed-messages";
function call(id: string, background = false, status = "running"): Message {
  return {
    id,
    session_id: sessionId("s"),
    task_id: taskId("task"),
    author_type: "agent",
    content: "",
    created_at: "",
    type: "tool_execute",
    turn_id: "t",
    metadata: { title: "test", status, normalized: { shell_exec: { background } } },
  };
}
const project = (messages: Message[]) =>
  buildGroupedRenderItems(messages, null, { compactActivity: true });
// @covers AC-UI-COMPACT-ACTIVITY-001.1 AC-UI-COMPACT-ACTIVITY-001.2
it("projection keeps a stable first call and independent jobs in launch order", () => {
  const a = call("a"),
    b = call("b", true),
    c = call("c", true);
  expect(buildGroupedRenderItems([a], null)[0].type).toBe("message");
  expect(project([a])[0]).toMatchObject({ id: "turn-group-a", messages: [a] });
  const thought: Message = { ...call("thought"), type: "thinking" };
  const agent = { ...call("agent"), metadata: { normalized: { kind: "subagent_task" } } };
  for (const result of [c, call("c", true, "complete")]) {
    const d = call("d");
    expect(project([thought, a, call("think"), b, result, agent, d])).toMatchObject([
      { message: thought },
      { id: "turn-group-a", messages: [a, call("think")] },
      { messages: [b] },
      { messages: [result] },
      { message: agent },
      { messages: [d] },
    ]);
  }
  expect(project([a, { ...b, turn_id: undefined }, { ...c, turn_id: undefined }])).toHaveLength(3);
  expect(project([a, call("b"), call("c")])).toHaveLength(1);
});
// @covers AC-UI-COMPACT-ACTIVITY-001.4
it("retains failure while another call runs and excludes thinking", () => {
  const active = call("active");
  expect(
    describeActivity([
      call("error", false, "failed"),
      active,
      { ...call("thought"), type: "thinking" },
      call("done", false, "success"),
    ]),
  ).toEqual({ count: 3, latest: active, running: true, failed: true, cancelled: false });
});
