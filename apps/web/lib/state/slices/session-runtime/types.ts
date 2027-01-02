/* eslint-disable max-lines -- session runtime state and actions share one slice contract. */
import type {
  BuiltinMCPPackage,
  BuiltinMCPManifest,
  BuiltinMCPAcceptedBinding,
} from "@/lib/types/builtin-mcp";
import type {
  TurnProcessGroupListResponse,
  WorkloadRunObservation,
  WorkloadOutputChunk,
} from "@/lib/types/background-work";
import type {
  WorkspaceRestorationAttempt,
  WorkspaceRestorationState,
} from "./workspace-restoration";
import type { PrepareStepInfo } from "./prepare-step-info";
export type { PrepareStepInfo } from "./prepare-step-info";
import type { ModelCatalog } from "@kandev/types/model-catalog";
import type { UserShellScope } from "@/lib/state/user-shell-scope";
import type {
  WorkspaceIgnoredListing,
  WorkspaceRootFilesResponse,
} from "@/lib/types/workspace-files";
import type * as ConfigurationFeedback from "./session-configuration-feedback";
import type { SubagentRun } from "@/lib/types/subagent-run";

export type TerminalState = {
  terminals: Array<{ id: string; output: string[] }>;
};

export type ShellState = {
  /** Shell output keyed by environmentId (shared across sessions in the same environment).
   *  Falls back to sessionId when no environment mapping exists. */
  outputs: Record<string, string>;
  /** Shell status keyed by environmentId (shared across sessions in the same environment).
   *  Falls back to sessionId when no environment mapping exists. */
  statuses: Record<
    string,
    {
      available: boolean;
      running?: boolean;
      shell?: string;
      cwd?: string;
    }
  >;
};

export type ProcessStatusEntry = {
  processId: string;
  sessionId: string;
  kind: string;
  scriptName?: string;
  status: string;
  command?: string;
  workingDir?: string;
  exitCode?: number | null;
  startedAt?: string;
  updatedAt?: string;
};

export type ProcessOutputEntry = { data: string; timestamp: string };

/** How live output relates to a loaded snapshot of the same process. */
export type ProcessOutputSync = {
  /** Live output received while a snapshot is loading. */
  pending?: ProcessOutputEntry[];
  pendingLength?: number;
  /** Capture time of the newest output in the loaded snapshot. */
  through?: string;
};

export type ProcessState = {
  outputsByProcessId: Record<string, string>;
  outputStartByProcessId: Record<string, number>;
  outputSyncByProcessId?: Record<string, ProcessOutputSync>;
  processesById: Record<string, ProcessStatusEntry>;
  processIdsBySessionId: Record<string, string[]>;
  activeProcessBySessionId: Record<string, string>;
  devProcessBySessionId: Record<string, string>;
};

export type GitChangeLayer = "staged" | "unstaged";

export type FileChangeFacet = {
  is_symlink?: boolean;
  status: "modified" | "added" | "deleted" | "untracked" | "renamed";
  additions?: number;
  deletions?: number;
  old_path?: string;
  diff?: string;
  diff_skip_reason?: "too_large" | "binary" | "truncated" | "budget_exceeded";
  diff_state?: "pending" | "ready" | "unavailable";
  /** True only on display projections that borrow details from a prior snapshot. */
  display_stale?: boolean;
};

export type FileInfo = {
  is_symlink?: boolean;
  path: string;
  status: "modified" | "added" | "deleted" | "untracked" | "renamed";
  staged: boolean;
  additions?: number;
  deletions?: number;
  old_path?: string;
  diff?: string;
  diff_skip_reason?: "too_large" | "binary" | "truncated" | "budget_exceeded";
  diff_state?: "pending" | "ready" | "unavailable";
  /** True only on display projections that borrow details from a prior snapshot. */
  display_stale?: boolean;
  staged_change?: FileChangeFacet;
  unstaged_change?: FileChangeFacet;
  /** Frontend-only projection used when one raw path appears in both change sections. */
  change_layer?: GitChangeLayer;
  /** Exact old-side ref for cumulative committed diffs. */
  base_ref?: string;
  /**
   * Repository this file belongs to in multi-repo task workspaces. Stamped
   * by useSessionGit when aggregating per-repo statuses; empty for single-
   * repo workspaces. The Changes panel uses it to group files under
   * per-repository headers.
   */
  repository_name?: string;
  /** True when the file belongs to an initialized Git submodule scope. */
  is_submodule?: boolean;
};

