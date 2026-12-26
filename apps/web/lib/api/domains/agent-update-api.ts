import { fetchJson, type ApiRequestOptions } from "../client";

export type AgentUpdateJobStatus =
  | "queued"
  | "resolving"
  | "updating"
  | "probing"
  | "saving"
  | "refreshing"
  | "succeeded"
  | "failed";

export type AgentUpdateOperation =
  | "update"
  | "rollback"
  | "repair"
  | "up_to_date"
  | "use_default"
  | "migrate";
export type AgentUpdateMode = "pinned" | "self_update";

export type AgentUpdateCheckState = "update_available" | "up_to_date" | "unknown";

/** Present when status comes from the agent's own update check. */
export type AgentUpdateCheckSource = "native";

/** Closed backend set explaining an unknown native check. */
export type AgentUpdateCheckReason =
  | "check_failed"
  | "unsupported"
  | "unrecognized_output"
  | "timeout"
  | "output_limit"
  | "not_installed"
  | "runtime_mismatch"
  | "cancelled"
  | "unavailable";

export type AgentUpdateVersion = {
  version: string;
  latest: boolean;
};

export type AgentUpdateJob = {
  update_mode?: AgentUpdateMode;
  runtime_id?: string;
  job_id: string;
  automatic?: boolean;
  previous_version?: string;
  agent_name: string;
  status: AgentUpdateJobStatus;
  operation?: AgentUpdateOperation | "";
  current_version?: string;
  default_version?: string;
  active_version?: string;
  effective_version?: string;
  target_version?: string;
  target_family?: "v1" | "v2";
  runtime_revision?: number;
  migration?: boolean;
  output?: string;
  error?: string;
  refresh_error?: string;
  started_at: string;
  finished_at?: string;
};

export type AgentRuntimeReview = {
  runtime_id: string;
  package: string;
  current_version?: string;
  effective_version?: string;
  active_version?: string;
  family?: string;
  source?: string;
  runtime_revision?: number;
};

export type AgentUpdatePreview = {
  update_mode: AgentUpdateMode;
  managed_fallback?: boolean;
  agent_name: string;
  package: string;
  current_version?: string;
  default_version?: string;
  active_version?: string;
  effective_version?: string;
  target_version: string;
  family?: "v1" | "v2";
  source?: "managed" | "native";
  target_family?: "v1" | "v2";
  runtime_revision?: number;
  migration_available?: boolean;
  stable_latest_version?: string;
  check_source?: AgentUpdateCheckSource;
  check_state?: AgentUpdateCheckState;
  latest_version?: string;
  update_channel?: string;
  check_reason?: AgentUpdateCheckReason;
  operation?: AgentUpdateOperation;
  available_versions?: AgentUpdateVersion[];
  command: string[];
  command_string: string;
  copilot_plugin_compatibility?: CopilotPluginCompatibility;
  /** Server-issued evidence required for guarded bulk admission. */
  reviewed_runtime?: AgentRuntimeReview;
};

export type CopilotPluginCompatibilityState = "not_checked" | "compatible" | "incompatible";

export type CopilotPluginCompatibility = {
  runtime_version: string;
  /** Missing state is treated as unchecked for older servers. */
  state?: CopilotPluginCompatibilityState;
  /** Null means the saved-profile impact could not be read. */
  selected_profile_count: number | null;
};

export async function previewAgentUpdate(
  agentName: string,
  targetVersion?: string,
  options?: ApiRequestOptions,
): Promise<AgentUpdatePreview> {
  const query = targetVersion ? `?${new URLSearchParams({ target_version: targetVersion })}` : "";
  return fetchJson<AgentUpdatePreview>(
    `/api/v1/agent-update/${encodeURIComponent(agentName)}/preview${query}`,
    options,
  );
}

export async function previewAgentUpdateToFamily(
  agentName: string,
  family: "v2",
  targetVersion?: string,
  options?: ApiRequestOptions,
): Promise<AgentUpdatePreview> {
  const params = new URLSearchParams({ target_family: family });
  if (targetVersion) params.set("target_version", targetVersion);
  return fetchJson<AgentUpdatePreview>(
    `/api/v1/agent-update/${encodeURIComponent(agentName)}/preview?${params}`,
    options,
  );
}

export async function previewAgentUpdateUseDefault(
  agentName: string,
  options?: ApiRequestOptions,
): Promise<AgentUpdatePreview> {
  return fetchJson<AgentUpdatePreview>(
    `/api/v1/agent-update/${encodeURIComponent(agentName)}/preview?use_default=true`,
    options,
  );
}

