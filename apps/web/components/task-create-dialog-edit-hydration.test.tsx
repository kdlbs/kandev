/* eslint-disable max-lines-per-function, sonarjs/no-duplicate-string -- hydration cases share one task identity fixture. */
import { act, renderHook, waitFor } from "@testing-library/react";
import type { ReactNode } from "react";
import { beforeEach, describe, expect, it, vi } from "vitest";
import { StateProvider } from "@/components/state-provider";
import type { AppState } from "@/lib/state/store";
import type { Task } from "@/lib/types/http";
import { fetchTask } from "@/lib/api";
import { toKanbanTask } from "@/lib/kanban/map-task";
import { useEditTaskFullHydration } from "@/hooks/domains/task/use-edit-task-full-hydration";

vi.mock("@/lib/api", async (importOriginal) => {
  const actual = await importOriginal<typeof import("@/lib/api")>();
  return { ...actual, fetchTask: vi.fn() };
});

const mockedFetchTask = vi.mocked(fetchTask);

type ExposedWindow = Window & {
  __KANDEV_E2E_EXPOSE_STORE__?: boolean;
  __KANDEV_E2E_STORE__?: { getState: () => AppState };
};

function wrapper({ children }: { children: ReactNode }) {
  return (
    <StateProvider
      initialState={{
        workspaces: { items: [], activeId: "workspace" },
        kanban: { workflowId: "workflow", steps: [], tasks: [] },
      }}
    >
      {children}
    </StateProvider>
  );
}

function canonical(description: string, updatedAt = "2026-12-09T12:00:00Z"): Task {
  return {
    id: "task-1",
    workspace_id: "workspace",
    workflow_id: "workflow",
    workflow_step_id: "step",
    title: "Task",
    description,
    state: "TODO",
    priority: "medium",
    position: 0,
    created_at: "2026-12-09T10:00:00Z",
    updated_at: updatedAt,
  } as unknown as Task;
}

function useHydration(onHydrated?: (task: Task) => void) {
  return useEditTaskFullHydration({
    open: true,
    mode: "edit",
    taskId: "task-1",
    projection: "summary",
    workspaceId: "workspace",
    onHydrated,
  });
}

