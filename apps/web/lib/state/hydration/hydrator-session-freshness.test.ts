import { describe, expect, it } from "vitest";
import { produce } from "immer";
import { defaultState } from "@/lib/state/default-state";
import type { AppState, HydrationState } from "@/lib/state/store";
import type { TaskSession } from "@/lib/types/http";
import { getBackendConfig } from "@/lib/config";
import { hydrateState } from "./hydrator";

const EARLIER = "2026-10-26T01:11:12.552000000Z";
const LATER = "2026-10-26T01:11:14.070603526Z";

function session(state: TaskSession["state"], updatedAt = LATER): TaskSession {
  return { id: "session", task_id: "task", state, updated_at: updatedAt } as TaskSession;
}

function hydrate(live: TaskSession, incoming: TaskSession) {
  const state = structuredClone(defaultState) as AppState;
  state.taskSessions.items[live.id] = live;
  state.taskSessionsByTask.itemsByTaskId[live.task_id] = [live];
  return produce(state, (draft) => {
    hydrateState(draft, {
      taskSessions: { items: { [incoming.id]: incoming } },
      taskSessionsByTask: { itemsByTaskId: { [incoming.task_id]: [incoming] } },
    } as Partial<AppState>);
  });
}

it("recognizes a legacy boot window but not a live-only message cache", () => {
  const state = structuredClone(defaultState) as AppState;
  const live = {
    isLoading: false,
    hasMore: true,
    oldestCursor: "oldest",
    isLoadingMore: false,
    historyInitialized: false,
  };
  const legacy = { ...live };
  Reflect.deleteProperty(legacy, "historyInitialized");
  Reflect.deleteProperty(legacy, "isLoadingMore");
  const result = produce(state, (draft) => {
    hydrateState(draft, {
      messages: {
        bySession: { session: [], live: [] },
        metaBySession: { session: legacy, live },
      },
    });
  });
  expect(result.messages.metaBySession.session.historyInitialized).toBe(true);
  expect(result.messages.metaBySession.live.historyInitialized).toBe(false);
});

it("only seeds matching boot history once and keeps the raw cache uninitialized", () => {
  const state = structuredClone(defaultState) as AppState;
  const live = session("RUNNING");
  state.taskSessions.items[live.id] = live;
  const seed = (id: string, before: string): HydrationState => ({
    tasks: { ...state.tasks, activeSessionId: live.id, activeTaskId: live.task_id },
    timelineBoot: {
      sessionId: id,
      window: {
        projection: "timeline_v1",
        before,
        has_more: true,
        rows: [],
        pending_actions: [],
        context: {},
      },
    },
  });
  const apply = (source: AppState, id: string, before: string) =>
    produce(source, (draft) => hydrateState(draft, seed(id, before)));
  const foreign = apply(state, "foreign", "wrong");
  expect(foreign.messages.timelineBySession?.session).toBeUndefined();
  const hydrated = apply(foreign, live.id, "current");
  expect(hydrated.messages.timelineBySession?.session.before).toBe("current");
  expect(hydrated.messages.bySession.session).toBeUndefined();
  expect(apply(hydrated, live.id, "stale").messages.timelineBySession?.session.before).toBe(
    "current",
  );
});

// @covers AC-UI-SESSION-REFRESH-EFFICIENCY-001.2
describe("session hydration freshness", () => {
  it("keeps a settled live session when optional enrichment returns an old starting row", () => {
    const live = session("WAITING_FOR_INPUT");
    const result = hydrate(live, session("STARTING", EARLIER));
    expect(result.taskSessions.items.session).toMatchObject(live);
    expect(result.taskSessionsByTask.itemsByTaskId.task[0]).toMatchObject(live);
  });

  it("does not seed a settled turn boundary from a rejected old session", () => {
    const result = hydrate(session("RUNNING"), session("WAITING_FOR_INPUT", EARLIER));
    expect(result.taskSessions.items.session.state).toBe("RUNNING");
    expect(result.taskSessionsByTask.itemsByTaskId.task[0].state).toBe("RUNNING");
    expect(result.turns.settledBoundaryBySession.session).toBeUndefined();
  });

  it("keeps the canonical state for stale by-task-only hydration", () => {
    const live = session("WAITING_FOR_INPUT");
    const state = structuredClone(defaultState) as AppState;
    state.taskSessions.items[live.id] = live;
    state.taskSessionsByTask.itemsByTaskId[live.task_id] = [live];
    const result = produce(state, (draft) => {
      hydrateState(draft, {
        taskSessionsByTask: {
          itemsByTaskId: { task: [session("STARTING", EARLIER)] },
          loadingByTaskId: {},
          loadedByTaskId: {},
        },
      } as Partial<AppState>);
    });
    expect(result.taskSessionsByTask.itemsByTaskId.task[0]).toMatchObject(live);
    expect(result.taskSessions.authoritativeBySessionId?.session).toBeUndefined();
  });

  it("does not mark a stale older workflow snapshot rejected after a newer live partial row", () => {
    const live = session("RUNNING");
    const stale = {
      ...session("STARTING", EARLIER),
      metadata: { workflow_replacement: true },
    } as unknown as TaskSession;
    const state = structuredClone(defaultState) as AppState;
    state.taskSessions.items[live.id] = live;
    state.taskSessionsByTask.itemsByTaskId[live.task_id] = [live];
    const result = produce(state, (draft) => {
      hydrateState(draft, {
        taskSessions: { items: { [stale.id]: stale } },
        taskSessionsByTask: {
          itemsByTaskId: { [stale.task_id]: [stale] },
          loadedByTaskId: { [stale.task_id]: true },
          loadingByTaskId: {},
        },
      } as Partial<AppState>);
    });

    expect(result.taskSessions.items.session).toMatchObject(live);
    expect(result.taskSessionsByTask.itemsByTaskId.task[0]).toMatchObject(live);
    expect(result.taskSessions.authoritativeBySessionId?.session).toBeUndefined();
  });
});

