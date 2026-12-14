import type { WebSocketClient } from "@/lib/ws/client";
import { listEnvFiles, requestTaskEnvironmentConflicts } from "@/lib/ws/task-environment";
import type { EnvFile, TaskEnvironmentConflict } from "@/lib/types/task-environment";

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
