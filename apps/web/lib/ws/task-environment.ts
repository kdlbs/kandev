import type { WebSocketClient } from "./client";
import { WebSocketRequestError } from "./request-error";
import {
  type EnvironmentReloadOutcome,
  type RepositoryBindingDraft,
  type TaskEnvironmentConflict,
  type TaskEnvironmentPending,
  type TaskEnvironmentPreview,
} from "@/lib/types/task-environment";

/** Environment keys the session's next launch or reset would reject. */
export async function requestTaskEnvironmentConflicts(
  client: WebSocketClient,
  sessionId: string,
  draft?: RepositoryBindingDraft,
): Promise<TaskEnvironmentConflict[]> {
  const preview = await requestTaskEnvironmentPreview(client, sessionId, draft);
  return preview.conflicts;
}

/** Reads conflict and source selection metadata for the active session. */
export async function requestTaskEnvironmentPreview(
  client: WebSocketClient,
  sessionId: string,
  draft?: RepositoryBindingDraft,
): Promise<TaskEnvironmentPreview> {
  const response = await client.request<{
    conflicts?: TaskEnvironmentConflict[] | null;
    sources?: TaskEnvironmentPreview["sources"] | null;
  }>("task.environment.conflicts", { session_id: sessionId, ...(draft ? { draft } : {}) });
  return { conflicts: response.conflicts ?? [], sources: response.sources ?? [] };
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
  const reload = response?.reload;
  return {
    environment: response?.environment !== false,
    recorded: Boolean(response?.recorded),
    keys: response?.keys ?? [],
    ...(response?.environment_removed === true ? { environment_removed: true } : {}),
    ...(response?.revision ? { revision: response.revision } : {}),
    ...(response?.kept === true ? { kept: true } : {}),
    ...(reload
      ? { reload: { available: reload.available === true, reason: reload.reason || undefined } }
      : {}),
  };
}

/** Keeps the old values for a settings revision, or brings the warning back. */
export async function requestTaskEnvironmentKeep(
  client: WebSocketClient,
  sessionId: string,
  revision: string,
  keep: boolean,
): Promise<boolean> {
  const response = await client.request<{ kept?: boolean } | null>("task.environment.keep", {
    session_id: sessionId,
    revision,
    keep,
  });
  return response?.kept === true;
}

/** A reload restarts the agent, so the response can take as long as a launch. */
const RELOAD_TIMEOUT_MS = 180_000;

/**
 * Reloads the session's agent in place with the current environment. A refused
 * or failed reload resolves as `failed` with its code; a transport failure
 * rejects, and the caller relies on the freshness refresh to settle.
 */
export async function requestEnvironmentReload(
  client: WebSocketClient,
  sessionId: string,
  executionId: string,
): Promise<EnvironmentReloadOutcome> {
  try {
    await client.request(
      "session.reload_environment",
      { session_id: sessionId, agent_execution_id: executionId },
      RELOAD_TIMEOUT_MS,
    );
    return { state: "succeeded", executionId };
  } catch (error) {
    const code = error instanceof WebSocketRequestError ? error.details?.code : undefined;
    if (typeof code !== "string") throw error;
    const key = error instanceof WebSocketRequestError ? error.details?.key : undefined;
    return { state: "failed", executionId, code, ...(typeof key === "string" ? { key } : {}) };
  }
}
