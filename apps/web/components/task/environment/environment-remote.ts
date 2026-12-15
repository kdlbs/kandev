import type { WebSocketClient } from "@/lib/ws/client";
import {
  listEnvFiles,
  requestTaskEnvironmentConflicts,
  requestTaskEnvironmentPending,
} from "@/lib/ws/task-environment";
import type { EnvFile, TaskEnvironmentConflict } from "@/lib/types/task-environment";
import { UNAVAILABLE_PENDING, type PendingState } from "./environment-pending";

export type EnvFilesState = {
  status: "loading" | "ready" | "unavailable";
  truncated: boolean;
  files: EnvFile[];
};

export type RemoteEnvironment = {
  envFiles: EnvFilesState;
  conflicts: TaskEnvironmentConflict[];
  conflictsUnavailable: boolean;
};

export const LOADING_ENV_FILES: EnvFilesState = { status: "loading", truncated: false, files: [] };

/** Session-scoped sources read through agentctl and the conflict check. */
export async function loadRemoteEnvironment(
  client: WebSocketClient,
  sessionId: string,
): Promise<RemoteEnvironment> {
  const [files, conflicts] = await Promise.allSettled([
    listEnvFiles(client, sessionId),
    requestTaskEnvironmentConflicts(client, sessionId),
  ]);
  return {
    envFiles:
      files.status === "fulfilled"
        ? { status: "ready", ...files.value }
        : { status: "unavailable", truncated: false, files: [] },
    conflicts: conflicts.status === "fulfilled" ? conflicts.value : [],
    conflictsUnavailable: conflicts.status === "rejected",
  };
}

/** The reset-needed check; a failure leaves rows unmarked and uses the fallback notice. */
export async function loadEnvironmentPending(
  client: WebSocketClient,
  sessionId: string,
): Promise<PendingState> {
  try {
    return { status: "ready", ...(await requestTaskEnvironmentPending(client, sessionId)) };
  } catch {
    return UNAVAILABLE_PENDING;
  }
}
