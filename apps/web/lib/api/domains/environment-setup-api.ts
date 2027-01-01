import { fetchJson, type ApiRequestOptions } from "../client";

export type EnvironmentSetupRepository = {
  repository_id: string;
  base_branch?: string;
  script: string;
  check_command?: string;
};

export type EnvironmentSetupRequiredSecret = {
  key: string;
  purpose: string;
};

export type EnvironmentSetupSecretBinding = {
  key: string;
  secret_id: string;
};

export type EnvironmentSetupRevisionStatus =
  | "proposed"
  | "checking"
  | "failed"
  | "active"
  | "superseded"
  | "discarded";

export type EnvironmentSetupRevisionRepository = {
  repository_id: string;
  repository_name?: string;
  base_branch?: string;
  script?: string;
  check_command?: string;
  removed?: boolean;
};

export type EnvironmentSetupRequiredSecretView = {
  key: string;
  purpose: string;
  configured: boolean;
};

export type EnvironmentSetupRevision = {
  id: string;
  executor_profile_id: string;
  run_id?: string;
  source_task_id?: string;
  prepare_script?: string;
  base_prepare_script?: string;
  prepare_script_changed?: boolean;
  source: "agent" | "manual";
  status: EnvironmentSetupRevisionStatus;
  shared_script: string;
  repositories: EnvironmentSetupRevisionRepository[];
  hidden_repository_count?: number;
  required_secrets: EnvironmentSetupRequiredSecretView[];
  secret_bindings: EnvironmentSetupSecretBinding[];
  summary: string;
  digest: string;
  approved_by?: string;
  approved_at?: string;
  created_at: string;
  updated_at: string;
};

export type EnvironmentSetupRun = {
  id: string;
  executor_profile_id: string;
  workspace_id: string;
  task_id: string;
  session_id: string;
  agent_profile_ids: string[];
  extra_instructions?: string;
  status: "starting" | "active" | "failed" | "finished" | "cancelled";
  created_by?: string;
  error_message?: string;
  cleanup_error?: string;
  created_at: string;
  updated_at: string;
};

export type EnvironmentSetupTask = {
  task_id: string;
  executor_profile_id: string;
  title: string;
  stage: "agent" | "review" | "check";
  check_failed?: boolean;
};

export type EnvironmentSetupCheckStepStatus =
  | "pending"
  | "running"
  | "passed"
  | "failed"
  | "skipped";

export type EnvironmentSetupCheckStep = {
  name: string;
  kind: string;
  repository_id?: string;
  command?: string;
  status: EnvironmentSetupCheckStepStatus;
  exit_code?: number;
  output?: string;
  error?: string;
  duration_ms?: number;
};

export type EnvironmentSetupCheckStatus =
  | "running"
  | "passed"
  | "failed"
  | "cancelled"
  | "interrupted";

export type EnvironmentSetupCheck = {
  id: string;
  executor_profile_id: string;
  revision_id?: string;
  kind: "candidate" | "verify" | "agents";
  status: EnvironmentSetupCheckStatus;
  task_id?: string;
  agent_profile_ids?: string[];
  steps: EnvironmentSetupCheckStep[];
  cleanup_error?: string;
  error_message?: string;
  created_at: string;
  updated_at: string;
  started_at?: string;
  finished_at?: string;
};

export type EnvironmentSetupAgentLevel = "passed" | "failed" | "not_run";

export type EnvironmentSetupAgentResult = {
  executor_profile_id: string;
  agent_profile_id: string;
  installed: EnvironmentSetupAgentLevel;
  signed_in: EnvironmentSetupAgentLevel;
  prompted: EnvironmentSetupAgentLevel;
  unsupported: boolean;
  message?: string;
  config_fingerprint: string;
  checked_at: string;
};

