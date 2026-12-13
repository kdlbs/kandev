import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import type { ReactNode } from "react";
import { cleanup, render, screen, waitFor, within } from "@testing-library/react";
import { TooltipProvider } from "@kandev/ui/tooltip";
import { StateProvider } from "@/components/state-provider";
import { ToastProvider } from "@/components/toast-provider";
import { ScopedTaskPRProvider } from "@/hooks/domains/github/scoped-task-pr-context";
import type { AppState } from "@/lib/state/store";
import type { TaskPR } from "@/lib/types/github";
import type { TaskStatusSummary } from "@/lib/types/task-status-summary";
import {
  selectTaskPREntrySummary,
  taskPREntryStatus,
  useTaskPREntryStatus,
} from "./pr-entry-status";
import { PRTopbarButton } from "./pr-topbar-button";
import { PRStatusChip } from "./pr-status-chip";
import { PRClosedBanner, PRMergedBanner } from "@/components/task/chat/pr-archive-banners";
import { makeTestPR } from "./pr-status-chip.test-fixtures";

// @covers AC-INTEGRATIONS-GITHUB-TASK-PR-ENTRY-001.1 through 001.4
const TASK_ID = "task-entry";
const CHIP_TESTID = "pr-status-chip";
const TOPBAR_TESTID = "pr-topbar-button";
const ATTR_PR_NUMBER = "data-pr-number";
const ATTR_PR_COUNT = "data-pr-count";
const ATTR_ENTRY = "data-pr-entry-status";
const OTHER_TASK_ID = "task-entry-other";
const WORKSPACE_ID = "workspace-1";
const OTHER_WORKSPACE_ID = "workspace-2";

const wsMock = vi.hoisted(() => ({
  client: null as { request: ReturnType<typeof vi.fn> } | null,
}));

const responsiveMock = vi.hoisted(() => ({
  breakpoint: "desktop" as "mobile" | "tablet" | "compactDesktop" | "desktop",
  isFinePointer: true,
}));

const apiMock = vi.hoisted(() => ({
  listTaskPRs: vi.fn(),
  listWorkspaceTaskPRs: vi.fn().mockResolvedValue({ task_prs: {} }),
  getTaskCIAutomationOptions: vi.fn().mockResolvedValue({
    task_id: "task-entry",
    auto_fix_enabled: false,
    auto_merge_enabled: false,
    auto_fix_prompt_override: null,
    effective_auto_fix_prompt: "Default CI fix prompt",
    using_default_prompt: true,
    updated_at: "2026-06-18T10:00:00Z",
    pr_states: [],
    pr_options: [],
  }),
  getPRFeedback: vi.fn().mockResolvedValue(null),
  deleteTaskPR: vi.fn(),
}));

vi.mock("@/lib/api/domains/github-api", async (importOriginal) => {
  const actual = await importOriginal<typeof import("@/lib/api/domains/github-api")>();
  return { ...actual, ...apiMock };
});

vi.mock("@/lib/ws/connection", () => ({
  getWebSocketClient: () => wsMock.client,
  useWebSocketClient: () => wsMock.client,
}));

vi.mock("@/hooks/use-responsive-breakpoint", () => ({
  useResponsiveBreakpoint: () => ({
    breakpoint: responsiveMock.breakpoint,
    isMobile: responsiveMock.breakpoint === "mobile",
    isTablet: responsiveMock.breakpoint === "tablet",
    isDesktop:
      responsiveMock.breakpoint === "compactDesktop" || responsiveMock.breakpoint === "desktop",
    isCompactDesktop: responsiveMock.breakpoint === "compactDesktop",
    isFullDesktop: responsiveMock.breakpoint === "desktop",
    isFinePointer: responsiveMock.isFinePointer,
    usesDesktopWorkbench:
      responsiveMock.breakpoint === "compactDesktop" || responsiveMock.breakpoint === "desktop",
  }),
}));

function makeSummary(
  pullRequest: NonNullable<TaskStatusSummary["pull_request"]> = {
    number: 42,
    state: "open",
    count: 1,
    open_count: 1,
    aggregate_state: "pending",
    ci_state: "in_progress",
  },
): TaskStatusSummary {
  return {
    revision: 1,
    updated_at: "2026-12-03T10:00:00Z",
    pull_request: pullRequest,
  };
}

