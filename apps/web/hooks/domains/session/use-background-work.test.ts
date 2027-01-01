import { describe, expect, it, vi, beforeEach } from "vitest";
import { renderHook, waitFor, act } from "@testing-library/react";
import type {
  TurnProcessGroupListResponse,
  WorkloadRunObservation,
} from "@/lib/types/background-work";
import type { BackgroundWorkState } from "@/lib/state/slices/session-runtime/types";

const SESSION_ID = "session-1";
const BUILD_WATCHER = "Build Watcher";
const listBackgroundWorkloads = vi.fn();
const executeBackgroundAction = vi.fn();

vi.mock("@/lib/api/domains/background-work-api", () => ({
  listBackgroundWorkloads: (...args: unknown[]) => listBackgroundWorkloads(...args),
  executeBackgroundAction: (...args: unknown[]) => executeBackgroundAction(...args),
}));

let storeState: Record<string, unknown>;
const beginBackgroundWorkRead = vi.fn((sessionId: string) => {
  const backgroundWork = storeState.backgroundWork as BackgroundWorkState;
  const generation = backgroundWork.nextReadGeneration ?? 1;
  backgroundWork.nextReadGeneration = generation + 1;
  backgroundWork.readGenerationBySessionId ??= {};
  backgroundWork.readGenerationBySessionId[sessionId] = generation;
  return generation;
});
const setBackgroundWorkLoading = vi.fn((sessionId: string, loading: boolean) => {
  (storeState.backgroundWork as BackgroundWorkState).loadingBySessionId[sessionId] = loading;
});
const setBackgroundWorkloads = vi.fn((sessionId: string, workloads: WorkloadRunObservation[]) => {
  storeState.backgroundWork = {
    ...((storeState.backgroundWork as Record<string, unknown>) || {}),
    workloadsBySessionId: {
      ...((storeState.backgroundWork as Record<string, Record<string, unknown>>)
        ?.workloadsBySessionId || {}),
      [sessionId]: workloads,
    },
  };
});
const setActiveBackgroundWorkload = vi.fn((sessionId: string, workId: string) => {
  storeState.backgroundWork = {
    ...((storeState.backgroundWork as Record<string, unknown>) || {}),
    activeWorkIdBySessionId: {
      ...((storeState.backgroundWork as Record<string, Record<string, unknown>>)
        ?.activeWorkIdBySessionId || {}),
      [sessionId]: workId,
    },
  };
});
const setTurnProcessGroups = vi.fn((sessionId: string, snapshot: TurnProcessGroupListResponse) => {
  const backgroundWork = storeState.backgroundWork as Record<string, unknown>;
  backgroundWork.turnProcessGroupsBySessionId = {
    ...((backgroundWork.turnProcessGroupsBySessionId as Record<string, unknown>) || {}),
    [sessionId]: snapshot,
  };
});

vi.mock("@/components/state-provider", () => ({
  useAppStore: (selector: (state: Record<string, unknown>) => unknown) =>
    selector({
      connection: { status: "disconnected" },
      taskSessions: { items: {} },
      ...storeState,
    }),
  useAppStoreApi: () => ({
    getState: () => ({
      ...storeState,
      beginBackgroundWorkRead,
      setBackgroundWorkLoading,
      setBackgroundWorkloads,
      setActiveBackgroundWorkload,
      setTurnProcessGroups,
    }),
  }),
}));

import { useBackgroundWork } from "./use-background-work";

function resetBackgroundWorkStore() {
  vi.clearAllMocks();
  storeState = {
    backgroundWork: {
      workloadsBySessionId: {},
      turnProcessGroupsBySessionId: {},
      activeWorkIdBySessionId: {},
      loadingBySessionId: {},
    },
  };
}

