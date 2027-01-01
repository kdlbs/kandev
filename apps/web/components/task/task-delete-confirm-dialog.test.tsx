/* eslint-disable max-lines -- This test file covers the dialog's complete focus, preflight, cleanup, and bulk-operation contract. */
import { describe, it, expect, vi, beforeEach, afterEach } from "vitest";
import { useRef, useState, type ReactNode } from "react";
import { act, render, screen, cleanup, waitFor, fireEvent } from "@testing-library/react";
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
import { expectCompactWarning } from "./task-confirm-dialog.test-helpers";

type SeedTask = {
  id: string;
  foregroundActivity?: "generating" | "background" | null;
  workspaceMode?: "inherit_parent" | "new_workspace" | "shared_group";
};

// The dialog reads live foreground_activity from the store via useTaskInFlight,
// so every render needs a StateProvider. `tasks` seeds the active kanban tasks
// the guard resolves.
function renderDialog(ui: ReactNode, tasks: SeedTask[] = []) {
  return render(
    <StateProvider
      initialState={{
        kanban: {
          workflowId: "wf-1",
          steps: [],
          tasks: tasks.map((t) => ({
            id: t.id,
            workflowId: "wf-1",
            workflowStepId: "step-1",
            title: t.id,
            position: 0,
            foregroundActivity: t.foregroundActivity ?? undefined,
            workspaceMode: t.workspaceMode,
          })),
        },
      }}
    >
      {ui}
    </StateProvider>,
  );
}

const WARNING_TESTID = "still-working-warning";
const DISCARD_CHECKBOX_TESTID = "delete-discard-worktree-checkbox";
const CASCADE_CHECKBOX_TESTID = "delete-cascade-checkbox";
const UNVERIFIED_CHECKBOX_TESTID = "delete-unverified-workspace-checkbox";
const KEEP_FILES_CHECKBOX_TESTID = "delete-keep-files-checkbox";
const KEEP_FILES_INFO_DISCLOSURE_TESTID = "delete-keep-files-info-disclosure";
const ARIA_CHECKED = "aria-checked";
const TASK_ID = "task-1";
const CONFIRMATION_ID = "confirmation-1";

beforeEach(() => {
  responsive.isFinePointer = true;
  mockGetSubtaskCount.mockReset();
  mockGetTaskDeletePreflight.mockReset();
  mockGetTaskDeletePreflight.mockResolvedValue({
    requires_discard_consent: false,
    confirmation_id: CONFIRMATION_ID,
  });
});

function makeDeleteScope(
  overrides: Partial<TaskDeletePreflightScope> = {},
): TaskDeletePreflightScope {
  const scope: TaskDeletePreflightScope = {
    folder_only_host: false,
    folders: [],
    folder_count: 0,
    folder_task_count: 0,
    locations: ["host"],
    cleanup_executor_counts: {},
    task: {
      executor_type: "local",
      executor_name: "Local",
      location: "host",
      repositories: [],
      folders: [],
    },
  };
  return { ...scope, ...overrides };
}

afterEach(cleanup);

function FocusReturnHarness({ custom }: { custom: boolean }) {
  const [open, setOpen] = useState(true);
  const fallback = useRef<HTMLButtonElement>(null);
  const customTarget = useRef<HTMLButtonElement>(null);
  return (
    <>
      <button ref={fallback}>Fallback trigger</button>
      <button ref={customTarget}>Surviving thread</button>
      <TaskDeleteConfirmDialog
        open={open}
        onOpenChange={setOpen}
        taskId={TASK_ID}
        executorType="local"
        onConfirm={() => {}}
        focusReturnRef={fallback}
        onCloseAutoFocus={
          custom
            ? (event) => {
                event.preventDefault();
                customTarget.current?.focus();
              }
            : undefined
        }
      />
    </>
  );
}

it.each([false, true])(
  "preserves dialog focus return with a custom override (%s)",
  async (custom) => {
    mockGetSubtaskCount.mockResolvedValue({ count: 0 });
    renderDialog(<FocusReturnHarness custom={custom} />);
    fireEvent.click(screen.getByRole("button", { name: "Cancel" }));
    await waitFor(() =>
      expect(document.activeElement).toBe(
        screen.getByRole("button", { name: custom ? "Surviving thread" : "Fallback trigger" }),
      ),
    );
  },
);

