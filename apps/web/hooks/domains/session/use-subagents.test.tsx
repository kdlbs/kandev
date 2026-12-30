import type { ReactNode } from "react";
import { act, cleanup, renderHook, waitFor } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { StateProvider, useAppStoreApi } from "@/components/state-provider";
import { defaultState } from "@/lib/state/default-state";
import type { SubagentRun } from "@/lib/types/subagent-run";
import type { WorkloadRunObservation } from "@/lib/types/background-work";
import type { WebSocketClient } from "@/lib/ws/client";
import { getWebSocketClient, setWebSocketClient } from "@/lib/ws/connection";
import { sessionId, taskId } from "@/lib/types/ids";
import { useSubagents } from "./use-subagents";

const { listSubagents } = vi.hoisted(() => ({ listSubagents: vi.fn() }));

vi.mock("@/lib/api/domains/subagent-api", () => ({
  listSubagents: (...args: unknown[]) => listSubagents(...args),
  listSubagentMessages: vi.fn(),
}));

const SESSION_ID = "session-1";
const CARD_TIME = "2026-12-30T10:00:00Z";

function run(id: string, overrides: Partial<SubagentRun> = {}): SubagentRun {
  return {
    tool_call_id: id,
    title: id,
    is_async: false,
    observed_at: CARD_TIME,
    updated_at: CARD_TIME,
    has_details: false,
    ...overrides,
  };
}

function deferred<T>() {
  let resolve!: (value: T) => void;
  let reject!: (reason?: unknown) => void;
  const promise = new Promise<T>((done, fail) => {
    resolve = done;
    reject = fail;
  });
  return { promise, resolve, reject };
}

function makeWrapper(status: "connected" | "disconnected" = "disconnected") {
  const initialState = {
    connection: { ...defaultState.connection, status },
  };
  return function Wrapper({ children }: { children: ReactNode }) {
    return <StateProvider initialState={initialState}>{children}</StateProvider>;
  };
}

const originalClient = getWebSocketClient();

beforeEach(() => {
  vi.clearAllMocks();
  setWebSocketClient(null);
});

afterEach(() => {
  cleanup();
  setWebSocketClient(originalClient);
});

describe("useSubagents shared requests", () => {
  it("shares one in-flight request between several consumers and joins workloads", async () => {
    const response = deferred<{ subagents: SubagentRun[] }>();
    listSubagents.mockReturnValueOnce(response.promise);
    const { result } = renderHook(
      () => ({
        first: useSubagents(SESSION_ID),
        second: useSubagents(SESSION_ID),
        store: useAppStoreApi(),
      }),
      { wrapper: makeWrapper() },
    );

    await waitFor(() => expect(listSubagents).toHaveBeenCalledTimes(1));
    expect(listSubagents).toHaveBeenCalledWith(SESSION_ID);
    expect(result.current.first.isInitialLoading).toBe(true);
    expect(result.current.second.isInitialLoading).toBe(true);

    await act(async () => {
      response.resolve({ subagents: [run("call-1")] });
    });
    await waitFor(() => expect(result.current.first.isInitialLoading).toBe(false));
    expect(result.current.second.isInitialLoading).toBe(false);
    expect(result.current.first.agents.map((agent) => agent.id)).toEqual(["call-1"]);
    expect(result.current.second.agents.map((agent) => agent.id)).toEqual(["call-1"]);
    expect(listSubagents).toHaveBeenCalledTimes(1);

    const workload: WorkloadRunObservation = {
      work_id: "work-1",
      kind: "subagent",
      title: "Running agent",
      state: "running",
      source_call_id: "call-1",
      capabilities: {
        discovery: "events_only",
        output: "none",
        transcript: true,
        parentage: false,
        reasoning_summary: false,
        attributable_usage: false,
      },
      revision: 1,
    };
    act(() => result.current.store.getState().updateBackgroundWorkload(SESSION_ID, workload));
    await waitFor(() => expect(result.current.first.agents[0]?.state).toBe("running"));
    expect(result.current.first.counts).toEqual({ running: 1, failed: 0 });
  });
});

describe("useSubagents reload errors", () => {
  it("keeps previous rows when a reload fails and clears the error on success", async () => {
    listSubagents.mockResolvedValueOnce({ subagents: [run("call-old")] });
    const { result } = renderHook(
      () => ({ subagents: useSubagents(SESSION_ID), store: useAppStoreApi() }),
      { wrapper: makeWrapper() },
    );
    await waitFor(() => expect(result.current.subagents.agents).toHaveLength(1));

    listSubagents.mockRejectedValueOnce(new Error("network down"));
    await act(async () => {
      await result.current.subagents.reload();
    });
    expect(result.current.subagents.agents.map((agent) => agent.id)).toEqual(["call-old"]);
    expect(result.current.subagents.loadError).toBe(true);
    expect(result.current.subagents.isInitialLoading).toBe(false);

    listSubagents.mockResolvedValueOnce({ subagents: [run("call-new")] });
    await act(async () => {
      await result.current.subagents.reload();
    });
    expect(result.current.subagents.agents.map((agent) => agent.id)).toEqual(["call-new"]);
    expect(result.current.subagents.loadError).toBe(false);
  });
});

