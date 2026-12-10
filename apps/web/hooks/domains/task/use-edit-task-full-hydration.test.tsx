import { renderHook, waitFor } from "@testing-library/react";
import type { ReactNode } from "react";
import { beforeEach, describe, expect, it, vi } from "vitest";
import { StateProvider } from "@/components/state-provider";
import type { Task } from "@/lib/types/http";
import { fetchTask } from "@/lib/api";
import { useEditTaskFullHydration } from "./use-edit-task-full-hydration";

vi.mock("@/lib/api", async (importOriginal) => {
  const actual = await importOriginal<typeof import("@/lib/api")>();
  return { ...actual, fetchTask: vi.fn() };
});

const mockedFetchTask = vi.mocked(fetchTask);

function hydratedTask(description: string): Task {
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
    updated_at: "2026-12-09T10:00:00Z",
    metadata: { agent_profile_id: "profile-1" },
  } as unknown as Task;
}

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

describe("useEditTaskFullHydration", () => {
  beforeEach(() => {
    mockedFetchTask.mockReset();
  });

  it("fetches canonical details for a summary edit target and reports the hydrated task", async () => {
    const canonical = hydratedTask("full description");
    mockedFetchTask.mockResolvedValue(canonical);
    const onHydrated = vi.fn();

    const { result } = renderHook(
      () =>
        useEditTaskFullHydration({
          open: true,
          mode: "edit",
          taskId: "task-1",
          projection: "summary",
          workspaceId: "workspace",
          onHydrated,
        }),
      { wrapper },
    );

    expect(result.current.editCanonicalReady).toBe(false);
    await waitFor(() => expect(result.current.status).toBe("ready"));
    expect(result.current.editCanonicalReady).toBe(true);
    expect(result.current.task?.description).toBe("full description");
    expect(onHydrated).toHaveBeenCalledWith(canonical);
  });

  it("skips the fetch for a confirmed full edit target", () => {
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

    expect(result.current.status).toBe("ready");
    expect(mockedFetchTask).not.toHaveBeenCalled();
  });

  it("exposes a retryable error after bounded hydration failures", async () => {
    mockedFetchTask.mockRejectedValue(new Error("network down"));
    const { result } = renderHook(
      () =>
        useEditTaskFullHydration({
          open: true,
          mode: "edit",
          taskId: "task-1",
          projection: "partial",
          workspaceId: "workspace",
        }),
      { wrapper },
    );

    await waitFor(() => expect(result.current.status).toBe("error"));
    expect(result.current.editCanonicalReady).toBe(false);
    expect(mockedFetchTask).toHaveBeenCalledTimes(1);
  });
});
