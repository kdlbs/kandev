import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { cleanup, fireEvent, render, screen } from "@testing-library/react";
import { TooltipProvider } from "@kandev/ui/tooltip";
import { StateProvider } from "@/components/state-provider";
import { PRTaskIcon } from "./pr-task-icon";
import type { TaskPRInfo } from "./pr-task-automation";
import type { TaskPR } from "@/lib/types/github";
import { makeTestPR } from "./pr-status-chip.test-fixtures";

const REPOSITORY = "acme/widget";
const listTaskPRsMock = vi.hoisted(() => vi.fn());
const getTaskCIAutomationOptionsMock = vi.hoisted(() => vi.fn());
const responsiveMock = vi.hoisted(() => ({ isFinePointer: true }));
const TASK_ID = "task-1";
const IN_PROGRESS_LABEL = "In progress";
const PROGRESS_RING_TESTID = "pr-ci-progress-ring";
const ARIA_LABEL = "aria-label";

vi.mock("@/hooks/use-responsive-breakpoint", () => ({
  useResponsiveBreakpoint: () => ({
    breakpoint: responsiveMock.isFinePointer ? "desktop" : "mobile",
    isMobile: !responsiveMock.isFinePointer,
    isTablet: false,
    isDesktop: responsiveMock.isFinePointer,
    isCompactDesktop: false,
    isFullDesktop: responsiveMock.isFinePointer,
    isFinePointer: responsiveMock.isFinePointer,
    usesDesktopWorkbench: responsiveMock.isFinePointer,
  }),
}));

vi.mock("@/lib/api/domains/github-api", () => ({
  listTaskPRs: listTaskPRsMock,
  getTaskCIAutomationOptions: getTaskCIAutomationOptionsMock,
}));

const compactCIInfo = {
  number: 42,
  state: "open",
  ciState: "in_progress",
  ciPRNumber: 42,
  ciRepository: REPOSITORY,
} as TaskPRInfo;

function renderCompactCI(info: TaskPRInfo = compactCIInfo) {
  render(
    <StateProvider initialState={{ workspaces: { items: [], activeId: "workspace-1" } }}>
      <TooltipProvider>
        <PRTaskIcon taskId={TASK_ID} prInfo={info} />
      </TooltipProvider>
    </StateProvider>,
  );
  return screen.getByTestId(`pr-task-icon-${TASK_ID}`);
}

function renderHydratedPRs(prs: TaskPR[], prInfo?: TaskPRInfo) {
  render(
    <StateProvider
      initialState={{
        workspaces: { items: [], activeId: "workspace-1" },
        taskPRs: { byTaskId: { [TASK_ID]: prs } },
      }}
    >
      <TooltipProvider>
        <PRTaskIcon taskId={TASK_ID} prInfo={prInfo} />
      </TooltipProvider>
    </StateProvider>,
  );
  return screen.getByTestId(`pr-task-icon-${TASK_ID}`);
}

beforeEach(() => {
  responsiveMock.isFinePointer = true;
  listTaskPRsMock.mockReset().mockRejectedValue(new Error("offline"));
  getTaskCIAutomationOptionsMock.mockReset().mockResolvedValue(undefined);
});

afterEach(() => cleanup());

describe("PRTaskIcon compact CI disclosure without full records", () => {
  it("keeps the known CI reason and selected identity beside an unavailable hydration result", async () => {
    const icon = renderCompactCI();
    const matches = vi.spyOn(icon, "matches").mockReturnValue(true);
    fireEvent.focus(icon);
    matches.mockRestore();

    expect((await screen.findByTestId("pr-task-status-ci-ci-state")).textContent).toContain(
      IN_PROGRESS_LABEL,
    );
    expect(screen.getByTestId("pr-task-status-ci-ci-state-detail").textContent).toContain(
      "acme/widget PR #42",
    );
    expect(await screen.findByTestId("pr-task-tooltip-unavailable")).toBeTruthy();
  });

  it("keeps the known CI reason beside a loading hydration result", async () => {
    listTaskPRsMock.mockReset().mockReturnValue(new Promise(() => {}));
    const icon = renderCompactCI();
    const matches = vi.spyOn(icon, "matches").mockReturnValue(true);
    fireEvent.focus(icon);
    matches.mockRestore();

    expect((await screen.findByTestId("pr-task-status-ci-ci-state")).textContent).toContain(
      IN_PROGRESS_LABEL,
    );
    expect(screen.getByTestId("pr-task-tooltip-loading")).toBeTruthy();
  });

  it("keeps the known CI reason in the touch drawer", async () => {
    responsiveMock.isFinePointer = false;
    const icon = renderCompactCI();
    fireEvent.click(icon);

    const drawer = await screen.findByTestId(`pr-task-automation-drawer-${TASK_ID}`);
    expect(drawer.textContent).toContain(IN_PROGRESS_LABEL);
    expect(drawer.textContent).toContain("acme/widget PR #42");
    expect(await screen.findByTestId("pr-task-tooltip-unavailable")).toBeTruthy();
  });
});

