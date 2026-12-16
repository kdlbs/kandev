export type EnvFileKind = "worktree" | "shared" | "external";

export type EnvFileEntry = {
  key: string;
  value: string;
  line: number;
  editable: boolean;
  reason?: "multiline";
};

/** Git ignore state of a worktree env file; `unknown` when Git could not be asked. */
export type EnvFileIgnoreStatus = "ignored" | "not_ignored" | "not_applicable" | "unknown";

export type EnvFile = {
  repository_name?: string;
  path: string;
  kind: EnvFileKind;
  link_target?: string;
  /** Opaque identity of the file an edit writes. */
  target_id?: string;
  tracked: boolean;
  ignore_status?: EnvFileIgnoreStatus;
  too_large?: boolean;
  sha256?: string;
  entries: EnvFileEntry[];
};

export type EnvFileListing = {
  truncated: boolean;
  files: EnvFile[];
};

export type EnvFileOp =
  | { op: "set"; key: string; value: string }
  | { op: "remove"; key: string }
  | { op: "rename"; key: string; new_key: string };

export type EnvFileEditRequest = {
  repository_name?: string;
  path: string;
  expected_sha256: string;
  expected_kind: EnvFileKind;
  expected_link_target?: string;
  expected_target_id?: string;
  ops: EnvFileOp[];
};

export const ENV_FILE_ERROR_CODES = [
  "conflict",
  "not_editable",
  "invalid_key",
  "key_exists",
  "invalid_request",
  "unavailable",
] as const;
export type EnvFileErrorCode = (typeof ENV_FILE_ERROR_CODES)[number];

export type EnvFileEditResult = { ok: true; file: EnvFile } | { ok: false; code: EnvFileErrorCode };

export type TaskEnvironmentConflictOrigin = {
  kind: "repository" | "executor_profile" | "agent_profile" | "other";
  name?: string;
};

export type TaskEnvironmentConflict = {
  key: string;
  origins: TaskEnvironmentConflictOrigin[];
};

export type RepositoryBindingDraft = {
  repository_id: string;
  secret_bindings: { key: string; secret_id: string }[];
};

export type TaskEnvironmentKeyChange = {
  key: string;
  change: "added" | "removed" | "changed";
  /** Set on `changed` keys: whether the definition or only a secret's value changed. */
  cause?: "definition" | "secret_value";
};

/** Keys whose launch definition differs from the session's launch record. */
export type TaskEnvironmentPending = {
  /** False when the task has no environment, such as after a reset. */
  environment: boolean;
  /** False when the session has no launch record. */
  recorded: boolean;
  keys: TaskEnvironmentKeyChange[];
};