// eslint-disable-next-line max-lines-per-function -- The dialog scenarios share one provider and preflight fixture.
describe("TaskDeleteConfirmDialog", () => {
  it("contains long confirmation content in a scrolling body with touch-safe actions", () => {
    mockGetSubtaskCount.mockResolvedValue({ count: 0 });
    renderDialog(
      <TaskDeleteConfirmDialog
        open
        onOpenChange={() => {}}
        taskTitle="A task with a title that needs to wrap inside a phone confirmation surface"
        taskId={TASK_ID}
        executorType="sprites"
        isInFlight
        confirmTestId="confirm"
        onConfirm={() => {}}
      />,
    );

    const dialog = screen.getByRole("alertdialog");
    expect(dialog.className).toContain("max-h-[calc(100dvh-2rem)]");
    expect(dialog.className).toContain("grid-rows-[auto_minmax(0,1fr)_auto]");
    expect(dialog.className).toContain("overflow-hidden");
    expect(screen.getByTestId("task-confirmation-body").className).toContain("min-h-0");
    expect(screen.getByTestId("task-confirmation-body").className).toContain("space-y-3");
    expect(screen.getByTestId("task-confirmation-body").className).toContain("overflow-y-auto");
    expect(screen.getByTestId("confirm").className).toContain("min-h-[44px]");
    expect(screen.getByTestId("confirm").className).toContain("w-full");
    expect(screen.getByTestId("confirm").getAttribute("data-variant")).toBe("destructive");
  });

  it("hides the cascade checkbox when the task has no subtasks", async () => {
    mockGetSubtaskCount.mockResolvedValue({ count: 0 });
    const onConfirm = vi.fn();
    renderDialog(
      <TaskDeleteConfirmDialog
        open
        onOpenChange={() => {}}
        taskTitle="My task"
        taskId={TASK_ID}
        onConfirm={onConfirm}
        confirmTestId="confirm"
      />,
    );
    await waitFor(() => expect(mockGetSubtaskCount).toHaveBeenCalledWith(TASK_ID));
    expect(screen.queryByTestId(CASCADE_CHECKBOX_TESTID)).toBeNull();

    fireEvent.click(screen.getByTestId("confirm"));
    expect(onConfirm).toHaveBeenCalledWith({
      cascade: false,
      discardWorktreeChanges: false,
      confirmationId: CONFIRMATION_ID,
    });
  });

  it("shows the cascade checkbox when the task has subtasks; defaults to unchecked", async () => {
    mockGetSubtaskCount.mockResolvedValue({ count: 3 });
    const onConfirm = vi.fn();
    renderDialog(
      <TaskDeleteConfirmDialog
        open
        onOpenChange={() => {}}
        taskTitle="My task"
        taskId={TASK_ID}
        onConfirm={onConfirm}
        confirmTestId="confirm"
      />,
    );
    await screen.findByTestId(CASCADE_CHECKBOX_TESTID);
    expect(screen.getByText(/Also delete 3 subtasks/i)).toBeTruthy();

    fireEvent.click(screen.getByTestId("confirm"));
    expect(onConfirm).toHaveBeenCalledWith({
      cascade: false,
      discardWorktreeChanges: false,
      confirmationId: CONFIRMATION_ID,
    });
  });

  it("propagates cascade=true when the user ticks the checkbox", async () => {
    mockGetSubtaskCount.mockResolvedValue({ count: 2 });
    const onConfirm = vi.fn();
    renderDialog(
      <TaskDeleteConfirmDialog
        open
        onOpenChange={() => {}}
        taskTitle="My task"
        taskId={TASK_ID}
        onConfirm={onConfirm}
        confirmTestId="confirm"
      />,
    );
    const checkbox = await screen.findByTestId(CASCADE_CHECKBOX_TESTID);
    fireEvent.click(checkbox);
    await waitFor(() => expect(mockGetTaskDeletePreflight).toHaveBeenCalledTimes(2));
    fireEvent.click(screen.getByTestId("confirm"));
    expect(onConfirm).toHaveBeenCalledWith({
      cascade: true,
      discardWorktreeChanges: false,
      confirmationId: CONFIRMATION_ID,
    });
  });

  it("sums subtask counts across taskIds for bulk delete", async () => {
    mockGetSubtaskCount.mockImplementation((id: string) =>
      Promise.resolve({ count: id === "a" ? 2 : 5 }),
    );
    renderDialog(
      <TaskDeleteConfirmDialog
        open
        onOpenChange={() => {}}
        isBulkOperation
        count={2}
        taskIds={["a", "b"]}
        onConfirm={() => {}}
      />,
    );
    await screen.findByText(/Also delete 7 subtasks/i);
  });
});

