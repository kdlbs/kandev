/** Live workflow payload delivered on `workflow.created` and `workflow.updated`. */
export type WorkflowPayload = {
  id: string;
  workspace_id: string;
  name: string;
  description?: string;
  prompt?: string;
  agent_profile_id?: string;
  source?: string;
  source_path?: string;
  hidden?: boolean;
  /** Workflow-scoped GitHub fork CI approval opt-in. */
  auto_approve_fork_ci?: boolean;
  /** Phase 2 (ADR-0004) UX hint — frontend-only. */
  style?: "kanban" | "office" | "custom";
  created_at?: string;
  updated_at?: string;
};
