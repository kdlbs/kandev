import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import type { ReactNode } from "react";
import { cleanup, render, screen } from "@testing-library/react";
import { TooltipProvider } from "@kandev/ui/tooltip";
import { StateProvider } from "@/components/state-provider";
import { ToastProvider } from "@/components/toast-provider";
import { PRStatusChip } from "./pr-status-chip";
import { makeTestPR as makePR } from "./pr-status-chip.test-fixtures";
import { CHANGE_REQUEST_STATUS_COLORS } from "@/components/integrations/change-request-task-status-color";
import type { AppState } from "@/lib/state/store";

const CHIP_TESTID = "pr-status-chip";
const ATTR_STATUS = "data-status";
const CONFLICT_BADGE = "pr-merge-conflict-warning";
const PROGRESS_RING = "pr-ci-progress-ring";
const DATA_COMBINED = "data-combined";
const HEAD_A = "head-a";
const OBSERVED_AT = "2026-12-04T12:00:00Z";

vi.mock("@/hooks/use-responsive-breakpoint", () => ({
  useResponsiveBreakpoint: () => ({
    breakpoint: "desktop",
    isMobile: false,
    isTablet: false,
    isDesktop: true,
    isCompactDesktop: false,
    isFullDesktop: true,
    isFinePointer: true,
    usesDesktopWorkbench: true,
  }),
}));

vi.mock("@/lib/api/domains/github-api", async (importOriginal) => {
  const actual = await importOriginal<typeof import("@/lib/api/domains/github-api")>();
  return {
    ...actual,
    getPRFeedback: vi.fn().mockResolvedValue(null),
    getTaskCIAutomationOptions: vi.fn().mockResolvedValue({
      task_id: "task-1",
      auto_fix_enabled: false,
      auto_merge_enabled: false,
      auto_fix_prompt_override: null,
      effective_auto_fix_prompt: "Default CI fix prompt",
      using_default_prompt: true,
      updated_at: "2026-06-18T10:00:00Z",
      pr_states: [],
      pr_options: [],
    }),
    listWorkspaceTaskPRs: vi.fn().mockResolvedValue({ task_prs: {} }),
  };
});

vi.mock("@/lib/ws/connection", () => ({
  getWebSocketClient: () => null,
}));

function renderWithStore(initialState: Partial<AppState> | undefined, ui: ReactNode) {
  return render(
    <StateProvider initialState={initialState}>
      <ToastProvider>
        <TooltipProvider>{ui}</TooltipProvider>
      </ToastProvider>
    </StateProvider>,
  );
}

beforeEach(() => undefined);

afterEach(() => cleanup());

describe("PRStatusChip draft CI bubble", () => {
  it("keeps a failed draft PR on the existing failure composition without a second bubble", () => {
    renderWithStore(
      {
        taskPRs: {
          byTaskId: {
            "task-1": [makePR({ mergeable_state: "draft", checks_state: "failure" })],
          },
        },
      },
      <PRStatusChip taskId="task-1" />,
    );
    expect(screen.getByTestId(CHIP_TESTID).getAttribute(ATTR_STATUS)).toBe("failed");
    expect(screen.queryByTestId("pr-ci-bubble-failed")).toBeNull();
  });

  it("renders the shared draft PR glyph instead of a muted dot", () => {
    renderWithStore(
      {
        taskPRs: {
          byTaskId: { "task-1": [makePR({ mergeable_state: "draft", checks_state: "success" })] },
        },
      },
      <PRStatusChip taskId="task-1" />,
    );
    const chip = screen.getByTestId(CHIP_TESTID);
    expect(chip.getAttribute(ATTR_STATUS)).toBe("draft");
    expect(chip.querySelector(".tabler-icon-git-pull-request")).not.toBeNull();
    expect(screen.queryByTestId("pr-ci-bubble-failed")).toBeNull();
  });

  it("shows display progress when the provider aggregate reports failure", () => {
    renderWithStore(
      {
        taskPRs: {
          byTaskId: {
            "task-1": [
              makePR({
                checks_state: "failure",
                head_sha: HEAD_A,
                check_summary: {
                  head_sha: HEAD_A,
                  observed: 2,
                  skipped: 0,
                  display: { state: "pending", observed_at: OBSERVED_AT },
                },
              }),
            ],
          },
        },
      },
      <PRStatusChip taskId="task-1" />,
    );
    expect(screen.getByTestId(CHIP_TESTID).getAttribute(ATTR_STATUS)).toBe("in_progress");
  });

  it("shows the conflict corner badge in the shared draft glyph", () => {
    renderWithStore(
      {
        taskPRs: {
          byTaskId: {
            "task-1": [
              makePR({
                mergeable_state: "draft",
                checks_state: "success",
                has_merge_conflicts: true,
              }),
            ],
          },
        },
      },
      <PRStatusChip taskId="task-1" />,
    );
    const chip = screen.getByTestId(CHIP_TESTID);
    expect(chip.getAttribute(ATTR_STATUS)).toBe("draft");
    expect(screen.getByTestId(CONFLICT_BADGE)).not.toBeNull();
    expect(screen.queryByTestId("pr-ci-bubble-failed")).toBeNull();
  });
});