export type GitStatusEntry = {
  status_state?: "ready" | "loading" | "unavailable";
  files_complete?: boolean;
  detail_state?: "pending" | "ready" | "unavailable";
  error_code?: string;
  tracker_id?: string;
  tracker_epoch?: number;
  snapshot_revision?: number;
  branch: string | null;
  remote_branch: string | null;
  modified: string[];
  added: string[];
  deleted: string[];
  untracked: string[];
  renamed: string[];
  ahead: number;
  behind: number;
  head_commit?: string;
  base_commit?: string;
  comparison_target?: string;
  comparison_status?: string;
  comparison_error_code?: string;
  remote_ahead?: number;
  remote_behind?: number;
  remote_head_commit?: string;
  files: Record<string, FileInfo>;
  timestamp: string | null;
  branch_additions?: number;
  branch_deletions?: number;
  /**
   * Repository this status belongs to in multi-repo task workspaces. Empty
   * for single-repo and used as the per-repo key in
   * GitStatusState.byEnvironmentRepo.
   */
  repository_name?: string;
  /** True when this status belongs to an initialized Git submodule scope. */
  is_submodule?: boolean;
};

/**
 * Runtime-only repository inventory for one environment. `scopes` is null
 * until an authoritative aggregate read validates the current Git scopes.
 * `generation` advances on every invalidation and fences refresh responses;
 * streaming events are filtered by `scopes` and `retiredScopes`.
 */
export type GitStatusInventoryState = {
  generation: number;
  scopes: string[] | null;
  /** Scopes removed by a validated inventory; late frames from them are rejected. */
  retiredScopes?: string[];
};

export type GitStatusState = {
  /** Git status keyed by delivered environment ID (shared across sessions in the same environment).
   *  For multi-repo workspaces this holds the most recently received status
   *  (whichever repo emitted last); per-repo state lives in byEnvironmentRepo.
   */
  byEnvironmentId: Record<string, GitStatusEntry>;
  /** Validated repository scopes and their invalidation generation per environment. */
  inventoryByEnvironment?: Record<string, GitStatusInventoryState>;
  /**
   * Per-repository git status for multi-repo task workspaces, keyed by
   * environment ID then repository name. Empty for single-repo workspaces.
   */
  byEnvironmentRepo: Record<string, Record<string, GitStatusEntry>>;
  /** Foreground status recovery keyed by environment when repository inventory is unknown. */
  refreshByEnvironmentId?: Record<string, GitStatusRefreshState>;
  /** Foreground status recovery keyed by environment and repository scope. */
  refreshByEnvironmentRepo?: Record<string, Record<string, GitStatusRefreshState>>;
};

export type GitStatusDisplayRepresentation = Pick<
  FileInfo,
  "is_symlink" | "additions" | "deletions" | "old_path" | "diff" | "diff_skip_reason"
>;

export type GitStatusDisplayFile = {
  flat?: GitStatusDisplayRepresentation;
  flatLayer?: "faceted" | "staged" | "unstaged";
  staged?: GitStatusDisplayRepresentation;
  unstaged?: GitStatusDisplayRepresentation;
};

export type GitStatusDisplayEntry = {
  checkoutGeneration: number;
  branch: string | null;
  headCommit: string | null;
  baseCommit: string | null;
  comparisonTarget: string | null;
  files: Record<string, GitStatusDisplayFile>;
};

export type GitStatusDisplayState = {
  byEnvironmentRepo: Record<string, Record<string, GitStatusDisplayEntry>>;
};

export type GitStatusRefreshState = {
  state: "pending" | "unavailable";
  error_code?: string;
  request_id?: string;
  tracker_id?: string;
  tracker_epoch?: number;
  snapshot_revision?: number;
  timestamp?: string;
};

export type WorkspaceIgnoredFilesState = {
  byEnvironmentId: Record<string, WorkspaceIgnoredListing>;
};

export type WorkspaceRootFilesState = {
  byEnvironmentId: Record<string, WorkspaceRootFilesResponse>;
};

