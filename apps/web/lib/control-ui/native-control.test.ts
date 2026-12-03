import { describe, expect, it } from "vitest";
import { nativeDashboard, nativeHistory, nativeTasks } from "./native-control";

const WORKSPACE = "workspace-a";

const validDashboard = {
  workspace_id: WORKSPACE,
  generated_at: "2026-11-09T12:00:00Z",
  since: "2026-11-08T12:00:00Z",
  basis: "recorded_task_session_queue_transition_state",
  inference_state: "unknown",
  tasks: { IN_PROGRESS: 2 },
  sessions: { RUNNING: 1 },
  waiting_input_tasks: 0,
  queued_messages: 0,
  transitions_24h: 0,
  completed_tasks_24h: 0,
  task_stages: [],
};

describe("native control dashboard contract", () => {
  it("accepts a workspace-scoped read with an exact 24-hour window", () => {
    expect(nativeDashboard(validDashboard, WORKSPACE)).toBe(true);
  });

  it.each([
    ["another workspace", { ...validDashboard, workspace_id: "workspace-b" }],
    ["a short window", { ...validDashboard, since: "2026-11-08T13:00:00Z" }],
    ["an invalid timestamp", { ...validDashboard, generated_at: "2026-11-09T12:00:00" }],
    ["a changed basis", { ...validDashboard, basis: "inferred_task_state" }],
    ["a known inference value", { ...validDashboard, inference_state: "complete" }],
    ["a negative count", { ...validDashboard, tasks: { IN_PROGRESS: -1 } }],
    ["an unsafe count", { ...validDashboard, waiting_input_tasks: Number.MAX_SAFE_INTEGER + 1 }],
    ["a malformed stage row", { ...validDashboard, task_stages: [{ state: "BLOCKED", count: 1 }] }],
    ["a negative WIP wait", { ...validDashboard, wip_waiting_tasks: -1 }],
  ])("rejects %s", (_name, value) => {
    expect(nativeDashboard(value, WORKSPACE)).toBe(false);
  });
});

const validHistory = {
  workspace_id: WORKSPACE,
  generated_at: "2026-11-09T12:00:00Z",
  since: "2026-11-08T12:00:00Z",
  coverage: "partial",
  truncated: false,
  sources: {
    task_creation: { state: "known", total: 1, returned: 1, truncated: false },
    automation_run: {
      state: "unavailable",
      reason: "source_read_failed",
      total: null,
      returned: 0,
      truncated: false,
    },
  },
  events: [
    { id: "task:t1", kind: "task_created", task_id: "t1", occurred_at: "2026-11-09T11:00:00Z" },
  ],
};

describe("native control history contract", () => {
  it("accepts events inside the read window", () => {
    expect(nativeHistory(validHistory, WORKSPACE)).toBe(true);
  });

  it.each([
    ["another workspace", { ...validHistory, workspace_id: "workspace-b" }],
    [
      "an event outside the window",
      {
        ...validHistory,
        events: [{ ...validHistory.events[0], occurred_at: "2026-11-08T11:00:00Z" }],
      },
    ],
    ["an event without id", { ...validHistory, events: [{ ...validHistory.events[0], id: "" }] }],
    [
      "an unknown source state",
      {
        ...validHistory,
        sources: { x: { state: "partial", total: 0, returned: 0, truncated: false } },
      },
    ],
  ])("rejects %s", (_name, value) => {
    expect(nativeHistory(value, WORKSPACE)).toBe(false);
  });
});

const validTasks = {
  kind: "tasks",
  filter: "all",
  total: 1,
  truncated: false,
  generated_at: "2026-11-09T12:00:00Z",
  tasks: [
    {
      task_id: "t1",
      workspace_id: WORKSPACE,
      title: "Task",
      state: "IN_PROGRESS",
      step_id: "s1",
      step_name: "Build",
      stage_type: "work",
      session_id: "",
      session_state: "",
      running_sessions: 0,
      wait_reason: "wip_queue",
      updated_at: "2026-11-09T11:00:00Z",
    },
  ],
};

describe("native control task list contract", () => {
  it("accepts rows of the requested workspace and filter", () => {
    expect(nativeTasks(validTasks, WORKSPACE, "all")).toBe(true);
  });

  it.each([
    ["another filter", validTasks, "waiting"],
    [
      "an unknown wait reason",
      { ...validTasks, tasks: [{ ...validTasks.tasks[0], wait_reason: "slow" }] },
      "all",
    ],
    [
      "a row of another workspace",
      { ...validTasks, tasks: [{ ...validTasks.tasks[0], workspace_id: "workspace-b" }] },
      "all",
    ],
    ["more rows than the total", { ...validTasks, total: 0 }, "all"],
  ])("rejects %s", (_name, value, filter) => {
    expect(nativeTasks(value, WORKSPACE, filter)).toBe(false);
  });
});
