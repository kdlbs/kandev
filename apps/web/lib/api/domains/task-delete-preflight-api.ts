export type TaskDeletePreflightResponse = {
  workspace_inspection?: "complete" | "unknown" | "not_requested";
  requires_discard_consent: boolean;
  confirmation_id: string;
  scope?: TaskDeletePreflightScope;
};

export type TaskDeleteScopeLocation = "host" | "host_container" | "remote";

export type TaskDeleteScopeFolder = {
  display_name: string;
  local_path: string;
};

export type TaskDeleteScopeRepository = {
  name?: string;
  branch?: string;
};

export type TaskDeletePreflightTaskScope = {
  executor_type: string;
  executor_name: string;
  location: TaskDeleteScopeLocation | "";
  repositories: TaskDeleteScopeRepository[];
  folders: TaskDeleteScopeFolder[];
  folder_count?: number;
  worktree_removed_folders?: TaskDeleteScopeFolder[];
  worktree_removed_folder_count?: number;
};

export type TaskDeletePreflightScope = {
  folder_only_host: boolean;
  folders: TaskDeleteScopeFolder[];
  folder_count: number;
  folder_task_count: number;
  worktree_removed_folders?: TaskDeleteScopeFolder[];
  worktree_removed_folder_count?: number;
  locations: TaskDeleteScopeLocation[];
  cleanup_executor_counts: Record<string, number>;
  task: TaskDeletePreflightTaskScope | null;
};