// Git Snapshot types for historical tracking
export type SessionCommit = {
  id: string;
  session_id: string;
  commit_sha: string;
  parent_sha: string;
  author_name: string;
  author_email: string;
  commit_message: string;
  committed_at: string;
  pre_commit_snapshot_id?: string;
  post_commit_snapshot_id?: string;
  files_changed: number;
  insertions: number;
  deletions: number;
  created_at: string;
  /** Multi-repo: name of the repo this commit was made in. Empty for single-repo. */
  repository_name?: string;
  /**
   * True when the commit is reachable from the branch's upstream tracking ref.
   * Sourced from git on the backend so it stays correct without an open PR.
   * Optional because incremental commit_created notifications don't carry it
   * (newly-made commits are always unpushed); the next full refetch fills it
   * in with the real value.
   */
  pushed?: boolean;
};

export type CumulativeDiff = {
  session_id: string;
  base_commit: string;
  head_commit: string;
  total_commits: number;
  files: Record<string, FileInfo>;
  /** Bounded machine-readable failure reason for an unavailable comparison. */
  error_code?: string;
  /**
   * Files dropped from `files` because the cumulative range exceeded the
   * backend's per-request file cap (a mid-rebase base→working-tree diff can
   * enumerate tens of thousands of files). Zero/absent when the full set fit.
   * Surfaced to the user as a "N more files hidden" banner.
   */
  truncated_files_count?: number;
};

export type SessionCommitsState = {
  byEnvironmentId: Record<string, SessionCommit[]>;
  loading: Record<string, boolean>;
  // Stale-while-revalidate signal: bumped by WS handlers (commits_reset,
  // branch_switched, and accepted Git status HEAD reconciliation) that
  // previously cleared `byEnvironmentId` outright.
  // useSessionCommits watches this counter and refetches without nulling the
  // visible list, so the Changes panel doesn't flicker through its empty
  // state while the refetch is in flight.
  refetchTrigger: Record<string, number>;
};

/** Checkout generations keyed by environment and repository scope. */
export type GitCheckoutGenerationState = {
  byEnvironmentId: Record<string, Record<string, number>>;
};

export type ContextCompactionReporting = {
  source: "usage_drop" | "copilot_native";
  availability: "available" | "unavailable";
  coverage: "observed" | "partial";
  revision: number;
};

export type ContextWindowPresence = "known" | "used_unknown" | "size_unknown";

export type ContextWindowEntry = {
  size: number;
  used: number;
  remaining: number;
  efficiency: number;
  /** Explicit ACP presence; absent for legacy producers. */
  state?: ContextWindowPresence;
  compactionCount: number;
  compactionReporting?: ContextCompactionReporting;
  source?: "acp" | "api";
  timestamp?: string;
};

export type ContextWindowState = {
  bySessionId: Record<string, ContextWindowEntry>;
};

export type AgentState = {
  agents: Array<{ id: string; status: "idle" | "running" | "error" }>;
};

export type AvailableCommand = {
  name: string;
  description?: string;
  input_hint?: string;
  kind?: string;
  action?: {
    kind: string;
    config_id: string;
    value: string;
    reset_value: string;
  };
};

export type AvailableCommandsState = {
  bySessionId: Record<string, AvailableCommand[]>;
};

export type SessionModeEntry = {
  id: string;
  name: string;
  description?: string;
};

export type SessionModeState = {
  bySessionId: Record<
    string,
    {
      currentModeId: string;
      availableModes: SessionModeEntry[];
      /** Marks the effective selector snapshot restored after explicit recovery. */
      settingsPolicy?: "provider_restored";
      /**
       * The mode Kandev asked for when the session did not end up in it. Set
       * so a clamped mode is distinguishable from an applied one.
       */
      requestedModeId?: string;
    }
  >;
};

export type AuthMethodEntry = {
  id: string;
  name: string;
  description?: string;
  terminalAuth?: { command: string; args?: string[]; label?: string };
  meta?: Record<string, unknown>;
};

export type SessionModelEntry = {
  modelId: string;
  name: string;
  description?: string;
  usageMultiplier?: string;
  meta?: Record<string, unknown>;
};

export type ConfigOptionEntry = {
  type: string;
  id: string;
  name: string;
  description?: string;
  currentValue: string;
  category?: string;
  options?: { value: string; name: string; description?: string }[];
  /** Bounded provider group structure and verified composition bindings. */
  catalog?: ModelCatalog;
};

export type AgentCapabilitiesEntry = {
  supportsImage: boolean;
  supportsAudio: boolean;
  supportsEmbeddedContext: boolean;
  authMethods: AuthMethodEntry[];
};