describe("PRStatusChip terminal multi-PR glyph", () => {
  it("renders the merged glyph when every linked PR is merged", () => {
    renderWithStore(
      {
        taskPRs: {
          byTaskId: {
            "task-1": [
              makePR({ id: "merged-a", state: "merged", pr_number: 1 }),
              makePR({ id: "merged-b", state: "merged", pr_number: 2 }),
            ],
          },
        },
      },
      <PRStatusChip taskId="task-1" />,
    );

    const glyph = screen.getByTestId(CHIP_TESTID).querySelector(".tabler-icon-git-pull-request");
    expect(glyph).not.toBeNull();
    expect(glyph?.getAttribute("class")).toContain(CHANGE_REQUEST_STATUS_COLORS.merged);
  });

  it("selects and renders the closed glyph ahead of a merged sibling", () => {
    renderWithStore(
      {
        taskPRs: {
          byTaskId: {
            "task-1": [
              makePR({ id: "merged", state: "merged", pr_number: 2 }),
              makePR({ id: "closed", state: "closed", pr_number: 1 }),
            ],
          },
        },
      },
      <PRStatusChip taskId="task-1" />,
    );

    const glyph = screen.getByTestId(CHIP_TESTID).querySelector(".tabler-icon-git-pull-request");
    expect(glyph).not.toBeNull();
    expect(glyph?.getAttribute("class")).toContain(CHANGE_REQUEST_STATUS_COLORS.danger);
  });
});

describe("PRStatusChip combined progress", () => {
  const pendingDisplay = {
    head_sha: HEAD_A,
    observed: 2,
    skipped: 0,
    display: { state: "pending" as const, observed_at: OBSERVED_AT },
  };
  const approvalAttention = {
    state: "approval_required" as const,
    head_sha: HEAD_A,
    observed_at: OBSERVED_AT,
    stale: false,
    runs: [],
  };

  it("shows the approval lock inside the progress arc", () => {
    renderWithStore(
      {
        taskPRs: {
          byTaskId: {
            "task-1": [
              makePR({
                checks_state: "success",
                head_sha: HEAD_A,
                check_summary: pendingDisplay,
                workflow_attention: approvalAttention,
              }),
            ],
          },
        },
      },
      <PRStatusChip taskId="task-1" />,
    );
    const badge = screen.getByTestId("pr-ci-bubble-approval-required");
    expect(badge.getAttribute(DATA_COMBINED)).toBe("true");
    expect(badge.parentElement?.parentElement?.className).toContain("w-[21px]");
    expect(screen.getByTestId(PROGRESS_RING)).not.toBeNull();
    expect(screen.getByTestId(CHIP_TESTID).getAttribute("aria-label")).toContain(
      "Awaiting maintainer approval",
    );
    expect(screen.getByTestId(CHIP_TESTID).getAttribute("aria-label")).toContain("Checks running");
  });

  it("combines conflict progress without borrowing a sibling's activity", () => {
    renderWithStore(
      {
        taskPRs: {
          byTaskId: {
            "task-1": [
              makePR({
                id: "conflict",
                pr_number: 42,
                has_merge_conflicts: true,
                mergeable_state: "dirty",
                checks_state: "success",
              }),
              makePR({
                id: "running",
                pr_number: 43,
                checks_state: "success",
                check_summary: pendingDisplay,
              }),
            ],
          },
        },
      },
      <PRStatusChip taskId="task-1" />,
    );
    const chip = screen.getByTestId(CHIP_TESTID);
    expect(chip.getAttribute(ATTR_STATUS)).toBe("conflict");
    expect(screen.queryByTestId(PROGRESS_RING)).toBeNull();
    expect(screen.getByTestId(CONFLICT_BADGE).getAttribute(DATA_COMBINED)).toBeNull();
  });
});

