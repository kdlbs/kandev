import { useCallback, useEffect, useRef, useState } from "react";
import { useAppStore } from "@/components/state-provider";
import type { AppState } from "@/lib/state/store";
import { isWorkspaceNotReady, STABLE_CONNECTION_MS } from "./ws-reconnect";

/**
 * Tracks whether a terminal target waits for its workspace to start.
 *
 * The gateway opens each not-ready socket before it closes it, so an open
 * socket alone does not prove that the waiting terminal is usable.
 */
export function useTerminalWaitingState(
  targetId: string | null,
  wsRef: React.RefObject<WebSocket | null>,
  requireConfirm = false,
) {
  const [waitingTargetId, setWaitingTargetId] = useState<string | null>(null);
  const waitingTargetRef = useRef<string | null>(null);
  const cancelConfirmRef = useRef<(() => void) | null>(null);

  const cancelConfirm = useCallback(() => {
    cancelConfirmRef.current?.();
    cancelConfirmRef.current = null;
  }, []);

  const setWaiting = useCallback((next: string | null) => {
    waitingTargetRef.current = next;
    setWaitingTargetId(next);
  }, []);

  useEffect(() => {
    setWaiting(null);
    return cancelConfirm;
  }, [targetId, cancelConfirm, setWaiting]);

  /** Calls `report` now, or once the socket proves usable. */
  const confirmConnected = useCallback(
    (report: () => void) => {
      cancelConfirm();
      const ws = wsRef.current;
      if (!ws || targetId === null || (!requireConfirm && waitingTargetRef.current !== targetId)) {
        report();
        return;
      }
      const confirm = () => {
        cancelConfirm();
        if (wsRef.current !== ws || ws.readyState !== WebSocket.OPEN) return;
        setWaiting(null);
        report();
      };
      const timer = setTimeout(confirm, STABLE_CONNECTION_MS);
      ws.addEventListener("message", confirm);
      cancelConfirmRef.current = () => {
        clearTimeout(timer);
        ws.removeEventListener("message", confirm);
      };
    },
    [cancelConfirm, requireConfirm, setWaiting, targetId, wsRef],
  );

  const recordClose = useCallback(
    (event: CloseEvent) => {
      cancelConfirm();
      setWaiting(isWorkspaceNotReady(event) ? targetId : null);
    },
    [cancelConfirm, setWaiting, targetId],
  );

  return {
    isWaiting: targetId !== null && waitingTargetId === targetId,
    confirmConnected,
    recordClose,
  };
}

function selectReadyObservation(state: AppState, environmentId: string | null | undefined): string {
  if (!environmentId) return "";
  return Object.entries(state.sessionAgentctl.itemsBySessionId)
    .filter(
      ([sessionId, item]) =>
        item.status === "ready" && state.environmentIdBySessionId[sessionId] === environmentId,
    )
    .map(([sessionId, item]) => `${sessionId}:${item.agentExecutionId}:${item.updatedAt}`)
    .join("|");
}

/** Calls the stable `wake` each time the environment reports a new ready workspace. */
export function useWakeOnWorkspaceReady(
  environmentId: string | null | undefined,
  wake: () => void,
): void {
  const observation = useAppStore((state) => selectReadyObservation(state, environmentId));
  useEffect(() => {
    if (observation) wake();
  }, [observation, wake]);
}
