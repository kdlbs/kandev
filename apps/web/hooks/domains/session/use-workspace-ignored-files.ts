"use client";

import { useCallback, useEffect, useRef } from "react";
import { useAppStore, useAppStoreApi } from "@/components/state-provider";
import { getWebSocketClient } from "@/lib/ws/connection";
import { listWorkspaceIgnoredFiles } from "@/lib/ws/workspace-files";
import type {
  WorkspaceIgnoredFilesResponse,
  WorkspaceIgnoredListing,
} from "@/lib/types/workspace-files";
import { useIgnoredRefreshSignal } from "./use-ignored-refresh-signal";

const CHANGE_DEBOUNCE_MS = 300;

type Store = ReturnType<typeof useAppStoreApi>;

const latestGeneration = new Map<string, number>();
const inFlight = new Set<string>();

/** A repository whose listing failed keeps the entries it had. */
function mergeListing(
  previous: WorkspaceIgnoredListing | undefined,
  response: WorkspaceIgnoredFilesResponse,
): WorkspaceIgnoredListing {
  const failed = new Set(response.failed_repositories ?? []);
  const kept = previous?.entries.filter((entry) => failed.has(entry.repository_name)) ?? [];
  const keptTruncated = previous?.truncated_repositories?.filter((name) => failed.has(name)) ?? [];
  return {
    ...response,
    truncated_repositories: [
      ...new Set([...(response.truncated_repositories ?? []), ...keptTruncated]),
    ],
    entries: [...(response.entries ?? []), ...kept],
    version: (previous?.version ?? 0) + 1,
  };
}

function failedListing(previous: WorkspaceIgnoredListing | undefined): WorkspaceIgnoredListing {
  return {
    ...(previous ?? { entries: [] }),
    failed: true,
    version: (previous?.version ?? 0) + 1,
  };
}

/** Start a new read. Only the newest read for an environment is stored. */
function fetchIgnoredFiles(store: Store, environmentId: string, sessionId: string) {
  const client = getWebSocketClient();
  if (!client) return;
  const generation = (latestGeneration.get(environmentId) ?? 0) + 1;
  latestGeneration.set(environmentId, generation);
  inFlight.add(environmentId);
  const publish = (
    next: (previous: WorkspaceIgnoredListing | undefined) => WorkspaceIgnoredListing,
  ) => {
    if (latestGeneration.get(environmentId) !== generation) return;
    inFlight.delete(environmentId);
    const state = store.getState();
    state.setWorkspaceIgnoredFiles(
      environmentId,
      next(state.workspaceIgnoredFiles.byEnvironmentId[environmentId]),
    );
  };
  listWorkspaceIgnoredFiles(client, sessionId).then(
    (response) => publish((previous) => mergeListing(previous, response)),
    () => publish(failedListing),
  );
}

/** The session environment's ignored files and folders, read only while shown. */
export function useWorkspaceIgnoredFiles(sessionId: string | null, enabled: boolean) {
  const store = useAppStoreApi();
  const environmentId = useAppStore((state) =>
    sessionId ? (state.environmentIdBySessionId[sessionId] ?? sessionId) : null,
  );
  const connected = useAppStore((state) => state.connection.status === "connected");
  const listing = useAppStore((state) =>
    environmentId ? state.workspaceIgnoredFiles.byEnvironmentId[environmentId] : undefined,
  );
  const signal = useIgnoredRefreshSignal(sessionId);
  const handledSignal = useRef(signal);
  const active = Boolean(enabled && sessionId && environmentId && connected);

  const refresh = useCallback(() => {
    if (!active || !sessionId || !environmentId) return;
    fetchIgnoredFiles(store, environmentId, sessionId);
  }, [active, store, environmentId, sessionId]);

  // A read started before the choice was turned off must not answer the next one.
  useEffect(() => {
    if (!enabled && environmentId) inFlight.delete(environmentId);
  }, [enabled, environmentId]);

  useEffect(() => {
    if (!active || !sessionId || !environmentId) return;
    // Consumers that mount together share the first read.
    if (!inFlight.has(environmentId)) fetchIgnoredFiles(store, environmentId, sessionId);
    const client = getWebSocketClient();
    let timer: ReturnType<typeof setTimeout> | null = null;
    const unsubscribe = client?.on("session.workspace.file.changes", (message) => {
      if (message.payload.session_id !== sessionId) return;
      if (timer) clearTimeout(timer);
      timer = setTimeout(
        () => fetchIgnoredFiles(store, environmentId, sessionId),
        CHANGE_DEBOUNCE_MS,
      );
    });
    return () => {
      if (timer) clearTimeout(timer);
      unsubscribe?.();
    };
  }, [active, store, environmentId, sessionId]);

  useEffect(() => {
    if (handledSignal.current === signal) return;
    handledSignal.current = signal;
    refresh();
  }, [signal, refresh]);

  return { listing: enabled ? listing : undefined, refresh };
}
