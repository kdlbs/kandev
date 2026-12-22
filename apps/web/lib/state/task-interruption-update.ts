import type { StoreApi } from "zustand";
import type { AppState } from "@/lib/state/store";
import type { KanbanState } from "@/lib/state/slices/kanban/types";
import { recordTaskOverviewChange } from "@/lib/state/slices/task-overview-merge";

type KanbanTask = KanbanState["tasks"][number];

function clearTaskInterruption(task: KanbanTask, taskId: string, stamp: string): KanbanTask {
  if (task.id !== taskId || task.interruptionStamp !== stamp) return task;
  return {
    ...task,
    interrupted: false,
    interruptionStamp: "",
    interruptedGeneration: (task.interruptedGeneration ?? 0) + 1,
  };
}

/** Applies a confirmed dismissal to cached projections that still show its stamp. */
export function applyTaskInterruptionDismissal(
  store: StoreApi<AppState>,
  taskId: string,
  stamp: string,
): void {
  if (!taskId || !stamp) return;
  store.setState((state) => {
    let changed = false;
    const tasks = state.kanban.tasks.map((task) => {
      const next = clearTaskInterruption(task, taskId, stamp);
      changed ||= next !== task;
      return next;
    });
    const snapshots = Object.fromEntries(
      Object.entries(state.kanbanMulti.snapshots).map(([workflowId, snapshot]) => {
        const nextTasks = snapshot.tasks.map((task) => {
          const next = clearTaskInterruption(task, taskId, stamp);
          changed ||= next !== task;
          return next;
        });
        return [
          workflowId,
          nextTasks.some((task, index) => task !== snapshot.tasks[index])
            ? { ...snapshot, tasks: nextTasks }
            : snapshot,
        ];
      }),
    );

    let taskOverview = state.taskOverview;
    const overviewTask = taskOverview.byId[taskId];
    if (overviewTask?.interruptionStamp === stamp) {
      changed = true;
      taskOverview = recordTaskOverviewChange(taskOverview, taskId, {
        id: taskId,
        interrupted: false,
        interruptionStamp: "",
        interruptedGeneration: (overviewTask.interruptedGeneration ?? 0) + 1,
      });
    }
    if (!changed) return state;
    return {
      ...state,
      kanban: { ...state.kanban, tasks },
      kanbanMulti: { ...state.kanbanMulti, snapshots },
      taskOverview,
    };
  });
}
