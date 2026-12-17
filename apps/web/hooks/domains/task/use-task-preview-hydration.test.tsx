import { renderHook, waitFor } from "@testing-library/react";
import type { ReactNode } from "react";
import { beforeEach, describe, expect, it, vi } from "vitest";
import { StateProvider } from "@/components/state-provider";
import type { Task } from "@/lib/types/http";
import { fetchTask } from "@/lib/api";
import { useTaskPreviewHydration } from "./use-task-preview-hydration";

vi.mock("@/lib/api", async (importOriginal) => {
  const actual = await importOriginal<typeof import("@/lib/api")>();
  return { ...actual, fetchTask: vi.fn() };
});

const mockedFetchTask = vi.mocked(fetchTask);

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

function canonical(description: string): Task {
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
  } as unknown as Task;
}

describe("useTaskPreviewHydration", () => {
  beforeEach(() => mockedFetchTask.mockReset());

  it("hydrates a summary preview in the background", async () => {
    mockedFetchTask.mockResolvedValue(canonical("full description"));
    const { result } = renderHook(
      () => useTaskPreviewHydration({ id: "task-1", projection: "summary" }),
      { wrapper },
    );

    expect(result.current.canonicalReady).toBe(false);
    await waitFor(() => expect(result.current.canonicalReady).toBe(true));
    expect(result.current.task?.description).toBe("full description");
  });

  it("does not fetch for an already canonical preview", () => {
    const { result } = renderHook(
      () => useTaskPreviewHydration({ id: "task-1", projection: "full" }),
      { wrapper },
    );

    expect(result.current.canonicalReady).toBe(true);
    expect(mockedFetchTask).not.toHaveBeenCalled();
  });

  it("reports a retryable error when hydration fails", async () => {
    mockedFetchTask.mockRejectedValueOnce(new Error("offline"));
    const { result } = renderHook(
      () => useTaskPreviewHydration({ id: "task-1", projection: "partial" }),
      { wrapper },
    );

    await waitFor(() => expect(result.current.status).toBe("error"));
    expect(result.current.canonicalReady).toBe(false);
  });
});