describe("TaskDeleteConfirmDialog discard consent", () => {
  it("hides discard consent for a clean worktree and confirms without consent", async () => {
    mockGetSubtaskCount.mockResolvedValue({ count: 0 });
    mockGetTaskDeletePreflight.mockResolvedValue({
      requires_discard_consent: false,
      confirmation_id: CONFIRMATION_ID,
    });
    const onConfirm = vi.fn();
    renderDialog(
      <TaskDeleteConfirmDialog
        open
        onOpenChange={() => {}}
        taskTitle="My task"
        taskId={TASK_ID}
        executorType="worktree"
        onConfirm={onConfirm}
        confirmTestId="confirm"
      />,
    );

    await waitFor(() =>
      expect(mockGetTaskDeletePreflight).toHaveBeenCalledWith([TASK_ID], false, false),
    );
    expect(screen.queryByTestId(DISCARD_CHECKBOX_TESTID)).toBeNull();
    fireEvent.click(screen.getByTestId("confirm"));
    expect(onConfirm).toHaveBeenCalledWith({
      cascade: false,
      discardWorktreeChanges: false,
      confirmationId: CONFIRMATION_ID,
    });
  });

  it("requires explicit discard consent for worktree cleanup", async () => {
    mockGetSubtaskCount.mockResolvedValue({ count: 0 });
    mockGetTaskDeletePreflight.mockResolvedValue({
      requires_discard_consent: true,
      confirmation_id: CONFIRMATION_ID,
    });
    const onConfirm = vi.fn();
    renderDialog(
      <TaskDeleteConfirmDialog
        open
        onOpenChange={() => {}}
        taskTitle="My task"
        taskId={TASK_ID}
        executorType="worktree"
        onConfirm={onConfirm}
        confirmTestId="confirm"
      />,
    );

    const discard = await screen.findByTestId(DISCARD_CHECKBOX_TESTID);
    const confirm = screen.getByTestId("confirm") as HTMLButtonElement;
    expect(confirm.disabled).toBe(true);
    fireEvent.click(confirm);
    expect(onConfirm).not.toHaveBeenCalled();

    fireEvent.click(discard);
    await waitFor(() =>
      expect(mockGetTaskDeletePreflight).toHaveBeenLastCalledWith([TASK_ID], false, true),
    );
    await waitFor(() =>
      expect(screen.getByTestId(DISCARD_CHECKBOX_TESTID).getAttribute(ARIA_CHECKED)).toBe("true"),
    );
    await waitFor(() => expect(confirm.disabled).toBe(false));
    fireEvent.click(confirm);
    expect(onConfirm).toHaveBeenCalledWith({
      cascade: false,
      discardWorktreeChanges: true,
      confirmationId: CONFIRMATION_ID,
    });
  });

  it("shows discard consent when a cascade can include child worktrees", async () => {
    mockGetSubtaskCount.mockResolvedValue({ count: 1 });
    mockGetTaskDeletePreflight.mockResolvedValue({
      requires_discard_consent: true,
      confirmation_id: CONFIRMATION_ID,
    });
    renderDialog(
      <TaskDeleteConfirmDialog
        open
        onOpenChange={() => {}}
        taskTitle="Parent task"
        taskId={TASK_ID}
        executorType="local"
        onConfirm={() => {}}
      />,
    );

    expect(await screen.findByTestId(DISCARD_CHECKBOX_TESTID)).toBeTruthy();
  });
});