export type PromptUsageEntry = {
  inputTokens: number;
  outputTokens: number;
  cachedReadTokens?: number;
  cachedWriteTokens?: number;
  totalTokens: number;
};

export type AgentCapabilitiesState = {
  bySessionId: Record<string, AgentCapabilitiesEntry>;
};

export type SessionModelsState = {
  bySessionId: Record<
    string,
    {
      currentModelId: string;
      models: SessionModelEntry[];
      configOptions: ConfigOptionEntry[];
      configOptionsSettled?: boolean;
      /** Provider-reported config values from the last settled snapshot. */
      confirmedConfigOptions?: Record<string, string>;
      confirmedConfigOptionsExecutionId?: string;
      pendingConfirmedConfigOptions?: {
        executionId: string;
        values: Record<string, string>;
      };
      configBaseline?: Record<string, string>;
      /** Marks the effective selector snapshot restored after explicit recovery. */
      settingsPolicy?: "provider_restored";
      /** Set when the session started on the profile's fallback model. */
      fallbackModel?: string;
      savedModelPreferenceId?: string;
    }
  >;
};

export type MCPAttachmentStatus =
  | "unknown"
  | "delivered"
  | "connected"
  | "active"
  | "failed"
  | "filtered"
  | "unavailable";

export type MCPToolSummary = {
  name: string;
  description?: string;
  input_schema?: unknown;
  input_schema_truncated?: boolean;
  estimated_tokens?: number;
};

export type MCPAttachmentServer = {
  builtin_package?: BuiltinMCPPackage;
  accepted_at?: string;
  name: string;
  source?: "kandev" | "profile";
  transport?: string;
  target?: string;
  status: MCPAttachmentStatus;
  reason_code?: string;
  summary?: string;
  connection_id?: string;
  tool_count?: number;
  tools_listed_at?: string;
  tools?: MCPToolSummary[];
  tool_catalog_truncated?: boolean;
  tool_token_estimator?: string;
};

export type MCPAttachmentAttempt = {
  attachment_attempt_id: string;
  task_id?: string;
  session_id?: string;
  execution_id?: string;
  builtin_packages?: BuiltinMCPManifest;
  started_at: string;
  updated_at?: string;
  servers?: MCPAttachmentServer[];
};
export type MCPAttachmentHistory = {
  version: number;
  builtin_binding?: BuiltinMCPAcceptedBinding;
  current: MCPAttachmentAttempt;
  previous?: MCPAttachmentAttempt[];
};

export type SessionMCPStatusState = { bySessionId: Record<string, MCPAttachmentHistory> };

export type PromptUsageState = {
  bySessionId: Record<string, PromptUsageEntry>;
};

/**
 * User shell terminal info. Discriminated by `kind`:
 * - `ordinary` — a DB-backed first-class terminal. Carries seq + custom_name
 *   + state. Renameable, parkable, gets a `#N` badge.
 * - `fixed` — the hardcoded `bottom-panel` terminal (cmd+J). No badge, no
 *   rename, never parked.
 * - `script` — a script-driven terminal. Lifecycle tied to the script.
 *
 * Legacy fields (processId, running, label, closable) are kept optional so
 * old wire shapes still parse cleanly during the transition; new UI reads
 * the discriminated fields below.
 */
export type UserShellKind = "ordinary" | "fixed" | "script";
export type UserShellState = "open" | "parked";
export type UserShellPTYStatus = "running" | "stopped";

export type UserShellInfo = {
  terminalId: string;
  kind?: UserShellKind;

  // Ordinary-only metadata.
  seq?: number;
  customName?: string | null;
  displayName?: string;
  state?: UserShellState;
  ptyStatus?: UserShellPTYStatus;

  // Legacy / common fields.
  processId?: string;
  running?: boolean;
  label?: string;
  closable?: boolean;
  initialCommand?: string;
};

