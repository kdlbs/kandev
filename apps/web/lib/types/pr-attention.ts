export type PRAttentionReasonKind =
  | "review_requested"
  | "review_required"
  | "changes_requested"
  | "unresolved_threads"
  | "checks_failed"
  | "merge_queue_action"
  | "merge_conflict"
  | "workflow_approval"
  | "workflow_action"
  | "awaiting_manual_merge";
export type PRAttentionHealth = {
  state: "ready" | "not_configured" | "auth_required" | "degraded" | "unknown";
  category?: "rate_limited" | "unavailable" | "invalid_query";
  retry_at?: string;
  observed_at?: string;
};
export type PRAttentionPR = {
  association_id: string;
  github_host: string;
  owner: string;
  repo: string;
  number: number;
  url: string;
  head_sha: string;
  reasons: {
    kind: PRAttentionReasonKind;
    stale: boolean;
    observed_at: string;
    previous_head_sha?: string;
  }[];
};
export type PRAttentionTask = {
  task_id: string;
  task_title: string;
  fix_session_id: string;
  /** Changes when the session finishes another turn. */
  fix_session_turn_id?: string;
  prs: PRAttentionPR[];
  prs_incomplete: boolean;
  revision?: string;
  hidden?: { state: "snoozed" | "dismissed"; snooze_until: string | null } | null;
};
export type PRAttentionPage = {
  tasks: PRAttentionTask[];
  count: number;
  has_more: boolean;
  next_cursor?: string;
  complete: boolean;
  health: PRAttentionHealth;
  hidden_total?: number;
  next_wake_at?: string | null;
};
export type PRAttentionBootSeed = {
  workspaceId: string;
  count: number;
  hasMore: boolean;
  complete: boolean;
  health: PRAttentionHealth;
};