describe("PRStatusChip conflict and progress priority", () => {
  const pendingDisplay = {
    head_sha: HEAD_A,
    observed: 2,
    skipped: 0,
    display: { state: "pending" as const, observed_at: OBSERVED_AT },
  };
  const approvalAttention = {
    state: "approval_required" as const,
    head_sha: "head-b",
    observed_at: OBSERVED_AT,
    stale: false,
    runs: [],
  };

  it("keeps the conflict triangle around running checks instead of a spinning X", () => {
    renderWithStore(
      {
        taskPRs: {
          byTaskId: {
            "task-1": [
              makePR({
                head_sha: HEAD_A,
                has_merge_conflicts: true,
                mergeable_state: "dirty",
                checks_state: "failure",
                check_summary: pendingDisplay,
              }),
            ],
          },
        },
      },
      <PRStatusChip taskId="task-1" />,
    );
    const chip = screen.getByTestId(CHIP_TESTID);
    expect(chip.getAttribute(ATTR_STATUS)).toBe("conflict");
    const conflict = screen.getByTestId(CONFLICT_BADGE);
    expect(conflict.getAttribute(DATA_COMBINED)).toBe("true");
    expect(screen.getByTestId(PROGRESS_RING)).not.toBeNull();
    expect(screen.queryByTestId("pr-ci-bubble-failed-in-progress")).toBeNull();
  });

  it("honors the independent conflict flag without dirty mergeability", () => {
    renderWithStore(
      {
        taskPRs: {
          byTaskId: {
            "task-1": [
              makePR({
                head_sha: HEAD_A,
                has_merge_conflicts: true,
                mergeable_state: "clean",
                checks_state: "success",
                check_summary: pendingDisplay,
              }),
            ],
          },
        },
      },
      <PRStatusChip taskId="task-1" />,
    );
    expect(screen.getByTestId(CHIP_TESTID).getAttribute(ATTR_STATUS)).toBe("conflict");
    expect(screen.getByTestId(CONFLICT_BADGE).getAttribute(DATA_COMBINED)).toBe("true");
  });

  it("does not pair a running conflict with another PR's approval lock", () => {
    renderWithStore(
      {
        taskPRs: {
          byTaskId: {
            "task-1": [
              makePR({
                id: "conflict",
                pr_number: 42,
                head_sha: HEAD_A,
                has_merge_conflicts: true,
                mergeable_state: "dirty",
                checks_state: "success",
                check_summary: pendingDisplay,
              }),
              makePR({
                id: "approval",
                pr_number: 43,
                head_sha: "head-b",
                checks_state: "success",
                workflow_attention: approvalAttention,
              }),
            ],
          },
        },
      },
      <PRStatusChip taskId="task-1" />,
    );
    expect(screen.getByTestId(CHIP_TESTID).getAttribute(ATTR_STATUS)).toBe("conflict");
    const conflict = screen.getByTestId(CONFLICT_BADGE);
    expect(conflict.getAttribute(DATA_COMBINED)).toBe("true");
    expect(screen.queryByTestId("pr-ci-bubble-approval-required")).toBeNull();
  });
});

describe("PRStatusChip shared conflict priority across siblings", () => {
  it("keeps conflict with running work above an idle sibling failure", () => {
    renderWithStore(
      {
        taskPRs: {
          byTaskId: {
            "task-1": [
              makePR({
                id: "conflict",
                pr_number: 42,
                head_sha: HEAD_A,
                has_merge_conflicts: true,
                mergeable_state: "dirty",
                checks_state: "success",
                check_summary: {
                  head_sha: HEAD_A,
                  observed: 2,
                  skipped: 0,
                  display: { state: "pending", observed_at: OBSERVED_AT },
                },
              }),
              makePR({
                id: "failing",
                pr_number: 43,
                head_sha: "head-b",
                checks_state: "failure",
              }),
            ],
          },
        },
      },
      <PRStatusChip taskId="task-1" />,
    );
    expect(screen.getByTestId(CHIP_TESTID).getAttribute(ATTR_STATUS)).toBe("conflict");
    const conflict = screen.getByTestId(CONFLICT_BADGE);
    expect(conflict.getAttribute(DATA_COMBINED)).toBe("true");
    expect(screen.queryByTestId("pr-ci-bubble-failed-in-progress")).toBeNull();
  });
});

// @covers AC-INTEGRATIONS-GITHUB-MULTI-PR-STATUS-001.1
// @covers AC-INTEGRATIONS-GITHUB-MULTI-PR-STATUS-001.3
describe("PRStatusChip draft and active sibling selection", () => {
  it("keeps the active running glyph clear of a conflicted draft sibling", () => {
    renderWithStore(
      {
        taskPRs: {
          byTaskId: {
            "task-1": [
              makePR({
                id: "draft-conflict",
                pr_number: 3920,
                mergeable_state: "draft",
                has_merge_conflicts: true,
              }),
              makePR({
                id: "active-running",
                pr_number: 5953,
                head_sha: HEAD_A,
                check_summary: {
                  head_sha: HEAD_A,
                  observed: 2,
                  skipped: 0,
                  display: { state: "pending", observed_at: OBSERVED_AT },
                },
              }),
            ],
          },
        },
        workspaces: { activeId: "workspace-1", items: [] },
      },
      <PRStatusChip taskId="task-1" />,
    );
    const chip = screen.getByTestId(CHIP_TESTID);
    expect(chip.getAttribute(ATTR_STATUS)).toBe("in_progress");
    expect(screen.queryByTestId(CONFLICT_BADGE)).toBeNull();
    expect(screen.getByTestId(PROGRESS_RING)).not.toBeNull();
    expect(chip.getAttribute("aria-label")).toContain("Conflicts");
  });
});
