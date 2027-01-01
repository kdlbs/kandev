import type { AppState } from "@/lib/state/store";
import type { PRDiffFile } from "@/lib/types/github";
import { getBackendConfig } from "@/lib/config";
import type { WebSocketClient } from "./client";

export type PRFilesFlightRequest = {
  workspaceId: string;
  expectedHost?: string;
  owner: string;
  repo: string;
  prNumber: number;
  revision?: string | null;
  /** Deliberate refresh generation; automatic sync reads leave it unset. */
  generation?: string | null;
};

export type PRFilesFlightResponse = { files?: PRDiffFile[] };

type Flight = { promise: Promise<PRFilesFlightResponse> };

const flightsByClient = new WeakMap<WebSocketClient, Map<string, Flight>>();

/**
 * Keeps PR file sharing scoped to one connection and one authorization/workspace
 * generation. A request without an expected host is a distinct scope: the host
 * constraint is never dropped to make two identities match.
 */
export function prFilesAuthorityScope(state: AppState): string {
  const auth = state.auth as AppState["auth"] | undefined;
  return JSON.stringify([
    getBackendConfig().apiBaseUrl,
    auth?.mode ?? null,
    auth?.authenticated ?? null,
    auth?.user?.id ?? null,
    state.workspaces?.activeId ?? null,
    state.workspaceContextGeneration ?? null,
  ]);
}

export function prFilesTransportScope(state: AppState): string {
  return JSON.stringify([state.connection?.status ?? null, state.connection?.generation ?? null]);
}

export function prFilesFlightScope(state: AppState): string {
  return `${prFilesAuthorityScope(state)}\u0000${prFilesTransportScope(state)}`;
}

function requestIdentity(scope: string, request: PRFilesFlightRequest): string {
  return JSON.stringify([
    scope,
    request.workspaceId,
    request.expectedHost ?? null,
    request.owner,
    request.repo,
    request.prNumber,
    request.revision ?? null,
    request.generation ?? null,
  ]);
}

function requestPayload(request: PRFilesFlightRequest) {
  return {
    workspace_id: request.workspaceId,
    ...(request.expectedHost === undefined ? {} : { expected_host: request.expectedHost }),
    owner: request.owner,
    repo: request.repo,
    number: request.prNumber,
  };
}

/**
 * Resource-owner flight for `github.pr_files.get`. The first admitted caller
 * owns transport; equal callers join the same request promise. Correctness is
 * fenced by connection generation, authorization scope and the complete
 * resource/refresh identity. This is deliberately not a general deduplicator.
 */
export function requestPRFilesFlight(
  client: WebSocketClient,
  scope: string,
  request: PRFilesFlightRequest,
): Promise<PRFilesFlightResponse> {
  const generation =
    typeof client.getConnectionGeneration === "function" ? client.getConnectionGeneration() : 0;
  const key = requestIdentity(`${scope}\u0000${generation}`, request);
  let flights = flightsByClient.get(client);
  if (!flights) {
    flights = new Map();
    flightsByClient.set(client, flights);
  }
  const existing = flights.get(key);
  if (existing) return existing.promise;

  const flight: Flight = {
    promise: Promise.resolve({}),
  };
  flights.set(key, flight);
  flight.promise = client
    .request<PRFilesFlightResponse>("github.pr_files.get", requestPayload(request))
    .finally(() => {
      // Fence late finalizers: a newer flight for the same identity owns the
      // map entry from now on.
      if (flights.get(key) === flight) flights.delete(key);
    });
  return flight.promise;
}
