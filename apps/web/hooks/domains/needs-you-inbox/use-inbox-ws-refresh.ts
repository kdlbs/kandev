import { useEffect, useRef } from "react";
import { FOREGROUND_EVENT_COALESCE_MS } from "@/hooks/use-foreground-refresh";
import type { BackendMessageMap, BackendMessageType } from "@/lib/types/backend";
import { getWebSocketClient } from "@/lib/ws/connection";

export const INBOX_PERIODIC_REFRESH_MS = 60_000;

type UseInboxWsRefreshOptions = {
  enabled: boolean;
  workspaceId: string | null;
  connectionStatus: string;
  scopeKey: string;
  events: readonly BackendMessageType[];
  onEvent: () => void;
  onReconnect: (workspaceId: string) => void;
  triggerOnInitialConnect?: boolean;
  shouldRefresh?: (
    event: BackendMessageType,
    message: BackendMessageMap[BackendMessageType],
  ) => boolean;
};

/**
 * Coalesced WebSocket event listener and edge-detected reconnect trigger
 * shared by independent Inbox controllers.
 */
export function useInboxWsRefresh({
  enabled,
  workspaceId,
  connectionStatus,
  scopeKey,
  events,
  onEvent,
  onReconnect,
  triggerOnInitialConnect = false,
  shouldRefresh,
}: UseInboxWsRefreshOptions) {
  const wasConnectedRef = useRef(
    triggerOnInitialConnect ? false : connectionStatus === "connected",
  );
  const lastWsBumpAtRef = useRef(-Infinity);
  const trailingBumpTimeoutRef = useRef<number | undefined>(undefined);
  const onEventRef = useRef(onEvent);
  const onReconnectRef = useRef(onReconnect);
  const shouldRefreshRef = useRef(shouldRefresh);

  useEffect(() => {
    onEventRef.current = onEvent;
    onReconnectRef.current = onReconnect;
    shouldRefreshRef.current = shouldRefresh;
  }, [onEvent, onReconnect, shouldRefresh]);

  useEffect(() => {
    const isConnected = connectionStatus === "connected";
    if (!enabled) {
      if (!triggerOnInitialConnect) wasConnectedRef.current = isConnected;
      return;
    }
    if (isConnected && !wasConnectedRef.current && workspaceId) {
      onReconnectRef.current(workspaceId);
    }
    wasConnectedRef.current = isConnected;

    const client = getWebSocketClient();
    if (!client) return;
    const doBump = () => {
      lastWsBumpAtRef.current = Date.now();
      onEventRef.current();
    };
    const bump = () => {
      const elapsed = Date.now() - lastWsBumpAtRef.current;
      if (elapsed >= FOREGROUND_EVENT_COALESCE_MS) {
        if (trailingBumpTimeoutRef.current !== undefined) {
          window.clearTimeout(trailingBumpTimeoutRef.current);
          trailingBumpTimeoutRef.current = undefined;
        }
        doBump();
        return;
      }
      if (trailingBumpTimeoutRef.current !== undefined) return;
      trailingBumpTimeoutRef.current = window.setTimeout(() => {
        trailingBumpTimeoutRef.current = undefined;
        doBump();
      }, FOREGROUND_EVENT_COALESCE_MS - elapsed);
    };
    const unsubs = events.map((event) =>
      client.on(event, (message) => {
        const predicate = shouldRefreshRef.current;
        if (predicate && !predicate(event, message)) return;
        bump();
      }),
    );
    return () => {
      for (const unsub of unsubs) unsub();
    };
  }, [enabled, connectionStatus, workspaceId, events, triggerOnInitialConnect]);

  useEffect(() => {
    lastWsBumpAtRef.current = -Infinity;
    return () => {
      if (trailingBumpTimeoutRef.current !== undefined) {
        window.clearTimeout(trailingBumpTimeoutRef.current);
        trailingBumpTimeoutRef.current = undefined;
      }
    };
  }, [scopeKey]);
}