describe("useSubagents snapshot races", () => {
  it("does not let a list response started before a live update undo the update", async () => {
    const response = deferred<{ subagents: SubagentRun[] }>();
    listSubagents.mockReturnValueOnce(response.promise);
    const { result } = renderHook(
      () => ({ subagents: useSubagents(SESSION_ID), store: useAppStoreApi() }),
      { wrapper: makeWrapper() },
    );
    await waitFor(() => expect(listSubagents).toHaveBeenCalledTimes(1));

    const live = run("call-1", {
      title: "Live title",
      updated_at: "2026-12-30T10:05:00Z",
      result_preview: "live result",
      source_message_id: "msg-live",
    });
    act(() => result.current.store.getState().upsertSubagentRun(SESSION_ID, live));

    await act(async () => {
      response.resolve({
        subagents: [
          run("call-1", {
            title: "Stale title",
            updated_at: CARD_TIME,
            result_preview: "stale result",
            source_message_id: "msg-stale",
          }),
        ],
      });
    });
    await waitFor(() => expect(result.current.subagents.isInitialLoading).toBe(false));
    const stored = result.current.store
      .getState()
      .subagents.runsBySessionId[SESSION_ID]?.find((row) => row.tool_call_id === "call-1");
    expect(stored).toMatchObject({
      title: "Live title",
      result_preview: "live result",
      source_message_id: "msg-live",
    });
  });
});

describe("useSubagents reads that overlap the subscription", () => {
  it("reads again when the subscription becomes ready during the first read", async () => {
    const first = deferred<{ subagents: SubagentRun[] }>();
    const ready = deferred<void>();
    setWebSocketClient({
      subscribeSessionWithReady: () => ({ ready: ready.promise, unsubscribe: vi.fn() }),
    } as unknown as WebSocketClient);
    const finished = run("call-1", {
      updated_at: "2026-12-30T10:05:00Z",
      agent_status: "completed",
      duration_ms: 2000,
    });
    listSubagents
      .mockReturnValueOnce(first.promise)
      .mockResolvedValueOnce({ subagents: [finished] });
    const { result } = renderHook(
      () => ({ panel: useSubagents(SESSION_ID), chip: useSubagents(SESSION_ID) }),
      { wrapper: makeWrapper("connected") },
    );
    await waitFor(() => expect(listSubagents).toHaveBeenCalledTimes(1));
    await act(async () => ready.resolve());
    await act(async () => first.resolve({ subagents: [run("call-1")] }));
    await waitFor(() => expect(result.current.panel.agents[0]?.durationMs).toBe(2000));
    expect(listSubagents).toHaveBeenCalledTimes(2);
  });

  it("prefers a list row that is newer than the live row", async () => {
    const response = deferred<{ subagents: SubagentRun[] }>();
    listSubagents.mockReturnValueOnce(response.promise);
    const { result } = renderHook(
      () => ({ subagents: useSubagents(SESSION_ID), store: useAppStoreApi() }),
      { wrapper: makeWrapper() },
    );
    await waitFor(() => expect(listSubagents).toHaveBeenCalledTimes(1));
    act(() => result.current.store.getState().upsertSubagentRun(SESSION_ID, run("call-1")));
    await act(async () =>
      response.resolve({
        subagents: [run("call-1", { updated_at: "2026-12-30T10:05:00Z", duration_ms: 2000 })],
      }),
    );
    await waitFor(() => expect(result.current.subagents.agents[0]?.durationMs).toBe(2000));
  });
});

describe("useSubagents reconnect", () => {
  it("reloads after the session subscription reconnects", async () => {
    const firstReady = deferred<void>();
    const reconnectedReady = deferred<void>();
    const readiness = [firstReady, reconnectedReady];
    let index = 0;
    const unsubscribe = vi.fn();
    const subscribeSessionWithReady = vi.fn(() => ({
      ready: readiness[index++]!.promise,
      unsubscribe,
    }));
    setWebSocketClient({ subscribeSessionWithReady } as unknown as WebSocketClient);
    listSubagents
      .mockResolvedValueOnce({ subagents: [] })
      .mockResolvedValueOnce({ subagents: [] })
      .mockResolvedValueOnce({ subagents: [run("call-reconnected")] });

    const { result } = renderHook(
      () => ({ subagents: useSubagents(SESSION_ID), store: useAppStoreApi() }),
      { wrapper: makeWrapper("connected") },
    );
    await waitFor(() => expect(listSubagents).toHaveBeenCalledTimes(1));
    await act(async () => firstReady.resolve());
    await waitFor(() => expect(listSubagents).toHaveBeenCalledTimes(2));

    act(() => result.current.store.getState().setConnectionStatus("reconnecting"));
    act(() => result.current.store.getState().setConnectionStatus("connected"));
    await waitFor(() => expect(subscribeSessionWithReady).toHaveBeenCalledTimes(2));
    expect(unsubscribe).toHaveBeenCalledTimes(1);

    await act(async () => reconnectedReady.resolve());
    await waitFor(() =>
      expect(result.current.subagents.agents.map((agent) => agent.id)).toEqual([
        "call-reconnected",
      ]),
    );
  });
});

describe("useSubagents pending requests", () => {
  it("keeps agents running while a permission request holds the turn open", async () => {
    listSubagents.mockResolvedValue({
      subagents: [run("call-1", { tool_status: "in_progress" })],
    });
    const { result } = renderHook(
      () => ({ subagents: useSubagents(SESSION_ID), store: useAppStoreApi() }),
      { wrapper: makeWrapper() },
    );
    await waitFor(() => expect(result.current.subagents.agents).toHaveLength(1));
    const session = {
      id: sessionId(SESSION_ID),
      task_id: taskId("task-1"),
      state: "WAITING_FOR_INPUT",
      started_at: CARD_TIME,
      updated_at: CARD_TIME,
    } as const;

    act(() => result.current.store.getState().setTaskSession(session));
    expect(result.current.subagents.agents[0]?.state).toBe("unknown");

    act(() =>
      result.current.store.getState().setTaskSession({ ...session, pending_action: "permission" }),
    );
    expect(result.current.subagents.agents[0]?.state).toBe("running");
  });
});
