import { describeActivity, hasVisibleCurrentActivity } from "./chat-activity";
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

it("keeps the coarse status for activity the transcript does not group", () => {
  const activeSubagent: Message = {
    ...call("subagent", false, "pending"),
    type: "tool_call",
    metadata: { title: "Task", status: "pending", normalized: { kind: "subagent_task" } },
  };

  expect(hasVisibleCurrentActivity([call("shell")])).toBe(true);
  expect(hasVisibleCurrentActivity([activeSubagent])).toBe(false);
  expect(hasVisibleCurrentActivity([{ ...call("thinking"), type: "thinking" }])).toBe(true);
});

it("keeps a visible running call ahead of later prose", () => {
  const prose: Message = { ...call("prose"), type: "message", content: "Still working" };
  const completedCall: Message = { ...call("completed", false, "complete") };
  const thinking: Message = { ...call("thinking"), type: "thinking", content: "Reviewing results" };

  expect(hasVisibleCurrentActivity([call("shell"), prose])).toBe(true);
  expect(hasVisibleCurrentActivity([completedCall, prose])).toBe(false);
  expect(hasVisibleCurrentActivity([completedCall, thinking])).toBe(true);
  expect(hasVisibleCurrentActivity([completedCall, thinking, prose])).toBe(false);
});

function pairedShell(
  id: string,
  terminal: boolean,
  options: {
    session?: string;
    turn?: string;
    parent?: string;
    command?: string;
    exitCode?: number;
  } = {},
): Message {
  const { session = "s", turn = "t", parent, command = "go test ./...", exitCode = 0 } = options;
  return {
    ...call(`${terminal ? "terminal:" : ""}${id}`, false, "complete"),
    session_id: sessionId(session),
    turn_id: turn,
    metadata: {
      tool_call_id: `${JSON.stringify(session)}:${terminal ? "terminal:" : ""}${id}`,
      parent_tool_call_id: parent,
      title: "Run tests",
      status: "complete",
      normalized: { shell_exec: { command, output: { exit_code: exitCode } } },
    },
  };
}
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
  ).toMatchObject({ count: 3, latest: active, running: true, failed: true, cancelled: false });
});

// @covers AC-UI-COMPACT-ACTIVITY-003.1
it("counts a verified terminal and execution as one operation in either order", () => {
  const execution = pairedShell("exec-001", false);
  const terminal = pairedShell("exec-001", true);

  for (const messages of [
    [execution, terminal],
    [terminal, execution],
  ]) {
    const projection = describeActivity(messages);
    expect(projection).toMatchObject({
      count: 1,
      latest: execution,
      running: false,
      failed: false,
      cancelled: false,
    });
    expect(projection.operations[0]).toEqual({
      id: messages[0].id,
      messages,
      action: execution,
      outputOwner: terminal,
    });
  }
});

// @covers AC-UI-COMPACT-ACTIVITY-003.1
it("keeps independent, mismatched and ambiguous shell identities separate", () => {
  const sameCommandA = pairedShell("exec-101", false);
  const sameCommandB = pairedShell("exec-102", false);
  const standaloneTerminal = pairedShell("terminal-only", true);
  const mismatchedCommand = pairedShell("exec-103", true, { command: "go test ./other" });
  const otherSession = pairedShell("exec-104", true, { session: "other" });
  const otherTurn = pairedShell("exec-105", true, { turn: "other-turn" });
  const otherParent = pairedShell("exec-106", true, { parent: "different-parent" });
  const duplicateExecution = pairedShell("exec-107", false);

  const operations = describeActivity([
    sameCommandA,
    sameCommandB,
    standaloneTerminal,
    pairedShell("exec-103", false),
    mismatchedCommand,
    pairedShell("exec-104", false),
    otherSession,
    pairedShell("exec-105", false),
    otherTurn,
    pairedShell("exec-106", false),
    otherParent,
    duplicateExecution,
    { ...duplicateExecution, id: "duplicate-execution-row" },
    pairedShell("exec-107", true),
  ]);

  expect(operations.count).toBe(14);
  expect(operations.operations.every((operation) => operation.messages.length === 1)).toBe(true);
});

// @covers AC-UI-COMPACT-ACTIVITY-003.1
it("keeps terminal exit failure when its paired execution reports success", () => {
  const failedTerminal = pairedShell("exec-201", true, { exitCode: 7 });
  const execution = pairedShell("exec-201", false);
  const projection = describeActivity([execution, failedTerminal]);

  expect(projection.count).toBe(1);
  expect(projection.failed).toBe(true);
  expect(projection.operations[0].outputOwner).toBe(failedTerminal);
});

// @covers AC-UI-COMPACT-ACTIVITY-003.1
it("reconciles partial history replacements before pairing", () => {
  const execution = pairedShell("exec-301", false);
  const terminal = pairedShell("exec-301", true);
  const replacement: Message = {
    ...execution,
    metadata: { ...execution.metadata, title: "Run tests again" },
  };

  const operations = describeActivity([execution, terminal, replacement]);

  expect(operations.count).toBe(1);
  expect(operations.operations[0].messages).toEqual([replacement, terminal]);
  expect(operations.operations[0].action).toBe(replacement);
});
