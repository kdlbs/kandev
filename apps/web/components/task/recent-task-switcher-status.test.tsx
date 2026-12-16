import { act, cleanup, renderHook, waitFor } from "@testing-library/react";
import type { ReactNode } from "react";
import { afterEach, expect, it, vi } from "vitest";
import { StateProvider, useAppStoreApi } from "@/components/state-provider";
import { fetchTask } from "@/lib/api/domains/kanban-api";
import type { RecentTaskEntry } from "@/lib/recent-tasks";
import { taskId, workspaceId, type Task, type TaskSessionState } from "@/lib/types/http";
import { useRecentTaskStatuses } from "./recent-task-switcher-status";

vi.mock("@/lib/api/domains/kanban-api", () => ({ fetchTask: vi.fn() }));

const workspace = workspaceId("workspace");
const visitedAt = "2026-12-10T10:00:00Z";
const entries: RecentTaskEntry[] = [
  { taskId: "previous", workspaceId: workspace, visitedAt, title: "Previous task" },
  { taskId: "other", workspaceId: workspace, visitedAt, title: "Other task" },
];

function summary(revision: number, state: TaskSessionState) {
  return {
    revision,
    updated_at: visitedAt,
    has_running_session: state === "RUNNING",
    primary_session: { id: "session", state },
  };
}

function snapshot(id: string, revision: number, state: TaskSessionState): Task {
  return {
    id: taskId(id),
    workspace_id: workspace,
    state: "IN_PROGRESS",
    updated_at: visitedAt,
    status_summary: summary(revision, state),
  } as Task;
}

function Wrapper({ children }: { children: ReactNode }) {
  return (
    <StateProvider initialState={{ workspaces: { activeId: workspace, items: [] } }}>
      {children}
    </StateProvider>
  );
}

function renderStatuses(open = true) {
  return renderHook(
    ({ open }) => ({ statuses: useRecentTaskStatuses(entries, open), store: useAppStoreApi() }),
    { initialProps: { open }, wrapper: Wrapper },
  );
}

afterEach(() => {
  cleanup();
  vi.resetAllMocks();
});

it("keeps the newer live status when an older read arrives and another row fails", async () => {
  const older = Promise.withResolvers<Task>();
  const failed = Promise.withResolvers<Task>();
  vi.mocked(fetchTask).mockImplementation((id) =>
    id === "previous" ? older.promise : failed.promise,
  );
  const { result } = renderStatuses();
  expect(fetchTask).toHaveBeenCalledTimes(2);
  expect(result.current.statuses.previous).toBeUndefined();

  act(() => {
    result.current.store.setState({
      sidebarStatusSummaryByWorkspaceId: {
        [workspace]: { previous: summary(3, "WAITING_FOR_INPUT") },
      },
    });
  });
  expect(result.current.statuses.previous?.summary?.revision).toBe(3);

  await act(async () => {
    older.resolve(snapshot("previous", 2, "RUNNING"));
    failed.reject(new Error("offline"));
  });
  expect(result.current.statuses.previous?.summary?.primary_session?.state).toBe(
    "WAITING_FOR_INPUT",
  );
  act(() => {
    result.current.store.setState({ sidebarStatusSummaryByWorkspaceId: {} });
  });
  expect(result.current.statuses.previous?.summary?.primary_session?.state).toBe(
    "WAITING_FOR_INPUT",
  );
  expect(result.current.statuses.other).toBeUndefined();
  expect(fetchTask).toHaveBeenCalledTimes(2);
});

it("cancels a closed opening and ignores its late response after reopening", async () => {
  const previous = Promise.withResolvers<Task>();
  vi.mocked(fetchTask).mockImplementationOnce(() => previous.promise);
  vi.mocked(fetchTask).mockImplementation(async (id) => snapshot(id, 3, "WAITING_FOR_INPUT"));
  const { result, rerender } = renderStatuses(false);
  expect(fetchTask).not.toHaveBeenCalled();
  rerender({ open: true });
  const firstSignal = vi.mocked(fetchTask).mock.calls[0]?.[1]?.init?.signal;
  rerender({ open: false });
  expect(firstSignal?.aborted).toBe(true);
  rerender({ open: true });
  await waitFor(() => expect(result.current.statuses.previous?.summary?.revision).toBe(3));

  await act(async () => previous.resolve(snapshot("previous", 4, "RUNNING")));
  expect(result.current.statuses.previous?.summary?.primary_session?.state).toBe(
    "WAITING_FOR_INPUT",
  );
});

it("loads a row added while open without restarting existing reads", async () => {
  const previous = Promise.withResolvers<Task>();
  vi.mocked(fetchTask).mockImplementation((id) =>
    id === "previous" ? previous.promise : Promise.resolve(snapshot(id, 3, "WAITING_FOR_INPUT")),
  );
  const { result, rerender } = renderHook(({ rows }) => useRecentTaskStatuses(rows, true), {
    initialProps: { rows: entries.slice(0, 1) },
    wrapper: Wrapper,
  });
  const firstSignal = vi.mocked(fetchTask).mock.calls[0]?.[1]?.init?.signal;

  rerender({ rows: entries });
  await waitFor(() => expect(result.current.other?.summary?.revision).toBe(3));
  expect(vi.mocked(fetchTask).mock.calls.map(([id]) => id)).toEqual(["previous", "other"]);
  expect(firstSignal?.aborted).toBe(false);

  await act(async () => previous.resolve(snapshot("previous", 2, "WAITING_FOR_INPUT")));
  expect(result.current.previous?.summary?.revision).toBe(2);
});