export type UserShellsState = {
  /**
   * Ordinary (DB-backed, task-owned) rows keyed by `userShellScopeKey`.
   * Different tasks sharing an environment never share this namespace.
   */
  byScope: Record<string, UserShellInfo[]>;
  /**
   * Unmanaged rows only - fixed (`bottom-panel`), script, and supported
   * legacy passthrough shells keyed by environmentId. These stay shared
   * across every task in the environment.
   */
  byEnvironmentId: Record<string, UserShellInfo[]>;
  /** Optimistically dismissed ordinary IDs, scoped by task/environment. */
  dismissedByScope: Record<string, Record<string, true>>;
  /** Optimistically dismissed unmanaged IDs, keyed by environmentId. */
  dismissedByEnvironmentId: Record<string, Record<string, true>>;
  /** Keyed by `userShellScopeKey`; true while a read for that scope is in flight. */
  loading: Record<string, boolean>;
  /** Keyed by `userShellScopeKey`; true once a read settled, successful or not. */
  loaded: Record<string, boolean>;
  /**
   * Keyed by `userShellScopeKey`; true only after a successful list. A settled
   * failure is `loaded` but not `listed`, so it cannot authorize creation.
   */
  listed: Record<string, boolean>;
  /**
   * Newest shell-list request generation applied to the environment-shared
   * rows. Task-scoped lists can finish out of order, so a delayed response
   * may not overwrite newer fixed/script rows.
   */
  sharedGeneration: Record<string, number>;
};

export type SessionPrepareState = {
  sessionId: string;
  status: string;
  preparationId?: string;
  preparationStartedAt?: string;
  steps: PrepareStepInfo[];
  errorMessage?: string;
  durationMs?: number;
};

export type PrepareProgressState = {
  bySessionId: Record<string, SessionPrepareState>;
};

export type TodoEntry = {
  description: string;
  status: "pending" | "in_progress" | "completed" | "failed";
  priority?: string;
};

export type SessionTodosState = {
  bySessionId: Record<string, TodoEntry[]>;
};

export type SessionPollMode = "fast" | "slow" | "paused";

export type SessionPollModeState = {
  bySessionId: Record<string, SessionPollMode>;
};

/**
 * Whether each session's executor can run the embedded code-server. Resolved
 * from the session status by the task page and published here so panels that
 * offer editors — the Files tree context menu — can honour the same capability
 * as the task top bar.
 */
export type EmbeddedVscodeSupportState = {
  bySessionId: Record<string, boolean>;
};

/** Applied verbatim from a session.launch.warning event; never re-derived
 * from reachability settings. See launch-warning.tsx. */
export type LaunchWarningEntry = {
  executorId: string;
  host: string;
  state: string;
  reason: string;
  lastSuccessAt?: string;
};

export type LaunchWarningState = {
  bySessionId: Record<string, LaunchWarningEntry>;
};

export type BackgroundWorkState = {
  workloadsBySessionId: Record<string, WorkloadRunObservation[]>;
  turnProcessGroupsBySessionId: Record<string, TurnProcessGroupListResponse>;
  outputWindowsBySessionId: Record<string, Record<string, BackgroundOutputWindow>>;
  nextOutputWindowGeneration: number;
  activeWorkIdBySessionId: Record<string, string>;
  loadingBySessionId: Record<string, boolean>;
  readGenerationBySessionId: Record<string, number>;
  nextReadGeneration: number;
  retiredWorkIdsBySessionId: Record<string, string[]>;
};

export type BackgroundOutputWindow = {
  runId: string | undefined;
  generation: number;
  evicted: number;
};

export type SubagentsState = {
  runsBySessionId: Record<string, SubagentRun[]>;
};

export type SessionRuntimeSliceState = ConfigurationFeedback.ConfigurationFeedbackState & {
  terminal: TerminalState;
  shell: ShellState;
  processes: ProcessState;
  gitStatus: GitStatusState;
  /** One runtime-only ready display companion per live environment/repository. */
  gitStatusDisplay: GitStatusDisplayState;
  /** Maps sessionId → environmentId for workspace state sharing. */
  environmentIdBySessionId: Record<string, string>;
  sessionCommits: SessionCommitsState;
  gitCheckoutGeneration: GitCheckoutGenerationState;
  contextWindow: ContextWindowState;
  agents: AgentState;
  availableCommands: AvailableCommandsState;
  sessionMode: SessionModeState;
  agentCapabilities: AgentCapabilitiesState;
  sessionModels: SessionModelsState;
  sessionMcpStatus: SessionMCPStatusState;
  promptUsage: PromptUsageState;
  usageInvalidation: { bySessionId: Record<string, number> };
  sessionTodos: SessionTodosState;
  userShells: UserShellsState;
  prepareProgress: PrepareProgressState;
  launchWarning: LaunchWarningState;
  sessionPollMode: SessionPollModeState;
  embeddedVscodeSupport: EmbeddedVscodeSupportState;
  workspaceFilesRefresh: { bySessionId: Record<string, number> };
  workspaceRootFiles: WorkspaceRootFilesState;
  workspaceIgnoredFiles: WorkspaceIgnoredFilesState;
  workspaceRestoration: WorkspaceRestorationState;
  backgroundWork: BackgroundWorkState;
  subagents: SubagentsState;
};