function overviewTask(
  statusSummary: TaskStatusSummary,
  overrides: Record<string, unknown> = {},
): AppState["kanban"]["tasks"][number] {
  return {
    id: TASK_ID,
    workspaceId: WORKSPACE_ID,
    workflowId: "workflow-1",
    workflowStepId: "step-1",
    title: "Entry status task",
    position: 0,
    statusSummary,
    ...overrides,
  } as AppState["kanban"]["tasks"][number];
}

function makeState({
  summary = makeSummary(),
  prs = [] as TaskPR[],
  deleted,
  taskWorkspaceId = WORKSPACE_ID,
  activeTaskId = TASK_ID,
}: {
  summary?: TaskStatusSummary;
  prs?: TaskPR[];
  deleted?: Record<string, true>;
  taskWorkspaceId?: string;
  activeTaskId?: string;
} = {}): Partial<AppState> {
  return {
    workspaces: { activeId: WORKSPACE_ID },
    workspaceContextGeneration: 0,
    tasks: { activeTaskId },
    kanban: {
      workflowId: "workflow-1",
      tasks: [overviewTask(summary, { workspaceId: taskWorkspaceId })],
    },
    taskOverview: {
      byId: { [TASK_ID]: overviewTask(summary, { workspaceId: taskWorkspaceId }) },
      owners: {},
      statusSummariesById: {},
      statusSummaryOwners: {},
      reads: {},
      scope: "",
      generation: 0,
      connectionGap: false,
    },
    taskPRs: {
      workspaceId: WORKSPACE_ID,
      workspaceContextGeneration: 0,
      byTaskId: prs.length > 0 ? { [TASK_ID]: prs } : {},
      ...(deleted ? { deletedAssociationIdsByTaskId: { [TASK_ID]: deleted } } : {}),
    },
  } as unknown as Partial<AppState>;
}

function selectEntryStatus(state: AppState, taskId = TASK_ID) {
  return taskPREntryStatus(selectTaskPREntrySummary(state, taskId));
}

function renderWithStore(initialState: Partial<AppState>, ui: ReactNode) {
  return render(
    <StateProvider initialState={initialState}>
      <ToastProvider>
        <TooltipProvider>{ui}</TooltipProvider>
      </ToastProvider>
    </StateProvider>,
  );
}

beforeEach(() => {
  responsiveMock.breakpoint = "desktop";
  responsiveMock.isFinePointer = true;
  wsMock.client = null;
  apiMock.listTaskPRs.mockReset().mockReturnValue(new Promise(() => {}));
});

afterEach(() => {
  cleanup();
});

