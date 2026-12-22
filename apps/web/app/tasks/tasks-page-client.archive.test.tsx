import { afterEach, describe, expect, it, vi } from "vitest";
import { cleanup, fireEvent, render, screen, waitFor } from "@testing-library/react";
import { StateProvider } from "@/components/state-provider";
import { defaultSettingsState } from "@/lib/state/slices/settings/settings-slice";

const { archiveTask, listTasksByWorkspace, toast } = vi.hoisted(() => ({
  archiveTask: vi.fn(),
  listTasksByWorkspace: vi.fn(),
  toast: vi.fn(),
}));
vi.mock("@/lib/routing/client-router", () => ({
  useRouter: () => ({ push: vi.fn(), replace: vi.fn() }),
  useSearchParams: () => new URLSearchParams(),
}));
vi.mock("@/lib/api", () => ({
  archiveTask,
  deleteTask: vi.fn(),
  unarchiveTask: vi.fn(),
  listTasksByWorkspace,
  updateUserSettings: vi.fn().mockResolvedValue({}),
}));
vi.mock("@/components/toast-provider", () => ({
  useToast: () => ({ toast, dismissToast: vi.fn() }),
}));
vi.mock("@/hooks/use-kanban-display-settings", () => ({
  useKanbanDisplaySettings: () => ({
    activeWorkspaceId: "ws1",
    activeWorkflowId: null,
    workflowFilterIds: [],
    repositoryIds: [],
    repositories: [],
    selectedRepositoryId: null,
  }),
}));
vi.mock("@/hooks/use-debounce", () => ({ useDebounce: (value: unknown) => value }));
vi.mock("@/hooks/use-task-listing-view", () => ({
  useTaskListingView: () => ({ effectiveView: "list", setView: vi.fn() }),
}));
vi.mock("@/hooks/use-foreground-refresh", () => ({ useForegroundRefresh: () => undefined }));
vi.mock("@/hooks/use-workflow-snapshot", () => ({ useWorkflowSnapshot: () => undefined }));
vi.mock("@/hooks/domains/gitlab/use-task-mr", () => ({ useWorkspaceMRs: () => undefined }));
vi.mock("@/hooks/domains/github/use-task-pr", () => ({ useWorkspacePRs: () => undefined }));
vi.mock("./tasks-page-content", () => ({
  TasksPageContent: ({
    onArchive,
  }: {
    onArchive: (taskId: string, opts?: { cascade?: boolean }) => Promise<void>;
  }) => (
    <button onClick={() => void onArchive("archive-task", { cascade: true })}>Archive task</button>
  ),
}));
import { TasksPageDesktopClient } from "./tasks-page-desktop-client";

afterEach(() => {
  cleanup();
  vi.clearAllMocks();
});

function renderPage() {
  return render(
    <StateProvider
      initialState={{
        workspaces: { items: [], activeId: "ws1" },
        userSettings: { ...defaultSettingsState.userSettings, loaded: true },
      }}
    >
      <TasksPageDesktopClient
        workspaces={[]}
        initialRepositories={[]}
        initialTasks={[]}
        initialTotal={0}
        initialDataLoaded
        initialSort="updated_desc"
        initialGroup="none"
      />
    </StateProvider>,
  );
}

describe("Desktop Tasks page archiving", () => {
  // @covers AC-TASKS-REMOVAL-NAVIGATION-004.1, AC-TASKS-REMOVAL-NAVIGATION-004.2
  it("refreshes the list after a successful archive without a progress or success toast", async () => {
    listTasksByWorkspace.mockResolvedValue({ tasks: [], total: 0 });
    archiveTask.mockResolvedValue(undefined);
    renderPage();
    await waitFor(() => expect(listTasksByWorkspace).toHaveBeenCalled());
    listTasksByWorkspace.mockClear();

    fireEvent.click(screen.getByRole("button", { name: "Archive task" }));

    await waitFor(() =>
      expect(archiveTask).toHaveBeenCalledWith("archive-task", { cascade: true }),
    );
    await waitFor(() => expect(listTasksByWorkspace).toHaveBeenCalledTimes(1));
    expect(toast).not.toHaveBeenCalled();
  });

  // @covers AC-TASKS-REMOVAL-NAVIGATION-004.2
  it("reports archive rejection without a progress or success toast", async () => {
    listTasksByWorkspace.mockResolvedValue({ tasks: [], total: 0 });
    const error = new Error("Archive unavailable");
    archiveTask.mockRejectedValueOnce(error);
    renderPage();
    await waitFor(() => expect(listTasksByWorkspace).toHaveBeenCalled());
    listTasksByWorkspace.mockClear();

    fireEvent.click(screen.getByRole("button", { name: "Archive task" }));

    await waitFor(() =>
      expect(toast).toHaveBeenCalledWith({
        title: "Failed to archive task",
        description: "Archive unavailable",
        variant: "error",
      }),
    );
    expect(toast).toHaveBeenCalledTimes(1);
    expect(listTasksByWorkspace).not.toHaveBeenCalled();
  });
});
