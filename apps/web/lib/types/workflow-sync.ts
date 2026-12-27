/**
 * The repository host workflow sync fetches definitions from. The two built-ins
 * are fixed; a plugin can contribute additional providers through the sync
 * provider catalog, so the type also accepts arbitrary catalog ids.
 */
export type WorkflowSyncProvider = "github" | "gitlab" | (string & {});

/**
 * One selectable sync source provider from the sync provider catalog: the
 * built-ins plus the providers contributed by installed, active plugins.
 * `plugin_id` names the contributing plugin for catalog entries.
 */
export interface SyncProviderEntry {
  id: string;
  plugin_contributed: boolean;
  plugin_id?: string;
}

/**
 * Per-workspace workflow sync configuration: a repo + branch + directory
 * containing workflow export files (`.yml`/`.yaml`/`.json` in the
 * `kandev_workflow` format). The backend polls the directory on
 * `interval_seconds` cadence and syncs workflows; `last_*` fields report the
 * outcome of the most recent sync attempt (poller or forced).
 *
 * `provider` selects the source: `"github"` uses `repo_owner` + `repo_name`;
 * `"gitlab"` uses `project_path` (a namespace path, e.g. "group/project" or
 * "group/subgroup/project") and leaves `repo_owner`/`repo_name` empty; a
 * plugin-contributed provider uses `git_remote` and stores no credential.
 * GitLab sync always uses the workspace's own configured GitLab connection —
 * there is no host field here.
 */
export interface WorkflowSyncConfig {
  github_host?: string;
  workspace_id: string;
  provider: WorkflowSyncProvider;
  repo_owner: string;
  repo_name: string;
  project_path: string;
  /** Git remote of a plugin-contributed source; empty for the built-ins. */
  git_remote?: string;
  branch: string;
  path: string;
  interval_seconds: number;
  /** When false, the workspace only syncs via "Sync now". */
  poll_enabled: boolean;
  /** RFC3339 timestamp; absent until the first sync attempt. */
  last_synced_at?: string;
  last_ok: boolean;
  last_error?: string;
  last_warnings?: string[];
  /**
   * Structured identity for removal warnings. Each group is paired with the
   * matching `last_warnings` index; `tasks` is resolved live and is empty once
   * the retained workflow no longer has blockers. Legacy rows omit this field.
   */
  last_blocked_workflows?: WorkflowSyncBlockerGroup[];
  created_at: string;
  updated_at: string;
}

export interface WorkflowSyncBlockerTask {
  id: string;
  title: string;
}

export interface WorkflowSyncBlockerGroup {
  workflow_id: string;
  source_path: string;
  name: string;
  warning_index: number;
  tasks: WorkflowSyncBlockerTask[];
}

/**
 * Payload for creating or updating a workspace's workflow sync config.
 * `branch`, `path`, and `interval_seconds` fall back to server-side defaults
 * (`main`, `.kandev/workflows`, 300s / min 60s) when omitted. `provider`
 * omitted means `"github"`, matching pre-GitLab clients. GitHub requires
 * `repo_owner`/`repo_name`; GitLab requires `project_path` instead; a
 * plugin-contributed provider requires `git_remote`.
 */
export interface WorkflowSyncSetConfigRequest {
  github_host?: string;
  provider?: WorkflowSyncProvider;
  repo_owner?: string;
  repo_name?: string;
  project_path?: string;
  git_remote?: string;
  branch?: string;
  path?: string;
  interval_seconds?: number;
  /** Defaults to true server-side when omitted. */
  poll_enabled?: boolean;
}

/** Outcome of a single sync run (poller or forced). */
export interface WorkflowSyncResult {
  created: string[];
  updated: string[];
  deleted: string[];
  warnings: string[];
  unchanged: boolean;
}

/**
 * Response from a forced sync. A failed sync still responds 200 with `error`
 * set and `config.last_ok === false` — the request itself only rejects (404)
 * when no config exists for the workspace.
 */
export interface WorkflowSyncForceSyncResponse {
  config: WorkflowSyncConfig;
  result?: WorkflowSyncResult;
  error?: string;
}
