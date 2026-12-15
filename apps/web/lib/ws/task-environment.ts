import type { WebSocketClient } from "./client";
import {
  ENV_FILE_ERROR_CODES,
  type EnvFile,
  type EnvFileEditRequest,
  type EnvFileEditResult,
  type EnvFileErrorCode,
  type EnvFileListing,
  type RepositoryBindingDraft,
  type TaskEnvironmentConflict,
  type TaskEnvironmentPending,
} from "@/lib/types/task-environment";

/** Environment keys the session's next launch or reset would reject. */
export async function requestTaskEnvironmentConflicts(
  client: WebSocketClient,
  sessionId: string,
  draft?: RepositoryBindingDraft,
): Promise<TaskEnvironmentConflict[]> {
  const response = await client.request<{ conflicts?: TaskEnvironmentConflict[] | null }>(
    "task.environment.conflicts",
    { session_id: sessionId, ...(draft ? { draft } : {}) },
  );
  return response.conflicts ?? [];
}

/** Keys whose definition changed since the session launched. */
export async function requestTaskEnvironmentPending(
  client: WebSocketClient,
  sessionId: string,
): Promise<TaskEnvironmentPending> {
  const response = await client.request<Partial<TaskEnvironmentPending> | null>(
    "task.environment.pending",
    { session_id: sessionId },
  );
  return {
    environment: response?.environment !== false,
    recorded: Boolean(response?.recorded),
    keys: response?.keys ?? [],
  };
}

/** Env files discovered in every repository of the session workspace. */
export async function listEnvFiles(
  client: WebSocketClient,
  sessionId: string,
): Promise<EnvFileListing> {
  const response = await client.request<Partial<EnvFileListing> | null>(
    "workspace.env_files.list",
    { session_id: sessionId },
  );
  return { truncated: Boolean(response?.truncated), files: response?.files ?? [] };
}

/** Applies edits to one env file when its content still matches the listed hash. */
export async function editEnvFile(
  client: WebSocketClient,
  sessionId: string,
  request: EnvFileEditRequest,
): Promise<EnvFileEditResult> {
  const response = await client.request<{ file?: EnvFile; code?: string }>(
    "workspace.env_files.edit",
    { session_id: sessionId, ...request },
  );
  if (response.file) return { ok: true, file: response.file };
  return { ok: false, code: toEnvFileErrorCode(response.code) };
}

function toEnvFileErrorCode(code: string | undefined): EnvFileErrorCode {
  return (ENV_FILE_ERROR_CODES as readonly string[]).includes(code ?? "")
    ? (code as EnvFileErrorCode)
    : "unavailable";
}
