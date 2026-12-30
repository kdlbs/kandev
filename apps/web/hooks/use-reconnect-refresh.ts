"use client";

import { useEffect, useRef } from "react";
import { useAppStore } from "@/components/state-provider";

type Refresh = () => void | Promise<void>;

/**
 * Runs a recovery refresh when the connection returns to `connected` after a
 * drop. The first connection does not refresh because mounting already reads.
 */
export function useReconnectRefresh(refresh: Refresh, enabled = true): void {
  const connectionStatus = useAppStore((state) => state.connection.status);
  const refreshRef = useRef(refresh);
  refreshRef.current = refresh;
  const previousStatusRef = useRef(connectionStatus);
  const hasConnectedRef = useRef(connectionStatus === "connected");

  useEffect(() => {
    const previous = previousStatusRef.current;
    previousStatusRef.current = connectionStatus;
    if (connectionStatus !== "connected") return;
    if (!hasConnectedRef.current) {
      hasConnectedRef.current = true;
      return;
    }
    if (previous === "connected" || !enabled) return;
    try {
      void Promise.resolve(refreshRef.current()).catch(() => undefined);
    } catch {
      // A failed recovery read is owned by the caller's error state.
    }
  }, [connectionStatus, enabled]);
}
