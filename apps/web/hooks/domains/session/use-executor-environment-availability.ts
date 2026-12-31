"use client";

import { useCallback, useEffect, useMemo, useRef, useState, useSyncExternalStore } from "react";
import { useOptionalAppStore, useOptionalAppStoreApi } from "@/components/state-provider";
import type { ContainerLiveStatus, TaskEnvironment } from "@/lib/api/domains/task-environment-api";
import { getWebSocketClient } from "@/lib/ws/connection";
import { environmentLiveResource } from "./environment-live-resource";
import {
  resolveExecutorEnvironmentStatus,
  type ExecutorEnvironmentStatus,
} from "@/components/task/executor-environment-status";

export function isExecutorEnvironmentUnavailable(
  status: ExecutorEnvironmentStatus | null,
): boolean {
  if (!status) return false;
  if (status.tone === "running" || status.tone === "neutral") return false;
  return status.label !== "starting";
}

export function useExecutorEnvironmentAvailability(
  taskId: string | null,
  enabled: boolean,
  sessionId?: string | null,
) {
  const storeOwner = useOptionalAppStoreApi();
  const connectionStatus = useOptionalAppStore((state) => state.connection.status, null);
  const consumerId = useRef(Symbol("executor-environment-consumer"));
  const [loadedState, setLoadedState] = useState<{
    taskId: string | null;
    sessionId?: string | null;
    env: TaskEnvironment | null;
    container: ContainerLiveStatus | null;
  }>({ taskId, sessionId, env: null, container: null });
  const retainedState =
    loadedState.taskId === taskId && loadedState.sessionId === sessionId
      ? loadedState
      : { taskId, sessionId, env: null, container: null };
  const subscribe = useCallback(
    (listener: () => void) =>
      enabled && taskId
        ? environmentLiveResource.subscribe(storeOwner, taskId, consumerId.current, listener, {
            sessionId,
          })
        : () => undefined,
    [enabled, sessionId, storeOwner, taskId],
  );
  const getSnapshot = useCallback(
    () => (enabled ? environmentLiveResource.getSnapshot(storeOwner, taskId, sessionId) : null),
    [enabled, sessionId, storeOwner, taskId],
  );
  const snapshot = useSyncExternalStore(subscribe, getSnapshot, getSnapshot);

  useEffect(() => {
    setLoadedState({ taskId, sessionId, env: null, container: null });
  }, [sessionId, taskId]);

  useEffect(() => {
    if (!enabled || !taskId || !sessionId) return;
    const client = getWebSocketClient();
    if (!client || typeof client.on !== "function") return;
    return client.on("session.agentctl_error", (message) => {
      if (message.payload.session_id !== sessionId) return;
      void environmentLiveResource.refresh(storeOwner, taskId, sessionId).catch(() => undefined);
    });
    // Reattach when the connection status changes after the client is created.
  }, [connectionStatus, enabled, sessionId, storeOwner, taskId]);

  useEffect(() => {
    if (!enabled || !taskId || !snapshot) return;
    if (snapshot.notFound) {
      setLoadedState({ taskId, sessionId, env: null, container: null });
      return;
    }
    if (snapshot.response) {
      setLoadedState({
        taskId,
        sessionId,
        env: snapshot.response.environment,
        container: snapshot.response.container ?? null,
      });
    }
  }, [enabled, sessionId, snapshot, taskId]);

  const env = enabled && snapshot?.notFound ? null : retainedState.env;
  const container = enabled && snapshot?.notFound ? null : retainedState.container;

  const status = useMemo(
    () => (env ? resolveExecutorEnvironmentStatus(env, container) : null),
    [env, container],
  );
  const unavailable = isExecutorEnvironmentUnavailable(status);
  const activePolling = status?.label === "starting" || unavailable;

  useEffect(() => {
    if (!enabled || !taskId) return;
    environmentLiveResource.setActive(
      storeOwner,
      taskId,
      consumerId.current,
      activePolling,
      sessionId,
    );
  }, [activePolling, enabled, sessionId, storeOwner, taskId]);

  return { status, unavailable };
}
