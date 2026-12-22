import { useEffect, useMemo } from "react";
import { useAppStore, useAppStoreApi } from "@/components/state-provider";
import { getWebSocketClient } from "@/lib/ws/connection";
import type { TaskSession } from "@/lib/types/http";
import {
  acquireSessionStateReconciliation,
  reconcileSessionStateNow,
} from "./session-state-reconciler";

type UseSessionResult = {
  session: TaskSession | null;
  isActive: boolean;
  isFailed: boolean;
  errorMessage: string | undefined;
};

export function useSession(
  sessionId: string | null,
  options: { detailActive?: boolean } = {},
): UseSessionResult {
  const detailActive = options.detailActive ?? true;
  const store = useAppStoreApi();
  const session = useAppStore((state) =>
    sessionId ? (state.taskSessions.items[sessionId] ?? null) : null,
  );
  const connectionStatus = useAppStore((state) => state.connection.status);
  const agentctlReady = useAppStore((state) =>
    sessionId ? state.sessionAgentctl.itemsBySessionId[sessionId]?.status === "ready" : false,
  );

  const isActive = useMemo(() => {
    if (!session?.state) return false;
    if (session.state === "RUNNING" || session.state === "WAITING_FOR_INPUT") return true;
    // Workspace infrastructure (agentctl) is ready even though the agent CLI hasn't started
    if (session.state === "CREATED" && agentctlReady) return true;
    return false;
  }, [session?.state, agentctlReady]);

  const isFailed = useMemo(() => {
    return session?.state === "FAILED";
  }, [session?.state]);

  useEffect(() => {
    if (!detailActive) return;
    if (connectionStatus !== "connected") return;
    if (!session?.id) return;
    const client = getWebSocketClient();
    if (!client) return;
    const sessionId = session.id;
    const subscription =
      typeof client.subscribeSessionWithReady === "function"
        ? client.subscribeSessionWithReady(sessionId)
        : { unsubscribe: client.subscribeSession(sessionId), ready: Promise.resolve() };
    let active = true;

    // Close both post-subscribe gaps: terminal state fan-out before the server
    // registers this subscription, and a first warning committed after the
    // initial detail read. The keyed coordinator shares one bounded poller
    // across every hook consumer.
    const releaseReconciliation = acquireSessionStateReconciliation(store, sessionId);
    const reconcileWhenReady = async (attempt: number): Promise<void> => {
      if (!active) return;
      try {
        await reconcileSessionStateNow(store, sessionId);
      } catch {
        if (!active || attempt >= 2) return;
        await new Promise((resolve) => setTimeout(resolve, 500 * (attempt + 1)));
        await reconcileWhenReady(attempt + 1);
      }
    };
    void subscription.ready.then(() => reconcileWhenReady(0)).catch(() => {});

    return () => {
      active = false;
      releaseReconciliation();
      subscription.unsubscribe();
    };
  }, [detailActive, session?.id, connectionStatus, store]);

  return { session, isActive, isFailed, errorMessage: session?.error_message };
}
