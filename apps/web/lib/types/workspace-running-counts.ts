export type WorkspaceRunningTaskCountStatus = "ready" | "unavailable";

/** One workspace row from GET /api/v1/workspaces/running-task-counts. */
export type WorkspaceRunningTaskCountRow = {
  workspace_id: string;
  status: WorkspaceRunningTaskCountStatus;
  running_tasks?: number;
};

export type WorkspaceRunningTaskCountsResponse = {
  workspaces: WorkspaceRunningTaskCountRow[];
  partial: boolean;
};
