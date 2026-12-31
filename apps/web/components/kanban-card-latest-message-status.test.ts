import { describe, expect, it } from "vitest";
import type { Task } from "@/components/kanban-card";
import type { TaskStatusSummary } from "@/lib/types/task-status-summary";
import { resolveLatestMessageStatus } from "./kanban-card-latest-message-status";

const NO_INPUT = { clarification: false, permission: false };
const WAITING = "kanban:latestMessageWaiting";
const WORKING = "kanban:latestMessageWorking";
const FAILED = "task:failed";

const FINISHED_TURN: Task = {
  id: "task-1",
  title: "Task",
  workflowStepId: "step-1",
  state: "REVIEW",
  primarySessionState: "WAITING_FOR_INPUT",
};

const QUOTA_SUMMARY: TaskStatusSummary = {
  revision: 1,
  updated_at: "2026-12-30T12:00:00Z",
  quota_wait: {
    session_id: "session-1",
    reason: "quota_limited",
    deadline: "2026-12-30T13:00:00Z",
  },
};

function statusOf(overrides: Partial<Task>, { input = NO_INPUT, hasError = false } = {}) {
  return resolveLatestMessageStatus({ ...FINISHED_TURN, ...overrides }, input, hasError);
}

// @covers AC-TASKS-CARD-LATEST-MESSAGE-001.7
describe("resolveLatestMessageStatus", () => {
  const cases: Array<[string, Partial<Task>, string, string]> = [
    ["a finished turn", {}, WAITING, "attention"],
    ["a task that waits for input", { state: "WAITING_FOR_INPUT" }, WAITING, "attention"],
    ["a running session", { primarySessionState: "RUNNING" }, WORKING, "working"],
    ["another session at work", { foregroundActivity: "generating" }, WORKING, "working"],
    [
      "background work",
      { foregroundActivity: "background" },
      "task:backgroundWorkIsRunning",
      "background",
    ],
    [
      "a turn parked on background work",
      { parkedOnBackgroundWork: true },
      "task:backgroundWorkIsRunning",
      "background",
    ],
    ["a restart in mid-turn", { interrupted: true }, "common:interruptedByRestart", "attention"],
    ["a failed auto-start", { autoStartFailed: true }, "common:autoStartFailed", "error"],
    ["a lost workspace", { workspaceOrphaned: true }, "common:workspaceOrphaned", "neutral"],
    ["an exhausted quota", { statusSummary: QUOTA_SUMMARY }, "task:waitingReasonQuota", "neutral"],
    ["a queued move", { queuedForStepId: "step-2" }, "task:waitingReasonWipQueue", "neutral"],
    ["a completed task", { state: "COMPLETED" }, "task:completed", "done"],
    ["a failed task", { state: "FAILED" }, FAILED, "error"],
    ["a cancelled task", { state: "CANCELLED" }, "task:cancelled", "neutral"],
    ["a failed session", { primarySessionState: "FAILED" }, FAILED, "error"],
    ["a stopped session", { primarySessionState: "CANCELLED" }, "task:cancelled", "neutral"],
    ["a paused session", { primarySessionState: "IDLE" }, "kanban:latestMessageNeutral", "neutral"],
    [
      "a task without a known session",
      { state: "TODO", primarySessionState: undefined },
      "kanban:latestMessageNeutral",
      "neutral",
    ],
  ];

  it.each(cases)("names %s", (_name, overrides, labelKey, tone) => {
    expect(statusOf(overrides)).toEqual({ labelKey, tone });
  });

  it("puts a permission request before a question, and both before live work", () => {
    const running = { primarySessionState: "RUNNING" } as const;
    expect(statusOf(running, { input: { clarification: true, permission: true } }).labelKey).toBe(
      "kanban:latestMessagePermission",
    );
    expect(statusOf(running, { input: { clarification: true, permission: false } }).labelKey).toBe(
      "kanban:latestMessageQuestion",
    );
  });

  it("lets an error replace only the plain waiting status", () => {
    const withError = { hasError: true };
    expect(statusOf({}, withError).labelKey).toBe(FAILED);
    expect(statusOf({ state: "WAITING_FOR_INPUT" }, withError).labelKey).toBe(FAILED);
    expect(statusOf({ primarySessionState: "RUNNING" }, withError).labelKey).toBe(WORKING);
    expect(statusOf({ state: "COMPLETED" }, withError).labelKey).toBe("task:completed");
    expect(statusOf({ statusSummary: QUOTA_SUMMARY }, withError).labelKey).toBe(
      "task:waitingReasonQuota",
    );
  });
});
