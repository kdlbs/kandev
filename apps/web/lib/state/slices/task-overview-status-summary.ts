import type { StateCreator } from "zustand";
import { selectTaskStatusSummary } from "@/lib/task-status-summary";
import type { AppState } from "../app-state-types";
import type { TaskOverviewSlice } from "./task-overview-types";

type TaskOverviewSet = Parameters<StateCreator<AppState, [], [], TaskOverviewSlice>>[0];
type TaskOverviewStatusSummaryActions = Pick<
  TaskOverviewSlice,
  "retainTaskOverviewStatusSummaries" | "releaseTaskOverviewStatusSummaries"
>;

export function createTaskOverviewStatusSummaryActions(
  set: TaskOverviewSet,
): TaskOverviewStatusSummaryActions {
  return {
    retainTaskOverviewStatusSummaries: (owner, summaries, readId) => {
      let accepted = false;
      set((state) => {
        if (summaries.some((summary) => summary.workspaceId !== state.workspaces.activeId))
          return state;
        const read = readId ? state.taskOverview.reads[readId] : undefined;
        if (readId && (!read || read.scope !== state.taskOverview.scope)) return state;

        accepted = true;
        const previousOwned = state.taskOverview.statusSummaryOwners[owner] ?? [];
        const statusSummaryOwners = { ...state.taskOverview.statusSummaryOwners };
        statusSummaryOwners[owner] = [...new Set(summaries.map((summary) => summary.id))];
        const retainedIds = new Set(Object.values(statusSummaryOwners).flat());
        const statusSummariesById = { ...state.taskOverview.statusSummariesById };

        for (const summary of summaries) {
          const change = read?.changes[summary.id];
          if (change === null) continue;
          const freshest = selectTaskStatusSummary(summary.statusSummary, [
            statusSummariesById[summary.id],
            state.taskOverview.byId[summary.id]?.statusSummary,
            change?.statusSummary,
          ]);
          if (freshest) statusSummariesById[summary.id] = freshest;
        }
        for (const taskId of previousOwned) {
          if (!retainedIds.has(taskId)) delete statusSummariesById[taskId];
        }

        return {
          taskOverview: {
            ...state.taskOverview,
            statusSummaryOwners,
            statusSummariesById,
          },
        };
      });
      return accepted;
    },
    releaseTaskOverviewStatusSummaries: (owner) =>
      set((state) => {
        const previousOwned = state.taskOverview.statusSummaryOwners[owner];
        if (!previousOwned) return state;
        const statusSummaryOwners = { ...state.taskOverview.statusSummaryOwners };
        delete statusSummaryOwners[owner];
        const retainedIds = new Set(Object.values(statusSummaryOwners).flat());
        const statusSummariesById = { ...state.taskOverview.statusSummariesById };
        for (const taskId of previousOwned) {
          if (!retainedIds.has(taskId)) delete statusSummariesById[taskId];
        }
        return {
          taskOverview: {
            ...state.taskOverview,
            statusSummaryOwners,
            statusSummariesById,
          },
        };
      }),
  };
}
