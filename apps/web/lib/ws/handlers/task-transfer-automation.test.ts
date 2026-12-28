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

// Cached automation names the repositories of the workspace the task has left.
it("forgets the automation of the moved task only", async () => {
  const store = createAppStore({ workspaces: { items: [], activeId: "ws-a" } });
  const entry = (taskId: string) => ({ task_id: taskId }) as never;
  const byTaskId = { [TASK]: entry(TASK), other: entry("other") };
  store.setState((state) => ({
    ...state,
    taskCIAutomation: { ...state.taskCIAutomation, byTaskId },
    taskMRAutomation: { ...state.taskMRAutomation, byTaskId },
  }));
  fetchTask.mockResolvedValue({ id: TASK, workspace_id: "ws-b", workflow_id: "wf-b" });

  registerTasksHandlers(store)["task.deleted"]?.({
    id: "event",
    type: "notification",
    action: "task.deleted",
    payload: {
      task_id: TASK,
      workspace_id: "ws-a",
      workflow_id: "wf-a",
      transfer_operation_id: "op-1",
    },
  } as never);
  await taskMembershipSettled(store, TASK);

  const { taskCIAutomation, taskMRAutomation } = store.getState();
  expect(Object.keys(taskCIAutomation.byTaskId)).toEqual(["other"]);
  expect(Object.keys(taskMRAutomation.byTaskId)).toEqual(["other"]);
  expect(taskMRAutomation.externalGeneration[TASK]).toBe(1);
});
