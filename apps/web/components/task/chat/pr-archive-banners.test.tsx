import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { cleanup, fireEvent, render, screen, waitFor } from "@testing-library/react";

const archiveAndSwitchMock = vi.fn();
const toastMock = vi.fn();
const mockGetSubtaskCount = vi.fn();
const mockGetTaskArchivePreflight = vi.fn();
const viewport = vi.hoisted(() => ({ isMobile: false }));
vi.mock("@/hooks/use-responsive-breakpoint", async (importOriginal) => ({
  ...(await importOriginal<typeof import("@/hooks/use-responsive-breakpoint")>()),
  useResponsiveBreakpoint: () => ({ isMobile: viewport.isMobile, isFinePointer: true }),
}));
const taskPRsByTaskId = vi.hoisted(() => ({
  value: {
    "task-1": [{ pr_number: 42, state: "merged" }],
  } as Record<string, Array<{ pr_number: number; state: string }>>,
}));

const taskPRHook = vi.hoisted(() => ({ loaded: true }));

vi.mock("@/hooks/domains/github/use-task-pr", () => ({
  useTaskPR: (taskId: string | null) => ({
    prs: taskId ? (taskPRsByTaskId.value[taskId] ?? []) : [],
    loaded: taskPRHook.loaded,
    pr: null,
    refresh: () => Promise.resolve(),
    unlink: () => Promise.resolve(),
  }),
}));

type MockStatusSummary = {
  revision: number;
  updated_at: string;
  pull_request?: {
    number?: number;
    state?: string;
    count?: number;
    open_count?: number;
    aggregate_state?: string;
  };
};

const mockState = {
  workspaces: { activeId: "workspace-1" },
  workspaceContextGeneration: 0,
  userSettings: { confirmTaskArchive: true },
  taskOverview: {
    byId: {} as Record<
      string,
      { id: string; workspaceId: string; statusSummary: MockStatusSummary }
    >,
    statusSummariesById: {} as Record<string, MockStatusSummary>,
  },
  taskPRs: {
    workspaceId: "workspace-1",
    workspaceContextGeneration: 0,
    deletedAssociationIdsByTaskId: {},
    get byTaskId() {
      return taskPRsByTaskId.value;
    },
  },
  kanban: {
    tasks: [{ id: "task-1", title: "Task One", primaryExecutorType: "worktree" }],
  },
  kanbanMulti: { snapshots: {} },
};

function setPendingTerminalSummary(taskId: string, state: "merged" | "closed", number = 42) {
  mockState.taskOverview.byId[taskId] = {
    id: taskId,
    workspaceId: "workspace-1",
    statusSummary: {
      revision: 1,
      updated_at: "2026-12-03T10:00:00Z",
      pull_request: {
        number,
        state,
        count: 1,
        aggregate_state: state,
      },
    },
  };
}

vi.mock("@/components/state-provider", () => ({
  useAppStore: (selector: (state: typeof mockState) => unknown) => selector(mockState),
  useAppStoreApi: () => ({ getState: () => mockState }),
}));

vi.mock("@/hooks/use-task-actions", () => ({
  useArchiveAndSwitchTask: () => archiveAndSwitchMock,
}));

vi.mock("@/components/toast-provider", () => ({
  useToast: () => ({ toast: toastMock }),
}));

vi.mock("@/lib/api", () => ({
  getSubtaskCount: (...args: unknown[]) => mockGetSubtaskCount(...args),
  getTaskArchivePreflight: (...args: unknown[]) => mockGetTaskArchivePreflight(...args),
}));

vi.mock("@/lib/local-storage", async (importOriginal) => ({
  ...(await importOriginal<typeof import("@/lib/local-storage")>()),
  markPRClosedBannerDismissed: vi.fn(),
  markPRMergedBannerDismissed: vi.fn(),
  wasPRClosedBannerDismissed: () => false,
  wasPRMergedBannerDismissed: () => false,
}));

import { PRClosedBanner, PRMergedBanner } from "./pr-archive-banners";