describe("selectTaskPREntrySummary", () => {
  it("returns the selected task's stored summary reference while details are pending", () => {
    const state = makeState() as AppState;
    const summary = selectTaskPREntrySummary(state, TASK_ID);
    expect(summary).toBe(state.taskOverview.byId[TASK_ID].statusSummary);
    expect(selectEntryStatus(state)).toMatchObject({
      count: 1,
      state: "open",
      terminal: false,
      showComposerChip: true,
    });
    expect(selectEntryStatus(state)?.info.number).toBe(42);
  });

  it("uses the freshest retained summary projection", () => {
    const state = makeState({
      summary: { ...makeSummary({ number: 42, state: "open", open_count: 1 }), revision: 1 },
    }) as AppState;
    state.taskOverview.statusSummariesById[TASK_ID] = {
      ...makeSummary({ number: 77, state: "open", open_count: 1 }),
      revision: 2,
    };
    expect(selectEntryStatus(state)?.info.number).toBe(77);
  });

  it("requires the summary to belong to the active workspace", () => {
    const state = makeState({ taskWorkspaceId: OTHER_WORKSPACE_ID }) as AppState;
    expect(selectTaskPREntrySummary(state, TASK_ID)).toBeUndefined();
  });

  it("ignores an unknown task and a summary without a PR number", () => {
    expect(selectTaskPREntrySummary(makeState() as AppState, "missing")).toBeUndefined();
    expect(
      selectEntryStatus(makeState({ summary: { revision: 2, updated_at: "" } }) as AppState),
    ).toBeUndefined();
  });

  it("treats a missing count as one linked PR", () => {
    const status = taskPREntryStatus(makeSummary({ number: 42, state: "open" }));
    expect(status?.count).toBe(1);
    expect(status?.showComposerChip).toBe(true);
  });

  it("keeps terminal siblings in the composer count", () => {
    const status = taskPREntryStatus(
      makeSummary({
        number: 42,
        state: "open",
        count: 3,
        open_count: 1,
        aggregate_state: "passing",
        ci_state: "none",
      }),
    );
    expect(status).toMatchObject({ count: 3, state: "open", showComposerChip: true });
  });

  it("uses the terminal notice for a single merged or closed PR", () => {
    expect(taskPREntryStatus(makeSummary({ number: 42, state: "merged" }))).toMatchObject({
      terminal: true,
      showComposerChip: false,
    });
    expect(taskPREntryStatus(makeSummary({ number: 42, state: "closed" }))).toMatchObject({
      terminal: true,
      showComposerChip: false,
    });
  });

  it("qualifies a missing state only with a positive open count", () => {
    expect(
      taskPREntryStatus(makeSummary({ number: 42, open_count: 1, aggregate_state: "passing" }))
        ?.showComposerChip,
    ).toBe(true);
    expect(
      taskPREntryStatus(makeSummary({ number: 42, open_count: 0, aggregate_state: "passing" }))
        ?.showComposerChip,
    ).toBe(false);
  });

  it("suppresses the initial status after an unlink tombstone in this scope", () => {
    const state = makeState({ deleted: { "association-1": true } }) as AppState;
    expect(selectTaskPREntrySummary(state, TASK_ID)).toBeUndefined();
  });

  it("ignores a tombstone from another workspace", () => {
    const state = makeState({ deleted: { "association-1": true } }) as AppState;
    const otherScope = {
      ...state,
      taskPRs: { ...state.taskPRs, workspaceId: OTHER_WORKSPACE_ID },
    };
    expect(selectEntryStatus(otherScope)).toMatchObject({ count: 1 });
  });

  it("ignores a same-workspace tombstone from an older generation", () => {
    const state = makeState({ deleted: { "association-1": true } }) as AppState;
    const newerContext = { ...state, workspaceContextGeneration: 1 };
    expect(selectEntryStatus(newerContext)).toMatchObject({ count: 1 });
  });
});

describe("PRTopbarButton entry status", () => {
  it("shows the known PR before the detail sync completes", () => {
    renderWithStore(makeState(), <PRTopbarButton taskId={TASK_ID} />);
    const button = screen.getByTestId(TOPBAR_TESTID);
    expect(button.getAttribute(ATTR_ENTRY)).toBe("true");
    expect(button.getAttribute(ATTR_PR_NUMBER)).toBe("42");
    expect(button.textContent).toContain("#42");
    expect(button.getAttribute("aria-label")).toContain("Pull request #42 status");
    expect(button.getAttribute("data-pr-ready-to-merge")).toBeNull();
    expect(screen.getByTestId("pr-ci-bubble-in-progress")).not.toBeNull();
  });

  it("shows the count for multiple linked PRs", () => {
    const summary = makeSummary({
      number: 42,
      state: "open",
      count: 2,
      open_count: 1,
      aggregate_state: "failure",
    });
    renderWithStore(makeState({ summary }), <PRTopbarButton taskId={TASK_ID} />);
    const button = screen.getByTestId(TOPBAR_TESTID);
    expect(button.getAttribute(ATTR_PR_COUNT)).toBe("2");
    expect(button.textContent).toContain("2 PRs");
  });

  it("hands off to the full record as soon as it arrives", () => {
    renderWithStore(
      makeState({ prs: [makeTestPR({ task_id: TASK_ID })] }),
      <PRTopbarButton taskId={TASK_ID} />,
    );
    const button = screen.getByTestId(TOPBAR_TESTID);
    expect(button.getAttribute(ATTR_ENTRY)).toBeNull();
    expect(button.getAttribute(ATTR_PR_NUMBER)).toBe("42");
    expect(button.getAttribute("data-pr-ready-to-merge")).toBe("true");
  });
});