describe("PRTaskIcon compact combined corner", () => {
  it.each([
    [REPOSITORY, undefined, "text-red-500"],
    ["acme/other", undefined, "text-[#D97706]"],
    ["acme/other", true, "text-red-500"],
  ] as const)(
    "colors the active conflict on %s using its own evidence (%s)",
    (repository, failure, color) => {
      renderCompactCI({
        ...compactCIInfo,
        ciState: "failed_in_progress",
        hasMergeConflicts: true,
        mergeConflictPRNumber: 42,
        mergeConflictRepository: repository,
        cornerHasProgress: true,
        cornerHasFailure: failure,
      });
      expect(screen.getByTestId(PROGRESS_RING_TESTID).className).toContain(color);
    },
  );

  const compactApproval = {
    number: 42,
    state: "open",
    ciState: "approval_required",
    ciPRNumber: 42,
    ciRepository: REPOSITORY,
    workflowApprovalRequired: true,
    workflowApprovalPRNumber: 42,
    workflowApprovalRepository: REPOSITORY,
    cornerHasProgress: true,
  } as TaskPRInfo;

  it("renders the combined approval lock with progress", () => {
    renderCompactCI(compactApproval);
    const badge = screen.getByTestId("pr-ci-bubble-approval-required");
    expect(badge.getAttribute("data-combined")).toBe("true");
    expect(screen.getByTestId(PROGRESS_RING_TESTID)).not.toBeNull();
    expect(screen.getByTestId("pr-ci-badge-symbol")).not.toBeNull();
  });

  it("clears only the progress layer when the compact flag is omitted", () => {
    renderCompactCI({ ...compactApproval, cornerHasProgress: undefined });
    const badge = screen.getByTestId("pr-ci-bubble-approval-required");
    expect(badge.getAttribute("data-combined")).toBeNull();
    expect(screen.queryByTestId(PROGRESS_RING_TESTID)).toBeNull();
  });

  it("names both conditions in the accessible label and disclosure", async () => {
    const icon = renderCompactCI(compactApproval);
    expect(icon.getAttribute(ARIA_LABEL)).toContain("Awaiting maintainer approval");
    expect(icon.getAttribute(ARIA_LABEL)).toContain("Checks running");
    const matches = vi.spyOn(icon, "matches").mockReturnValue(true);
    fireEvent.focus(icon);
    matches.mockRestore();
    expect(
      (await screen.findByTestId("pr-task-status-ci-workflow-attention")).textContent,
    ).toContain("Awaiting maintainer approval");
    expect((await screen.findByTestId("pr-task-status-ci-ci-state")).textContent).toContain(
      IN_PROGRESS_LABEL,
    );
  });
});

describe("PRTaskIcon compact summary fallback", () => {
  it("keeps compact-only conflict and approval glyphs visible before hydration", () => {
    const conflictIcon = renderCompactCI({
      number: 42,
      state: "open",
      hasMergeConflicts: true,
      mergeConflictPRNumber: 42,
      mergeConflictRepository: REPOSITORY,
    } as TaskPRInfo);
    expect(conflictIcon.querySelector('[data-testid="pr-merge-conflict-warning"]')).not.toBeNull();
    expect(conflictIcon.getAttribute(ARIA_LABEL)).toContain("Conflicts");

    cleanup();
    const approvalIcon = renderCompactCI({
      number: 42,
      state: "open",
      workflowApprovalRequired: true,
      workflowApprovalPRNumber: 42,
      workflowApprovalRepository: REPOSITORY,
    } as TaskPRInfo);
    expect(
      approvalIcon.querySelector('[data-testid="pr-ci-bubble-approval-required"]'),
    ).not.toBeNull();
    expect(approvalIcon.getAttribute(ARIA_LABEL)).toContain("Awaiting maintainer approval");
  });

  it("does not keep a stale compact conflict in a hydrated row's accessible name", () => {
    const icon = renderHydratedPRs(
      [
        makeTestPR({
          has_merge_conflicts: false,
          mergeable_state: "clean",
          checks_state: "success",
          review_state: "approved",
        }),
      ],
      {
        number: 42,
        state: "open",
        hasMergeConflicts: true,
        mergeConflictPRNumber: 42,
        mergeConflictRepository: REPOSITORY,
      } as TaskPRInfo,
    );

    expect(icon.getAttribute(ARIA_LABEL)).not.toContain("Conflicts");
    expect(icon.querySelector('[data-testid="pr-merge-conflict-warning"]')).toBeNull();
  });
});

// @covers AC-INTEGRATIONS-GITHUB-MULTI-PR-STATUS-001.1
// @covers AC-INTEGRATIONS-GITHUB-MULTI-PR-STATUS-001.3
describe("PRTaskIcon hydrated multi-PR winner", () => {
  it("keeps a draft sibling's conflict in accessible text without borrowing its glyph", () => {
    renderHydratedPRs([
      makeTestPR({
        id: "draft-conflict",
        pr_number: 3920,
        mergeable_state: "draft",
        has_merge_conflicts: true,
      }),
      makeTestPR({
        id: "active-running",
        pr_number: 5953,
        head_sha: "head-a",
        check_summary: {
          head_sha: "head-a",
          observed: 2,
          skipped: 0,
          display: { state: "pending", observed_at: "2026-12-04T12:00:00Z" },
        },
      }),
    ]);
    const icon = screen.getByTestId(`pr-task-icon-${TASK_ID}`);
    expect(screen.queryByTestId("pr-merge-conflict-warning")).toBeNull();
    expect(screen.getByTestId(PROGRESS_RING_TESTID)).not.toBeNull();
    expect(icon.getAttribute(ARIA_LABEL)).toContain("Conflicts");
  });
});
