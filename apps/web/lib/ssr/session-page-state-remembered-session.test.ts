import { describe, expect, it } from "vitest";
import { sessionId, taskId } from "@/lib/types/ids";
import type { Task, TaskSession } from "@/lib/types/http";
import type { TaskNavigationIdentity } from "@/lib/state/task-navigation-reads";
import { buildTaskNavigationShellData } from "./session-page-state";

const NOW = "2026-07-16T12:00:00Z";
const TASK_ID = "task-1";

function makeTask(): Task {
  return {
    id: TASK_ID,
    workspace_id: "workspace-office",
    workflow_id: "",
    workflow_step_id: "",
    position: 0,
    title: "Office task",
    description: "",
    state: "TODO",
    priority: "medium",
    created_at: NOW,
    updated_at: NOW,
  } as Task;
}

function makeSession(id: string, overrides: Partial<TaskSession> = {}): TaskSession {
  return {
    id: sessionId(id),
    task_id: taskId(TASK_ID),
    state: "COMPLETED",
    started_at: NOW,
    updated_at: NOW,
    ...overrides,
  } as TaskSession;
}

describe("task navigation shell remembered session", () => {
  it("opens the replacement of a remembered session that was superseded", () => {
    const identity: TaskNavigationIdentity = {
      task: makeTask(),
      allSessionsResponse: {
        sessions: [
          makeSession("superseded", { default_session_id: sessionId("replacement") }),
          makeSession("replacement"),
        ],
        total: 2,
      },
    };

    const shell = buildTaskNavigationShellData(identity, undefined, "superseded");

    expect(shell.sessionId).toBe("replacement");
  });
});
