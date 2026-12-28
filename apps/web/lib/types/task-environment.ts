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

/** Keys whose launch definition differs from the session's launch record. */
export type TaskEnvironmentPending = {
  environment: boolean;
  recorded: boolean;
  /** No usable baseline for the current execution; only a new launch can track it. */
  untracked: boolean;
  keys: TaskEnvironmentKeyChange[];
};

/** Client view of the session-scoped pending query, including its local identity fence. */
export type TaskEnvironmentPendingView = TaskEnvironmentPending & {
  status: "loading" | "ready" | "unavailable";
  identity: string;
  /** A verified warning retained while this same identity is being rechecked. */
  lastKnownPending: boolean;
};