const MERGED_BANNER = "pr-merged-banner";
const CLOSED_BANNER = "pr-closed-banner";
const MERGED_ARCHIVE_BUTTON = "pr-merged-archive-button";
const MERGED_ARCHIVE_CONFIRM = "pr-merged-archive-confirm";
const TERMINAL_READONLY = "data-terminal-notice-readonly";

async function findEnabledConfirm(testId: string) {
  await screen.findByTestId<HTMLButtonElement>(testId);
  await waitFor(() => expect(screen.getByTestId<HTMLButtonElement>(testId).disabled).toBe(false));
  return screen.getByTestId<HTMLButtonElement>(testId);
}

beforeEach(() => {
  viewport.isMobile = false;
  archiveAndSwitchMock.mockResolvedValue(undefined);
  mockGetSubtaskCount.mockResolvedValue({ count: 0 });
  mockGetTaskArchivePreflight.mockResolvedValue({ repositories: [], blocked_subtasks: 0 });
  mockState.userSettings.confirmTaskArchive = true;
  mockState.taskOverview.byId = {};
  taskPRHook.loaded = true;
  taskPRsByTaskId.value = {
    "task-1": [{ pr_number: 42, state: "merged" }],
  };
});

afterEach(() => {
  cleanup();
  vi.restoreAllMocks();
  vi.clearAllMocks();
});

describe("PRMergedBanner", () => {
  it("uses a concise localized terminal message at desktop width", () => {
    render(<PRMergedBanner taskId="task-1" />);
    expect(screen.getByTestId(MERGED_BANNER).textContent).toContain("PR #42 merged");
  });

  it("uses the count-aware message once all PRs are merged", () => {
    taskPRsByTaskId.value = {
      "task-1": [
        { pr_number: 42, state: "merged" },
        { pr_number: 43, state: "merged" },
      ],
    };
    render(<PRMergedBanner taskId="task-1" />);
    expect(screen.getByTestId(MERGED_BANNER).textContent).toContain("All 2 PRs merged");
  });

  it("opens the confirmation dialog instead of archiving directly", async () => {
    render(<PRMergedBanner taskId="task-1" />);

    fireEvent.click(screen.getByTestId(MERGED_ARCHIVE_BUTTON));

    expect(await screen.findByTestId(MERGED_ARCHIVE_CONFIRM)).toBeTruthy();
    expect(screen.getByTestId("task-confirmation-outcome").textContent).toMatch(
      /Archive [“"]?Task One[”"]?\?/i,
    );
    expect(archiveAndSwitchMock).not.toHaveBeenCalled();
  });

  it("archives after confirming, without a success toast", async () => {
    render(<PRMergedBanner taskId="task-1" />);

    fireEvent.click(screen.getByTestId(MERGED_ARCHIVE_BUTTON));
    fireEvent.click(await findEnabledConfirm(MERGED_ARCHIVE_CONFIRM));

    await waitFor(() =>
      expect(archiveAndSwitchMock).toHaveBeenCalledWith("task-1", { cascade: false }),
    );
    expect(toastMock).not.toHaveBeenCalled();
  });

  it("does not archive when the dialog is cancelled", async () => {
    render(<PRMergedBanner taskId="task-1" />);

    fireEvent.click(screen.getByTestId(MERGED_ARCHIVE_BUTTON));
    await findEnabledConfirm(MERGED_ARCHIVE_CONFIRM);
    fireEvent.click(screen.getByText("Cancel"));

    await waitFor(() => expect(screen.queryByTestId(MERGED_ARCHIVE_CONFIRM)).toBeNull());
    expect(archiveAndSwitchMock).not.toHaveBeenCalled();
    expect(screen.getByTestId(MERGED_BANNER)).toBeTruthy();
  });

  it("keeps the failure toast when archive fails", async () => {
    archiveAndSwitchMock.mockRejectedValueOnce(new Error("archive failed"));
    render(<PRMergedBanner taskId="task-1" />);

    fireEvent.click(screen.getByTestId(MERGED_ARCHIVE_BUTTON));
    fireEvent.click(await findEnabledConfirm(MERGED_ARCHIVE_CONFIRM));

    await waitFor(() =>
      expect(toastMock).toHaveBeenCalledWith({
        description: "Failed to archive task",
        variant: "error",
      }),
    );
  });

  it("passes cascade=true through when the subtask checkbox is ticked", async () => {
    mockGetSubtaskCount.mockResolvedValue({ count: 2 });
    render(<PRMergedBanner taskId="task-1" />);

    fireEvent.click(screen.getByTestId(MERGED_ARCHIVE_BUTTON));
    fireEvent.click(await screen.findByTestId("archive-cascade-checkbox"));
    fireEvent.click(screen.getByTestId(MERGED_ARCHIVE_CONFIRM));

    await waitFor(() =>
      expect(archiveAndSwitchMock).toHaveBeenCalledWith("task-1", { cascade: true }),
    );
  });

  it("disables the confirm button while an archive is in flight", async () => {
    let resolveArchive: () => void = () => {};
    archiveAndSwitchMock.mockImplementation(
      () => new Promise<void>((resolve) => (resolveArchive = resolve)),
    );
    render(<PRMergedBanner taskId="task-1" />);

    fireEvent.click(screen.getByTestId(MERGED_ARCHIVE_BUTTON));
    fireEvent.click(await findEnabledConfirm(MERGED_ARCHIVE_CONFIRM));
    await waitFor(() => expect(archiveAndSwitchMock).toHaveBeenCalledTimes(1));

    // Reopen while the async archive is still pending: confirm must be disabled.
    fireEvent.click(screen.getByTestId(MERGED_ARCHIVE_BUTTON));
    const confirm = await screen.findByTestId<HTMLButtonElement>(MERGED_ARCHIVE_CONFIRM);
    expect(confirm.disabled).toBe(true);
    fireEvent.click(confirm);
    expect(archiveAndSwitchMock).toHaveBeenCalledTimes(1);

    resolveArchive();
    await waitFor(() =>
      expect(screen.getByTestId<HTMLButtonElement>(MERGED_ARCHIVE_CONFIRM).disabled).toBe(false),
    );
  });

  it("falls back to a generic title when the task is not in the store", async () => {
    taskPRsByTaskId.value = {
      "task-2": [{ pr_number: 7, state: "merged" }],
    };
    render(<PRMergedBanner taskId="task-2" />);

    fireEvent.click(screen.getByTestId(MERGED_ARCHIVE_BUTTON));

    expect(await screen.findByTestId(MERGED_ARCHIVE_CONFIRM)).toBeTruthy();
    expect(screen.getByTestId("task-confirmation-outcome").textContent).toMatch(
      /Archive [“"]?this task[”"]?\?/i,
    );
  });
});

