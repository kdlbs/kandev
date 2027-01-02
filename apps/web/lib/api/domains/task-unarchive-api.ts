export type BranchRecovery = {
  task_id: string;
  repository_id: string;
  repository_name?: string;
  branch: string;
  status: "local" | "remote" | "missing" | "changed" | "unknown";
};

export type UnarchiveWorkspaceRecovery = {
  task_id: string;
  status: "restored" | "failed" | "not_found";
  message?: string;
};

export type UnarchiveTaskResponse = {
  success: boolean;
  cascade_id: string;
  already_active?: boolean;
  follow_up_incomplete?: boolean;
  unarchived_ids: string[];
  skipped_ids: string[];
  affected_group_ids: string[];
  recovery?: BranchRecovery[];
  workspace_recovery?: UnarchiveWorkspaceRecovery[];
};
