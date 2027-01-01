import { useCallback, useEffect, useMemo, useRef, useState } from "react";
import { useAppStore, useAppStoreApi } from "@/components/state-provider";
import type { CommandWait, Message } from "@/lib/types/http";
import { useWebSocketClient } from "@/lib/ws/connection";
import {
  listBackgroundWorkloads,
  executeBackgroundAction,
} from "@/lib/api/domains/background-work-api";
import type {
  WorkloadRunObservation,
  BackgroundWorkActionRequest,
  BackgroundWorkActionResponse,
  TurnProcessGroupListResponse,
} from "@/lib/types/background-work";
import { projectTurnProcessGroups } from "@/lib/background-work/turn-process-groups";
import {
  countRecentUnknownWorkloads,
  selectActiveWorkloads,
  selectHistoryWorkloads,
  selectRunningWorkloads,
} from "@/lib/background-work/workload-views";
import { timelineMessages } from "@/lib/state/slices/session/timeline";
import { readWakeupHold } from "@/lib/background-work/wakeup-hold";

const EMPTY_WORKLOADS: WorkloadRunObservation[] = [];
const EMPTY_MESSAGES: readonly Message[] = [];
const UNKNOWN_PROCESS_GROUPS: TurnProcessGroupListResponse = { status: "unknown" };
const NOT_APPLICABLE_PROCESS_GROUPS: TurnProcessGroupListResponse = {
  status: "not_applicable",
};

type WorkloadCountSummary = {
  runningCount: number;
  waitingCount: number;
  unknownCount: number;
  totalCount: number;
  totalJobCount: number;
  hasActiveWork: boolean;
  hasHistory: boolean;
};

/** Counts the shared workload list once for the chip summary and history. */
function summarizeWorkloads(workloads: WorkloadRunObservation[]): WorkloadCountSummary {
  let running = 0;
  let waiting = 0;
  let unknown = 0;
  for (const w of workloads) {
    if (w.state === "running") running++;
    else if (w.state === "waiting") waiting++;
    else if (w.state === "unknown") unknown++;
  }
  const active = running + waiting + unknown;
  return {
    runningCount: running,
    waitingCount: waiting,
    unknownCount: unknown,
    totalCount: active,
    totalJobCount: workloads.length,
    hasActiveWork: active > 0,
    hasHistory: workloads.length > 0,
  };
}

/** Derived counts and tab membership for the shared workload list. */
function useWorkloadViews(workloads: WorkloadRunObservation[]) {
  const summary = useMemo(() => summarizeWorkloads(workloads), [workloads]);
  const views = useMemo(
    () => ({
      runningWorkloads: selectRunningWorkloads(workloads),
      activeWorkloads: selectActiveWorkloads(workloads),
      historyWorkloads: selectHistoryWorkloads(workloads),
    }),
    [workloads],
  );
  return { ...summary, ...views };
}

export interface UseBackgroundWorkReturn {
  /** Every accepted observation, including terminal and unknown history. */
  workloads: WorkloadRunObservation[];
  turnProcessGroupHandlesByWorkId: Record<string, string>;
  unreportedTurnProcessGroupWorkIds: ReadonlySet<string>;
  turnProcessGroupStatus: TurnProcessGroupListResponse["status"] | null;
  turnProcessGroupHoldRevision?: string;
  /** Running records only; the composer chip and summary read this list. */
  runningWorkloads: WorkloadRunObservation[];
  /** Running and waiting records; the overview Active tab reads this list. */
  activeWorkloads: WorkloadRunObservation[];
  /** Terminal and unknown records; the overview History tab reads this list. */
  historyWorkloads: WorkloadRunObservation[];
  activeWorkload: WorkloadRunObservation | null;
  activeWorkId: string | null;
  runningCount: number;
  waitingCount: number;
  unknownCount: number;
  /** Active (running, waiting, or unknown) jobs; zero when only history remains. */
  totalCount: number;
  /** Every observed job, including completed and failed history. */
  totalJobCount: number;
  /** Recent unknown jobs the idle OpenCode composer label reports. */
  unknownJobCount: number;
  hasActiveWork: boolean;
  hasHistory: boolean;
  isLoading: boolean;
  /** True until this session's first read settles, so a fresh empty store does
   *  not resolve the overview before its rows arrive. */
  isInitialLoading: boolean;
  /** True when the last read failed and no verified rows are available. */
  loadError: boolean;
  executeAction: (
    req: Omit<BackgroundWorkActionRequest, "work_id"> & { work_id?: string },
  ) => Promise<BackgroundWorkActionResponse>;
  setActiveWorkload: (workId: string) => void;
  fetchWorkloads: () => Promise<void>;
}

