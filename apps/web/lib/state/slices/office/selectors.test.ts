import { expect, it } from "vitest";
import type { AppState } from "@/lib/state/store";
import { createAppStore } from "../../store";
import { MAX_SIDEBAR_STATUS_SUMMARIES } from "@/lib/task-status-summary";
import { registerTasksHandlers } from "@/lib/ws/handlers/tasks";
import { selectOfficeTaskIsRunning } from "./selectors";

const TASK_ID = "task-1";
const WORKSPACE_ID = "workspace-1";

const runningSession = (taskId: string) =>
  ({
    id: `${taskId}-session`,
    task_id: taskId,
    state: "RUNNING",
    started_at: "2026-12-01T00:00:00Z",
    updated_at: "2026-12-01T00:00:00Z",
  }) as unknown as AppState["taskSessionsByTask"]["itemsByTaskId"][string][number];

const task = (statusSummary?: AppState["taskOverview"]["byId"][string]["statusSummary"]) => ({
  id: TASK_ID,
  workspaceId: WORKSPACE_ID,
  statusSummary,
});

const summary = (revision: number, running: boolean) => ({
  revision,
  updated_at: `2026-12-01T00:00:${String(revision).padStart(2, "0")}Z`,
  has_running_session: running,
});

it("keeps an explicit stopped summary ahead of a running session", () => {
  const store = createAppStore({ workspaces: { items: [], activeId: WORKSPACE_ID } });
  const session = runningSession(TASK_ID);
  store.setState((state) => {
    state.taskSessionsByTask.itemsByTaskId[TASK_ID] = [session];
  });

  expect(selectOfficeTaskIsRunning(store.getState(), task(summary(2, false)))).toBe(false);
});

it("uses only the task's indexed sessions when the summary is absent", () => {
  const store = createAppStore({ workspaces: { items: [], activeId: WORKSPACE_ID } });
  const session = runningSession(TASK_ID);
  store.setState((state) => {
    state.taskSessionsByTask.itemsByTaskId[TASK_ID] = [session];
  });

  expect(selectOfficeTaskIsRunning(store.getState(), task())).toBe(true);
  expect(selectOfficeTaskIsRunning(store.getState(), { ...task(), id: "task-2" })).toBe(false);
});

it("uses the retained task summary after the bounded sidebar entry is gone", () => {
  const store = createAppStore({ workspaces: { items: [], activeId: WORKSPACE_ID } });
  const taskRow = task(summary(1, true));
  expect(
    store
      .getState()
      .retainTaskOverviewStatusSummaries("office:list", [
        { ...taskRow, statusSummary: taskRow.statusSummary },
      ]),
  ).toBe(true);
  const readId = store.getState().beginTaskOverviewRead();
  const handler = registerTasksHandlers(store)["task.status_summary.updated"]!;
  const publishSummary = (taskId: string, revision: number, running: boolean) =>
    handler({
      id: `summary-${taskId}-${revision}`,
      type: "notification",
      action: "task.status_summary.updated",
      payload: {
        task_id: taskId,
        workspace_id: WORKSPACE_ID,
        status_summary: summary(revision, running),
      },
    });

  publishSummary(TASK_ID, 2, false);
  expect(
    store
      .getState()
      .retainTaskOverviewStatusSummaries(
        "office:list",
        [{ ...taskRow, statusSummary: taskRow.statusSummary }],
        readId,
      ),
  ).toBe(true);
  store.getState().finishTaskOverviewRead(readId);
  for (let index = 0; index < MAX_SIDEBAR_STATUS_SUMMARIES; index++) {
    publishSummary(`other-${index}`, 1, index % 2 === 0);
  }

  expect(store.getState().sidebarStatusSummaryByWorkspaceId[WORKSPACE_ID][TASK_ID]).toBeUndefined();
  expect(store.getState().taskOverview.statusSummariesById[TASK_ID]).toMatchObject({
    revision: 2,
    has_running_session: false,
  });
  expect(selectOfficeTaskIsRunning(store.getState(), taskRow)).toBe(false);

  store.getState().releaseTaskOverviewStatusSummaries("office:list");
  expect(store.getState().taskOverview.statusSummariesById[TASK_ID]).toBeUndefined();
});