describe("useBackgroundWork fetching", () => {
  beforeEach(() => {
    vi.clearAllMocks();
    listBackgroundWorkloads.mockResolvedValue({ workloads: [] });
    storeState = {
      backgroundWork: {
        workloadsBySessionId: {},
        turnProcessGroupsBySessionId: {},
        activeWorkIdBySessionId: {},
        loadingBySessionId: {},
      },
    };
  });

  it("reports initial loading until the first session read settles", async () => {
    let resolveList: ((value: { workloads: WorkloadRunObservation[] }) => void) | undefined;
    listBackgroundWorkloads.mockReturnValueOnce(
      new Promise<{ workloads: WorkloadRunObservation[] }>((resolve) => {
        resolveList = resolve;
      }),
    );

    const { result } = renderHook(() => useBackgroundWork(SESSION_ID));

    expect(result.current.isInitialLoading).toBe(true);
    expect(result.current.workloads).toEqual([]);

    await act(async () => {
      resolveList?.({
        workloads: [
          {
            work_id: "work-1",
            title: BUILD_WATCHER,
            kind: "shell",
            state: "running",
            capabilities: {
              discovery: "snapshot",
              output: "stream",
              transcript: false,
              parentage: false,
              reasoning_summary: false,
              attributable_usage: false,
            },
            revision: 1,
          },
        ],
      });
    });

    await waitFor(() => {
      expect(result.current.isInitialLoading).toBe(false);
    });
    expect(result.current.workloads.map((row) => row.work_id)).toEqual(["work-1"]);
    expect(result.current.loadError).toBe(false);
  });

  it("marks a failed first read instead of treating it as verified empty", async () => {
    listBackgroundWorkloads.mockRejectedValueOnce(new Error("read failed"));

    const { result } = renderHook(() => useBackgroundWork(SESSION_ID));

    await waitFor(() => {
      expect(result.current.isInitialLoading).toBe(false);
    });
    expect(result.current.loadError).toBe(true);
    expect(result.current.workloads).toEqual([]);
  });
});

describe("useBackgroundWork request generations", () => {
  beforeEach(() => {
    vi.clearAllMocks();
    storeState = {
      backgroundWork: {
        workloadsBySessionId: {},
        turnProcessGroupsBySessionId: {},
        activeWorkIdBySessionId: {},
        loadingBySessionId: {},
      },
    };
  });

  it("does not settle readiness from an older read across A-B-A session changes", async () => {
    const pending: Array<(value: { workloads: WorkloadRunObservation[] }) => void> = [];
    listBackgroundWorkloads.mockImplementation(
      () =>
        new Promise<{ workloads: WorkloadRunObservation[] }>((resolve) => {
          pending.push(resolve);
        }),
    );

    const { result, rerender } = renderHook(
      ({ sessionId }: { sessionId: string }) => useBackgroundWork(sessionId),
      { initialProps: { sessionId: "session-a" } },
    );
    await waitFor(() => expect(pending).toHaveLength(1));

    rerender({ sessionId: "session-b" });
    await waitFor(() => expect(pending).toHaveLength(2));

    rerender({ sessionId: "session-a" });
    await waitFor(() => expect(pending).toHaveLength(3));

    await act(async () => {
      pending[0]?.({ workloads: [] });
    });
    expect(result.current.isInitialLoading).toBe(true);

    await act(async () => {
      pending[2]?.({ workloads: [] });
    });
    await waitFor(() => expect(result.current.isInitialLoading).toBe(false));
  });
});

describe("useBackgroundWork snapshot refresh", () => {
  beforeEach(resetBackgroundWorkStore);

  it("does not report initial loading without a fetched session", () => {
    const { result } = renderHook(() => useBackgroundWork(null));
    expect(result.current.isInitialLoading).toBe(false);
  });

  it("fetches workloads on mount for a session", async () => {
    const mockWorkloads: WorkloadRunObservation[] = [
      {
        work_id: "work-1",
        title: BUILD_WATCHER,
        kind: "shell",
        state: "running",
        capabilities: {
          discovery: "snapshot",
          output: "stream",
          transcript: false,
          parentage: false,
          reasoning_summary: false,
          attributable_usage: false,
        },
        revision: 1,
      },
    ];
    listBackgroundWorkloads.mockResolvedValueOnce({ workloads: mockWorkloads });

    renderHook(() => useBackgroundWork(SESSION_ID));

    await waitFor(() => {
      expect(listBackgroundWorkloads).toHaveBeenCalledWith(SESSION_ID);
      expect(setBackgroundWorkloads).toHaveBeenCalledWith(SESSION_ID, mockWorkloads);
    });
  });
});

