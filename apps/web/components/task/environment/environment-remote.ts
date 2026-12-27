import type { WebSocketClient } from "@/lib/ws/client";
import {
  requestTaskEnvironmentPreview,
  requestTaskEnvironmentPending,
} from "@/lib/ws/task-environment";
import type { TaskEnvironmentConflict, TaskEnvironmentSource } from "@/lib/types/task-environment";
import { UNAVAILABLE_PENDING, type PendingState } from "./environment-pending";

const pendingFlights = new WeakMap<WebSocketClient, Map<string, Promise<PendingState>>>();

export type RemoteEnvironment = {
  conflicts: TaskEnvironmentConflict[];
  sources: TaskEnvironmentSource[];
  conflictsUnavailable: boolean;
};

/** Reads conflict metadata for the active session without accessing workspace files. */
export async function loadRemoteEnvironment(
  client: WebSocketClient,
  sessionId: string,
): Promise<RemoteEnvironment> {
  try {
    return {
      ...(await requestTaskEnvironmentPreview(client, sessionId)),
      conflictsUnavailable: false,
    };
  } catch {
    return { conflicts: [], sources: [], conflictsUnavailable: true };
  }
}

/** Reads launch freshness metadata without returning any environment values. */
export async function loadEnvironmentPending(
  client: WebSocketClient,
  sessionId: string,
): Promise<PendingState> {
  let sessions = pendingFlights.get(client);
  if (!sessions) {
    sessions = new Map();
    pendingFlights.set(client, sessions);
  }
  const existing = sessions.get(sessionId);
  if (existing) return existing;

  const flight = requestTaskEnvironmentPending(client, sessionId)
    .then((pending) => ({
      status: "ready" as const,
      ...pending,
      identity: "",
      lastKnownPending: false,
    }))
    .catch(() => UNAVAILABLE_PENDING)
    .finally(() => {
      if (sessions?.get(sessionId) === flight) sessions.delete(sessionId);
    });
  sessions.set(sessionId, flight);
  return flight;
}
