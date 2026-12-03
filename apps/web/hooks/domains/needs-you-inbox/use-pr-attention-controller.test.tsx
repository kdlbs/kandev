import { act, cleanup, renderHook, waitFor } from "@testing-library/react";
import { afterEach, beforeEach, expect, it, vi } from "vitest";
import { StateProvider, useAppStoreApi } from "@/components/state-provider";
import { defaultFeatureFlags } from "@/lib/state/slices/features/types";
import { attentionPage } from "@/lib/state/slices/pr-attention/test-helpers";
import { ApiError } from "@/lib/api/client";
import type { ConnectionStatus } from "@/lib/types/connection";
const api = vi.hoisted(() => ({ list: vi.fn(), refresh: vi.fn(), boot: vi.fn() }));
vi.mock("@/lib/api/domains/pr-attention-api", () => ({
  listPRAttention: api.list,
  refreshPRAttention: api.refresh,
}));
vi.mock("@/src/boot-payload", () => ({ readBootPayload: api.boot }));

type WsHandler = () => void;
const wsMocks = vi.hoisted(() => ({
  handlers: new Map<string, Set<WsHandler>>(),
}));
function emitWsEvent(type: string) {
  for (const handler of wsMocks.handlers.get(type) ?? []) handler();
}
vi.mock("@/lib/ws/connection", () => ({
  getWebSocketClient: () => ({
    on: (type: string, handler: WsHandler) => {
      const handlers = wsMocks.handlers.get(type) ?? new Set<WsHandler>();
      handlers.add(handler);
      wsMocks.handlers.set(type, handlers);
      return () => handlers.delete(handler);
    },
  }),
}));

import { usePRAttentionController } from "./use-pr-attention-controller";
function mount(enabled = true, connectionStatus: ConnectionStatus = "disconnected") {
  return renderHook(
    () => {
      usePRAttentionController();
      return useAppStoreApi();
    },
    {
      wrapper: ({ children }) => (
        <StateProvider
          initialState={{
            features: { ...defaultFeatureFlags, needsYouInbox: enabled },
            workspaces: { activeId: "w1", items: [] },
            connection: { status: connectionStatus, error: null, issueSeverity: "none" },
          }}
        >
          {children}
        </StateProvider>
      ),
    },
  );
}
beforeEach(() => {
  api.boot.mockReturnValue({ initialState: {} });
  api.list.mockReset().mockResolvedValue(attentionPage());
  api.refresh.mockReset().mockResolvedValue({});
  wsMocks.handlers.clear();
});
afterEach(() => {
  cleanup();
  vi.useRealTimers();
});
it("fences late replies after workspace change and keeps question state independent", async () => {
  let resolve!: (value: unknown) => void;
  api.list.mockImplementationOnce(
    () =>
      new Promise((r) => {
        resolve = r;
      }),
  );
  const { result } = mount();
  await waitFor(() => expect(api.list).toHaveBeenCalledTimes(1));
  act(() => {
    result.current.setState((s) => ({ workspaces: { ...s.workspaces, activeId: "w2" } }));
  });
  await waitFor(() => expect(api.list).toHaveBeenCalledTimes(2));
  await act(async () => {
    resolve(attentionPage({ count: 42 }));
  });
  expect(result.current.getState().prAttention.byWorkspaceId.w2.count).toBe(1);
  expect(result.current.getState().prAttention.byWorkspaceId.w1.count).toBe(0);
  expect(result.current.getState().needsYouInbox.byWorkspaceId).toEqual({});
});
it("retains Retry-After through successful local reads and repeated manual retries", async () => {
  vi.useFakeTimers();
  api.refresh.mockRejectedValueOnce(new ApiError("safe", 429, {}, 120));
  const { result } = mount();
  await act(async () => {
    await vi.advanceTimersByTimeAsync(0);
  });
  act(() => result.current.getState().requestPRAttentionRetry());
  await act(async () => {
    await vi.advanceTimersByTimeAsync(1000);
  });
  expect(api.refresh).toHaveBeenCalledTimes(1);
  const deadline = result.current.getState().prAttention.byWorkspaceId.w1.retryAt;
  expect(Date.parse(deadline!)).toBeGreaterThan(Date.now());
  act(() => {
    result.current.getState().requestPRAttentionRetry();
    result.current.getState().bumpPRAttentionRefreshTick();
  });
  await act(async () => {
    await vi.advanceTimersByTimeAsync(1000);
  });
  expect(api.refresh).toHaveBeenCalledTimes(1);
  expect(result.current.getState().prAttention.byWorkspaceId.w1.retryAt).toBe(deadline);
});
it("clears cached observations on authentication identity change", async () => {
  const { result } = mount();
  await waitFor(() => expect(result.current.getState().prAttention.byWorkspaceId.w1.count).toBe(1));
  api.list.mockImplementation(() => new Promise(() => {}));
  act(() =>
    result.current.setState((s) => ({ auth: { ...s.auth, authenticated: !s.auth.authenticated } })),
  );
  await waitFor(() => expect(result.current.getState().prAttention.byWorkspaceId.w1.count).toBe(0));
});

it("does not seed an earlier authentication identity when the feature enables later", async () => {
  api.boot.mockReturnValue({
    initialState: {
      prAttentionBoot: {
        workspaceId: "w1",
        count: 9,
        hasMore: false,
        complete: true,
        health: { state: "ready" },
      },
    },
  });
  api.list.mockImplementation(() => new Promise(() => {}));
  const { result } = mount(false);
  act(() =>
    result.current.setState((s) => ({ auth: { ...s.auth, authenticated: !s.auth.authenticated } })),
  );
  act(() => result.current.setState((s) => ({ features: { ...s.features, needsYouInbox: true } })));
  await waitFor(() => expect(api.list).toHaveBeenCalledTimes(1));
  expect(result.current.getState().prAttention.byWorkspaceId.w1.count).toBe(0);
});