/** The workload a session-level action targets: the explicit active id when
 *  present, otherwise the first accepted row. */
function useActiveWorkload(
  workloads: WorkloadRunObservation[],
  activeWorkId: string | null,
): WorkloadRunObservation | null {
  return useMemo(() => {
    if (!activeWorkId) return workloads[0] ?? null;
    return workloads.find((w) => w.work_id === activeWorkId) ?? workloads[0] ?? null;
  }, [workloads, activeWorkId]);
}

/** Session-scoped first-read readiness, so an empty initial store does not
 *  resolve the overview before its rows arrive. */
function useInitialWorkloadReadiness(sessionId: string | null, detailActive: boolean) {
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

  const isInitialLoading =
    Boolean(detailActive && sessionId) &&
    (sessionRef.current !== sessionId || settledSessionId !== sessionId);
  const loadError = Boolean(sessionId) && failedSessionId === sessionId;

  return { isInitialLoading, loadError, settle };
}

/** Read the session-scoped store projection. */
function useSessionBackgroundWorkState(sessionId: string | null) {
  const workloads = useAppStore((state) => {
    if (!sessionId) return EMPTY_WORKLOADS;
    return state.backgroundWork.workloadsBySessionId[sessionId] ?? EMPTY_WORKLOADS;
  });
  const activeWorkId = useAppStore((state) => {
    if (!sessionId) return null;
    return state.backgroundWork.activeWorkIdBySessionId[sessionId] ?? null;
  });
  const isLoading = useAppStore((state) => {
    if (!sessionId) return false;
    return state.backgroundWork.loadingBySessionId[sessionId] ?? false;
  });
  return { workloads, activeWorkId, isLoading };
}

/** An HTTP snapshot can omit observations accepted after its request began. */
function preserveLiveWorkloads(
  snapshot: WorkloadRunObservation[],
  baseline: WorkloadRunObservation[],
  current: WorkloadRunObservation[],
): WorkloadRunObservation[] {
  const beforeRead = new Map(baseline.map((work) => [work.work_id, work]));
  const currentById = new Map(current.map((work) => [work.work_id, work]));
  const snapshotIds = new Set(snapshot.map((work) => work.work_id));
  const accepted = snapshot.map((work) => {
    const live = currentById.get(work.work_id);
    if (!live || live === beforeRead.get(work.work_id)) return work;
    // Output chunks advance retained output without a durable revision, so an
    // equal-revision live row carries data the earlier snapshot cannot.
    return live.revision >= work.revision ? live : work;
  });
  return [
    ...accepted,
    ...current.filter(
      (work) => !snapshotIds.has(work.work_id) && beforeRead.get(work.work_id) !== work,
    ),
  ];
}

async function readBackgroundWorkloads(
  store: ReturnType<typeof useAppStoreApi>,
  sessionId: string,
): Promise<boolean> {
  const generation = store.getState().beginBackgroundWorkRead(sessionId);
  const baseline =
    store.getState().backgroundWork.workloadsBySessionId[sessionId] ?? EMPTY_WORKLOADS;
  const ownsRead = () =>
    store.getState().backgroundWork.readGenerationBySessionId[sessionId] === generation;
  try {
    const response = await listBackgroundWorkloads(sessionId);
    if (!ownsRead()) return false;
    const current =
      store.getState().backgroundWork.workloadsBySessionId[sessionId] ?? EMPTY_WORKLOADS;
    store
      .getState()
      .setBackgroundWorkloads(
        sessionId,
        preserveLiveWorkloads(response.workloads ?? [], baseline, current),
      );
    store
      .getState()
      .setTurnProcessGroups(sessionId, response.turn_process_groups ?? UNKNOWN_PROCESS_GROUPS);
    return false;
  } catch {
    if (!ownsRead()) return false;
    store.getState().setBackgroundWorkLoading(sessionId, false);
    store.getState().setTurnProcessGroups(sessionId, UNKNOWN_PROCESS_GROUPS);
    return true;
  }
}

