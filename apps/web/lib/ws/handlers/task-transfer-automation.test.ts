import { expect, it, vi } from "vitest";
import { createAppStore } from "@/lib/state/store";
import { registerTasksHandlers } from "./tasks";
import { taskMembershipSettled } from "./task-transfer";

const fetchTask = vi.hoisted(() => vi.fn());
vi.mock("@/lib/api/domains/kanban-api", async (importOriginal) => ({
  ...(await importOriginal<typeof import("@/lib/api/domains/kanban-api")>()),
  fetchTask,
}));

const TASK = "task-1";

function storeWithCachedAutomation(activeId: string) {
  const store = createAppStore({ workspaces: { items: [], activeId } });
  const entry = (taskId: string) => ({ task_id: taskId }) as never;
  const byTaskId = { [TASK]: entry(TASK), other: entry("other") };
  store.setState((state) => ({
    ...state,
    taskCIAutomation: { ...state.taskCIAutomation, byTaskId },
    taskMRAutomation: { ...state.taskMRAutomation, byTaskId },
  }));
  return store;
}

// Cached automation names the repositories of the workspace the task was in.
it.each([
  ["leaves", "ws-a", "task.deleted" as const, { workspace_id: "ws-a", workflow_id: "wf-a" }],
  [
    "enters",
    "ws-b",
    "task.updated" as const,
    { workspace_id: "ws-b", workflow_id: "wf-b", source_workspace_id: "ws-a" },
  ],
  [
    "moves between other workspaces, seen from",
    "ws-c",
    "task.updated" as const,
    { workspace_id: "ws-b", workflow_id: "wf-b", source_workspace_id: "ws-a" },
  ],
])(
  "forgets the automation of a task that %s the active workspace",
  async (_, activeId, action, fields) => {
    const store = storeWithCachedAutomation(activeId);
    fetchTask.mockResolvedValue({ id: TASK, workspace_id: "ws-b", workflow_id: "wf-b" });
    registerTasksHandlers(store)[action]?.({
      id: "event",
      type: "notification",
      action,
      payload: { task_id: TASK, transfer_operation_id: "op-1", ...fields },
    } as never);
    await taskMembershipSettled(store, TASK);

    const { taskCIAutomation, taskMRAutomation } = store.getState();
    expect(Object.keys(taskCIAutomation.byTaskId)).toEqual(["other"]);
    expect(Object.keys(taskMRAutomation.byTaskId)).toEqual(["other"]);
    expect(taskMRAutomation.externalGeneration[TASK]).toBe(1);
  },
);
