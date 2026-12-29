export type SessionStatus = {
  session_id: string;
  task_id: string;
  state: string;
  updated_at?: string;
  agent_profile_id?: string;
  is_agent_running: boolean;
  is_resumable: boolean;
  needs_resume: boolean;
  startup_recovery_active?: boolean;
  is_idle_suspended?: boolean;
  auto_resume_allowed?: boolean;
  auto_resume_blocked_reason?: string;
  needs_workspace_restore?: boolean;
  resume_reason?: string;
  acp_session_id?: string;
  worktree_path?: string;
  worktree_branch?: string;
  executor_id?: string;
  executor_type?: string;
  executor_name?: string;
  runtime?: string;
  is_remote_executor?: boolean;
  remote_state?: string;
  remote_name?: string;
  remote_created_at?: string;
  remote_checked_at?: string;
  remote_status_error?: string;
  capabilities?: {
    embedded_vscode: boolean;
  };
  error?: string;
};

type ResumeAction = "running" | "skip" | "resume" | "restore" | "idle";

export function decideResumeAction(status: SessionStatus, preventAutoStart: boolean): ResumeAction {
  if (status.is_agent_running) return "running";
  if (status.is_idle_suspended) return "idle";
  if (status.auto_resume_allowed === false) return "idle";
  // Completed sessions remain passive until the user explicitly chooses the
  // completed-chat Resume action. Workspace recovery is separate and does not
  // revive the agent conversation.
  if (status.state === "COMPLETED") {
    return status.needs_workspace_restore ? "restore" : "idle";
  }
  if (preventAutoStart && status.needs_resume && status.is_resumable) return "skip";
  if (status.needs_resume && status.is_resumable) return "resume";
  if (status.needs_workspace_restore) return "restore";
  return "idle";
}
