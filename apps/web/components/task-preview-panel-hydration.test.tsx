import { cleanup, fireEvent, render, screen, waitFor } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { TooltipProvider } from "@kandev/ui/tooltip";
import { StateProvider } from "@/components/state-provider";
import { ToastProvider } from "@/components/toast-provider";
import { fetchTask } from "@/lib/api";
import type { Task } from "@/lib/types/http";
import { TaskPreviewPanel } from "./task-preview-panel";
import type { Task as BoardTask } from "./kanban-card";

vi.mock("@/lib/api", async (importOriginal) => {
  const actual = await importOriginal<typeof import("@/lib/api")>();
  return { ...actual, fetchTask: vi.fn() };
});

vi.mock("./task/preview-session-tabs", () => ({
  PreviewSessionTabs: () => <div data-testid="preview-session-tabs" />,
}));

vi.mock("@/hooks/use-task-actions-menu", () => ({
  useTaskActionsMenu: () => ({
    entries: [],
    triggerRef: { current: null },
    setShowEditDialog: vi.fn(),
  }),
}));

vi.mock("@/hooks/use-task-crud", () => ({
  useTaskCRUD: () => ({
    archivingTaskId: null,
    deletingTaskId: null,
    handleArchive: vi.fn(),
    handleDelete: vi.fn(),
  }),
}));

vi.mock("@/components/task/task-actions-menu-trigger", () => ({
  TaskActionsMenuTrigger: () => null,
}));

vi.mock("@/components/task/task-actions-menu-dialogs", () => ({
  TaskActionsMenuDialogs: () => null,
}));

const mockedFetchTask = vi.mocked(fetchTask);

const SUMMARY_TASK: BoardTask = {
  id: "task-1",
  title: "Bounded task",
  workflowStepId: "step-1",
  description: "bounded",
  projection: "summary",
  descriptionTruncated: true,
};

function canonical(description: string): Task {
  return {
    id: "task-1",
    workspace_id: "workspace",
    workflow_id: "workflow",
    workflow_step_id: "step-1",
    title: "Bounded task",
    description,
    state: "TODO",
    priority: "medium",
    position: 0,
    created_at: "2026-12-09T10:00:00Z",
    updated_at: "2026-12-09T10:00:00Z",
  } as unknown as Task;
}

function renderPanel(task: BoardTask | null) {
  return render(
    <ToastProvider>
      <StateProvider
        initialState={{
          workspaces: { items: [], activeId: "workspace" },
          kanban: { workflowId: "workflow", steps: [], tasks: [] },
        }}
      >
        <TooltipProvider>
          <TaskPreviewPanel task={task} onClose={() => undefined} />
        </TooltipProvider>
      </StateProvider>
    </ToastProvider>,
  );
}

describe("TaskPreviewPanel canonical hydration", () => {
  beforeEach(() => mockedFetchTask.mockReset());
  afterEach(cleanup);

  it("hydrates a summary preview and recovers through the 44px Retry control", async () => {
    mockedFetchTask.mockRejectedValueOnce(new Error("offline"));
    renderPanel(SUMMARY_TASK);

    const retry = await screen.findByTestId("task-preview-hydration-retry");
    expect(retry.className).toContain("min-h-11");
    expect(screen.getByTestId("task-preview-hydration-error")).toBeTruthy();

    mockedFetchTask.mockResolvedValueOnce(canonical("full description"));
    fireEvent.click(retry);

    await waitFor(() => expect(screen.queryByTestId("task-preview-hydration-error")).toBeNull());
    expect(mockedFetchTask).toHaveBeenCalledTimes(2);
  });

  it("does not fetch for an already canonical preview", () => {
    renderPanel({ ...SUMMARY_TASK, projection: "full", descriptionTruncated: false });
    expect(mockedFetchTask).not.toHaveBeenCalled();
  });
});