export type EnvironmentSetupSnapshot = {
  eligible: boolean;
  executor_profile_id: string;
  active_revision?: EnvironmentSetupRevision;
  open_revision?: EnvironmentSetupRevision;
  active_run?: EnvironmentSetupRun;
  latest_run?: EnvironmentSetupRun;
  latest_check?: EnvironmentSetupCheck;
  agent_results: EnvironmentSetupAgentResult[];
  history_count: number;
};

export type EnvironmentSetupRevisionInput = {
  shared_script: string;
  repositories: EnvironmentSetupRepository[];
  required_secrets: EnvironmentSetupRequiredSecret[];
  summary?: string;
  source_revision_id?: string;
};

export type StartEnvironmentSetupRunRequest = {
  workspace_id?: string;
  repositories: Array<{ repository_id: string; base_branch: string }>;
  agent_profile_id: string;
  agent_profile_ids?: string[];
  extra_instructions?: string;
  replace?: boolean;
};

export type EnvironmentSetupReadinessState =
  | "missing_credentials"
  | "failed"
  | "changed"
  | "stale"
  | "untested"
  | "ready";

export type EnvironmentSetupAgentReadiness = {
  agent_profile_id: string;
  agent_name?: string;
  state: EnvironmentSetupReadinessState;
  blocked: boolean;
  warn: boolean;
  step_ids?: string[];
  step_names?: string[];
  source_agent_profile_ids?: string[];
  checked_at?: string;
};

export type EnvironmentSetupReadinessResponse = {
  agents: EnvironmentSetupAgentReadiness[];
  blocked: boolean;
};

export type EnvironmentSetupReadinessRequest = {
  workspace_id: string;
  workflow_id: string;
  agent_profile_id: string;
  workflow_agent_overrides?: Record<string, string>;
  executor_profile_id?: string;
  executor_id?: string;
};

const profileBasePath = (profileId: string) =>
  `/api/v1/executor-profiles/${encodeURIComponent(profileId)}`;

const basePath = (profileId: string) => `${profileBasePath(profileId)}/environment-setup`;

export function getEnvironmentSetup(
  profileId: string,
  options?: ApiRequestOptions,
): Promise<EnvironmentSetupSnapshot> {
  return fetchJson<EnvironmentSetupSnapshot>(basePath(profileId), {
    ...options,
    cache: "no-store",
  });
}

export function listEnvironmentSetupRevisions(
  profileId: string,
  options?: ApiRequestOptions,
): Promise<{ revisions: EnvironmentSetupRevision[] }> {
  return fetchJson<{ revisions: EnvironmentSetupRevision[] }>(`${basePath(profileId)}/revisions`, {
    ...options,
    cache: "no-store",
  });
}

export function createEnvironmentSetupRevision(
  profileId: string,
  input: EnvironmentSetupRevisionInput,
  options?: ApiRequestOptions,
): Promise<EnvironmentSetupRevision> {
  return fetchJson<EnvironmentSetupRevision>(`${basePath(profileId)}/revisions`, {
    ...options,
    init: { method: "POST", body: JSON.stringify(input), ...options?.init },
  });
}

export function startEnvironmentSetupRun(
  profileId: string,
  input: StartEnvironmentSetupRunRequest,
  options?: ApiRequestOptions,
): Promise<EnvironmentSetupRun> {
  return fetchJson<EnvironmentSetupRun>(`${basePath(profileId)}/runs`, {
    ...options,
    init: { method: "POST", body: JSON.stringify(input), ...options?.init },
  });
}

export function cancelEnvironmentSetupRun(
  profileId: string,
  runId: string,
  options?: ApiRequestOptions,
): Promise<{ cancelled: boolean }> {
  return fetchJson<{ cancelled: boolean }>(
    `${basePath(profileId)}/runs/${encodeURIComponent(runId)}/cancel`,
    { ...options, init: { method: "POST", body: "{}", ...options?.init } },
  );
}

