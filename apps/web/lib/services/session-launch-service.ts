import { getWebSocketClient } from "@/lib/ws/connection";
import type { TaskPriority } from "@/lib/types/http";
import { t } from "@/lib/i18n";

const DEFAULT_SESSION_LAUNCH_TIMEOUT_MS = 60_000;

export type SessionIntent =
  | "prepare"
  | "start"
  | "start_created"
  | "resume"
  | "workflow_step"
  | "restore_workspace";

export type LaunchActivationSource = "user_action" | "session_open" | "session_focus";

export type MessageAttachment = {
  type: "image" | "audio" | "resource";
  data?: string;
  attachment_id?: string;
  mime_type: string;
  name?: string;
  size_bytes?: number;
  delivery_mode?: "prompt" | "path";
  comment_id?: string;
};

export type LaunchSessionRequest = {
  task_id: string;
  intent?: SessionIntent;
  session_id?: string;
  agent_profile_id?: string;
  profile_explicit?: boolean;
  executor_id?: string;
  executor_profile_id?: string;
  prompt?: string;
  plan_mode?: boolean;
  workflow_step_id?: string;
  priority?: TaskPriority;
  launch_workspace?: boolean;
  skip_message_record?: boolean;
  auto_start?: boolean;
  attachments?: MessageAttachment[];
  activation_source?: LaunchActivationSource;
  startup_open_intent?: string;
  mcp_server_ids?: string[];
  /** For `start`: respond once the session is accepted, before it is prepared. */
  return_on_accept?: boolean;
  ad_hoc?: boolean;
};

export type LaunchSessionResponse = {
  success: boolean;
  task_id: string;
  session_id?: string;
  agent_execution_id?: string;
  agent_profile_id?: string;
  state: string;
  worktree_path?: string;
  worktree_branch?: string;
  error?: string;
  activation_disposition?: "queued" | "suppressed" | "restoring";
  activation_reason?: string;
};

export async function launchSession(
  request: LaunchSessionRequest,
  timeout?: number,
): Promise<LaunchSessionResponse> {
  const client = getWebSocketClient();
  if (!client) throw new Error("WebSocket client not available");
  const effectiveTimeout = timeout ?? DEFAULT_SESSION_LAUNCH_TIMEOUT_MS;
  const response = await client.request<LaunchSessionResponse>(
    "session.launch",
    request,
    effectiveTimeout,
  );
  if (
    request.intent === "restore_workspace" &&
    response.success &&
    response.activation_disposition !== "queued" &&
    response.activation_disposition !== "suppressed" &&
    !response.agent_execution_id?.trim()
  ) {
    throw new Error(t("task:failedToRestoreWorkspace"));
  }
  return response;
}

export type ForkConversationResponse = {
  task_id: string;
  session_id: string;
  state: string;
};

export async function forkConversation(request: {
  task_id: string;
  session_id: string;
  turn_id: string;
  request_id: string;
}): Promise<ForkConversationResponse> {
  const client = getWebSocketClient();
  if (!client) throw new Error("WebSocket client not available");
  return client.request<ForkConversationResponse>("session.fork", request, 60_000);
}

export type EnsureSessionResponse = {
  success: boolean;
  task_id: string;
  session_id?: string;
  state: string;
  agent_profile_id?: string;
  source:
    | "existing_primary"
    | "existing_newest"
    | "created_prepare"
    | "created_start"
    | "skipped_terminal_pr"
    | "awaiting_manual_start"
    | "queued"
    | "existing_queued";
  newly_created: boolean;
  workspace_path?: string;
  activation_disposition?: "queued" | "suppressed" | "restoring";
  activation_reason?: string;
};

/**
 * Server-authoritative idempotent ensure: returns the task's existing primary
 * (or newest) session, otherwise creates one with the agent profile resolved
 * server-side from task metadata, workflow step, workflow, or workspace
 * default. Safe for preview mode — the backend chooses prepare vs start based
 * on the workflow step's auto_start_agent action.
 */
export async function ensureTaskSession(
  taskId: string,
  opts?: {
    ensureExecution?: boolean;
    autoStart?: boolean;
    activationSource?: LaunchActivationSource;
    timeout?: number;
  },
): Promise<EnsureSessionResponse> {
  const client = getWebSocketClient();
  if (!client) throw new Error("WebSocket client not available");
  return client.request<EnsureSessionResponse>(
    "session.ensure",
    {
      task_id: taskId,
      ensure_execution: opts?.ensureExecution,
      ...(opts?.autoStart !== undefined ? { auto_start: opts.autoStart } : {}),
      ...(opts?.activationSource !== undefined ? { activation_source: opts.activationSource } : {}),
    },
    opts?.timeout ?? DEFAULT_SESSION_LAUNCH_TIMEOUT_MS,
  );
}