describe("useBackgroundWork held process-group refresh", () => {
  beforeEach(resetBackgroundWorkStore);

  it("refreshes the process-group snapshot when a hold is set", async () => {
    listBackgroundWorkloads
      .mockResolvedValueOnce({
        workloads: [],
        turn_process_groups: { status: "not_applicable" },
      })
      .mockResolvedValueOnce({
        workloads: [],
        turn_process_groups: {
          status: "known",
          hold_revision: "hold-1",
          groups: [
            {
              handle: "opaque-handle",
              command: "sleep 31",
              started_at: "2026-12-24T20:00:00Z",
              stop_available: true,
            },
          ],
        },
      });

    const { result, rerender } = renderHook(
      (_props: { version: number }) => useBackgroundWork(SESSION_ID),
      { initialProps: { version: 0 } },
    );
    await waitFor(() => expect(listBackgroundWorkloads).toHaveBeenCalledTimes(1));
    expect(result.current.turnProcessGroupStatus).toBeNull();

    storeState.taskSessions = {
      items: {
        [SESSION_ID]: {
          metadata: {
            wakeup_hold: {
              revision: "hold-1",
              state: "held",
            },
          },
        },
      },
    };
    rerender({ version: 1 });

    await waitFor(() => expect(listBackgroundWorkloads).toHaveBeenCalledTimes(2));
    await waitFor(() =>
      expect(setTurnProcessGroups).toHaveBeenLastCalledWith(
        SESSION_ID,
        expect.objectContaining({ status: "known", hold_revision: "hold-1" }),
      ),
    );
    rerender({ version: 2 });
    await waitFor(() => {
      expect(result.current.turnProcessGroupStatus).toBe("known");
    });
    expect(result.current.workloads.map((work) => work.work_id)).toEqual([
      "turn-process-group:opaque-handle",
    ]);
  });
});

describe("useBackgroundWork shared process-group snapshots", () => {
  beforeEach(resetBackgroundWorkStore);

  it("shares the winning held process-group snapshot between chip and panel hooks", async () => {
    storeState.taskSessions = {
      items: {
        [SESSION_ID]: {
          metadata: {
            wakeup_hold: { revision: "hold-1", state: "held" },
          },
        },
      },
    };
    const pending: Array<
      (value: {
        workloads: WorkloadRunObservation[];
        turn_process_groups: TurnProcessGroupListResponse;
      }) => void
    > = [];
    listBackgroundWorkloads.mockImplementation(
      () =>
        new Promise((resolve) => {
          pending.push(resolve);
        }),
    );
    const chip = renderHook(() => useBackgroundWork(SESSION_ID));
    const panel = renderHook(() => useBackgroundWork(SESSION_ID));
    await waitFor(() => expect(pending).toHaveLength(2));

    await act(async () => {
      pending[0]?.({
        workloads: [],
        turn_process_groups: { status: "known", hold_revision: "hold-1", groups: [] },
      });
    });
    await act(async () => {
      pending[1]?.({
        workloads: [],
        turn_process_groups: {
          status: "known",
          hold_revision: "hold-1",
          groups: [
            {
              handle: "opaque-handle",
              command: "sleep 31",
              started_at: "2026-12-24T20:00:00Z",
              stop_available: true,
            },
          ],
        },
      });
    });
    chip.rerender();
    panel.rerender();

    expect(chip.result.current.turnProcessGroupStatus).toBe("known");
    expect(panel.result.current.turnProcessGroupStatus).toBe("known");
    expect(chip.result.current.workloads.map((work) => work.work_id)).toEqual([
      "turn-process-group:opaque-handle",
    ]);
    expect(panel.result.current.workloads.map((work) => work.work_id)).toEqual([
      "turn-process-group:opaque-handle",
    ]);
  });
});

describe("useBackgroundWork calculations", () => {
  it("calculates counts and active workload correctly", () => {
    const mockWorkloads: WorkloadRunObservation[] = [
      {
        work_id: "work-1",
        title: BUILD_WATCHER,
        kind: "shell",
        state: "running",
        capabilities: {
          discovery: "snapshot",
          output: "stream",
          transcript: false,
          parentage: false,
          reasoning_summary: false,
          attributable_usage: false,
        },
        revision: 1,
      },
      {
        work_id: "work-2",
        title: "Subagent Task",
        kind: "subagent",
        state: "waiting",
        capabilities: {
          discovery: "snapshot",
          output: "stream",
          transcript: true,
          parentage: true,
          reasoning_summary: true,
          attributable_usage: true,
        },
        revision: 1,
      },
    ];

    storeState.backgroundWork = {
      workloadsBySessionId: {
        [SESSION_ID]: mockWorkloads,
      },
      turnProcessGroupsBySessionId: {},
      activeWorkIdBySessionId: {
        [SESSION_ID]: "work-2",
      },
      loadingBySessionId: {},
    };

    const { result } = renderHook(() => useBackgroundWork(SESSION_ID));

    expect(result.current.totalCount).toBe(2);
    expect(result.current.runningCount).toBe(1);
    expect(result.current.waitingCount).toBe(1);
    expect(result.current.unknownCount).toBe(0);
    expect(result.current.totalJobCount).toBe(2);
    expect(result.current.runningWorkloads.map((w) => w.work_id)).toEqual(["work-1"]);
    expect(result.current.activeWorkloads.map((w) => w.work_id)).toEqual(["work-1", "work-2"]);
    expect(result.current.historyWorkloads).toEqual([]);
    expect(result.current.hasActiveWork).toBe(true);
    expect(result.current.activeWorkload?.work_id).toBe("work-2");
  });
});