describe("entry status combined clearance", () => {
  const combinedSummary = (count: number) =>
    makeSummary({
      number: 42,
      state: "open",
      count,
      open_count: count,
      aggregate_state: "pending",
      ci_state: "approval_required",
      corner_has_progress: true,
      workflow_approval_required: true,
      workflow_approval_pr_number: 42,
      workflow_approval_repository: "org/repo",
    });

  function glyphMargin(testId: string): string {
    const root = screen.getByTestId(testId);
    const badge = within(root).getByTestId("pr-ci-bubble-approval-required");
    return badge.parentElement?.parentElement?.className ?? "";
  }

  it.each([1, 2])("reserves top-bar and composer clearance for %s PRs before detail", (count) => {
    renderWithStore(
      makeState({ summary: combinedSummary(count) }),
      <>
        <PRTopbarButton taskId={TASK_ID} />
        <PRStatusChip taskId={TASK_ID} />
      </>,
    );
    expect(glyphMargin(TOPBAR_TESTID)).toContain("mr-[8px]");
    expect(glyphMargin(CHIP_TESTID)).toContain("mr-[11px]");
  });

  it("keeps the hydrated top-bar clearance", () => {
    renderWithStore(
      makeState({
        prs: [
          makeTestPR({
            task_id: TASK_ID,
            head_sha: "head-a",
            checks_state: "success",
            review_state: "pending",
            pending_review_count: 1,
            check_summary: {
              head_sha: "head-a",
              observed: 2,
              skipped: 0,
              display: { state: "pending", observed_at: "2026-12-04T12:00:00Z" },
            },
            workflow_attention: {
              state: "approval_required",
              head_sha: "head-a",
              observed_at: "2026-12-04T12:00:00Z",
              stale: false,
              runs: [],
            },
          }),
        ],
      }),
      <PRTopbarButton taskId={TASK_ID} />,
    );
    expect(screen.getByTestId(TOPBAR_TESTID).getAttribute(ATTR_ENTRY)).toBeNull();
    expect(glyphMargin(TOPBAR_TESTID)).toContain("mr-[8px]");
  });
});

describe("pending CI evidence", () => {
  it("keeps the legacy workflow approval badge when ci_state is missing", () => {
    const summary = makeSummary({
      number: 42,
      state: "open",
      open_count: 1,
      workflow_approval_required: true,
    });
    renderWithStore(
      makeState({ summary }),
      <>
        <PRTopbarButton taskId={TASK_ID} />
        <PRStatusChip taskId={TASK_ID} />
      </>,
    );
    expect(screen.getAllByTestId("pr-ci-bubble-approval-required")).toHaveLength(2);
  });

  it("honors an explicit ci_state none over the workflow approval flag", () => {
    const summary = makeSummary({
      number: 42,
      state: "open",
      open_count: 1,
      workflow_approval_required: true,
      ci_state: "none",
    });
    renderWithStore(
      makeState({ summary }),
      <>
        <PRTopbarButton taskId={TASK_ID} />
        <PRStatusChip taskId={TASK_ID} />
      </>,
    );
    expect(screen.queryAllByTestId("pr-ci-bubble-approval-required")).toHaveLength(0);
  });
});

