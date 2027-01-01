import type { KanbanState } from "./kanban/types";
import type { TaskStatusSummary } from "@/lib/types/task-status-summary";

export type TaskOverview = KanbanState["tasks"][number];
export type TaskOverviewPatch = Partial<TaskOverview> & { id: string };

export type TaskOverviewStatusSummary = {
  id: string;
  workspaceId: string;
  statusSummary?: TaskStatusSummary | null;
};

export type TaskOverviewRead = {
  scope: string;
  changes: Record<string, TaskOverviewPatch | null>;
  bytes: number;
};

export type TaskOverviewState = {
  byId: Record<string, TaskOverview>;
  owners: Record<string, string[]>;
  statusSummariesById: Record<string, TaskStatusSummary>;
  statusSummaryOwners: Record<string, string[]>;
  reads: Record<string, TaskOverviewRead>;
  scope: string;
  generation: number;
  connectionGap: boolean;
};

export type TaskOverviewActions = {
  beginTaskOverviewRead: () => string;
  finishTaskOverviewRead: (readId: string, acceptedTasks?: TaskOverview[]) => void;
  retainTaskOverviews: (owner: string, tasks: TaskOverview[], readId?: string) => boolean;
  releaseTaskOverviews: (owner: string) => void;
  retainTaskOverviewStatusSummaries: (
    owner: string,
    summaries: TaskOverviewStatusSummary[],
    readId?: string,
  ) => boolean;
  releaseTaskOverviewStatusSummaries: (owner: string) => void;
  denyTaskOverviewAccess: () => void;
};

export type TaskOverviewSlice = TaskOverviewActions & { taskOverview: TaskOverviewState };

export function emptyTaskOverviewState(scope = "", generation = 0): TaskOverviewState {
  return {
    byId: {},
    owners: {},
    statusSummariesById: {},
    statusSummaryOwners: {},
    reads: {},
    scope,
    generation,
    connectionGap: false,
  };
}