describe("TaskDeleteConfirmDialog discard consent state", () => {
  it("hides the discard option and disables Delete while inspection is pending", async () => {
    let resolvePreflight: (value: {
      requires_discard_consent: boolean;
      confirmation_id: string;
    }) => void = () => {};
    mockGetTaskDeletePreflight.mockImplementationOnce(
      () =>
        new Promise((resolve) => {
          resolvePreflight = resolve;
        }),
    );
    mockGetSubtaskCount.mockResolvedValue({ count: 0 });
    renderDialog(
      <TaskDeleteConfirmDialog
        open
        onOpenChange={() => {}}
        taskTitle="My task"
        taskId={TASK_ID}
        executorType="worktree"
        onConfirm={() => {}}
        confirmTestId="confirm"
      />,
    );

    expect(await screen.findByTestId("delete-preflight-loading")).toBeTruthy();
    expect(screen.queryByTestId(DISCARD_CHECKBOX_TESTID)).toBeNull();
    expect((screen.getByTestId("confirm") as HTMLButtonElement).disabled).toBe(true);
    resolvePreflight({ requires_discard_consent: false, confirmation_id: CONFIRMATION_ID });
    await waitFor(() =>
      expect((screen.getByTestId("confirm") as HTMLButtonElement).disabled).toBe(false),
    );
  });

  it("shows a retry action and keeps Delete disabled after inspection errors", async () => {
    mockGetTaskDeletePreflight.mockRejectedValueOnce(new Error("inspection failed"));
    mockGetTaskDeletePreflight.mockResolvedValueOnce({
      requires_discard_consent: true,
      confirmation_id: CONFIRMATION_ID,
    });
    mockGetSubtaskCount.mockResolvedValue({ count: 0 });
    renderDialog(
      <TaskDeleteConfirmDialog
        open
        onOpenChange={() => {}}
        taskTitle="My task"
        taskId={TASK_ID}
        executorType="worktree"
        onConfirm={() => {}}
        confirmTestId="confirm"
      />,
    );

    const error = await screen.findByTestId("delete-preflight-error");
    expect(error).toBeTruthy();
    expect(screen.queryByTestId(DISCARD_CHECKBOX_TESTID)).toBeNull();
    expect((screen.getByTestId("confirm") as HTMLButtonElement).disabled).toBe(true);
    fireEvent.click(screen.getByRole("button", { name: "Retry" }));
    expect(await screen.findByTestId(DISCARD_CHECKBOX_TESTID)).toBeTruthy();
    expect((screen.getByTestId("confirm") as HTMLButtonElement).disabled).toBe(true);
  });

  it("invalidates checked consent when the delete scope changes", async () => {
    mockGetSubtaskCount.mockResolvedValue({ count: 1 });
    mockGetTaskDeletePreflight.mockImplementation(
      (_ids: string[], cascade: boolean, discardWorktreeChanges: boolean) =>
        Promise.resolve({
          requires_discard_consent: !cascade,
          confirmation_id: `confirmation-${cascade}-${discardWorktreeChanges}`,
        }),
    );
    renderDialog(
      <TaskDeleteConfirmDialog
        open
        onOpenChange={() => {}}
        taskTitle="Parent task"
        taskId={TASK_ID}
        executorType="worktree"
        onConfirm={() => {}}
        confirmTestId="confirm"
      />,
    );

    const discard = await screen.findByTestId(DISCARD_CHECKBOX_TESTID);
    fireEvent.click(discard);
    await waitFor(() =>
      expect(screen.getByTestId(DISCARD_CHECKBOX_TESTID).getAttribute(ARIA_CHECKED)).toBe("true"),
    );
    fireEvent.click(screen.getByTestId(CASCADE_CHECKBOX_TESTID));
    await waitFor(() =>
      expect(mockGetTaskDeletePreflight).toHaveBeenLastCalledWith([TASK_ID], true, false),
    );
    expect(screen.queryByTestId(DISCARD_CHECKBOX_TESTID)).toBeNull();
    fireEvent.click(screen.getByTestId(CASCADE_CHECKBOX_TESTID));
    const freshDiscard = await screen.findByTestId(DISCARD_CHECKBOX_TESTID);
    expect(freshDiscard.getAttribute(ARIA_CHECKED)).toBe("false");
    await waitFor(() =>
      expect(mockGetTaskDeletePreflight).toHaveBeenLastCalledWith([TASK_ID], false, false),
    );
  });
});

describe("TaskDeleteConfirmDialog executor cleanup copy", () => {
  it("states the named delete outcome directly and separates cleanup effects", () => {
    mockGetSubtaskCount.mockResolvedValue({ count: 0 });
    renderDialog(
      <TaskDeleteConfirmDialog
        open
        onOpenChange={() => {}}
        taskTitle="My task"
        taskId={TASK_ID}
        executorType="worktree"
        onConfirm={() => {}}
      />,
    );

    expect(screen.getByTestId("task-delete-heading").textContent).toBe('Delete "My task"');
    expect(screen.getByTestId("task-delete-heading").getAttribute("title")).toBe("My task");
    expect(screen.getByTestId("task-confirmation-outcome").textContent).toBe(
      "This action cannot be undone.",
    );
    expect(screen.getByTestId("task-cleanup-effects").tagName).toBe("UL");
    expect(screen.getByTestId("task-cleanup-effects").querySelectorAll("li")).toHaveLength(2);
    expect(screen.getByTestId("task-cleanup-notes").tagName).toBe("DIV");
    expect(screen.queryByText(/Are you sure/i)).toBeNull();
  });

  it("local reassures repo is untouched", async () => {
    mockGetSubtaskCount.mockResolvedValue({ count: 0 });
    renderDialog(
      <TaskDeleteConfirmDialog
        open
        onOpenChange={() => {}}
        taskTitle="My task"
        taskId={TASK_ID}
        executorType="local"
        onConfirm={() => {}}
      />,
    );
    expect(screen.getByText(/directly in your repo/i)).toBeTruthy();
    expect(screen.getByText(/not touched/i)).toBeTruthy();
  });

  it("worktree describes worktree+branch removal", async () => {
    mockGetSubtaskCount.mockResolvedValue({ count: 0 });
    renderDialog(
      <TaskDeleteConfirmDialog
        open
        onOpenChange={() => {}}
        taskTitle="My task"
        taskId={TASK_ID}
        executorType="worktree"
        onConfirm={() => {}}
      />,
    );
    expect(screen.getByText(/worktree and its branch will be deleted/i)).toBeTruthy();
  });

  it("groups bulk delete copy by executor type", async () => {
    mockGetSubtaskCount.mockResolvedValue({ count: 0 });
    renderDialog(
      <TaskDeleteConfirmDialog
        open
        onOpenChange={() => {}}
        isBulkOperation
        count={3}
        taskIds={["a", "b", "c"]}
        executorTypes={["worktree", "worktree", "local"]}
        onConfirm={() => {}}
      />,
    );
    expect(screen.getByText(/2 worktrees/i)).toBeTruthy();
    expect(screen.getByText(/1 local task/i)).toBeTruthy();
  });

  it("falls back to a generic message when no executorType is provided", async () => {
    mockGetSubtaskCount.mockResolvedValue({ count: 0 });
    renderDialog(
      <TaskDeleteConfirmDialog
        open
        onOpenChange={() => {}}
        taskTitle="My task"
        taskId={TASK_ID}
        onConfirm={() => {}}
      />,
    );
    expect(screen.getByText(/Any running agent sessions will be stopped/i)).toBeTruthy();
    expect(screen.queryByTestId(DISCARD_CHECKBOX_TESTID)).toBeNull();
  });
});