type AgentUpdateRequest =
  | { update_mode: "pinned"; target_version: string; reviewed_runtime?: AgentRuntimeReview }
  | { update_mode: "self_update" };

export async function updateAgent(
  agentName: string,
  request: AgentUpdateRequest,
  options?: ApiRequestOptions,
): Promise<AgentUpdateJob> {
  return fetchJson<AgentUpdateJob>(`/api/v1/agent-update/${encodeURIComponent(agentName)}`, {
    ...options,
    init: {
      method: "POST",
      body: JSON.stringify(
        request.update_mode === "self_update"
          ? {}
          : {
              target_version: request.target_version,
              ...(request.reviewed_runtime ? { reviewed_runtime: request.reviewed_runtime } : {}),
            },
      ),
      ...(options?.init ?? {}),
    },
  });
}

export async function updateAgentToFamily(
  agentName: string,
  targetVersion: string,
  family: "v2",
  expectedRuntimeRevision: number,
  options?: ApiRequestOptions,
): Promise<AgentUpdateJob> {
  return fetchJson<AgentUpdateJob>(`/api/v1/agent-update/${encodeURIComponent(agentName)}`, {
    ...options,
    init: {
      method: "POST",
      body: JSON.stringify({
        target_version: targetVersion,
        target_family: family,
        expected_runtime_revision: expectedRuntimeRevision,
      }),
      ...(options?.init ?? {}),
    },
  });
}

export async function updateAgentUseDefault(
  agentName: string,
  options?: ApiRequestOptions,
): Promise<AgentUpdateJob> {
  return fetchJson<AgentUpdateJob>(`/api/v1/agent-update/${encodeURIComponent(agentName)}`, {
    ...options,
    init: {
      method: "POST",
      body: JSON.stringify({ use_default: true }),
      ...(options?.init ?? {}),
    },
  });
}

export type AgentRuntimeOutcome = {
  id: string;
  status: "running" | "succeeded" | "failed" | "interrupted";
  previous_version: string;
  target_version: string;
  finished_at: string;
};

export type AgentUpdateStatus = {
  update_mode?: AgentUpdateMode;
  managed_fallback?: boolean;
  display_name: string;
  runtime_id: string;
  owner: "kandev" | "external" | "none";
  mechanism: string;
  management: "managed" | "manual" | "unsupported";
  source?: string;
  guidance_url?: string;
  current_version?: string;
  available: boolean;
  enabled: boolean;
  auto_update_supported: boolean;
  auto_update: boolean;
  last_outcome?: AgentRuntimeOutcome;
  agent_name: string;
  package: string;
  default_version: string;
  active_version?: string;
  effective_version: string;
  latest_version?: string;
  checked_at?: string;
  check_state: AgentUpdateCheckState;
  check_source?: AgentUpdateCheckSource;
  update_channel?: string;
  check_reason?: AgentUpdateCheckReason;
  family?: "v1" | "v2";
  runtime_source?: "managed" | "native";
  runtime_revision?: number;
  migration_available?: boolean;
};

export async function listAgentUpdateStatuses(
  options?: ApiRequestOptions,
): Promise<{ statuses: AgentUpdateStatus[] }> {
  return fetchJson<{ statuses: AgentUpdateStatus[] }>("/api/v1/agent-update/status", options);
}

export async function listAgentUpdateJobs(
  options?: ApiRequestOptions,
): Promise<{ jobs: AgentUpdateJob[] }> {
  return fetchJson<{ jobs: AgentUpdateJob[] }>("/api/v1/agent-update/jobs", options);
}

/** Drops the cached Grok native update check and returns fresh statuses. */
export async function retryGrokUpdateCheck(
  options?: ApiRequestOptions,
): Promise<{ statuses: AgentUpdateStatus[] }> {
  return fetchJson<{ statuses: AgentUpdateStatus[] }>("/api/v1/agent-update/grok-acp/retry", {
    ...options,
    init: { method: "POST", ...(options?.init ?? {}) },
  });
}

export async function getAgentUpdateJob(
  jobId: string,
  options?: ApiRequestOptions,
): Promise<AgentUpdateJob> {
  return fetchJson<AgentUpdateJob>(`/api/v1/agent-update/jobs/${jobId}`, options);
}

export async function setAgentAutomaticUpdates(agentName: string, enabled: boolean): Promise<void> {
  await fetchJson(`/api/v1/agent-update/${encodeURIComponent(agentName)}/automatic`, {
    init: { method: "PATCH", body: JSON.stringify({ enabled }) },
  });
}
