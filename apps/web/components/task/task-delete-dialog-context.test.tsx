import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { cleanup, fireEvent, render, screen, waitFor } from "@testing-library/react";
import type { ReactNode } from "react";
import { StateProvider } from "@/components/state-provider";
import type { TaskDeletePreflightScope } from "@/lib/api/domains/kanban-api";

const mockGetSubtaskCount = vi.fn();
const mockGetTaskDeletePreflight = vi.fn();
const responsive = vi.hoisted(() => ({ isFinePointer: true }));

vi.mock("@/hooks/use-responsive-breakpoint", () => ({
  useResponsiveBreakpoint: () => ({ isFinePointer: responsive.isFinePointer }),
}));

vi.mock("@/lib/api", () => ({
  getSubtaskCount: (...args: unknown[]) => mockGetSubtaskCount(...args),
  getTaskDeletePreflight: (...args: unknown[]) => mockGetTaskDeletePreflight(...args),
}));

import { TaskDeleteConfirmDialog } from "./task-delete-confirm-dialog";

const TASK_ID = "task-context-1";

function renderDialog(ui: ReactNode) {
  return render(
    <StateProvider initialState={{ kanban: { workflowId: "wf-1", steps: [], tasks: [] } }}>
      {ui}
    </StateProvider>,
  );
}

function makeScope(task: TaskDeletePreflightScope["task"]): TaskDeletePreflightScope {
  return {
    folder_only_host: false,
    folders: [],
    folder_count: 0,
    folder_task_count: 0,
    locations: [],
    cleanup_executor_counts: {},
    task,
  };
}

beforeEach(() => {
  responsive.isFinePointer = true;
  mockGetSubtaskCount.mockReset();
  mockGetSubtaskCount.mockResolvedValue({ count: 0 });
  mockGetTaskDeletePreflight.mockReset();
  mockGetTaskDeletePreflight.mockResolvedValue({
    requires_discard_consent: false,
    workspace_inspection: "complete",
    confirmation_id: "context-ticket",
  });
});

afterEach(cleanup);

describe("TaskDeleteConfirmDialog execution context", () => {
  // @covers AC-TASKS-DELETE-RECOVERY-003.2/.3
  it("labels a local container and explains what keep-files retains", async () => {
    mockGetTaskDeletePreflight.mockResolvedValue({
      requires_discard_consent: false,
      workspace_inspection: "complete",
      confirmation_id: "container-ticket",
      scope: makeScope({
        executor_type: "local_docker",
        executor_name: "Docker Desktop",
        location: "host_container",
        repositories: [{ name: "kdlbs/ingest", branch: "main" }],
        folders: [],
      }),
    });
    renderDialog(
      <TaskDeleteConfirmDialog
        open
        onOpenChange={() => {}}
        taskTitle="Container task"
        taskId={TASK_ID}
        onConfirm={() => {}}
      />,
    );

    const panel = await screen.findByTestId("task-delete-context-panel");
    const panelText = panel.textContent ?? "";
    expect(panelText).toContain("Docker Desktop");
    expect(panelText).toContain("container on this machine");
    expect(panelText).not.toContain("Remote");
    const info = await screen.findByTestId("delete-keep-files-info");
    fireEvent.focus(info);
    expect((await screen.findByRole("tooltip")).textContent).toContain(
      "Keeps the task's container and its files on this machine.",
    );
  });

  // @covers AC-TASKS-DELETE-RECOVERY-003.2/.3
  it("hides single-root context for bulk delete and uses one combined explanation", async () => {
    mockGetTaskDeletePreflight.mockResolvedValue({
      requires_discard_consent: false,
      workspace_inspection: "complete",
      confirmation_id: "bulk-ticket",
      scope: makeScope(null),
    });
    renderDialog(
      <TaskDeleteConfirmDialog
        open
        onOpenChange={() => {}}
        isBulkOperation
        count={2}
        taskIds={["task-1", "task-2"]}
        onConfirm={() => {}}
      />,
    );

    await screen.findByTestId("delete-keep-files-checkbox");
    expect(screen.queryByTestId("task-delete-context-panel")).toBeNull();
    const info = await screen.findByRole("button", {
      name: "More about keeping workspace files",
    });
    fireEvent.focus(info);
    expect((await screen.findByRole("tooltip")).textContent).toContain(
      "Keeps each task's workspace where it runs.",
    );
  });

  // @covers AC-TASKS-DELETE-RECOVERY-001.6/.2
  it("shows a context placeholder and defers the information control while loading", async () => {
    mockGetTaskDeletePreflight.mockImplementation(() => new Promise(() => {}));
    renderDialog(
      <TaskDeleteConfirmDialog
        open
        onOpenChange={() => {}}
        taskTitle="Loading task"
        taskId={TASK_ID}
        onConfirm={() => {}}
      />,
    );

    expect(await screen.findByTestId("task-delete-context-loading")).toBeTruthy();
    expect(screen.getByTestId("delete-keep-files-checkbox")).toBeTruthy();
    expect(screen.queryByTestId("delete-keep-files-info")).toBeNull();
  });
});

describe("TaskDeleteConfirmDialog legacy nested folder", () => {
  // @covers AC-TASKS-DELETE-RECOVERY-003.2/.5
  it("reports a legacy folder as removed with its worktree", async () => {
    const folderPath = "/kandev/tasks/task-a/worktree/assets";
    const folder = { display_name: "assets", local_path: folderPath };
    mockGetTaskDeletePreflight.mockResolvedValue({
      requires_discard_consent: false,
      workspace_inspection: "complete",
      confirmation_id: "nested-folder-ticket",
      scope: {
        ...makeScope({
          executor_type: "worktree",
          executor_name: "Worktree runner",
          location: "host",
          repositories: [],
          folders: [],
          worktree_removed_folders: [folder],
          worktree_removed_folder_count: 1,
        }),
        cleanup_executor_counts: { worktree: 1 },
        worktree_removed_folders: [folder],
        worktree_removed_folder_count: 1,
      },
    });
    renderDialog(
      <TaskDeleteConfirmDialog
        open
        onOpenChange={() => {}}
        taskTitle="Legacy nested folder"
        taskId={TASK_ID}
        onConfirm={() => {}}
      />,
    );

    const panel = await screen.findByTestId("task-delete-context-panel");
    expect(panel.textContent).toContain(folderPath);
    expect(panel.textContent).toContain("removed with worktree");
    const keepFilesCheckbox = await screen.findByTestId("delete-keep-files-checkbox");
    const consequences = screen.getByTestId("task-cleanup-consequences").textContent ?? "";
    expect(consequences).toContain(`will be removed with it: ${folderPath}`);
    expect(consequences).not.toMatch(/not deleted|stay where they are/i);

    fireEvent.click(keepFilesCheckbox);
    await waitFor(() => {
      expect(keepFilesCheckbox.getAttribute("data-state")).toBe("checked");
      expect(panel.textContent).not.toContain("removed with worktree");
    });
    expect(screen.getByText(/Workspace files and branches will remain/)).toBeTruthy();
  });
});
