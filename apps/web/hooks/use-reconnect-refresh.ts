"use client";

import { useEffect, useRef } from "react";
import { useAppStore } from "@/components/state-provider";

type Refresh = () => void | Promise<void>;

/**
 * Runs a recovery refresh when the connection becomes `connected` after the hook
 * saw it not connected. A mount that already sees a connection does not refresh,
 * because mounting reads; a mount made before the first connection does, since
 * events published before the socket opened are not replayed.
 */
export function useReconnectRefresh(refresh: Refresh, enabled = true): void {
  const connectionStatus = useAppStore((state) => state.connection.status);
  const refreshRef = useRef(refresh);
  refreshRef.current = refresh;
  const previousStatusRef = useRef(connectionStatus);

  useEffect(() => {
    const previous = previousStatusRef.current;
    previousStatusRef.current = connectionStatus;
    if (connectionStatus !== "connected") return;
    if (previous === "connected" || !enabled) return;
    try {
      void Promise.resolve(refreshRef.current()).catch(() => undefined);
    } catch {
      // A failed recovery read is owned by the caller's error state.
    }
  }, [connectionStatus, enabled]);
}