it("uses the preflight scope for repository and folder consequences", async () => {
  mockGetSubtaskCount.mockResolvedValue({ count: 0 });
  mockGetTaskDeletePreflight.mockResolvedValue({
    requires_discard_consent: false,
    confirmation_id: CONFIRMATION_ID,
    scope: {
      folder_only_host: false,
      folders: [{ display_name: "Assets", local_path: "/repo/assets" }],
      folder_count: 1,
      folder_task_count: 1,
      locations: ["host"],
      cleanup_executor_counts: { worktree: 1 },
      task: null,
    },
  });
  renderDialog(
    <TaskDeleteConfirmDialog
      open
      onOpenChange={() => {}}
      taskTitle="My task"
      taskId={TASK_ID}
      executorType="local"
      onConfirm={() => {}}
    />,
  );

  expect(await screen.findByText(/worktree and its branch will be deleted/i)).toBeTruthy();
  expect(
    screen.getByText(
      /Folders used by this task are not deleted\. Their files stay where they are\./i,
    ),
  ).toBeTruthy();
});

describe("TaskDeleteConfirmDialog execution context and keep-files help", () => {
  it("keeps single-root context through cascade and opens remote help on focus", async () => {
    mockGetSubtaskCount.mockResolvedValue({ count: 2 });
    const scope = makeDeleteScope({
      task: {
        executor_type: "plugin_remote",
        executor_name: "prod-cluster",
        location: "remote",
        repositories: [{ name: "kdlbs/ingest", branch: "feature/queue-v2" }],
        folders: [{ display_name: "Assets", local_path: "/workspace/assets" }],
      },
    });
    mockGetTaskDeletePreflight.mockImplementation((_ids: string[], cascade: boolean) =>
      Promise.resolve({
        requires_discard_consent: false,
        workspace_inspection: "complete",
        confirmation_id: `ticket-${cascade}`,
        scope,
      }),
    );
    renderDialog(
      <TaskDeleteConfirmDialog
        open
        onOpenChange={() => {}}
        taskTitle="Remote task"
        taskId={TASK_ID}
        onConfirm={() => {}}
      />,
    );

    const panel = await screen.findByTestId("task-delete-context-panel");
    const panelText = panel.textContent ?? "";
    expect(panelText).toContain("prod-cluster");
    expect(panelText).toContain("Remote");
    expect(panelText).toContain("kdlbs/ingest");
    expect(panelText).toContain("feature/queue-v2");
    expect(panelText).toContain("/workspace/assets");
    const info = await screen.findByRole("button", {
      name: "More about keeping workspace files",
    });
    fireEvent.focus(info);
    expect((await screen.findByRole("tooltip")).textContent).toContain(
      "Keeps the task's workspace on prod-cluster",
    );

    fireEvent.click(screen.getByTestId(CASCADE_CHECKBOX_TESTID));
    await waitFor(() => expect(mockGetTaskDeletePreflight).toHaveBeenCalledTimes(2));
    expect(screen.getByTestId("task-delete-context-panel").textContent).toContain("prod-cluster");
  });
});

