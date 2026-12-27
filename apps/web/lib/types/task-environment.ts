export type TaskEnvironmentConflictOrigin = {
  kind: "repository" | "executor_profile" | "agent_profile" | "other";
  name?: string;
};

export type TaskEnvironmentConflict = {
  key: string;
  origins: TaskEnvironmentConflictOrigin[];
};

export type TaskEnvironmentSourceDisposition =
  | "selected"
  | "excluded"
  | "overridden"
  | "conflicting";

export type TaskEnvironmentSource = {
  key: string;
  origin: TaskEnvironmentConflictOrigin;
  disposition: TaskEnvironmentSourceDisposition;
};

export type TaskEnvironmentPreview = {
  conflicts: TaskEnvironmentConflict[];
  sources: TaskEnvironmentSource[];
};

export type RepositoryBindingDraft = {
  repository_id: string;
  secret_bindings: { key: string; secret_id: string }[];
};

export type TaskEnvironmentKeyChange = {
  key: string;
  change: "added" | "removed" | "changed";
  cause?: "definition" | "secret_value";
};

/** Whether the running session can reload its environment in place, or why not. */
export type TaskEnvironmentReloadEligibility = {
  available: boolean;
  reason?: string;
};

/** Keys whose launch definition differs from the session's launch record. */
export type TaskEnvironmentPending = {
  environment: boolean;
  recorded: boolean;
  keys: TaskEnvironmentKeyChange[];
  /** Present when the backend checked the session's current environment. */
  reload?: TaskEnvironmentReloadEligibility;
  /** The environment the session is bound to was deleted, such as by a reset; it cannot continue. */
  environment_removed?: boolean;
  /** Identifies the current settings; Keep old values stores it. */
  revision?: string;
  /** The user kept the old values for `revision`. */
  kept?: boolean;
};

/** Progress and outcome of one in-place environment reload. */
export type EnvironmentReloadOutcome = {
  state: "running" | "succeeded" | "failed";
  executionId: string;
  /** Stable result code on failure; the web localizes it. */
  code?: string;
  /** Environment key a conflict or unavailable secret is about. */
  key?: string;
};

/** Client view of the session-scoped pending query, including its local identity fence. */
export type TaskEnvironmentPendingView = TaskEnvironmentPending & {
  status: "loading" | "ready" | "unavailable";
  identity: string;
  /** A verified warning retained while this same identity is being rechecked. */
  lastKnownPending: boolean;
};
