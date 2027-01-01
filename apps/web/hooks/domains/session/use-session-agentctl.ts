import { useEffect, useRef } from "react";
import { useAppStore } from "@/components/state-provider";
import { getWebSocketClient } from "@/lib/ws/connection";
import { createDebugLogger } from "@/lib/debug/log";
import { sessionStateImpliesAgentctlReady } from "@/lib/session-state";
import type { TaskSessionState } from "@/lib/types/http";

const debug = createDebugLogger("agentctl:status");

type SessionReadinessState = {
  sessionAgentctl?: {
    itemsBySessionId?: Record<string, { status?: string } | undefined>;
  };
  taskSessions?: {
    items?: Record<
      string,
      { id?: string; state?: TaskSessionState; task_environment_id?: string | null } | undefined
    >;
  };
  environmentIdBySessionId?: Record<string, string | undefined>;
};

function sessionEnvironmentId(state: SessionReadinessState, sessionId: string): string | null {
  return (
    state.environmentIdBySessionId?.[sessionId] ??
    state.taskSessions?.items?.[sessionId]?.task_environment_id ??
    null
  );
}

function sessionReadyForAgentctl(
  state: SessionReadinessState,
  sessionId: string,
  sessionState: TaskSessionState | undefined,
): boolean {
  const status = state.sessionAgentctl?.itemsBySessionId?.[sessionId]?.status;
  if (status === "ready") return true;
  // Boot payloads omit sessionAgentctl, so a live session state proves its
  // agentctl completed startup until an explicit status arrives.
  return !status && sessionStateImpliesAgentctlReady(sessionState);
}

type EnvironmentAgentctlReadyOptions = {
  /** Failed sessions must rely on another live session sharing the environment. */
  requireSibling?: boolean;
};

function environmentHasReadySibling(
  state: SessionReadinessState,
  sessionId: string,
  targetEnvironmentId: string,
): boolean {
  for (const sibling of Object.values(state.taskSessions?.items ?? {})) {
    if (!sibling?.id || sibling.id === sessionId) continue;
    if (sessionEnvironmentId(state, sibling.id) !== targetEnvironmentId) continue;
    if (sessionReadyForAgentctl(state, sibling.id, sibling.state)) return true;
  }
  return false;
}

export function environmentAgentctlReady(
  state: SessionReadinessState,
  sessionId: string | null,
  environmentId?: string | null,
  options?: EnvironmentAgentctlReadyOptions,
): boolean {
  if (!sessionId) return false;
  if (!options?.requireSibling) {
    const selected = state.taskSessions?.items?.[sessionId];
    if (sessionReadyForAgentctl(state, sessionId, selected?.state)) return true;
  }
  const targetEnvironmentId = environmentId ?? sessionEnvironmentId(state, sessionId);
  return (
    Boolean(targetEnvironmentId) &&
    environmentHasReadySibling(state, sessionId, targetEnvironmentId ?? "")
  );
}

export function useEnvironmentAgentctlReady(
  sessionId: string | null,
  environmentId?: string | null,
  options?: EnvironmentAgentctlReadyOptions,
): boolean {
  const requireSibling = options?.requireSibling ?? false;
  return useAppStore((state) =>
    environmentAgentctlReady(state, sessionId, environmentId, { requireSibling }),
  );
}

export function useSessionAgentctl(sessionId: string | null) {
  const session = useAppStore((state) =>
    sessionId ? state.taskSessions.items[sessionId] : undefined,
  );
  const status = useAppStore((state) =>
    sessionId ? state.sessionAgentctl.itemsBySessionId[sessionId] : undefined,
  );
  const connectionStatus = useAppStore((state) => state.connection.status);

  useEffect(() => {
    if (!session?.id) return;
    if (connectionStatus !== "connected") return;
    const client = getWebSocketClient();
    if (!client) return;
    return client.subscribeSession(session.id);
  }, [session?.id, connectionStatus]);

  // Log status transitions only — re-rendering should not spam.
  const lastLoggedRef = useRef<string | null>(null);
  const statusValue = status?.status ?? "missing";
  const snapshot = `${sessionId ?? "none"}|${statusValue}|${status?.errorMessage ?? ""}|${status?.agentExecutionId ?? ""}`;
  useEffect(() => {
    if (!sessionId) return;
    if (lastLoggedRef.current === snapshot) return;
    debug("transition", {
      sessionId,
      from: lastLoggedRef.current ?? "init",
      status: statusValue,
      errorMessage: status?.errorMessage ?? null,
      agentExecutionId: status?.agentExecutionId ?? null,
      connectionStatus,
    });
    lastLoggedRef.current = snapshot;
  }, [sessionId, snapshot, statusValue, status, connectionStatus]);

  return {
    status: status?.status ?? "starting",
    errorMessage: status?.errorMessage,
    agentExecutionId: status?.agentExecutionId,
    isReady: statusValue === "ready",
    isStarting: statusValue === "starting" || !status,
    isError: statusValue === "error",
  };
}
