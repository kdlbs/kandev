import { act, cleanup, renderHook, waitFor } from "@testing-library/react";
import { type ReactNode } from "react";
import { afterEach, beforeEach, expect, it, vi } from "vitest";
import { StateProvider, useAppStoreApi } from "@/components/state-provider";
import type { OverviewRunningTasks } from "@/lib/api/domains/workspace-overview-api";
import { defaultWorkspaceRunningTaskCountsState } from "@/lib/state/slices/workspace/workspace-running-counts";
import type { AppState } from "@/lib/state/store";
import type { StoreApi } from "zustand";
import { useWorkspaceRunningOverviewTasks } from "./use-workspace-running-tasks";

const api = vi.hoisted(() => ({ running: vi.fn() }));
vi.mock("@/lib/api/domains/workspace-overview-api", async (original) => ({
  ...(await original<typeof import("@/lib/api/domains/workspace-overview-api")>()),
  readOverviewRunningTasks: api.running,
}));

type Pending = {
  workspaceId: string;
  resolve: (value: OverviewRunningTasks) => void;
  reject: (error: unknown) => void;
  signal?: AbortSignal;
};
const reads: Pending[] = [];
let store: StoreApi<AppState>;
const alice = {
  id: "alice",
  email: "alice@example.com",
  display_name: "Alice",
  role: "member",
  status: "active",
};

function CaptureStore() {
  store = useAppStoreApi();
  return null;
}

function Providers({ children }: { children: ReactNode }) {
  return (
    <StateProvider
      initialState={{
        auth: { mode: "enabled", authenticated: true, user: alice },
        workspaceRunningTaskCounts: {
          ...defaultWorkspaceRunningTaskCountsState,
          loaded: true,
          byWorkspaceId: { alpha: { status: "ready", runningTasks: 1 } },
        },
        workspaces: {
          activeId: "alpha",
          items: ["alpha", "beta", "gamma", "delta", "epsilon", "zeta"].map((id) => ({
            id,
            name: id,
            owner_id: "alice",
            created_at: "2026-01-01T00:00:00Z",
            updated_at: "2026-01-01T00:00:00Z",
          })),
        },
      }}
    >
      <CaptureStore />
      {children}
    </StateProvider>
  );
}

beforeEach(() => {
  reads.length = 0;
  api.running
    .mockReset()
    .mockImplementation(
      (workspaceId: string, options?: { init?: { signal?: AbortSignal } }) =>
        new Promise<OverviewRunningTasks>((resolve, reject) =>
          reads.push({ workspaceId, resolve, reject, signal: options?.init?.signal }),
        ),
    );
});
afterEach(cleanup);

it("loads only when expanded with bounded concurrency", async () => {
  const view = renderHook(
    ({ enabled, ids }: { enabled: boolean; ids: string[] }) =>
      useWorkspaceRunningOverviewTasks(enabled, ids, 0),
    {
      initialProps: { enabled: false, ids: ["a1", "a2"] },
      wrapper: Providers,
    },
  );
  expect(api.running).not.toHaveBeenCalled();
  expect(view.result.current).toEqual({});

  const ids = ["alpha", "beta", "gamma", "delta", "epsilon", "zeta"];
  view.rerender({ enabled: true, ids });
  await waitFor(() => expect(reads).toHaveLength(4));
  expect(reads.map((read) => read.workspaceId)).toEqual(["alpha", "beta", "gamma", "delta"]);
  for (let index = 0; index < 4; index += 1) {
    await act(async () =>
      reads[index].resolve({
        total: 1,
        truncated: false,
        tasks: [{ task_id: index.toString(), title: `Task ${index}` }],
      }),
    );
  }
  await waitFor(() => expect(reads).toHaveLength(6));
});

it("reloads expanded details after an accepted snapshot with the same running count", async () => {
  const view = renderHook(() => useWorkspaceRunningOverviewTasks(true, ["alpha"], 0), {
    wrapper: Providers,
  });
  await waitFor(() => expect(reads).toHaveLength(1));
  await act(async () =>
    reads[0].resolve({
      total: 1,
      truncated: false,
      tasks: [{ task_id: "old", title: "Old task" }],
    }),
  );
  await waitFor(() => expect(view.result.current.alpha?.status).toBe("ready"));

  act(() => {
    const state = store.getState();
    state.applyWorkspaceRunningTaskCounts(
      [{ workspace_id: "alpha", status: "ready", running_tasks: 1 }],
      state.workspaceRunningTaskCounts,
    );
  });
  expect(reads[0].signal?.aborted).toBe(true);
  expect(view.result.current).toEqual({ alpha: { status: "loading" } });
  await waitFor(() => expect(reads).toHaveLength(2));
  await act(async () =>
    reads[1].resolve({
      total: 1,
      truncated: false,
      tasks: [{ task_id: "current", title: "Current task" }],
    }),
  );
  await waitFor(() =>
    expect(view.result.current.alpha).toEqual({
      status: "ready",
      data: {
        total: 1,
        truncated: false,
        tasks: [{ task_id: "current", title: "Current task" }],
      },
    }),
  );
});

it("clears prior scope results immediately and ignores late responses after an account change", async () => {
  const view = renderHook(() => useWorkspaceRunningOverviewTasks(true, ["alpha", "beta"], 0), {
    wrapper: Providers,
  });
  await waitFor(() => expect(reads).toHaveLength(2));
  await act(async () => {
    reads[0].resolve({ total: 1, truncated: false, tasks: [{ task_id: "old", title: "Old" }] });
  });
  await waitFor(() =>
    expect(view.result.current.alpha).toEqual({
      status: "ready",
      data: { total: 1, truncated: false, tasks: [{ task_id: "old", title: "Old" }] },
    }),
  );

  act(() =>
    store
      .getState()
      .setAuthState({ mode: "enabled", authenticated: true, user: { ...alice, id: "bob" } }),
  );
  expect(view.result.current).toEqual({
    alpha: { status: "loading" },
    beta: { status: "loading" },
  });
  expect(reads[1]?.signal?.aborted).toBe(true);
  await waitFor(() => expect(reads).toHaveLength(4));
  await act(async () => {
    reads[1].resolve({ total: 2, truncated: false, tasks: [{ task_id: "late", title: "Late" }] });
  });
  expect(view.result.current).toEqual({
    alpha: { status: "loading" },
    beta: { status: "loading" },
  });
  await act(async () => {
    reads[2].resolve({
      total: 1,
      truncated: false,
      tasks: [{ task_id: "bob-task", title: "Bob" }],
    });
  });
  await waitFor(() =>
    expect(view.result.current.alpha).toEqual({
      status: "ready",
      data: { total: 1, truncated: false, tasks: [{ task_id: "bob-task", title: "Bob" }] },
    }),
  );
});