describe("task edit dialog canonical hydration", () => {
  beforeEach(() => {
    mockedFetchTask.mockReset();
    const win = window as ExposedWindow;
    win.__KANDEV_E2E_EXPOSE_STORE__ = true;
    delete win.__KANDEV_E2E_STORE__;
  });

  it("hydrates a short-description summary so submit can unlock", async () => {
    mockedFetchTask.mockResolvedValue(canonical("short"));
    const onHydrated = vi.fn();
    const { result } = renderHook(() => useHydration(onHydrated), { wrapper });

    expect(result.current.editCanonicalReady).toBe(false);
    await waitFor(() => expect(result.current.editCanonicalReady).toBe(true));
    expect(mockedFetchTask).toHaveBeenCalledOnce();
    expect(onHydrated).toHaveBeenCalledWith(canonical("short"));
  });

  it("keeps readiness closed when a newer v2 summary overtakes an in-flight v1 GET", async () => {
    let resolveV1!: (task: Task) => void;
    mockedFetchTask
      .mockReturnValueOnce(new Promise<Task>((resolve) => (resolveV1 = resolve)))
      .mockResolvedValueOnce(canonical("canonical v2", "2026-12-09T12:00:00Z"));
    const { result } = renderHook(() => useHydration(), { wrapper });
    await waitFor(() => expect(mockedFetchTask).toHaveBeenCalledTimes(1));

    const store = (window as ExposedWindow).__KANDEV_E2E_STORE__;
    expect(store).toBeDefined();
    act(() => {
      store!.getState().retainTaskOverviews("test", [
        toKanbanTask(
          {
            id: "task-1",
            workspace_id: "workspace",
            workflow_id: "workflow",
            workflow_step_id: "step",
            title: "Task",
            description: "bounded v2",
            projection: "summary",
            description_truncated: true,
            updated_at: "2026-12-09T12:00:00Z",
          },
          { defaultProjection: "full" },
        ),
      ]);
    });
    await act(async () => {
      resolveV1(canonical("canonical v1", "2026-12-09T10:00:00Z"));
    });

    await waitFor(() => expect(result.current.editCanonicalReady).toBe(true));
    expect(mockedFetchTask).toHaveBeenCalledTimes(2);
    expect(result.current.task?.description).toBe("canonical v2");
  });

  it("invalidates a ready editor when a newer live summary arrives", async () => {
    mockedFetchTask
      .mockResolvedValueOnce(canonical("canonical v1", "2026-12-09T10:00:00Z"))
      .mockResolvedValueOnce(canonical("canonical v2", "2026-12-09T12:00:00Z"));
    const { result } = renderHook(() => useHydration(), { wrapper });
    await waitFor(() => expect(result.current.editCanonicalReady).toBe(true));

    const store = (window as ExposedWindow).__KANDEV_E2E_STORE__;
    expect(store).toBeDefined();
    act(() => {
      store!.getState().retainTaskOverviews("test", [
        toKanbanTask(
          {
            id: "task-1",
            workspace_id: "workspace",
            workflow_id: "workflow",
            workflow_step_id: "step",
            title: "Task",
            description: "bounded v2",
            projection: "summary",
            description_truncated: true,
            updated_at: "2026-12-09T12:00:00Z",
          },
          { defaultProjection: "full" },
        ),
      ]);
    });

    await waitFor(() => expect(result.current.status).toBe("loading"));
    await waitFor(() => expect(result.current.editCanonicalReady).toBe(true));
    expect(mockedFetchTask).toHaveBeenCalledTimes(2);
    expect(result.current.task?.description).toBe("canonical v2");
  });

  it("fetches when a full edit target is downgraded to a live partial row", async () => {
    mockedFetchTask.mockResolvedValueOnce(canonical("full from read"));
    const { result } = renderHook(
      () =>
        useEditTaskFullHydration({
          open: true,
          mode: "edit",
          taskId: "task-1",
          projection: "full",
          workspaceId: "workspace",
        }),
      { wrapper },
    );
    await waitFor(() => expect(result.current.editCanonicalReady).toBe(true));
    const store = (window as ExposedWindow).__KANDEV_E2E_STORE__;
    act(() => {
      store!.getState().retainTaskOverviews("test", [
        toKanbanTask(
          {
            id: "task-1",
            workspace_id: "workspace",
            workflow_id: "workflow",
            workflow_step_id: "step",
            title: "Task",
            updated_at: "2026-12-09T12:00:00Z",
          },
          { defaultProjection: "partial" },
        ),
      ]);
    });

    await waitFor(() => expect(mockedFetchTask).toHaveBeenCalledTimes(1));
    await waitFor(() => expect(result.current.editCanonicalReady).toBe(true));
  });

  it("re-reads when a newer full row replaces an already hydrated task", async () => {
    mockedFetchTask
      .mockResolvedValueOnce(canonical("canonical v1", "2026-12-09T10:00:00Z"))
      .mockResolvedValueOnce(canonical("canonical v2", "2026-12-09T12:00:00Z"));
    const { result } = renderHook(() => useHydration(), { wrapper });
    await waitFor(() => expect(result.current.editCanonicalReady).toBe(true));
    const store = (window as ExposedWindow).__KANDEV_E2E_STORE__;
    act(() => {
      store!.getState().retainTaskOverviews("test", [
        toKanbanTask(
          {
            id: "task-1",
            workspace_id: "workspace",
            workflow_id: "workflow",
            workflow_step_id: "step",
            title: "Task",
            description: "canonical v2",
            updated_at: "2026-12-09T12:00:00Z",
          },
          { defaultProjection: "full" },
        ),
      ]);
    });

    await waitFor(() => expect(mockedFetchTask).toHaveBeenCalledTimes(2));
    await waitFor(() => expect(result.current.editCanonicalReady).toBe(true));
    expect(result.current.task?.description).toBe("canonical v2");
  });

  it("surfaces a retryable error instead of looping network failures", async () => {
    mockedFetchTask.mockRejectedValueOnce(new Error("offline"));
    const { result } = renderHook(() => useHydration(), { wrapper });

    await waitFor(() => expect(result.current.status).toBe("error"));
    expect(mockedFetchTask).toHaveBeenCalledTimes(1);

    mockedFetchTask.mockResolvedValueOnce(canonical("recovered"));
    act(() => result.current.retry());
    await waitFor(() => expect(result.current.editCanonicalReady).toBe(true));
    expect(result.current.task?.description).toBe("recovered");
  });
});
