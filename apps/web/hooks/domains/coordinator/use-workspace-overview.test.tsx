import { act, cleanup, renderHook, waitFor } from "@testing-library/react";
import { type ReactNode } from "react";
import { afterEach, beforeEach, expect, it, vi } from "vitest";
import { StateProvider, useAppStoreApi } from "@/components/state-provider";
import type {
  OverviewCounts,
  OverviewWaitingTasks,
} from "@/lib/api/domains/workspace-overview-api";
import type { AppState } from "@/lib/state/store";
import type { StoreApi } from "zustand";
import { useWorkspaceOverview } from "./use-workspace-overview";

const api = vi.hoisted(() => ({ counts: vi.fn(), tasks: vi.fn() }));
vi.mock("@/lib/api/domains/workspace-overview-api", async (original) => ({
  ...(await original<typeof import("@/lib/api/domains/workspace-overview-api")>()),
  readOverviewCounts: api.counts,
  readOverviewWaitingTasks: api.tasks,
}));

type PendingRead<T> = {
  resolve: (value: T) => void;
  signal?: AbortSignal;
};
const countReads: PendingRead<OverviewCounts>[] = [];
const taskReads: Array<PendingRead<OverviewWaitingTasks> & { workspaceId: string }> = [];
let store: StoreApi<AppState>;
const BOB_WORKSPACE = "Bob workspace";
const BOB_SECOND = "Bob second";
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
        workspaces: {
          activeId: "alpha",
          items: ["alpha", "beta"].map((id) => ({
            id,
            name: id,
            owner_id: "alice",
            office_workflow_id: "",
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
function readyCounts(ids: Array<[string, string]>): OverviewCounts {
  return {
    partial: false,
    workspaces: ids.map(([workspace_id, name]) => ({
      workspace_id,
      name,
      status: "ready",
      waiting_input_tasks: 0,
      wip_waiting_tasks: 0,
    })),
  };
}
function emptyTasks(): OverviewWaitingTasks {
  return { tasks: [], total: 0, truncated: false };
}
async function resolveCount(index: number, result: OverviewCounts) {
  await act(async () => countReads[index].resolve(result));
}
async function resolveTasks(index: number) {
  await act(async () => taskReads[index].resolve(emptyTasks()));
}

beforeEach(() => {
  countReads.length = 0;
  taskReads.length = 0;
  api.counts
    .mockReset()
    .mockImplementation(
      (options?: { init?: { signal?: AbortSignal } }) =>
        new Promise<OverviewCounts>((resolve) =>
          countReads.push({ resolve, signal: options?.init?.signal }),
        ),
    );
  api.tasks
    .mockReset()
    .mockImplementation(
      (workspaceId: string, options?: { init?: { signal?: AbortSignal } }) =>
        new Promise<OverviewWaitingTasks>((resolve) =>
          taskReads.push({ workspaceId, resolve, signal: options?.init?.signal }),
        ),
    );
});
afterEach(cleanup);

it("hides prior-account data immediately and ignores its late task response", async () => {
  const view = renderHook(() => useWorkspaceOverview(0), { wrapper: Providers });
  await waitFor(() => expect(countReads).toHaveLength(1));
  await resolveCount(
    0,
    readyCounts([
      ["alpha", "Alice workspace"],
      ["beta", "Alice second"],
    ]),
  );
  await waitFor(() => expect(taskReads).toHaveLength(2));

  await act(async () =>
    store
      .getState()
      .setAuthState({ mode: "enabled", authenticated: true, user: { ...alice, id: "bob" } }),
  );
  expect(view.result.current).toEqual({ status: "loading" });
  await waitFor(() => expect(countReads).toHaveLength(2));
  await resolveTasks(0);
  expect(view.result.current).toEqual({ status: "loading" });
  await resolveCount(
    1,
    readyCounts([
      ["gamma", BOB_WORKSPACE],
      ["delta", BOB_SECOND],
    ]),
  );
  await waitFor(() => expect(taskReads).toHaveLength(4));
  await resolveTasks(2);
  await resolveTasks(3);
  await waitFor(() => expect(view.result.current.status).toBe("ready"));
  expect(view.result.current).toMatchObject({
    rows: [{ name: BOB_WORKSPACE }, { name: BOB_SECOND }],
  });
});

it("refreshes the overview after a workspace is deleted", async () => {
  const view = renderHook(() => useWorkspaceOverview(0), { wrapper: Providers });
  await waitFor(() => expect(countReads).toHaveLength(1));
  await resolveCount(
    0,
    readyCounts([
      ["alpha", "Alpha"],
      ["beta", "Beta"],
    ]),
  );
  await waitFor(() => expect(taskReads).toHaveLength(2));
  expect(view.result.current).toMatchObject({
    rows: [{ workspace_id: "alpha" }, { workspace_id: "beta" }],
  });

  act(() =>
    store.setState((state) => ({
      workspaces: {
        ...state.workspaces,
        items: state.workspaces.items.filter(({ id }) => id !== "beta"),
      },
    })),
  );
  expect(view.result.current).toEqual({ status: "loading" });
  await waitFor(() => expect(countReads).toHaveLength(2));
  await resolveCount(1, readyCounts([["alpha", "Alpha"]]));
  expect(view.result.current).toMatchObject({ rows: [{ workspace_id: "alpha" }] });
  await resolveTasks(0);
  expect(view.result.current).toMatchObject({ rows: [{ workspace_id: "alpha" }] });
});

it("rechecks overview eligibility after a workspace type changes", async () => {
  const view = renderHook(() => useWorkspaceOverview(0), { wrapper: Providers });
  await waitFor(() => expect(countReads).toHaveLength(1));
  await resolveCount(
    0,
    readyCounts([
      ["alpha", "Alpha"],
      ["beta", "Beta"],
    ]),
  );
  await waitFor(() => expect(taskReads).toHaveLength(2));

  act(() =>
    store.setState((state) => ({
      workspaces: {
        ...state.workspaces,
        items: state.workspaces.items.map((workspace) =>
          workspace.id === "beta" ? { ...workspace, office_workflow_id: "wf-office" } : workspace,
        ),
      },
    })),
  );
  expect(view.result.current).toEqual({ status: "loading" });
  await waitFor(() => expect(countReads).toHaveLength(2));
  await resolveCount(1, readyCounts([["alpha", "Alpha"]]));
  expect(view.result.current).toMatchObject({ rows: [{ workspace_id: "alpha" }] });
});

it("ignores a late count response after the auth scope changes", async () => {
  const view = renderHook(() => useWorkspaceOverview(0), { wrapper: Providers });
  await waitFor(() => expect(countReads).toHaveLength(1));
  await act(async () =>
    store
      .getState()
      .setAuthState({ mode: "enabled", authenticated: true, user: { ...alice, id: "bob" } }),
  );
  expect(countReads[0].signal?.aborted).toBe(true);
  await waitFor(() => expect(countReads).toHaveLength(2));
  await resolveCount(
    0,
    readyCounts([
      ["alpha", "Alice workspace"],
      ["beta", "Alice second"],
    ]),
  );
  expect(view.result.current).toEqual({ status: "loading" });
  await resolveCount(
    1,
    readyCounts([
      ["gamma", BOB_WORKSPACE],
      ["delta", BOB_SECOND],
    ]),
  );
  await waitFor(() => expect(taskReads).toHaveLength(2));
  await resolveTasks(0);
  await resolveTasks(1);
  await waitFor(() =>
    expect(view.result.current).toMatchObject({
      rows: [{ name: BOB_WORKSPACE }, { name: BOB_SECOND }],
    }),
  );
});