it("coalesces manual retries while the provider request is in flight", async () => {
  vi.useFakeTimers();
  let resolve!: (value: object) => void;
  api.refresh.mockImplementationOnce(
    () =>
      new Promise((r) => {
        resolve = r;
      }),
  );
  const { result } = mount();
  await act(async () => {
    await vi.advanceTimersByTimeAsync(0);
  });
  act(() => result.current.getState().requestPRAttentionRetry());
  await act(async () => {
    await vi.advanceTimersByTimeAsync(1000);
  });
  expect(api.refresh).toHaveBeenCalledTimes(1);
  act(() => result.current.getState().requestPRAttentionRetry());
  await act(async () => {
    resolve({});
    await vi.advanceTimersByTimeAsync(2000);
  });
  expect(api.refresh).toHaveBeenCalledTimes(1);
});

it.each([401, 403, 404])(
  "clears denied continuation data and fences late responses after HTTP %s",
  async (status) => {
    api.list
      .mockResolvedValueOnce(attentionPage({ has_more: true, next_cursor: "next" }))
      .mockRejectedValueOnce(new ApiError("denied", status, {}));
    const { result } = mount();
    await waitFor(() =>
      expect(result.current.getState().prAttention.byWorkspaceId.w1.status).toBe("ready"),
    );
    const generation = result.current.getState().prAttention.byWorkspaceId.w1.generation;
    act(() => result.current.getState().requestPRAttentionLoadMore());
    await waitFor(() =>
      expect(result.current.getState().prAttention.byWorkspaceId.w1.status).toBe("error"),
    );
    expect(result.current.getState().prAttention.byWorkspaceId.w1).toMatchObject({
      count: 0,
      tasks: [],
      complete: false,
    });
    act(() =>
      result.current.getState().setPRAttentionPage("w1", generation, attentionPage(), true),
    );
    expect(result.current.getState().prAttention.byWorkspaceId.w1.count).toBe(0);
  },
);
it("retains displayed PRs when a continuation fails temporarily", async () => {
  api.list
    .mockResolvedValueOnce(attentionPage({ has_more: true, next_cursor: "next" }))
    .mockRejectedValueOnce(new ApiError("temporary", 503, {}));
  const { result } = mount();
  await waitFor(() =>
    expect(result.current.getState().prAttention.byWorkspaceId.w1.status).toBe("ready"),
  );
  act(() => result.current.getState().requestPRAttentionLoadMore());
  await waitFor(() =>
    expect(result.current.getState().prAttention.byWorkspaceId.w1.loadMoreError).toBe(true),
  );
  expect(result.current.getState().prAttention.byWorkspaceId.w1).toMatchObject({
    count: 1,
    hasMore: true,
    status: "ready",
  });
});

it("issues one read on mount and workspace change even when already connected", async () => {
  vi.useFakeTimers();
  const { result } = mount(true, "connected");
  await act(async () => {
    await vi.advanceTimersByTimeAsync(2_000);
  });
  expect(api.list).toHaveBeenCalledTimes(1);

  act(() => {
    result.current.getState().setActiveWorkspace("w2");
  });
  await act(async () => {
    await vi.advanceTimersByTimeAsync(2_000);
  });
  expect(api.list).toHaveBeenCalledTimes(2);
});

it("refreshes independently on PR/task/session WS events, reconnects, foreground, and 60s periodic ticks", async () => {
  vi.useFakeTimers();
  const { result } = mount(true, "disconnected");
  await act(async () => {
    await vi.advanceTimersByTimeAsync(0);
  });
  expect(api.list).toHaveBeenCalledTimes(1);

  // Coalesced WS event burst triggers one refresh after spacing floor.
  act(() => {
    emitWsEvent("github.task_pr.updated");
    emitWsEvent("task.state_changed");
    emitWsEvent("session.state_changed");
  });
  await act(async () => {
    await vi.advanceTimersByTimeAsync(1_000);
  });
  expect(api.list).toHaveBeenCalledTimes(2);

  // Subsequent PR/task deletion events trigger refresh independently.
  act(() => {
    emitWsEvent("github.task_pr.deleted");
    emitWsEvent("task.deleted");
    emitWsEvent("task.updated");
  });
  await act(async () => {
    await vi.advanceTimersByTimeAsync(1_250);
  });
  expect(api.list).toHaveBeenCalledTimes(3);

  // Edge-detected WS reconnect refreshes.
  await act(async () => {
    await vi.advanceTimersByTimeAsync(1_000);
  });
  act(() => {
    result.current.getState().setConnectionStatus("connected");
  });
  await act(async () => {
    await vi.advanceTimersByTimeAsync(0);
  });
  expect(api.list).toHaveBeenCalledTimes(4);

  // Foreground return refreshes.
  await act(async () => {
    await vi.advanceTimersByTimeAsync(1_000);
  });
  act(() => {
    window.dispatchEvent(new Event("focus"));
  });
  await act(async () => {
    await vi.advanceTimersByTimeAsync(0);
  });
  expect(api.list).toHaveBeenCalledTimes(5);

  // 60s periodic refresh while visible.
  await act(async () => {
    await vi.advanceTimersByTimeAsync(60_000);
  });
  expect(api.list).toHaveBeenCalledTimes(6);
});