export type SessionRuntimeSliceActions = ConfigurationFeedback.ConfigurationFeedbackActions & {
  setTerminalOutput: (terminalId: string, data: string) => void;
  appendShellOutput: (sessionId: string, data: string) => void;
  setShellStatus: (
    sessionId: string,
    status: { available: boolean; running?: boolean; shell?: string; cwd?: string },
  ) => void;
  clearShellOutput: (sessionId: string) => void;
  appendProcessOutput: (processId: string, data: string, timestamp?: string) => void;
  beginProcessOutputLoad: (processId: string) => void;
  /** Applies a loaded snapshot, or stops waiting for one when it is null. */
  finishProcessOutputLoad: (
    processId: string,
    snapshot: { header: string; chunks: ProcessOutputEntry[] } | null,
  ) => void;
  upsertProcessStatus: (status: ProcessStatusEntry) => void;
  clearProcessOutput: (processId: string) => void;
  setActiveProcess: (sessionId: string, processId: string) => void;
  /** Returns true when the update meaningfully changed git state (so callers
   *  can invalidate derived caches without repeating the deep comparison). */
  setGitStatus: (taskEnvironmentId: string, gitStatus: GitStatusEntry) => boolean;
  setGitStatusRefresh: (
    taskEnvironmentId: string,
    repositoryName: string | undefined,
    refresh: GitStatusRefreshState | null,
  ) => void;
  clearGitStatus: (sessionId: string) => void;
  /** Drops one repository scope after its root leaves the task. */
  clearGitRepositoryStatus: (
    sessionId: string,
    environmentId: string,
    repositoryName: string,
  ) => void;
  bumpWorkspaceFilesRefresh: (sessionId: string) => void;
  setWorkspaceRootFiles: (environmentId: string, files: WorkspaceRootFilesResponse) => void;
  setWorkspaceIgnoredFiles: (environmentId: string, listing: WorkspaceIgnoredListing) => void;
  /** Drops the pre-multi-repo (empty-repo-name) git-status entries so a
   *  freshly-multi-branch session doesn't surface a stale snapshot from the
   *  workspace tracker that was replaced on the backend during rescan. */
  clearLegacyGitStatusEntry: (sessionId: string) => void;
  /** Advances the environment's inventory generation once and marks scopes unknown. */
  invalidateGitStatusInventory: (sessionId: string) => void;
  /** Applies one validated aggregate scope set and retires obsolete refresh state. */
  reconcileGitStatusInventory: (
    environmentId: string,
    generation: number,
    scopes: readonly string[],
  ) => boolean;
  registerSessionEnvironment: (sessionId: string, environmentId: string) => void;
  setContextWindow: (sessionId: string, contextWindow: ContextWindowEntry) => void;
  clearContextWindow: (sessionId: string) => void;
  // Session commit actions
  setSessionCommits: (
    sessionId: string,
    commits: SessionCommit[],
    opts?: { allowEmpty?: boolean },
  ) => void;
  setSessionCommitsLoading: (sessionId: string, loading: boolean) => void;
  addSessionCommit: (sessionId: string, commit: SessionCommit) => void;
  clearSessionCommits: (sessionId: string) => void;
  // Signal a refetch without clearing the visible list — see
  // SessionCommitsState.refetchTrigger.
  bumpSessionCommitsRefetch: (sessionId: string) => void;
  /** Same stale-while-revalidate signal for events keyed by task environment. */
  bumpEnvironmentCommitsRefetch: (environmentId: string) => void;
  /** Bump only the affected repository's checkout generation. */
  bumpSessionGitCheckoutGeneration: (sessionId: string, repositoryName?: string) => void;
  // Available commands actions
  setAvailableCommands: (sessionId: string, commands: AvailableCommand[]) => void;
  clearAvailableCommands: (sessionId: string) => void;
  // Session mode actions
  setSessionMode: (
    sessionId: string,
    modeId: string,
    availableModes?: SessionModeEntry[],
    requestedModeId?: string,
    settingsPolicy?: "provider_restored" | "strict",
  ) => void;
  clearSessionMode: (sessionId: string) => void;
  // Agent capabilities actions
  setAgentCapabilities: (sessionId: string, caps: AgentCapabilitiesEntry) => void;
  // Session models actions
  setSessionModels: (
    sessionId: string,
    data: {
      currentModelId: string;
      models: SessionModelEntry[];
      configOptions: ConfigOptionEntry[];
      configOptionsSettled?: boolean;
      /** Provider-reported config values from the last settled snapshot. */
      confirmedConfigOptions?: Record<string, string>;
      confirmedConfigOptionsExecutionId?: string;
      pendingConfirmedConfigOptions?: {
        executionId: string;
        values: Record<string, string>;
      };
      configBaseline?: Record<string, string>;
      settingsPolicy?: "provider_restored";
      /** Set when the session started on the profile's fallback model
       *  because the configured start model was unavailable. */
      fallbackModel?: string;
      savedModelPreferenceId?: string;
    },
  ) => void;
  /** Hide a previous execution's provider configuration while startup identity settles. */
  invalidateConfirmedConfigOptions: (sessionId: string, executionId?: string) => void;
  setSessionMCPStatus: (sessionId: string, history: MCPAttachmentHistory) => void;
  // Prompt usage actions
  setPromptUsage: (sessionId: string, usage: PromptUsageEntry) => void;
  bumpSessionUsageInvalidation: (sessionId: string) => void;
  // Session todos actions
  setSessionTodos: (sessionId: string, entries: TodoEntry[]) => void;
  // User shells actions - ordinary rows are task/environment scoped; unmanaged
  // rows (fixed/script) remain environment scoped.
  setUserShells: (
    scope: UserShellScope,
    shells: UserShellInfo[],
    sharedGeneration?: number,
  ) => void;
  setUserShellsLoading: (scope: UserShellScope, loading: boolean) => void;
  /** Settles a failed read without granting creation authority. */
  setUserShellsFailed: (scope: UserShellScope) => void;
  addUserShell: (scope: UserShellScope, shell: UserShellInfo) => void;
  removeUserShell: (scope: UserShellScope, terminalId: string) => void;
  updateUserShell: (
    scope: UserShellScope,
    terminalId: string,
    // `terminalId` is the row key — patching it would silently break
    // future lookups while leaving the array index pointing at the old
    // entry. `Omit` removes it from the patch surface.
    patch: Partial<Omit<UserShellInfo, "terminalId">>,
  ) => void;
  setSessionPollMode: (sessionId: string, mode: SessionPollMode) => void;
  setEmbeddedVscodeSupport: (sessionId: string, supported: boolean) => void;
  beginWorkspaceRestoration: (
    taskId: string,
    sessionId: string,
    environmentId: string,
  ) => WorkspaceRestorationAttempt | null;
  completeWorkspaceRestoration: (attempt: WorkspaceRestorationAttempt) => boolean;
  failWorkspaceRestoration: (attempt: WorkspaceRestorationAttempt, details: string) => boolean;
  clearWorkspaceRestoration: (attempt: WorkspaceRestorationAttempt) => boolean;
  setLaunchWarning: (sessionId: string, entry: LaunchWarningEntry) => void;
  clearLaunchWarning: (sessionId: string) => void;
  beginBackgroundWorkRead: (sessionId: string) => number;
  setBackgroundWorkloads: (sessionId: string, workloads: WorkloadRunObservation[]) => void;
  setTurnProcessGroups: (sessionId: string, snapshot: TurnProcessGroupListResponse) => void;
  updateBackgroundWorkload: (sessionId: string, workload: WorkloadRunObservation) => void;
  appendBackgroundWorkloadOutput: (sessionId: string, chunk: WorkloadOutputChunk) => void;
  setActiveBackgroundWorkload: (sessionId: string, workId: string) => void;
  clearBackgroundWork: (sessionId: string) => void;
  setBackgroundWorkLoading: (sessionId: string, loading: boolean) => void;
  setSubagentRuns: (sessionId: string, runs: SubagentRun[]) => void;
  upsertSubagentRun: (sessionId: string, run: SubagentRun) => void;
  clearSubagentRuns: (sessionId: string) => void;
};

export type SessionRuntimeSlice = SessionRuntimeSliceState & SessionRuntimeSliceActions;