describe("useBackgroundWork history views", () => {
  it("counts recent unknown jobs when only the timeline holds the history", () => {
    resetBackgroundWorkStore();
    storeState.taskSessions = {
      items: {
        [SESSION_ID]: {
          state: "WAITING_FOR_INPUT",
          agent_profile_snapshot: { agent_name: "opencode-acp" },
        },
      },
    };
    storeState.messages = {
      bySession: {},
      timelineBySession: {
        [SESSION_ID]: {
          readerMessages: [{ author_type: "user", created_at: "2026-01-01T10:00:00Z" }],
        },
      },
    };
    storeState.backgroundWork = {
      ...(storeState.backgroundWork as Record<string, unknown>),
      workloadsBySessionId: {
        [SESSION_ID]: [
          {
            work_id: "work-1",
            title: "CI poller",
            kind: "shell",
            state: "unknown",
            started_at: "2026-01-01T10:00:01Z",
            revision: 1,
          },
        ],
      },
    };

    const { result } = renderHook(() => useBackgroundWork(SESSION_ID));

    expect(result.current.unknownJobCount).toBe(1);
  });

  it("counts unknown activity separately and keeps terminal history", () => {
    storeState.backgroundWork = {
      workloadsBySessionId: {
        [SESSION_ID]: [
          {
            work_id: "work-1",
            title: "CI poller",
            kind: "shell",
            state: "unknown",
            capabilities: {
              discovery: "events_only",
              output: "none",
              transcript: false,
              parentage: false,
              reasoning_summary: false,
              attributable_usage: false,
            },
            revision: 1,
          },
          {
            work_id: "work-2",
            title: "Local tests",
            kind: "shell",
            state: "completed",
            capabilities: {
              discovery: "events_only",
              output: "none",
              transcript: false,
              parentage: false,
              reasoning_summary: false,
              attributable_usage: false,
            },
            revision: 2,
          },
        ],
      },
      turnProcessGroupsBySessionId: {},
      activeWorkIdBySessionId: {},
      loadingBySessionId: {},
    };

    const { result } = renderHook(() => useBackgroundWork(SESSION_ID));

    expect(result.current.unknownCount).toBe(1);
    expect(result.current.runningCount).toBe(0);
    expect(result.current.totalCount).toBe(1);
    expect(result.current.totalJobCount).toBe(2);
    expect(result.current.runningWorkloads).toEqual([]);
    expect(result.current.activeWorkloads).toEqual([]);
    expect(result.current.historyWorkloads.map((w) => w.work_id)).toEqual(["work-1", "work-2"]);
    expect(result.current.hasActiveWork).toBe(true);
    expect(result.current.hasHistory).toBe(true);
  });
});

describe("useBackgroundWork actions", () => {
  it("executes background action with target workload", async () => {
    executeBackgroundAction.mockResolvedValueOnce({
      success: true,
      work_id: "work-1",
      action: "stop",
    });

    storeState.backgroundWork = {
      workloadsBySessionId: {
        [SESSION_ID]: [
          {
            work_id: "work-1",
            title: BUILD_WATCHER,
            kind: "shell",
            state: "running",
            capabilities: {
              discovery: "snapshot",
              output: "stream",
              transcript: false,
              parentage: false,
              reasoning_summary: false,
              attributable_usage: false,
            },
            revision: 1,
          },
        ],
      },
      turnProcessGroupsBySessionId: {},
      activeWorkIdBySessionId: {
        [SESSION_ID]: "work-1",
      },
      loadingBySessionId: {},
    };

    const { result } = renderHook(() => useBackgroundWork(SESSION_ID));

    let actionRes;
    await act(async () => {
      actionRes = await result.current.executeAction({ action: "stop" });
    });

    expect(executeBackgroundAction).toHaveBeenCalledWith(SESSION_ID, {
      work_id: "work-1",
      action: "stop",
    });
    expect(actionRes).toEqual({ success: true, work_id: "work-1", action: "stop" });
  });
});
