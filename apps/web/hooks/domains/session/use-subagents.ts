import { useCallback, useEffect, useMemo, useRef, useState } from "react";
import { useAppStore, useAppStoreApi } from "@/components/state-provider";
import { useWebSocketClient } from "@/lib/ws/connection";
import { listSubagents } from "@/lib/api/domains/subagent-api";
import type { WorkloadRunObservation } from "@/lib/types/background-work";
import type { TaskSession } from "@/lib/types/http";
import type { SubagentRun } from "@/lib/types/subagent-run";
import { mergeSubagentListSnapshot } from "@/lib/subagents/subagent-list";
import { buildAgentViews, countAgents, type AgentView } from "@/lib/subagents/subagent-views";

const EMPTY_RUNS: SubagentRun[] = [];
const EMPTY_WORKLOADS: WorkloadRunObservation[] = [];

type RosterReadOutcome = { ok: boolean };
type RosterRead = { current: Promise<RosterReadOutcome>; next?: Promise<RosterReadOutcome> };
const rosterReads = new Map<string, RosterRead>();

function startRosterRead(
  store: ReturnType<typeof useAppStoreApi>,
  sessionId: string,
): Promise<RosterReadOutcome> {
  const baseline = store.getState().subagents?.runsBySessionId?.[sessionId] ?? EMPTY_RUNS;
  const current = listSubagents(sessionId)
    .then((response) => {
      const live = store.getState().subagents?.runsBySessionId?.[sessionId] ?? EMPTY_RUNS;
      const merged = mergeSubagentListSnapshot(response?.subagents ?? [], baseline, live);
      store.getState().setSubagentRuns(sessionId, merged);
      return { ok: true };
    })
    .catch(() => ({ ok: false }))
    .finally(() => {
      rosterReads.delete(sessionId);
    });
  rosterReads.set(sessionId, { current });
  return current;
}

/** Joins the running read. */
function joinRosterRead(store: ReturnType<typeof useAppStoreApi>, sessionId: string) {
  return rosterReads.get(sessionId)?.current ?? startRosterRead(store, sessionId);
}

/** Resolves with a read that starts after this call; a running read may predate the caller's events. */
function freshRosterRead(store: ReturnType<typeof useAppStoreApi>, sessionId: string) {
  const running = rosterReads.get(sessionId);
  if (!running) return startRosterRead(store, sessionId);
  running.next ??= running.current.then(() => joinRosterRead(store, sessionId));
  return running.next;
}

function useSubagentReadiness(sessionId: string | null, detailActive: boolean) {
  const sessionRef = useRef<string | null>(null);
  const [settledSessionId, setSettledSessionId] = useState<string | null>(null);
  const [failedSessionId, setFailedSessionId] = useState<string | null>(null);

  useEffect(() => {
    if (sessionRef.current === sessionId) return;
    sessionRef.current = sessionId;
    setSettledSessionId(null);
    setFailedSessionId(null);
  }, [sessionId]);

  const settle = useCallback((target: string, failed: boolean) => {
    if (sessionRef.current !== target) return;
    setSettledSessionId(target);
    setFailedSessionId(failed ? target : null);
  }, []);

  const active = Boolean(detailActive && sessionId);
  const isInitialLoading =
    active && (sessionRef.current !== sessionId || settledSessionId !== sessionId);
  const loadError = active && failedSessionId === sessionId;
  return { isInitialLoading, loadError, settle };
}

function useSubagentSubscription(
  sessionId: string | null,
  detailActive: boolean,
  reload: () => Promise<void>,
) {
  const client = useWebSocketClient();
  const connectionStatus = useAppStore((state) => state.connection.status);

  useEffect(() => {
    if (!detailActive || !sessionId || !client || connectionStatus !== "connected") {
      return;
    }
    const subscription = client.subscribeSessionWithReady(sessionId);
    let active = true;
    void subscription.ready
      .then(() => {
        if (active) return reload();
      })
      .catch(() => {});
    return () => {
      active = false;
      subscription.unsubscribe();
    };
  }, [client, connectionStatus, detailActive, reload, sessionId]);
}

export type UseSubagentsResult = {
  agents: AgentView[];
  counts: { running: number; failed: number };
  isInitialLoading: boolean;
  loadError: boolean;
  reload: () => Promise<void>;
};

// A request for the user parks the session in WAITING_FOR_INPUT mid-turn.
function isTurnOpen(session: TaskSession | undefined): boolean {
  if (!session) return false;
  if (session.state === "STARTING" || session.state === "RUNNING") return true;
  return session.state === "WAITING_FOR_INPUT" && Boolean(session.pending_action);
}

export function useSubagents(
  sessionId: string | null,
  options: { detailActive?: boolean } = {},
): UseSubagentsResult {
  const detailActive = options.detailActive ?? true;
  const store = useAppStoreApi();
  const runs = useAppStore((state) =>
    sessionId ? (state.subagents?.runsBySessionId?.[sessionId] ?? EMPTY_RUNS) : EMPTY_RUNS,
  );
  const workloads = useAppStore((state) =>
    sessionId
      ? (state.backgroundWork.workloadsBySessionId[sessionId] ?? EMPTY_WORKLOADS)
      : EMPTY_WORKLOADS,
  );
  const turnActive = useAppStore((state) =>
    isTurnOpen(sessionId ? state.taskSessions.items[sessionId] : undefined),
  );
  const { isInitialLoading, loadError, settle } = useSubagentReadiness(sessionId, detailActive);

  const load = useCallback(
    async (read: typeof joinRosterRead) => {
      if (!sessionId) return;
      const outcome = await read(store, sessionId);
      settle(sessionId, !outcome.ok);
    },
    [sessionId, settle, store],
  );
  const reload = useCallback(() => load(freshRosterRead), [load]);

  const loadedSessionRef = useRef<string | null>(null);
  useEffect(() => {
    if (!detailActive || !sessionId) {
      loadedSessionRef.current = null;
      return;
    }
    if (loadedSessionRef.current === sessionId) return;
    loadedSessionRef.current = sessionId;
    void load(joinRosterRead);
  }, [detailActive, load, sessionId]);

  useSubagentSubscription(sessionId, detailActive, reload);

  const agents = useMemo(
    () => buildAgentViews({ runs, workloads, turnActive }),
    [runs, workloads, turnActive],
  );
  const counts = useMemo(() => countAgents(agents), [agents]);

  return { agents, counts, isInitialLoading, loadError, reload };
}
