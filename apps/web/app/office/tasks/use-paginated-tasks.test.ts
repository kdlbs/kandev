import { act, renderHook, waitFor } from "@testing-library/react";
import { createElement, useState, type ReactNode } from "react";
import { beforeEach, expect, it, vi } from "vitest";
import { StateProvider, useAppStoreApi } from "@/components/state-provider";
import { listTasks } from "@/lib/api/domains/office-extended-api";
import type { ListTasksResponse } from "@/lib/api/domains/office-tasks-api";
import type { OfficeTask } from "@/lib/state/slices/office/types";
import { usePaginatedTasks } from "./use-paginated-tasks";

vi.mock("@/lib/api/domains/office-extended-api", () => ({
  listTasks: vi.fn(),
}));

function row(id: string, projectId: string): OfficeTask {
  return {
    id,
    projectId,
    workspaceId: "office",
    identifier: id,
    title: id,
    status: "todo",
    priority: "none",
    createdAt: "2026-01-01",
    updatedAt: "2026-01-01",
  };
}

function useTestTasks() {
  const [projectIds, setProjectIds] = useState(["a"]);
  const pagination = usePaginatedTasks("office", false, {
    statuses: [],
    priorities: [],
    assigneeIds: [],
    projectIds,
    search: "",
  });
  return { ...pagination, store: useAppStoreApi(), setProjectIds };
}

function wrapper({ children }: { children: ReactNode }) {
  return createElement(StateProvider, {
    children,
    initialState: { workspaces: { activeId: "office", items: [] } },
  });
}

beforeEach(() => vi.mocked(listTasks).mockReset());

it.each(["load more", "refresh"] as const)(
  "ignores a stale %s after changing projects",
  async (action) => {
    const stale = Promise.withResolvers<ListTasksResponse>();
    const first = row("first", "a");
    const active = row("active", "b");
    const next = row("next", "b");
    vi.mocked(listTasks)
      .mockResolvedValueOnce({ tasks: [first], next_cursor: "a1", next_id: first.id })
      .mockReturnValueOnce(stale.promise)
      .mockResolvedValueOnce({ tasks: [active], next_cursor: "b1", next_id: active.id })
      .mockResolvedValueOnce({ tasks: [next] });
    const { result } = renderHook(useTestTasks, { wrapper });
    await waitFor(() => expect(result.current.hasMore).toBe(true));

    act(() => {
      if (action === "load more") result.current.loadMore();
      else void result.current.refetch();
    });
    act(() => result.current.setProjectIds(["b"]));
    await waitFor(() =>
      expect(result.current.store.getState().office.tasks.items.map((task) => task.id)).toEqual([
        active.id,
      ]),
    );
    await act(async () => stale.resolve({ tasks: [row("stale", "a")], next_cursor: "a2" }));

    expect(result.current.hasMore).toBe(true);
    expect(result.current.store.getState().office.tasks.items.map((task) => task.id)).toEqual([
      active.id,
    ]);
    await act(async () => {
      result.current.loadMore();
    });
    expect(listTasks).toHaveBeenLastCalledWith(
      "office",
      expect.objectContaining({ project: "b", cursor: "b1" }),
      expect.anything(),
    );
    await waitFor(() => expect(result.current.hasMore).toBe(false));
  },
);