describe("TaskDeleteConfirmDialog phone keep-files disclosure", () => {
  it("uses the fallback title, omits unknown context rows, and exposes a phone disclosure", async () => {
    responsive.isFinePointer = false;
    mockGetSubtaskCount.mockResolvedValue({ count: 0 });
    mockGetTaskDeletePreflight.mockResolvedValue({
      requires_discard_consent: false,
      workspace_inspection: "complete",
      confirmation_id: CONFIRMATION_ID,
      scope: makeDeleteScope({
        folders: [{ display_name: "Logs", local_path: "/home/me/logs" }],
        folder_count: 1,
        task: {
          executor_type: "",
          executor_name: "",
          location: "host",
          repositories: [],
          folders: [{ display_name: "Logs", local_path: "/home/me/logs" }],
        },
      }),
    });
    renderDialog(
      <TaskDeleteConfirmDialog
        open
        onOpenChange={() => {}}
        taskId={TASK_ID}
        onConfirm={() => {}}
      />,
    );

    await screen.findByTestId(KEEP_FILES_CHECKBOX_TESTID);
    expect(screen.getByTestId("task-delete-heading").textContent).toBe("Delete task");
    const panel = await screen.findByTestId("task-delete-context-panel");
    expect(panel.textContent).toContain("/home/me/logs");
    expect(panel.textContent).not.toContain("Runs on");
    expect(panel.textContent).not.toContain("Repository");
    const checkbox = screen.getByTestId(KEEP_FILES_CHECKBOX_TESTID);
    const info = await screen.findByRole("button", {
      name: "More about keeping workspace files",
    });
    expect(info.className).toContain("min-h-11");
    fireEvent.click(info);
    expect(await screen.findByTestId(KEEP_FILES_INFO_DISCLOSURE_TESTID)).toBeTruthy();
    expect(checkbox.getAttribute(ARIA_CHECKED)).toBe("false");
    fireEvent.pointerDown(screen.getByText("This action cannot be undone."), {
      pointerType: "touch",
    });
    expect(screen.queryByTestId(KEEP_FILES_INFO_DISCLOSURE_TESTID)).toBeNull();
    fireEvent.click(info);
    expect(await screen.findByTestId(KEEP_FILES_INFO_DISCLOSURE_TESTID)).toBeTruthy();
    fireEvent.keyDown(screen.getByRole("alertdialog"), { key: "Escape" });
    await waitFor(() => expect(screen.queryByTestId(KEEP_FILES_INFO_DISCLOSURE_TESTID)).toBeNull());
    expect(screen.getByRole("alertdialog")).toBeTruthy();
  });
});

describe("TaskDeleteConfirmDialog folder-only notice", () => {
  it("replaces keep-files with a bounded folder notice and never retains after cascade", async () => {
    mockGetSubtaskCount.mockResolvedValue({ count: 1 });
    let resolveInitial:
      | ((response: {
          requires_discard_consent: boolean;
          workspace_inspection: "complete";
          confirmation_id: string;
          scope: TaskDeletePreflightScope;
        }) => void)
      | undefined;
    const folders = Array.from({ length: 10 }, (_, index) => ({
      display_name: `Folder ${index + 1}`,
      local_path: `/home/me/folder-${index + 1}`,
    }));
    const scope = makeDeleteScope({
      folder_only_host: true,
      folders,
      folder_count: 12,
      folder_task_count: 1,
      cleanup_executor_counts: {},
      task: {
        executor_type: "local",
        executor_name: "Local",
        location: "host",
        repositories: [],
        folders,
      },
    });
    const response = {
      requires_discard_consent: false,
      workspace_inspection: "complete" as const,
      confirmation_id: "folder-ticket",
      scope,
    };
    mockGetTaskDeletePreflight.mockImplementation(
      (_ids: string[], _cascade: boolean, _discard: boolean) => {
        if (mockGetTaskDeletePreflight.mock.calls.length === 1) {
          return new Promise((resolve) => {
            resolveInitial = resolve;
          });
        }
        return Promise.resolve(response);
      },
    );
    const onConfirm = vi.fn();
    renderDialog(
      <TaskDeleteConfirmDialog
        open
        onOpenChange={() => {}}
        taskTitle="Folder task"
        taskId={TASK_ID}
        confirmTestId="confirm"
        onConfirm={onConfirm}
      />,
    );

    const checkbox = await screen.findByTestId(KEEP_FILES_CHECKBOX_TESTID);
    await screen.findByTestId("delete-preflight-loading");
    expect(screen.getByTestId("task-delete-context-loading")).toBeTruthy();
    expect(screen.queryByTestId("delete-keep-files-info")).toBeNull();
    fireEvent.click(checkbox);
    expect(checkbox.getAttribute(ARIA_CHECKED)).toBe("true");
    await waitFor(() => expect(mockGetTaskDeletePreflight).toHaveBeenCalledTimes(2));
    await act(async () => resolveInitial?.(response));
    const notice = await screen.findByTestId("folder-only-delete-notice");
    expect(notice.textContent).toContain("Your folders are not deleted");
    expect(notice.querySelectorAll("li")).toHaveLength(10);
    expect(screen.getByTestId("folder-only-delete-more").textContent).toContain("+2 more");
    expect(screen.queryByTestId(KEEP_FILES_CHECKBOX_TESTID)).toBeNull();
    expect(screen.queryByTestId("task-cleanup-note")).toBeNull();
    await waitFor(() => expect(mockGetTaskDeletePreflight).toHaveBeenCalledTimes(3));

    const retainedRequests = () =>
      mockGetTaskDeletePreflight.mock.calls.filter((call) => call[4]?.workspaceCleanup === "retain")
        .length;
    const retainCountBeforeCascade = retainedRequests();
    fireEvent.click(screen.getByTestId(CASCADE_CHECKBOX_TESTID));
    await waitFor(() => expect(mockGetTaskDeletePreflight).toHaveBeenCalledTimes(4));
    expect(retainedRequests()).toBe(retainCountBeforeCascade);
    await waitFor(() => expect(screen.queryByTestId(KEEP_FILES_CHECKBOX_TESTID)).toBeNull());
    fireEvent.click(screen.getByTestId("confirm"));
    expect(onConfirm).toHaveBeenCalledWith({
      cascade: true,
      discardWorktreeChanges: false,
      confirmationId: "folder-ticket",
    });
  });
});