describe("PRStatusChip entry status", () => {
  it("shows the known PR in the composer before the detail sync completes", () => {
    renderWithStore(makeState(), <PRStatusChip taskId={TASK_ID} />);
    const chip = screen.getByTestId(CHIP_TESTID);
    expect(chip.getAttribute(ATTR_ENTRY)).toBe("true");
    expect(chip.getAttribute(ATTR_PR_NUMBER)).toBe("42");
    expect(chip.getAttribute(ATTR_PR_COUNT)).toBeNull();
    expect(chip.getAttribute("aria-label")).toContain("Pull request #42 CI status");
  });

  it("does not open the mobile drawer from the read-only entry chip", () => {
    responsiveMock.breakpoint = "mobile";
    responsiveMock.isFinePointer = false;
    renderWithStore(makeState(), <PRStatusChip taskId={TASK_ID} />);
    screen.getByTestId(CHIP_TESTID).click();
    expect(document.querySelector("[data-testid='pr-status-chip-drawer']")).toBeNull();
  });

  it("shows the linked count including terminal siblings", () => {
    const summary = makeSummary({
      number: 42,
      state: "open",
      count: 3,
      open_count: 1,
      aggregate_state: "passing",
    });
    renderWithStore(makeState({ summary }), <PRStatusChip taskId={TASK_ID} />);
    const chip = screen.getByTestId(CHIP_TESTID);
    expect(chip.getAttribute(ATTR_PR_COUNT)).toBe("3");
    expect(chip.textContent).toContain("3");
    expect(chip.getAttribute("aria-label")).toContain("3 pull requests CI status");
  });

  it("leaves a single terminal PR to its terminal notice", () => {
    const summary = makeSummary({ number: 42, state: "merged", aggregate_state: "merged" });
    renderWithStore(makeState({ summary }), <PRStatusChip taskId={TASK_ID} />);
    expect(screen.queryByTestId(CHIP_TESTID)).toBeNull();
  });

  it("hands off to the interactive chip when the full record arrives", () => {
    renderWithStore(
      makeState({ prs: [makeTestPR({ task_id: TASK_ID })] }),
      <PRStatusChip taskId={TASK_ID} />,
    );
    const chip = screen.getByTestId(CHIP_TESTID);
    expect(chip.getAttribute(ATTR_ENTRY)).toBeNull();
    expect(chip.getAttribute("data-pr-ready-to-merge")).toBe("true");
  });

  it("clears the entry status when the detail read settles empty", async () => {
    wsMock.client = { request: vi.fn().mockResolvedValue({ prs: [] }) };
    renderWithStore(makeState(), <PRStatusChip taskId={TASK_ID} />);
    await waitFor(() => expect(screen.queryByTestId(CHIP_TESTID)).toBeNull());
  });

  it("clears the entry status after an unlink tombstone", () => {
    renderWithStore(
      makeState({ deleted: { "association-1": true } }),
      <PRStatusChip taskId={TASK_ID} />,
    );
    expect(screen.queryByTestId(CHIP_TESTID)).toBeNull();
  });

  it("follows the newly rendered task", () => {
    const state = makeState();
    const otherSummary = makeSummary({ number: 77, state: "open", open_count: 1 });
    const otherTask = overviewTask(otherSummary, {
      id: OTHER_TASK_ID,
      title: "Other task",
    });
    state.kanban!.tasks.push(otherTask);
    state.taskOverview!.byId[OTHER_TASK_ID] = otherTask;
    const { rerender } = renderWithStore(state, <PRStatusChip taskId={TASK_ID} />);
    expect(screen.getByTestId(CHIP_TESTID).getAttribute(ATTR_PR_NUMBER)).toBe("42");
    rerender(
      <StateProvider initialState={state}>
        <ToastProvider>
          <TooltipProvider>
            <PRStatusChip taskId={OTHER_TASK_ID} />
          </TooltipProvider>
        </ToastProvider>
      </StateProvider>,
    );
    expect(screen.getByTestId(CHIP_TESTID).getAttribute(ATTR_PR_NUMBER)).toBe("77");
  });
});

function EntryProbe({ taskId }: { taskId: string }) {
  const status = useTaskPREntryStatus(taskId, [], false);
  return <span data-testid="entry-probe">{status ? status.info.number : "none"}</span>;
}

describe("scoped PR detail", () => {
  it("does not fall back to the workspace summary inside a scoped provider", () => {
    renderWithStore(makeState(), <EntryProbe taskId={TASK_ID} />);
    expect(screen.getByTestId("entry-probe").textContent).toBe("42");
  });

  it("uses only the scoped detail result", () => {
    renderWithStore(
      makeState(),
      <ScopedTaskPRProvider taskId={TASK_ID} workspaceId={WORKSPACE_ID}>
        <EntryProbe taskId={TASK_ID} />
      </ScopedTaskPRProvider>,
    );
    expect(screen.getByTestId("entry-probe").textContent).toBe("none");
  });
});

describe("terminal entry notice", () => {
  it("shows the merged notice from the summary before the detail sync completes", () => {
    const summary = makeSummary({ number: 42, state: "merged", aggregate_state: "merged" });
    renderWithStore(makeState({ summary }), <PRMergedBanner taskId={TASK_ID} />);
    expect(screen.getByTestId("pr-merged-banner").textContent).toContain("PR #42 has been merged");
  });

  it("shows the closed notice from the summary before the detail sync completes", () => {
    const summary = makeSummary({ number: 42, state: "closed", aggregate_state: "closed" });
    renderWithStore(makeState({ summary }), <PRClosedBanner taskId={TASK_ID} />);
    expect(screen.getByTestId("pr-closed-banner").textContent).toContain(
      "PR #42 was closed without merging",
    );
  });

  it("hands off to the full-record notice", () => {
    const summary = makeSummary({ number: 42, state: "merged", aggregate_state: "merged" });
    renderWithStore(
      makeState({
        summary,
        prs: [
          makeTestPR({
            task_id: TASK_ID,
            state: "merged",
            mergeable_state: "unknown",
            checks_state: "",
          }),
        ],
      }),
      <PRMergedBanner taskId={TASK_ID} />,
    );
    expect(screen.getByTestId("pr-merged-banner").textContent).toContain("PR #42 has been merged");
  });
});