function useBackgroundWorkSubscription({
  detailActive,
  fetchWorkloads,
  sessionId,
}: {
  detailActive: boolean;
  fetchWorkloads: () => Promise<void>;
  sessionId: string | null;
}) {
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
        if (active) void fetchWorkloads();
      })
      .catch(() => {});

    return () => {
      active = false;
      subscription.unsubscribe();
    };
  }, [client, connectionStatus, detailActive, fetchWorkloads, sessionId]);
}

function useSessionWorkloadReads({
  store,
  sessionId,
  detailActive,
  wakeupHold,
  workloads,
  settle,
}: {
  store: ReturnType<typeof useAppStoreApi>;
  sessionId: string | null;
  detailActive: boolean;
  wakeupHold: ReturnType<typeof readWakeupHold>;
  workloads: WorkloadRunObservation[];
  settle: (target: string, failed: boolean) => void;
}) {
  const holdActive = wakeupHold?.state === "held" || wakeupHold?.state === "blocked";
  const currentSnapshot = useAppStore((state) =>
    sessionId ? (state.backgroundWork.turnProcessGroupsBySessionId[sessionId] ?? null) : null,
  );
  const currentResponse = holdActive
    ? (currentSnapshot ?? UNKNOWN_PROCESS_GROUPS)
    : NOT_APPLICABLE_PROCESS_GROUPS;
  const projection = useMemo(
    () => projectTurnProcessGroups(workloads, currentResponse),
    [workloads, currentResponse],
  );
  const lastFetchedSessionIdRef = useRef<string | null>(null);
  const latestFetchIdRef = useRef(0);
  const requestedHoldRevisionRef = useRef<string | null>(null);

  const fetchWorkloads = useCallback(async () => {
    if (!detailActive || !sessionId) return;
    const requestId = (latestFetchIdRef.current += 1);
    const failed = await readBackgroundWorkloads(store, sessionId);
    if (requestId !== latestFetchIdRef.current) return;
    settle(sessionId, failed);
  }, [detailActive, sessionId, settle, store]);

  useEffect(() => {
    if (!detailActive || !sessionId) {
      lastFetchedSessionIdRef.current = null;
      return;
    }
    if (lastFetchedSessionIdRef.current === sessionId) return;
    lastFetchedSessionIdRef.current = sessionId;
    void fetchWorkloads();
  }, [detailActive, sessionId, fetchWorkloads]);

  useEffect(() => {
    if (!detailActive || !sessionId || !holdActive || !currentSnapshot) {
      requestedHoldRevisionRef.current = null;
      return;
    }
    if (currentSnapshot.hold_revision === wakeupHold?.revision) {
      requestedHoldRevisionRef.current = null;
      return;
    }
    const requestKey = `${sessionId}:${wakeupHold?.revision ?? ""}`;
    if (requestedHoldRevisionRef.current === requestKey) return;
    requestedHoldRevisionRef.current = requestKey;
    void fetchWorkloads();
  }, [currentSnapshot, detailActive, fetchWorkloads, holdActive, sessionId, wakeupHold?.revision]);

  return { holdActive, currentSnapshot, projection, fetchWorkloads };
}

function useBackgroundWorkActions({
  store,
  sessionId,
  activeWorkId,
  workloads,
}: {
  store: ReturnType<typeof useAppStoreApi>;
  sessionId: string | null;
  activeWorkId: string | null;
  workloads: WorkloadRunObservation[];
}) {
  const executeAction = useCallback(
    async (
      req: Omit<BackgroundWorkActionRequest, "work_id"> & { work_id?: string },
    ): Promise<BackgroundWorkActionResponse> => {
      const targetWorkId = req.work_id || activeWorkId || (workloads[0]?.work_id ?? "");
      if (!sessionId || !targetWorkId) {
        return {
          success: false,
          work_id: targetWorkId,
          action: req.action,
          error: "No active background work target",
        };
      }
      return executeBackgroundAction(sessionId, { ...req, work_id: targetWorkId });
    },
    [sessionId, activeWorkId, workloads],
  );
  const setActiveWorkload = useCallback(
    (workId: string) => {
      if (sessionId) store.getState().setActiveBackgroundWorkload(sessionId, workId);
    },
    [sessionId, store],
  );
  return { executeAction, setActiveWorkload };
}