describe("TaskDeleteConfirmDialog inherited-parent workspace copy", () => {
  it("describes inherited-parent workspace preservation from explicit context", () => {
    mockGetSubtaskCount.mockResolvedValue({ count: 0 });
    renderDialog(
      <TaskDeleteConfirmDialog
        open
        onOpenChange={() => {}}
        taskTitle="Child task"
        taskId={TASK_ID}
        executorType="worktree"
        sharesParentWorkspace
        onConfirm={() => {}}
      />,
    );

    expect(screen.getByTestId("task-cleanup-effects").querySelectorAll("li")).toHaveLength(1);
    expect(
      screen.getByText(
        /This task shares its parent's workspace\. The parent task's worktree, branch, and files are not touched\./i,
      ),
    ).toBeTruthy();
    expect(screen.queryByText(/worktree and its branch will be deleted/i)).toBeNull();
  });

  it("resolves inherited-parent workspace preservation from the task store", () => {
    mockGetSubtaskCount.mockResolvedValue({ count: 0 });
    renderDialog(
      <TaskDeleteConfirmDialog
        open
        onOpenChange={() => {}}
        taskTitle="Child task"
        taskId={TASK_ID}
        executorType="worktree"
        onConfirm={() => {}}
      />,
      [{ id: TASK_ID, workspaceMode: "inherit_parent" }],
    );

    expect(
      screen.getByText(
        /This task shares its parent's workspace\. The parent task's worktree, branch, and files are not touched\./i,
      ),
    ).toBeTruthy();
    expect(screen.queryByText(/worktree and its branch will be deleted/i)).toBeNull();
  });

  it("prefers the live task-store mode over stale caller context", () => {
    mockGetSubtaskCount.mockResolvedValue({ count: 0 });
    renderDialog(
      <TaskDeleteConfirmDialog
        open
        onOpenChange={() => {}}
        taskTitle="Child task"
        taskId={TASK_ID}
        executorType="worktree"
        sharesParentWorkspace
        onConfirm={() => {}}
      />,
      [{ id: TASK_ID, workspaceMode: "new_workspace" }],
    );

    expect(screen.getByText(/worktree and its branch will be deleted/i)).toBeTruthy();
    expect(screen.queryByText(/shares its parent's workspace/i)).toBeNull();
  });
});

describe("TaskDeleteConfirmDialog still-working guard", () => {
  it("keeps the shared in-flight warning visually subordinate", () => {
    mockGetSubtaskCount.mockResolvedValue({ count: 0 });
    renderDialog(
      <TaskDeleteConfirmDialog
        open
        onOpenChange={() => {}}
        taskTitle="My task"
        taskId={TASK_ID}
        executorType="worktree"
        onConfirm={() => {}}
      />,
      [{ id: TASK_ID, foregroundActivity: "generating" }],
    );

    expectCompactWarning(screen.getByTestId(WARNING_TESTID));
  });

  it("warns when the task is generating", () => {
    mockGetSubtaskCount.mockResolvedValue({ count: 0 });
    renderDialog(
      <TaskDeleteConfirmDialog
        open
        onOpenChange={() => {}}
        taskTitle="My task"
        taskId={TASK_ID}
        executorType="worktree"
        onConfirm={() => {}}
      />,
      [{ id: TASK_ID, foregroundActivity: "generating" }],
    );
    expect(screen.getByTestId(WARNING_TESTID)).toBeTruthy();
    expect(screen.getByTestId(WARNING_TESTID).textContent).toMatch(/still working/i);
  });

  it("warns when spawned background work is still running", () => {
    mockGetSubtaskCount.mockResolvedValue({ count: 0 });
    renderDialog(
      <TaskDeleteConfirmDialog
        open
        onOpenChange={() => {}}
        taskTitle="My task"
        taskId={TASK_ID}
        executorType="worktree"
        onConfirm={() => {}}
      />,
      [{ id: TASK_ID, foregroundActivity: "background" }],
    );
    expect(screen.getByTestId(WARNING_TESTID)).toBeTruthy();
  });

  it("omits the warning for an idle task", () => {
    mockGetSubtaskCount.mockResolvedValue({ count: 0 });
    renderDialog(
      <TaskDeleteConfirmDialog
        open
        onOpenChange={() => {}}
        taskTitle="My task"
        taskId={TASK_ID}
        executorType="worktree"
        onConfirm={() => {}}
      />,
      [{ id: TASK_ID, foregroundActivity: null }],
    );
    expect(screen.getByRole("alertdialog")).toBeTruthy();
    expect(screen.queryByTestId(WARNING_TESTID)).toBeNull();
  });

  it("warns for a bulk delete when any selected task is in-flight", () => {
    mockGetSubtaskCount.mockResolvedValue({ count: 0 });
    renderDialog(
      <TaskDeleteConfirmDialog
        open
        onOpenChange={() => {}}
        isBulkOperation
        count={2}
        taskIds={["a", "b"]}
        executorTypes={["worktree", "worktree"]}
        onConfirm={() => {}}
      />,
      [
        { id: "a", foregroundActivity: null },
        { id: "b", foregroundActivity: "generating" },
      ],
    );
    expect(screen.getByTestId(WARNING_TESTID)).toBeTruthy();
  });
});

it("allows an explicit keep-files preview after workspace inspection fails", async () => {
  mockGetSubtaskCount.mockResolvedValue({ count: 0 });
  mockGetTaskDeletePreflight.mockRejectedValueOnce(new Error("invalid marker"));
  const confirm = vi.fn();
  renderDialog(
    <TaskDeleteConfirmDialog open taskId={TASK_ID} onOpenChange={() => {}} onConfirm={confirm} />,
  );
  await screen.findByTestId("delete-preflight-error");
  expect((screen.getByRole("button", { name: "Delete" }) as HTMLButtonElement).disabled).toBe(true);
  mockGetTaskDeletePreflight.mockResolvedValue({
    requires_discard_consent: false,
    confirmation_id: "retain-ticket",
  });
  fireEvent.click(screen.getByTestId(KEEP_FILES_CHECKBOX_TESTID));
  const action = await screen.findByRole("button", { name: "Delete task and keep files" });
  await waitFor(() => expect((action as HTMLButtonElement).disabled).toBe(false));
  expect(mockGetTaskDeletePreflight).toHaveBeenLastCalledWith([TASK_ID], false, false, undefined, {
    workspaceCleanup: "retain",
  });
  expect(screen.queryByTestId(DISCARD_CHECKBOX_TESTID)).toBeNull();
  fireEvent.click(action);
  expect(confirm).toHaveBeenCalledWith({
    cascade: false,
    discardWorktreeChanges: false,
    confirmationId: "retain-ticket",
    workspaceCleanup: "retain",
  });
});

it("requires a separate unknown-workspace acknowledgement and fresh ticket", async () => {
  mockGetSubtaskCount.mockResolvedValue({ count: 0 });
  mockGetTaskDeletePreflight.mockResolvedValue({
    requires_discard_consent: true,
    workspace_inspection: "unknown",
    confirmation_id: "unknown",
  });
  const confirm = vi.fn();
  renderDialog(
    <TaskDeleteConfirmDialog open taskId={TASK_ID} onOpenChange={() => {}} onConfirm={confirm} />,
  );
  const acknowledgement = await screen.findByTestId(UNVERIFIED_CHECKBOX_TESTID);
  expect(acknowledgement.getAttribute(ARIA_CHECKED)).toBe("false");
  expect(screen.queryByTestId(DISCARD_CHECKBOX_TESTID)).toBeNull();
  expect(screen.getByRole("button", { name: "Delete" })).toHaveProperty("disabled", true);
  mockGetTaskDeletePreflight.mockResolvedValue({
    requires_discard_consent: true,
    workspace_inspection: "unknown",
    confirmation_id: "acknowledged",
  });
  fireEvent.click(acknowledgement);
  await waitFor(() =>
    expect(screen.getByRole("button", { name: "Delete" })).toHaveProperty("disabled", false),
  );
  fireEvent.click(screen.getByRole("button", { name: "Delete" }));
  expect(confirm).toHaveBeenCalledWith({
    cascade: false,
    discardWorktreeChanges: true,
    allowUnverifiedWorkspaceChanges: true,
    confirmationId: "acknowledged",
  });
});