export function retryEnvironmentSetupRunCleanup(
  profileId: string,
  runId: string,
  options?: ApiRequestOptions,
): Promise<EnvironmentSetupRun> {
  return fetchJson<EnvironmentSetupRun>(
    `${basePath(profileId)}/runs/${encodeURIComponent(runId)}/retry-cleanup`,
    { ...options, init: { method: "POST", body: "{}", ...options?.init } },
  );
}

export function approveEnvironmentSetupRevision(
  profileId: string,
  revisionId: string,
  payload: { digest: string; secret_bindings: EnvironmentSetupSecretBinding[] },
  options?: ApiRequestOptions,
): Promise<{ check: EnvironmentSetupCheck }> {
  return fetchJson<{ check: EnvironmentSetupCheck }>(
    `${basePath(profileId)}/revisions/${encodeURIComponent(revisionId)}/approve`,
    {
      ...options,
      init: { method: "POST", body: JSON.stringify(payload), ...options?.init },
    },
  );
}

export function requestEnvironmentSetupChanges(
  profileId: string,
  revisionId: string,
  message: string,
  options?: ApiRequestOptions,
): Promise<{ ok: boolean }> {
  return fetchJson<{ ok: boolean }>(
    `${basePath(profileId)}/revisions/${encodeURIComponent(revisionId)}/request-changes`,
    {
      ...options,
      init: { method: "POST", body: JSON.stringify({ message }), ...options?.init },
    },
  );
}

export function removeEnvironmentSetup(
  profileId: string,
  options?: ApiRequestOptions,
): Promise<EnvironmentSetupSnapshot> {
  return fetchJson<EnvironmentSetupSnapshot>(basePath(profileId), {
    ...options,
    init: { method: "DELETE", ...options?.init },
  });
}

export function startEnvironmentSetupCheck(
  profileId: string,
  input: { kind: "verify" | "agents"; agent_profile_ids?: string[] },
  options?: ApiRequestOptions,
): Promise<EnvironmentSetupCheck> {
  return fetchJson<EnvironmentSetupCheck>(`${basePath(profileId)}/checks`, {
    ...options,
    init: { method: "POST", body: JSON.stringify(input), ...options?.init },
  });
}

export function cancelEnvironmentSetupCheck(
  profileId: string,
  checkId: string,
  options?: ApiRequestOptions,
): Promise<EnvironmentSetupCheck> {
  return fetchJson<EnvironmentSetupCheck>(
    `${basePath(profileId)}/checks/${encodeURIComponent(checkId)}/cancel`,
    { ...options, init: { method: "POST", body: "{}", ...options?.init } },
  );
}

export function retryEnvironmentSetupCleanup(
  profileId: string,
  checkId: string,
  options?: ApiRequestOptions,
): Promise<EnvironmentSetupCheck> {
  return fetchJson<EnvironmentSetupCheck>(
    `${basePath(profileId)}/checks/${encodeURIComponent(checkId)}/retry-cleanup`,
    { ...options, init: { method: "POST", body: "{}", ...options?.init } },
  );
}

export function evaluateEnvironmentSetupReadiness(
  profileId: string,
  input: EnvironmentSetupReadinessRequest,
  options?: ApiRequestOptions,
): Promise<EnvironmentSetupReadinessResponse> {
  return fetchJson<EnvironmentSetupReadinessResponse>(
    `${profileBasePath(profileId)}/agent-readiness`,
    {
      ...options,
      init: { method: "POST", body: JSON.stringify(input), ...options?.init },
    },
  );
}

/** Active setup tasks of a workspace that the caller can read. */
export function listEnvironmentSetupTasks(
  workspaceId: string,
  options?: ApiRequestOptions,
): Promise<{ tasks: EnvironmentSetupTask[] }> {
  return fetchJson<{ tasks: EnvironmentSetupTask[] }>(
    `/api/v1/workspaces/${encodeURIComponent(workspaceId)}/environment-setup-tasks`,
    options,
  );
}
