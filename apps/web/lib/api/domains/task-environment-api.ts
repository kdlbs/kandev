import { fetchJson, type ApiRequestOptions } from "../client";
import type { SystemMetricsSource } from "@/lib/types/system";

export type TaskEnvironment = {
  id: string;
  task_id: string;
  repository_id: string;
  executor_type: string;
  executor_id: string;
  executor_profile_id: string;
  agent_execution_id: string;
  control_port: number;
  status: string;
  worktree_id?: string;
  worktree_path?: string;
  worktree_branch?: string;
  workspace_path?: string;
  container_id?: string;
  sandbox_id?: string;
  created_at: string;
  updated_at?: string;
};

export type ResetTaskEnvironmentPayload = {
  push_branch?: boolean;
};

export type ContainerLiveStatus = {
  container_id: string;
  /** running, exited, paused, restarting, removing, dead, created, missing */
  state: string;
  /** Human-readable status, e.g. "Up 5 minutes". */
  status: string;
  started_at?: string;
  finished_at?: string;
  exit_code?: number;
  health?: string;
  missing?: boolean;
};

export type SSHLiveStatus = {
  host?: string;
  port?: number;
  user?: string;
  remote_task_dir?: string;
  remote_agentctl_pid?: number;
  remote_agentctl_port?: number;
  local_forward_port?: number;
  fingerprint?: string;
};

export type PluginExecutorLiveStatus = {
  state: string;
  retention: string;
  expires_at?: string;
  deadline_passed: boolean;
  reason?: string;
};

export type RemoteExecutionMetricsSnapshot = {
  task_id: string;
  session_id: string;
  agent_execution_id: string;
  timestamp: string;
  interval_seconds: number;
  source: SystemMetricsSource;
};

export type TaskEnvironmentLiveResponse = {
  environment: TaskEnvironment;
  container?: ContainerLiveStatus;
  ssh?: SSHLiveStatus;
  plugin_executor?: PluginExecutorLiveStatus;
  remote_metrics?: RemoteExecutionMetricsSnapshot;
};

export async function fetchTaskEnvironment(taskId: string, options?: ApiRequestOptions) {
  return fetchJson<TaskEnvironment>(`/api/v1/tasks/${taskId}/environment`, options);
}

export async function fetchTaskEnvironmentLive(
  taskId: string,
  sessionId?: string | null,
  options?: ApiRequestOptions,
) {
  const query = sessionId ? `?session_id=${encodeURIComponent(sessionId)}` : "";
  return fetchJson<TaskEnvironmentLiveResponse>(
    `/api/v1/tasks/${taskId}/environment/live${query}`,
    options,
  );
}

export async function resetTaskEnvironment(
  taskId: string,
  payload: ResetTaskEnvironmentPayload,
  options?: ApiRequestOptions,
) {
  return fetchJson<{ success: boolean }>(`/api/v1/tasks/${taskId}/environment/reset`, {
    ...options,
    init: {
      method: "POST",
      body: JSON.stringify(payload),
      ...(options?.init ?? {}),
    },
  });
}
