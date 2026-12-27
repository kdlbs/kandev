"use client";

import { useCallback, useEffect } from "react";
import { useAppStore, useAppStoreApi } from "@/components/state-provider";
import {
  observeTaskEnvironmentFreshness,
  retryTaskEnvironmentFreshness,
  taskEnvironmentIdentity,
  taskEnvironmentRefreshTargetsIdentity,
} from "@/lib/state/task-environment-freshness";

/** Owns the active task session's one freshness read above responsive panel visibility. */
export function useTaskEnvironmentFreshness(sessionId: string | null | undefined) {
  const store = useAppStoreApi();
  const activeSessionId = useAppStore((state) => state.tasks.activeSessionId);
  const connectionStatus = useAppStore((state) => state.connection.status);
  const connectionGeneration = useAppStore((state) => state.connection.generation ?? 0);
  const identity = useAppStore((state) =>
    sessionId ? taskEnvironmentIdentity(state, sessionId) : "",
  );
  const targetsIdentity = useAppStore((state) =>
    sessionId ? taskEnvironmentRefreshTargetsIdentity(state, sessionId) : "",
  );
  const pending = useAppStore((state) =>
    sessionId ? state.environmentFreshnessBySession[sessionId] : undefined,
  );
  const retry = useCallback(() => {
    if (!sessionId) return Promise.resolve();
    return retryTaskEnvironmentFreshness(store, sessionId);
  }, [sessionId, store]);

  useEffect(() => {
    if (!sessionId || activeSessionId !== sessionId) return;
    return observeTaskEnvironmentFreshness(store, sessionId, connectionStatus === "connected");
  }, [
    activeSessionId,
    connectionGeneration,
    connectionStatus,
    identity,
    sessionId,
    store,
    targetsIdentity,
  ]);

  return { pending, retry };
}