function useSessionAgentName(sessionId: string | null): string | null {
  return useAppStore((state) => {
    const session = sessionId ? state.taskSessions?.items?.[sessionId] : undefined;
    if (!session) return null;
    const snapshotName = session.agent_profile_snapshot?.agent_name;
    if (typeof snapshotName === "string" && snapshotName) return snapshotName;
    if (!session.agent_profile_id) return null;
    return (
      state.agentProfiles?.items?.find((profile) => profile.id === session.agent_profile_id)
        ?.agent_name ?? null
    );
  });
}

function useSessionIdle(sessionId: string | null): boolean {
  return useAppStore((state) => {
    const session = sessionId ? state.taskSessions?.items?.[sessionId] : undefined;
    return session?.state === "WAITING_FOR_INPUT" || session?.state === "IDLE";
  });
}

function useUnknownJobCount({
  sessionId,
  agentName,
  idle,
  workloads,
  commandWait,
  processDetected,
}: {
  sessionId: string | null;
  agentName: string | null;
  idle: boolean;
  workloads: WorkloadRunObservation[];
  commandWait: CommandWait | null;
  processDetected: boolean;
}): number {
  const messages = useAppStore((state) =>
    sessionId && state.messages
      ? (timelineMessages(state.messages, sessionId) ?? EMPTY_MESSAGES)
      : EMPTY_MESSAGES,
  );
  return useMemo(
    () =>
      idle
        ? countRecentUnknownWorkloads({
            agentName,
            workloads,
            messages,
            commandWait,
            processDetected,
          })
        : 0,
    [idle, agentName, workloads, messages, commandWait, processDetected],
  );
}

type UseBackgroundWorkOptions = {
  detailActive?: boolean;
  commandWait?: CommandWait | null;
  processDetected?: boolean;
};

export function useBackgroundWork(
  sessionId: string | null,
  {
    detailActive = true,
    commandWait = null,
    processDetected = false,
  }: UseBackgroundWorkOptions = {},
): UseBackgroundWorkReturn {
  const store = useAppStoreApi();
  const {
    workloads: storedWorkloads,
    activeWorkId,
    isLoading,
  } = useSessionBackgroundWorkState(sessionId);
  const rawWakeupHold = useAppStore((state) =>
    sessionId ? state.taskSessions.items[sessionId]?.metadata?.wakeup_hold : null,
  );
  const wakeupHold = readWakeupHold(rawWakeupHold);

  const { isInitialLoading, loadError, settle } = useInitialWorkloadReadiness(
    sessionId,
    detailActive,
  );

  const processGroups = useSessionWorkloadReads({
    store,
    sessionId,
    detailActive,
    wakeupHold,
    workloads: storedWorkloads,
    settle,
  });
  const workloads = processGroups.projection.workloads;
  const fetchWorkloads = processGroups.fetchWorkloads;

  useBackgroundWorkSubscription({
    detailActive,
    fetchWorkloads,
    sessionId,
  });

  const activeWorkload = useActiveWorkload(workloads, activeWorkId);

  const {
    runningCount,
    waitingCount,
    unknownCount,
    totalCount,
    totalJobCount,
    hasActiveWork,
    hasHistory,
    runningWorkloads,
    activeWorkloads,
    historyWorkloads,
  } = useWorkloadViews(workloads);
  const unknownJobCount = useUnknownJobCount({
    sessionId,
    agentName: useSessionAgentName(sessionId),
    idle: useSessionIdle(sessionId),
    workloads,
    commandWait,
    processDetected,
  });
  const { executeAction, setActiveWorkload } = useBackgroundWorkActions({
    store,
    sessionId,
    activeWorkId,
    workloads,
  });

  return {
    workloads,
    turnProcessGroupHandlesByWorkId: processGroups.projection.handleByWorkId,
    unreportedTurnProcessGroupWorkIds: processGroups.projection.unreportedWorkIds,
    turnProcessGroupStatus:
      processGroups.holdActive && processGroups.currentSnapshot
        ? processGroups.projection.status
        : null,
    turnProcessGroupHoldRevision: processGroups.holdActive
      ? processGroups.projection.holdRevision
      : undefined,
    runningWorkloads,
    activeWorkloads,
    historyWorkloads,
    activeWorkload,
    activeWorkId,
    runningCount,
    waitingCount,
    unknownCount,
    totalCount,
    totalJobCount,
    unknownJobCount,
    hasActiveWork,
    hasHistory,
    isLoading,
    isInitialLoading: isInitialLoading || (isLoading && workloads.length === 0),
    loadError,
    executeAction,
    setActiveWorkload,
    fetchWorkloads,
  };
}
