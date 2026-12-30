import { useSyncExternalStore } from "react";
import type { WebSocketClient } from "@/lib/ws/client";

let activeClient: WebSocketClient | null = null;
const listeners = new Set<() => void>();

export function setWebSocketClient(client: WebSocketClient | null) {
  activeClient = client;
  if (typeof window !== "undefined") {
    const e2eWindow = window as Window & {
      __KANDEV_E2E_EXPOSE_STORE__?: boolean;
      __KANDEV_E2E_WS__?: WebSocketClient | null;
    };
    if (e2eWindow.__KANDEV_E2E_EXPOSE_STORE__) e2eWindow.__KANDEV_E2E_WS__ = client;
  }
  for (const listener of listeners) listener();
}

export function getWebSocketClient() {
  return activeClient;
}

export function subscribeWebSocketClient(listener: () => void) {
  listeners.add(listener);
  return () => listeners.delete(listener);
}

/**
 * Calls `listener` once, on the next status of the active client other than
 * `connecting`. Returns a function that cancels the observation.
 */
export function onNextWebSocketStatus(listener: () => void) {
  let stopStatus: (() => void) | undefined;
  function stop() {
    stopStatus?.();
    stopClient();
  }
  function watchClient() {
    stopStatus?.();
    stopStatus = activeClient?.onConnectionStatus((status) => {
      if (status === "connecting") return;
      stop();
      listener();
    });
  }
  const stopClient = subscribeWebSocketClient(watchClient);
  watchClient();
  return stop;
}

export function useWebSocketClient() {
  return useSyncExternalStore(subscribeWebSocketClient, getWebSocketClient, () => null);
}