describe("session hydration by-task authority", () => {
  it("accepts newer by-task-only full data and marks it authoritative", () => {
    const live = session("RUNNING", EARLIER);
    const incoming = {
      ...session("WAITING_FOR_INPUT"),
      metadata: { workflow_replacement: true },
    } as unknown as TaskSession;
    const state = structuredClone(defaultState) as AppState;
    state.taskSessions.items[live.id] = live;
    state.taskSessionsByTask.itemsByTaskId[live.task_id] = [live];
    const result = produce(state, (draft) => {
      hydrateState(draft, {
        taskSessionsByTask: {
          itemsByTaskId: { [incoming.task_id]: [incoming] },
          loadingByTaskId: {},
          loadedByTaskId: {},
        },
      } as Partial<AppState>);
    });

    expect(result.taskSessions.items.session).toMatchObject({
      state: "WAITING_FOR_INPUT",
      metadata: { workflow_replacement: true },
    });
    expect(result.taskSessionsByTask.itemsByTaskId.task[0]).toMatchObject({
      state: "WAITING_FOR_INPUT",
      metadata: { workflow_replacement: true },
    });
    expect(result.taskSessions.authoritativeBySessionId?.session).toBe(true);
  });

  it("does not promote removed hydrated rows and clears their authority marker", () => {
    const removed = session("RUNNING");
    const state = structuredClone(defaultState) as AppState;
    state.taskSessions.confirmedRemovals = {
      backend: getBackendConfig().apiBaseUrl,
      ids: { session: true },
    };
    state.taskSessions.authoritativeBySessionId = { session: true };
    const result = produce(state, (draft) => {
      hydrateState(draft, {
        taskSessions: { items: { [removed.id]: removed } },
        taskSessionsByTask: {
          itemsByTaskId: { [removed.task_id]: [removed] },
          loadingByTaskId: {},
          loadedByTaskId: { [removed.task_id]: true },
        },
      } as Partial<AppState>);
    });

    expect(result.taskSessions.items.session).toBeUndefined();
    expect(result.taskSessionsByTask.itemsByTaskId.task).toEqual([]);
    expect(result.taskSessions.authoritativeBySessionId?.session).toBeUndefined();
  });
});

describe("session hydration authority markers", () => {
  it("marks hydrated fetched rows without promoting existing partial rows or input markers", () => {
    const partial = {
      id: "partial",
      task_id: "task",
      state: "STARTING",
      started_at: LATER,
      updated_at: LATER,
      metadata: { workflow_replacement: true },
    } as unknown as TaskSession;
    const fetched = {
      id: "fetched",
      task_id: "task",
      state: "WAITING_FOR_INPUT",
      started_at: LATER,
      updated_at: LATER,
    } as unknown as TaskSession;
    const state = structuredClone(defaultState) as AppState;
    state.taskSessions.items[partial.id] = partial;
    state.taskSessions.authoritativeBySessionId = { existing: true };
    state.taskSessionsByTask.itemsByTaskId.task = [partial];

    const result = produce(state, (draft) => {
      hydrateState(draft, {
        taskSessions: {
          items: {},
          authoritativeBySessionId: { forged: true },
        },
        taskSessionsByTask: {
          itemsByTaskId: { task: [fetched] },
          loadingByTaskId: {},
          loadedByTaskId: { task: true },
        },
      } as Partial<AppState>);
    });

    expect(result.taskSessions.authoritativeBySessionId).toEqual({
      existing: true,
      fetched: true,
    });
    expect(result.taskSessions.authoritativeBySessionId?.partial).toBeUndefined();
    expect(result.taskSessions.authoritativeBySessionId?.forged).toBeUndefined();
  });

  it("preserves sub-millisecond ordering", () => {
    const live = session("RUNNING", "2026-10-26T01:11:14.000000002Z");
    const result = hydrate(live, session("STARTING", "2026-10-26T01:11:14.000000001Z"));
    expect(result.taskSessions.items.session).toMatchObject(live);
  });

  it("accepts a newer legitimate restart", () => {
    const incoming = { ...session("STARTING"), agent_execution_id: "replacement" };
    const result = hydrate(session("WAITING_FOR_INPUT", EARLIER), incoming);
    expect(result.taskSessions.items.session).toMatchObject(incoming);
    expect(result.taskSessionsByTask.itemsByTaskId.task[0]).toMatchObject(incoming);
  });

  it("retains equal-timestamp and timestamp-free hydration behavior", () => {
    expect(
      hydrate(session("STARTING"), session("WAITING_FOR_INPUT")).taskSessions.items.session.state,
    ).toBe("WAITING_FOR_INPUT");
    expect(
      hydrate(session("STARTING", ""), session("WAITING_FOR_INPUT", "")).taskSessions.items.session
        .state,
    ).toBe("WAITING_FOR_INPUT");
  });
});
