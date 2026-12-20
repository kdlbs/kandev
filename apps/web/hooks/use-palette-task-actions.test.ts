import { act, cleanup, renderHook, waitFor } from "@testing-library/react";
import { createElement, type ReactNode } from "react";
import { afterEach, expect, it, vi } from "vitest";
import { StateProvider, useAppStoreApi } from "@/components/state-provider";
import { getTaskResultValue } from "@/components/command-panel-results";
import { taskId, workspaceId, workflowId } from "@/lib/types/ids";
import type { ConversationTask } from "@/lib/types/conversation-search";
import { ApiError } from "@/lib/api/client";
import { usePaletteNestTasks } from "./use-palette-nest-tasks";
import { fetchTask, listTasksByWorkspace } from "@/lib/api/domains/kanban-api";
import { usePaletteTaskActions, usePaletteTaskDetail } from "./use-palette-task-actions";

vi.mock("@/lib/api/domains/kanban-api", async (original) => ({
  ...(await original<typeof import("@/lib/api/domains/kanban-api")>()),
  fetchTask: vi.fn(),
  listTasksByWorkspace: vi.fn(),
}));
const workspace = workspaceId("w");
const hit: ConversationTask = {
  id: taskId("target"),
  workspace_id: workspace,
  workflow_id: workflowId("workflow"),
  workflow_step_id: "step",
  position: 1,
  title: "Same",
  description: "",
  state: "IN_PROGRESS",
  priority: "medium",
  created_at: "2026-10-10T09:00:00Z",
  updated_at: "2026-10-10T09:00:00Z",
};

function wrapper({ children }: { children: ReactNode }) {
  return createElement(StateProvider, {
    children,
    initialState: { workspaces: { activeId: workspace, items: [] } },
  });
}
afterEach(() => {
  cleanup();
  vi.resetAllMocks();
});

// @covers AC-TASKS-PALETTE-ACTIONS-001.7
it("drops a response after closing and reopening the same search hit", async () => {
  const delayed = Promise.withResolvers<ConversationTask>();
  vi.mocked(fetchTask).mockReturnValueOnce(delayed.promise).mockResolvedValueOnce(hit);
  const old = renderHook(() => usePaletteTaskDetail(hit.id, workspace), { wrapper });
  old.unmount();
  expect(vi.mocked(fetchTask).mock.calls[0][1]?.init?.signal?.aborted).toBe(true);
  const { result } = renderHook(() => usePaletteTaskDetail(hit.id, workspace), { wrapper });
  await waitFor(() => expect(result.current.status).toBe("ready"));
  await act(async () => delayed.resolve({ ...hit, title: "Stale" }));
  expect(result.current.row?.title).toBe(hit.title);
});

it("retries a transient read and invalidates a retained task when access is lost", async () => {
  vi.mocked(fetchTask).mockRejectedValueOnce(new Error("offline")).mockResolvedValueOnce(hit);
  const { result } = renderHook(
    () => ({ detail: usePaletteTaskDetail(hit.id, workspace), store: useAppStoreApi() }),
    { wrapper },
  );
  await waitFor(() => expect(result.current.detail.status).toBe("error"));
  act(() => result.current.detail.retry());
  await waitFor(() => expect(result.current.detail.row?.id).toBe(hit.id));
  act(() => result.current.store.getState().denyTaskOverviewAccess());
  expect(result.current.detail.unavailable).toBe(true);
  expect(result.current.detail.row).toBeUndefined();
});

it.each(["denied", "workspace", "task"])("rejects an unavailable subject (%s)", async (reason) => {
  if (reason === "denied")
    vi.mocked(fetchTask).mockRejectedValueOnce(new ApiError("Forbidden", 403, null));
  else
    vi.mocked(fetchTask).mockResolvedValueOnce({
      ...hit,
      ...(reason === "task" ? { id: taskId("other") } : { workspace_id: workspaceId("other") }),
    });
  const { result } = renderHook(() => usePaletteTaskDetail(hit.id, workspace), { wrapper });
  await waitFor(() => expect(result.current.unavailable).toBe(true));
  expect(result.current.row).toBeUndefined();
});

// @covers AC-TASKS-PALETTE-ACTIONS-001.2
it("retains the original conversation through a rename and drops a missing target", () => {
  const match = {
    ...hit,
    conversation_match: {
      session_id: "original",
      message_id: "m",
      author_type: "user" as const,
      excerpt: "snippet",
      highlight_ranges: [],
    },
  };
  const setSelectedValue = vi.fn();
  const { result, rerender } = renderHook(
    (taskResults: ConversationTask[]) =>
      usePaletteTaskActions({
        open: true,
        setOpen: vi.fn(),
        search: "snippet",
        mode: "commands",
        commands: [],
        taskResults,
        selectedValue: getTaskResultValue(hit),
        setSelectedValue,
      }),
    { wrapper, initialProps: [match] as ConversationTask[] },
  );
  act(() => result.current.show?.(match));
  const renamed = { ...hit, title: "New" };
  rerender([renamed]);
  expect(result.current.target?.task.conversation_match?.session_id).toBe("original");
  expect(setSelectedValue).toHaveBeenLastCalledWith(getTaskResultValue(renamed));
  rerender([{ ...hit, id: taskId("other") }]);
  expect(result.current.target).toBeUndefined();
});

// @covers AC-TASKS-PALETTE-ACTIONS-001.3, AC-TASKS-PALETTE-ACTIONS-001.7
it("drops previous parent choices on reopening and retries a failed hierarchy read", async () => {
  const list = vi.mocked(listTasksByWorkspace);
  const reopened = Promise.withResolvers<Awaited<ReturnType<typeof listTasksByWorkspace>>>();
  list
    .mockResolvedValueOnce({ tasks: [hit], total: 1 })
    .mockReturnValueOnce(reopened.promise)
    .mockResolvedValueOnce({ tasks: [], total: 0 });
  const { result, rerender } = renderHook(
    (open: boolean) => usePaletteNestTasks(open ? workspace : undefined, hit.workflow_id),
    { initialProps: false },
  );
  expect(list).not.toHaveBeenCalled();
  rerender(true);
  await waitFor(() => expect(result.current.tasks?.[0]?.id).toBe(hit.id));
  rerender(false);
  expect(list.mock.calls[0][2]?.init?.signal?.aborted).toBe(true);
  rerender(true);
  expect(result.current.tasks).toBeUndefined();
  await act(async () => reopened.reject(new Error("offline")));
  expect(result.current.tasks).toBeNull();
  act(() => result.current.retry());
  await waitFor(() => expect(result.current.tasks).toEqual([]));
});
