import { describe, expect, it, vi } from "vitest";
import { registerTasksHandlers } from "./tasks";
import { makeStore } from "./tasks.test-helpers";

const SOURCE = "ws-a";
const DESTINATION = "ws-b";

function transferUpdate() {
  return {
    id: "message-transfer",
    type: "notification" as const,
    action: "task.updated" as const,
    payload: {
      task_id: "task-transfer",
      workspace_id: DESTINATION,
      source_workspace_id: SOURCE,
      transfer_operation_id: "transfer-op",
      workflow_id: "wf-b",
      workflow_step_id: "step-b",
      title: "Transferred task",
      state: "IN_PROGRESS",
      is_ephemeral: false,
      updated_at: "2026-12-11T22:00:00Z",
    },
  } as Parameters<NonNullable<ReturnType<typeof registerTasksHandlers>["task.updated"]>>[0];
}

describe("running counts across task transfers", () => {
  it("invalidates source and destination before transfer admission", () => {
    const invalidate = vi.fn();
    const store = makeStore({
      workspaces: { items: [], activeId: SOURCE, activeIdRevision: 0 },
      invalidateWorkspaceRunningTaskCounts: invalidate,
      kanban: { workflowId: "wf-a", steps: [], tasks: [] },
    } as never);

    registerTasksHandlers(store)["task.updated"]!(transferUpdate());

    expect(invalidate.mock.calls).toEqual([[SOURCE], [DESTINATION]]);
  });

  it("does not invalidate counts for an ordinary foreign update", () => {
    const invalidate = vi.fn();
    const store = makeStore({
      workspaces: { items: [], activeId: SOURCE, activeIdRevision: 0 },
      invalidateWorkspaceRunningTaskCounts: invalidate,
      kanban: { workflowId: "wf-a", steps: [], tasks: [] },
    } as never);
    const message = transferUpdate();
    delete (message.payload as Record<string, unknown>).transfer_operation_id;
    delete (message.payload as Record<string, unknown>).source_workspace_id;

    registerTasksHandlers(store)["task.updated"]!(message);

    expect(invalidate).not.toHaveBeenCalled();
  });
});

const TASK_ID = "task-transfer";

function summaryUpdate(revision: number, hasRunning: boolean) {
  return {
    id: "message-summary",
    type: "notification" as const,
    action: "task.status_summary.updated" as const,
    payload: {
      task_id: TASK_ID,
      workspace_id: SOURCE,
      status_summary: {
        revision,
        updated_at: "2026-12-11T22:00:00Z",
        has_running_session: hasRunning,
      },
    },
  } as Parameters<
    NonNullable<ReturnType<typeof registerTasksHandlers>["task.status_summary.updated"]>
  >[0];
}

describe("running counts and hydrated summaries", () => {
  it("invalidates when a hydrated snapshot already holds the event revision", () => {
    const invalidate = vi.fn();
    const store = makeStore({
      workspaces: { items: [], activeId: SOURCE, activeIdRevision: 0 },
      invalidateWorkspaceRunningTaskCounts: invalidate,
      kanban: {
        workflowId: "wf-a",
        steps: [],
        tasks: [
          {
            id: TASK_ID,
            workflowStepId: "step-a",
            title: "Transferred task",
            statusSummary: {
              revision: 5,
              updated_at: "2026-12-11T22:00:00Z",
              has_running_session: true,
            },
          },
        ],
      },
    } as never);
    const handler = registerTasksHandlers(store)["task.status_summary.updated"]!;

    handler(summaryUpdate(5, true));
    handler(summaryUpdate(5, true));

    expect(invalidate.mock.calls).toEqual([[SOURCE]]);
  });

  it("invalidates an archived event before admission can drop it", () => {
    const invalidate = vi.fn();
    const store = makeStore({
      workspaces: { items: [], activeId: SOURCE, activeIdRevision: 0 },
      invalidateWorkspaceRunningTaskCounts: invalidate,
      kanban: { workflowId: "wf-a", steps: [], tasks: [] },
    } as never);
    const message = transferUpdate();
    message.payload.workspace_id = DESTINATION;
    delete (message.payload as Record<string, unknown>).transfer_operation_id;
    delete (message.payload as Record<string, unknown>).source_workspace_id;
    (message.payload as Record<string, unknown>).archived_at = "2026-12-11T22:10:00Z";

    registerTasksHandlers(store)["task.updated"]!(message);

    expect(invalidate).toHaveBeenCalledWith(DESTINATION);
  });
});