describe("PRClosedBanner", () => {
  it("distinguishes the concise closed notice from a merged PR", () => {
    viewport.isMobile = true;
    taskPRsByTaskId.value = { "task-1": [{ pr_number: 42, state: "closed" }] };
    render(<PRClosedBanner taskId="task-1" />);
    expect(screen.getByTestId(CLOSED_BANNER).textContent).toContain(
      "PR #42 closed without merging",
    );
  });

  it("counts all closed PRs without describing them as merged", () => {
    viewport.isMobile = true;
    taskPRsByTaskId.value = {
      "task-1": [
        { pr_number: 42, state: "closed" },
        { pr_number: 43, state: "closed" },
      ],
    };
    render(<PRClosedBanner taskId="task-1" />);
    expect(screen.getByTestId(CLOSED_BANNER).textContent).toContain(
      "All 2 PRs closed without merging",
    );
  });

  it("archives through the confirmation dialog", async () => {
    taskPRsByTaskId.value = {
      "task-1": [{ pr_number: 42, state: "closed" }],
    };
    render(<PRClosedBanner taskId="task-1" />);

    fireEvent.click(screen.getByTestId("pr-closed-archive-button"));
    expect(archiveAndSwitchMock).not.toHaveBeenCalled();
    fireEvent.click(await findEnabledConfirm("pr-closed-archive-confirm"));

    await waitFor(() =>
      expect(archiveAndSwitchMock).toHaveBeenCalledWith("task-1", { cascade: false }),
    );
  });
});

