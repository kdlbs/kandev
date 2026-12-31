"use client";

import { useEffect, useRef, useSyncExternalStore } from "react";
import type { StoreApi } from "zustand";
import { WebSocketClient } from "@/lib/ws/client";
import { registerWsHandlers } from "@/lib/ws/router";
import type { AppState } from "@/lib/state/store";
import { setWebSocketClient } from "@/lib/ws/connection";
import { createDebugLogger } from "@/lib/debug/log";
import { invalidatePrompts } from "@/lib/state/prompts-loader";
import { createWorkspaceAccessRefresh } from "@/lib/ws/refresh-workspace-access";
import { ConnectionIssueMonitor } from "@/lib/ws/connection-issue-monitor";

import { getMetricsHistory } from "@/lib/system-metric-history";

const debug = createDebugLogger("ws:connection");

export function useWebSocket(store: StoreApi<AppState>, url: string) {
  const userID = useSyncExternalStore(
    store.subscribe,
    () => {
      const auth = store.getState().auth;
      return auth.authenticated ? (auth.user?.id ?? "") : null;
    },
    () => null,
  );
  const clientRef = useRef<WebSocketClient | null>(null);

  useEffect(() => {
    let active = true;
    let connectedBefore = false;
    const workspaceAccess = createWorkspaceAccessRefresh(store);
    const history = getMetricsHistory(store);
    history.clear();
    const connectionIssueMonitor = new ConnectionIssueMonitor((severity) => {
      store.getState().setConnectionIssueSeverity(severity);
    });
    const client = new WebSocketClient(
      url,
      (status) => {
        if (!active) return;
        connectionIssueMonitor.onStatusChange(status);
        if (status === "connected") {
          invalidatePrompts(store);
          if (connectedBefore) workspaceAccess.refresh();
          connectedBefore = true;
        }
        const setConnectionStatus = store.getState().setConnectionStatus;
        debug("status transition", { status, timestamp: new Date().toISOString() });
        // WS client and ConnectionState share one ConnectionStatus vocabulary,
        // so this is a 1:1 forward with an `error` message attached.
        // i18n-exempt: transport diagnostic interpolated into the translated
        // `sidebar:connectionErrorDetail` frame; see connection-status-item.tsx.
        setConnectionStatus(status, status === "error" ? "WebSocket connection failed" : null);
        if (status !== "connected") {
          history.disconnect();
          store.getState().clearSystemMetricsSnapshot();
          store.getState().clearSessionResources();
        }
      },
      {
        enabled: true,
        maxAttempts: 10,
        initialDelay: 1000,
        maxDelay: 30000,
        backoffMultiplier: 1.5,
        conversationProtocol: "v2",
      },
    );
    client.subscribeUser();
    clientRef.current = client;
    client.connect();
    setWebSocketClient(client);

    const registration = registerWsHandlers(store);
    const unsubscribers = Object.entries(registration.handlers).map(([type, handler]) =>
      client.on(
        type as keyof typeof registration.handlers,
        ((payload: never) => {
          if (active) (handler as (value: never) => void)(payload);
        }) as never,
      ),
    );

    const removeWorkspaceListener = client.on("workspace.updated", workspaceAccess.refresh);
    const removeAccessListener = client.on(
      "user.workspace_access.invalidated",
      workspaceAccess.refresh,
    );
    return () => {
      active = false;
      removeWorkspaceListener();
      removeAccessListener();
      workspaceAccess.dispose();
      history.clear();
      unsubscribers.forEach((unsubscribe) => unsubscribe());
      registration.dispose();
      connectionIssueMonitor.dispose();
      client.disconnect();
      setWebSocketClient(null);
    };
  }, [store, url, userID]);

  return clientRef;
}
