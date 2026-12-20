import type { CheckSummary, WorkflowAttention } from "./github-checks";

export type MergeableState =
  | "clean"
  | "blocked"
  | "behind"
  | "dirty"
  | "has_hooks"
  | "unstable"
  | "draft"
  | "unknown"
  | "";

/** Normalized GitHub merge-queue entry states. Future provider values are
 * retained as strings so the UI can use a generic queued presentation. */
export type MergeQueueState =
  | "queued"
  | "awaiting_checks"
  | "mergeable"
  | "unmergeable"
  | "locked"
  | (string & {});

export type TaskPR = {
  github_host?: string;
  id: string;
  workspace_id: string;
  task_id: string;
  /** ID of the task repository this PR belongs to. Empty for legacy single-repo
   *  tasks persisted before multi-repo support. */
  repository_id?: string;
  /** Write path that created the association: watch, url_link, or observation. */
  source?: string;
  owner: string;
  repo: string;
  pr_number: number;
  pr_url: string;
  pr_title: string;
  head_branch: string;
  base_branch: string;
  author_login: string;
  state: "open" | "closed" | "merged";
  review_state: "approved" | "changes_requested" | "pending" | "";
  checks_state: "success" | "failure" | "pending" | "unstable" | "";
  mergeable_state: MergeableState;
  has_merge_conflicts?: boolean | null;
  review_count: number;
  pending_review_count: number;
  /** Number of approving reviews required by the base branch protection rule.
   *  Null when no protection rule exists or the token lacks scope to read it. */
  required_reviews?: number | null;
  /** Head-scoped GitHub review decision used by multi-PR status projection. */
  review_decision_required?: boolean | null;
  comment_count: number;
  /** Count of unresolved review threads. Surfaced in the CI hover popover. */
  unresolved_review_threads: number;
  /** Aggregate check counts. Used by the CI hover popover to render the
   *  Passed/Failed/In-Progress count rows before the lazy PRFeedback loads. */
  checks_total: number;
  checks_passing: number;
  additions: number;
  deletions: number;
  created_at: string;
  merged_at: string | null;
  closed_at: string | null;
  last_synced_at: string | null;
  updated_at: string;
  /** Current pull-request head used to explain safe queue recovery. */
  head_sha?: string;
  /** Head-scoped GitHub Actions evidence that needs human attention. */
  workflow_attention?: WorkflowAttention | null;
  /** Last selected detailed check snapshot. Null when never observed. */
  check_summary?: CheckSummary | null;
  /** Empty when GitHub did not return an active merge-queue entry. */
  merge_queue_state?: MergeQueueState;
  merge_queue_entry_id?: string;
  merge_queue_entry_head_sha?: string;
  /** GitHub's one-based queue position, when available. */
  merge_queue_position?: number | null;
  /** GitHub's estimated time to merge in seconds, when available. */
  merge_queue_estimated_time_to_merge_seconds?: number | null;
  merge_queue_last_removal_id?: string;
  merge_queue_last_removed_at?: string | null;
  merge_queue_last_removal_reason?: string;
  merge_queue_last_removal_before_sha?: string;
  // The five PR-outcome-attribution fields below are always present on a
  // real API/WS payload (the backend sends every key, never omits one) — the
  // `?:` here follows this file's existing convention for nullable fields
  // added after the type's original shape (e.g. required_reviews?) so
  // hand-written test fixtures aren't forced to enumerate all five. Treat
  // `undefined` the same as `null` ("nobody looked" / "never observed");
  // never treat `null` as "unknown" or vice versa.
  /** Never observed by a populating sync when null. */
  is_draft?: boolean | null;
  /** Never observed when null, distinct from 0 (a real "no files changed" observation). */
  changed_files?: number | null;
  /** Not merged, or merged but never observed by a populating sync, when null. */
  merged_by_login?: string | null;
  /** Not closed, or closure never observed by the GraphQL path specifically
   *  (closed_by is absent from the REST pulls endpoint and the gh CLI's PR
   *  field set), when null. A PR closed only through those paths keeps this
   *  null permanently. */
  closed_by_login?: string | null;
  /** A latched observation, never a merge cause: GitHub clears auto_merge
   *  once it fires, so this can only mean "armed at some instant while
   *  Kandev was watching." */
  auto_merge_observed_at?: string | null;
};

/** Workspace-scoped websocket payload emitted when a task PR association is detached. */
export type TaskPRDeletedEvent = {
  workspace_id: string;
  task_id: string;
  association_id: string;
};
