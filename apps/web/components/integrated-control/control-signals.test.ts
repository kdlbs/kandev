import { describe, expect, it } from "vitest";
import type { NativeDashboard, NativeTask } from "@/lib/types/control-native";
import { buildAttention, countAttention } from "./control-attention";
import { sortBySignal, taskSignal, workspaceFigures } from "./control-signals";
import {
  historyItems,
  mergeHistories,
  repeatedMoves,
  type ControlEvent,
} from "./control-step-moves";

const task = (over: Partial<NativeTask> = {}): NativeTask => ({
  task_id: "t1",
  workspace_id: "w1",
  title: "Task",
  state: "IN_PROGRESS",
  step_id: "s",
  step_name: "Step",
  stage_type: "work",
  session_id: "session-1",
  session_state: "IDLE",
  running_sessions: 0,
  updated_at: "2026-12-03T10:00:00Z",
  ...over,
});

const move = (taskId: string, minute: number): ControlEvent => ({
  id: `${taskId}:${minute}`,
  kind: "task_moved",
  task_id: taskId,
  title: `Title ${taskId}`,
  workspace_id: "w1",
  occurred_at: new Date(Date.UTC(2026, 11, 3, 10, minute)).toISOString(),
});

const NONE = new Set<string>();

describe("workspace figures", () => {
  it("counts in-progress states and reads sessions from the recorded dashboard", () => {
    const data = {
      tasks: { IN_PROGRESS: 2, REVIEW: 3, SCHEDULING: 1, TODO: 4 },
      sessions: { RUNNING: 1, WAITING_FOR_INPUT: 5 },
      waiting_input_tasks: 2,
      queued_messages: 3,
      transitions_24h: 9,
      completed_tasks_24h: 1,
    } as unknown as NativeDashboard;
    expect(workspaceFigures(data)).toEqual({
      inProgress: 6,
      running: 1,
      waitingInput: 2,
      queued: 3,
      completed24h: 1,
      moves24h: 9,
    });
  });
});

describe("task signals", () => {
  it("follows the server wait reason and never guesses from names", () => {
    expect(taskSignal(task({ wait_reason: "failed" }), NONE)).toBe("failed");
    expect(taskSignal(task({ wait_reason: "hold" }), NONE)).toBe("held");
    expect(taskSignal(task({ wait_reason: "approval" }), NONE)).toBe("held");
    expect(taskSignal(task({ wait_reason: "blocked" }), NONE)).toBe("held");
    expect(taskSignal(task({ wait_reason: "wip_queue" }), NONE)).toBe("queued");
    expect(taskSignal(task({ wait_reason: "queued_messages" }), NONE)).toBe("queued");
    expect(taskSignal(task({ wait_reason: "waiting_input" }), NONE)).toBe("waiting");
    expect(taskSignal(task({ title: "failed hold", step_name: "Blocked" }), NONE)).toBe("other");
    expect(taskSignal(task({ session_id: "" }), NONE)).toBe("noSession");
  });
  it("ranks running above a reason and a repeat above everything on unfinished work", () => {
    expect(taskSignal(task({ running_sessions: 1, wait_reason: "failed" }), NONE)).toBe("running");
    const repeating = new Set(["t1"]);
    expect(taskSignal(task({ running_sessions: 1 }), repeating)).toBe("repeat");
    expect(taskSignal(task({ state: "COMPLETED" }), repeating)).toBe("other");
  });
  it("sorts attention first, then newest change first", () => {
    const rows = sortBySignal([
      { task: task({ task_id: "a", updated_at: "2026-12-03T09:00:00Z" }), signal: "running" },
      { task: task({ task_id: "b" }), signal: "failed" },
      { task: task({ task_id: "c", updated_at: "2026-12-03T11:00:00Z" }), signal: "running" },
    ] as const);
    expect(rows.map((row) => row.task.task_id)).toEqual(["b", "c", "a"]);
  });
});

describe("attention", () => {
  const coordinators = { enabled: false, known: true, total: 0 };
  it("lists repeats before failures, keeps each task once and counts kinds", () => {
    const busy = Array.from({ length: 10 }, (_, i) => move("busy", i * 5));
    const items = buildAttention({
      workspaceIds: ["w1"],
      tasks: [
        task({ task_id: "failed", wait_reason: "failed" }),
        task({ task_id: "busy", wait_reason: "failed" }),
        task({ task_id: "fine" }),
      ],
      repeats: repeatedMoves(busy),
      coordinators,
    });
    expect(items.map((item) => `${item.kind}:${item.task?.task_id}`)).toEqual([
      "repeat:busy",
      "failed:failed",
    ]);
    expect(countAttention(items)).toEqual({ all: 2, repeat: 1, failed: 1, config: 0 });
  });
  it("raises the coordinator setup row only when coordinators are on and none is known", () => {
    const base = { workspaceIds: ["w1", "w2"], tasks: [], repeats: new Map() };
    expect(
      buildAttention({ ...base, coordinators: { enabled: true, known: true, total: 0 } }),
    ).toEqual([{ kind: "config", scope: "global", workspaceCount: 2 }]);
    expect(
      buildAttention({ ...base, coordinators: { enabled: true, known: false, total: 0 } }),
    ).toEqual([]);
  });
});

describe("history", () => {
  it("merges workspace reads newest first and tags each event with its workspace", () => {
    const read = (workspace: string, minute: number) => ({
      workspace_id: workspace,
      generated_at: "",
      since: "",
      coverage: "partial",
      truncated: false,
      sources: {},
      events: [
        { id: `e${minute}`, kind: "task_created", occurred_at: move("x", minute).occurred_at },
      ],
    });
    const events = mergeHistories([read("a", 5), undefined, read("b", 30)]);
    expect(events.map((event) => `${event.workspace_id}:${event.id}`)).toEqual(["b:e30", "a:e5"]);
  });
  it("reports the densest hour of step moves once it reaches the threshold", () => {
    const events = [
      ...Array.from({ length: 10 }, (_, i) => move("busy", i * 6)),
      ...Array.from({ length: 9 }, (_, i) => move("calm", i)),
    ];
    const result = repeatedMoves(events);
    expect([...result.keys()]).toEqual(["busy"]);
    expect(result.get("busy")).toMatchObject({ count: 10, workspaceId: "w1", title: "Title busy" });
  });
  it("folds a task's consecutive moves and breaks the run at another event of that task", () => {
    const created: ControlEvent = {
      id: "c",
      kind: "session_started",
      task_id: "a",
      workspace_id: "w1",
      occurred_at: move("a", 25).occurred_at,
    };
    const items = historyItems([
      move("a", 50),
      move("a", 30),
      created,
      move("a", 20),
      move("a", 10),
    ]);
    expect(items.map((item) => (item.type === "moves" ? item.events.length : 1))).toEqual([
      2, 1, 2,
    ]);
  });
});
