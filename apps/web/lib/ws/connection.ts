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

export function useWebSocketClient() {
  return useSyncExternalStore(subscribeWebSocketClient, getWebSocketClient, () => null);
}
