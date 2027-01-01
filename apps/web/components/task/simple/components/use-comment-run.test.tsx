import { act, renderHook, waitFor } from "@testing-library/react";
import { beforeEach, describe, expect, it, vi } from "vitest";
import type { RunDetail } from "@/lib/api/domains/office-runs-api";
import type { BackendMessageMap } from "@/lib/types/backend";
import { registerRunHandlers } from "@/lib/ws/handlers/run";
import { useCommentRun } from "./use-comment-run";

const state = vi.hoisted(() => ({
  connectionStatus: "connected",
  readyCallbacks: [] as (() => void)[],
}));
const api = vi.hoisted(() => ({ getRunDetail: vi.fn() }));
const clients = vi.hoisted(() => ({ active: { subscribeRun: vi.fn() } }));

function makeRunDetail(): RunDetail {
  return {
    id: "run-1",
    id_short: "run-1",
    agent_id: "agent-1",
    reason: "",
    status: "claimed",
    requested_at: "2026-12-02T10:42:00Z",
    costs: { input_tokens: 0, output_tokens: 0, cached_tokens: 0, cost_subcents: 0 },
    session: {},
    invocation: {},
    runtime: { capabilities: {}, input_snapshot: {}, skills: [] },
    tasks_touched: [],
    events: [],
  };
}

vi.mock("@/components/state-provider", () => ({
  useAppStore: (selector: (value: { connection: { status: string } }) => unknown) =>
    selector({ connection: { status: state.connectionStatus } }),
}));
vi.mock("@/lib/api/domains/office-runs-api", () => api);
vi.mock("@/lib/ws/connection", () => ({
  useWebSocketClient: () => clients.active,
}));

function deferred<T>() {
  let resolve!: (value: T) => void;
  const promise = new Promise<T>((res) => {
    resolve = res;
  });
  return { promise, resolve };
}

function emitRunEvent(eventType: string, seq: number) {
  const handlers = registerRunHandlers();
  const handler = handlers["run.event.appended"];
  handler?.({
    type: "notification",
    action: "run.event.appended",
    payload: {
      run_id: "run-1",
      event: {
        seq,
        event_type: eventType,
        level: eventType === "error" ? "error" : "info",
        payload: "{}",
        created_at: "2026-12-02T10:42:03Z",
      },
    },
  } as BackendMessageMap["run.event.appended"]);
}

describe("useCommentRun", () => {
  beforeEach(() => {
    state.connectionStatus = "connected";
    state.readyCallbacks = [];
    api.getRunDetail.mockReset();
    clients.active = {
      subscribeRun: vi.fn((_runId: string, onReady?: () => void) => {
        if (onReady) state.readyCallbacks.push(onReady);
        return vi.fn();
      }),
    };
  });

  it("attaches live events before fetching the post-ack snapshot", async () => {
    const snapshot = deferred<RunDetail>();
    api.getRunDetail.mockReturnValue(snapshot.promise);
    const { result } = renderHook(() => useCommentRun("agent-1", "run-1", "claimed"));

    expect(api.getRunDetail).not.toHaveBeenCalled();
    expect(clients.active.subscribeRun).toHaveBeenCalledOnce();
    act(() => emitRunEvent("runtime.action", 1));
    expect(result.current.events.map((event) => event.event_type)).toEqual(["runtime.action"]);

    act(() => state.readyCallbacks[0]?.());
    expect(api.getRunDetail).toHaveBeenCalledOnce();
    act(() => emitRunEvent("error", 2));
    expect(result.current.status).toBe("claimed");

    await act(async () => {
      snapshot.resolve(makeRunDetail());
      await snapshot.promise;
    });
    expect(result.current.events.map((event) => event.event_type)).toEqual([
      "runtime.action",
      "error",
    ]);
  });

  it("requests a fresh snapshot after each reconnect acknowledgement", async () => {
    api.getRunDetail.mockResolvedValue(makeRunDetail());
    const { rerender } = renderHook(() => useCommentRun("agent-1", "run-1", "claimed"));

    expect(api.getRunDetail).not.toHaveBeenCalled();
    act(() => state.readyCallbacks[0]?.());
    await waitFor(() => expect(api.getRunDetail).toHaveBeenCalledTimes(1));

    state.connectionStatus = "disconnected";
    rerender();
    state.connectionStatus = "connected";
    rerender();
    act(() => state.readyCallbacks[0]?.());
    await waitFor(() => expect(api.getRunDetail).toHaveBeenCalledTimes(2));
  });
});