describe("terminal notice eligibility", () => {
  it.each([
    { label: "absent", prs: [] },
    { label: "open", prs: [{ pr_number: 42, state: "open" }] },
    {
      label: "mixed",
      prs: [
        { pr_number: 42, state: "merged" },
        { pr_number: 43, state: "closed" },
      ],
    },
  ])("does not offer terminal archive for $label PRs", ({ prs }) => {
    taskPRsByTaskId.value = { "task-1": prs };
    render(
      <>
        <PRMergedBanner taskId="task-1" />
        <PRClosedBanner taskId="task-1" />
      </>,
    );
    expect(screen.queryByTestId(MERGED_BANNER)).toBeNull();
    expect(screen.queryByTestId(CLOSED_BANNER)).toBeNull();
  });
});

describe("pending terminal notice", () => {
  it("stays read-only when an old merged summary resolves to an open PR", () => {
    mockState.userSettings.confirmTaskArchive = false;
    setPendingTerminalSummary("task-1", "merged");
    taskPRsByTaskId.value = {};
    taskPRHook.loaded = false;

    const view = render(<PRMergedBanner taskId="task-1" />);
    const banner = screen.getByTestId(MERGED_BANNER);
    expect(banner.getAttribute(TERMINAL_READONLY)).toBe("true");
    expect(banner.textContent).toContain("PR #42 merged");
    expect(screen.queryByTestId(MERGED_ARCHIVE_BUTTON)).toBeNull();
    expect(screen.queryByTestId("pr-merged-dismiss-button")).toBeNull();

    taskPRsByTaskId.value = { "task-1": [{ pr_number: 42, state: "open" }] };
    taskPRHook.loaded = true;
    view.rerender(<PRMergedBanner taskId="task-1" />);

    expect(screen.queryByTestId(MERGED_BANNER)).toBeNull();
    expect(archiveAndSwitchMock).not.toHaveBeenCalled();
  });

  it("stays read-only when an old closed summary resolves to a mixed result", () => {
    mockState.userSettings.confirmTaskArchive = false;
    setPendingTerminalSummary("task-1", "closed");
    taskPRsByTaskId.value = {};
    taskPRHook.loaded = false;

    const view = render(<PRClosedBanner taskId="task-1" />);
    const banner = screen.getByTestId(CLOSED_BANNER);
    expect(banner.getAttribute(TERMINAL_READONLY)).toBe("true");
    expect(banner.textContent).toContain("PR #42 closed without merging");
    expect(screen.queryByTestId("pr-closed-archive-button")).toBeNull();
    expect(screen.queryByTestId("pr-closed-dismiss-button")).toBeNull();

    taskPRsByTaskId.value = {
      "task-1": [
        { pr_number: 42, state: "merged" },
        { pr_number: 43, state: "open" },
      ],
    };
    taskPRHook.loaded = true;
    view.rerender(<PRClosedBanner taskId="task-1" />);

    expect(screen.queryByTestId(CLOSED_BANNER)).toBeNull();
    expect(archiveAndSwitchMock).not.toHaveBeenCalled();
  });

  it("enables archive only after the full list qualifies", () => {
    setPendingTerminalSummary("task-1", "merged");
    taskPRsByTaskId.value = {};
    taskPRHook.loaded = false;

    const view = render(<PRMergedBanner taskId="task-1" />);
    expect(screen.getByTestId(MERGED_BANNER).getAttribute(TERMINAL_READONLY)).toBe("true");
    expect(screen.queryByTestId(MERGED_ARCHIVE_BUTTON)).toBeNull();

    taskPRsByTaskId.value = { "task-1": [{ pr_number: 42, state: "merged" }] };
    taskPRHook.loaded = true;
    view.rerender(<PRMergedBanner taskId="task-1" />);

    expect(screen.getByTestId(MERGED_BANNER).getAttribute(TERMINAL_READONLY)).toBeNull();
    expect(screen.getByTestId(MERGED_ARCHIVE_BUTTON)).not.toBeNull();
  });
});
