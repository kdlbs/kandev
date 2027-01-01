import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { useState } from "react";
import type { ReactNode } from "react";
import { cleanup, fireEvent, render, screen, waitFor } from "@testing-library/react";
import { TooltipProvider } from "@kandev/ui/tooltip";
import { StateProvider } from "@/components/state-provider";
import { ToastProvider } from "@/components/toast-provider";
import type { TaskCIAutomationOptions, TaskPR } from "@/lib/types/github";
import { makeTestCIOptions, makeTestPR } from "./pr-status-chip.test-fixtures";
import { MultiPRCIPopover } from "./multi-pr-ci-popover";

const hookMocks = vi.hoisted(() => ({
  options: null as TaskCIAutomationOptions | null,
  refresh: vi.fn(),
  update: vi.fn(),
  resetPrompt: vi.fn(),
}));

vi.mock("@/hooks/use-responsive-breakpoint", () => ({
  useResponsiveBreakpoint: () => ({ isFinePointer: true, isMobile: false }),
}));

vi.mock("@/hooks/domains/github/use-pr-ci-popover", () => ({
  usePRFeedbackBackgroundSync: vi.fn(),
  usePRCIPopover: () => ({
    feedback: null,
    isFetching: false,
    isRefreshing: false,
    lastUpdatedAt: null,
    refetch: vi.fn(),
  }),
}));

vi.mock("@/hooks/domains/github/use-task-ci-options", () => ({
  useTaskCIAutomationOptions: () => ({
    options: hookMocks.options ?? makeOptions(),
    loading: false,
    saving: false,
    error: null,
    refresh: hookMocks.refresh,
    update: hookMocks.update,
    resetPrompt: hookMocks.resetPrompt,
  }),
}));

const REMOVE_FIRST_PR_LABEL = "Remove o/r #1 from task";
const REMOVE_SECOND_PR_LABEL = "Remove o/r #2 from task";
const BACKEND_UNAVAILABLE = "backend unavailable";
const ARIA_SELECTED = "aria-selected";

function makeOptions(): TaskCIAutomationOptions {
  return makeTestCIOptions();
}

function makePR(overrides: Partial<TaskPR> = {}): TaskPR {
  return makeTestPR({
    id: "id",
    owner: "o",
    repo: "r",
    pr_number: 1,
    pr_url: "https://github.com/o/r/pull/1",
    ...overrides,
  });
}

function renderMulti(
  prs: TaskPR[],
  onRemovePR?: (pr: TaskPR) => Promise<void>,
  onCollapseFocus?: (pr: TaskPR) => void,
) {
  return render(
    <TooltipProvider>
      <StateProvider>
        <ToastProvider>
          <MultiPRCIPopover
            prs={prs}
            enabled={true}
            onRemovePR={onRemovePR}
            onCollapseFocus={onCollapseFocus}
          />
        </ToastProvider>
      </StateProvider>
    </TooltipProvider>,
  );
}

describe("MultiPRCIPopover tabs", () => {
  afterEach(cleanup);

  it("renders each tab's own status glyph and defaults to the winning active PR", () => {
    renderMulti([
      makePR({
        id: "draft",
        pr_number: 3920,
        repo: "stale-draft",
        mergeable_state: "draft",
        has_merge_conflicts: true,
        checks_state: "",
      }),
      makePR({ id: "failed", pr_number: 55, repo: "failing", checks_state: "failure" }),
      makePR({
        id: "approval",
        pr_number: 418,
        repo: "approval",
        checks_state: "",
        head_sha: "head-a",
        workflow_attention: {
          state: "approval_required",
          head_sha: "head-a",
          observed_at: "2026-12-17T00:00:00Z",
          stale: false,
          runs: [],
        },
      }),
      makePR({ id: "running", pr_number: 5953, repo: "running", checks_state: "pending" }),
    ]);

    const draftTab = screen.getByTestId("pr-popover-tab-o-stale-draft-3920");
    const failedTab = screen.getByTestId("pr-popover-tab-o-failing-55");
    const approvalTab = screen.getByTestId("pr-popover-tab-o-approval-418");
    const runningTab = screen.getByTestId("pr-popover-tab-o-running-5953");

    expect(draftTab.getAttribute(ARIA_SELECTED)).toBe("false");
    expect(draftTab.querySelector('[data-testid="pr-merge-conflict-warning"]')).not.toBeNull();
    expect(draftTab.querySelector('[data-testid^="pr-popover-remove-"]')).toBeNull();
    expect(failedTab.getAttribute(ARIA_SELECTED)).toBe("true");
    expect(failedTab.querySelector('[data-testid="pr-ci-bubble-failed"]')).not.toBeNull();
    expect(
      approvalTab.querySelector('[data-testid="pr-ci-bubble-approval-required"]'),
    ).not.toBeNull();
    expect(runningTab.querySelector('[data-testid="pr-ci-bubble-in-progress"]')).not.toBeNull();
    expect(runningTab.querySelector('[data-testid="pr-merge-conflict-warning"]')).toBeNull();
  });

  it("includes conflicts in the accessible name when a tab shows the conflict glyph", () => {
    renderMulti([
      makePR({
        id: "conflicted",
        pr_number: 3920,
        repo: "projects",
        mergeable_state: "draft",
        has_merge_conflicts: true,
      }),
      makePR({ id: "active", pr_number: 5953, repo: "projects" }),
    ]);

    const tab = screen.getByTestId("pr-popover-tab-o-projects-3920");
    expect(tab.querySelector('[data-testid="pr-merge-conflict-warning"]')).not.toBeNull();
    expect(tab.getAttribute("aria-label")).toContain("Conflicts");
  });

  it("wraps number-only tabs that keep the full repo and PR number accessible", () => {
    const repo = "a-very-long-github-repository-name-that-needs-truncation";
    renderMulti([
      makePR({ id: "long", owner: "long-owner", repo, pr_number: 55 }),
      makePR({ id: "other", pr_number: 56 }),
    ]);

    const tablist = screen.getByTestId("pr-multi-popover-tabs");
    const tab = screen.getByTestId(
      "pr-popover-tab-long-owner-a-very-long-github-repository-name-that-needs-truncation-55",
    );
    expect(tablist.className).toContain("flex-wrap");
    expect(tablist.className).toContain("overflow-x-hidden");
    expect(tablist.className).toContain("overflow-y-auto");
    expect(tablist.className).toContain("max-h-24");
    expect(tablist.className).toContain("max-md:h-[min(3.5rem,20dvh)]");
    expect(tablist.className).not.toContain("overflow-x-auto");
    expect(tab.getAttribute("title")).toBe(`long-owner/${repo} #55`);
    expect(tab.getAttribute("aria-label")).toContain(`long-owner/${repo} #55`);
    expect(tab.textContent).toBe("#55");
  });
});

describe("MultiPRCIPopover unlink", () => {
  beforeEach(() => {
    hookMocks.options = null;
  });
  afterEach(cleanup);

  it("unlinks the selected PR from the actions menu and restores focus on collapse", async () => {
    const onCollapseFocus = vi.fn();
    function RemovablePopover() {
      const [prs, setPrs] = useState([
        makePR({ id: "a", pr_number: 1, pr_title: "First PR" }),
        makePR({ id: "b", pr_number: 2, pr_title: "Second PR" }),
      ]);
      return (
        <MultiPRCIPopover
          prs={prs}
          enabled={true}
          onRemovePR={async (pr) =>
            setPrs((current) => current.filter((item) => item.id !== pr.id))
          }
          onCollapseFocus={onCollapseFocus}
        />
      );
    }
    renderMultiMount(<RemovablePopover />);

    fireEvent.click(screen.getByTestId("pr-popover-tab-o-r-1"));
    expect(screen.queryByRole("menuitem")).toBeNull();
    expect(screen.getByRole("link", { name: "Open PR" })).not.toBeNull();
    openActions();
    const removeButton = screen.getByRole("menuitem", { name: REMOVE_FIRST_PR_LABEL });
    fireEvent.click(removeButton);

    await waitFor(() => expect(screen.queryByRole("tab", { name: /o\/r #1/ })).toBeNull());
    expect(screen.getByRole("tab", { name: /o\/r #2/ }).textContent).toBe("#2");
    expect(onCollapseFocus).toHaveBeenCalledWith(expect.objectContaining({ id: "b" }));
  });

  it("shows a pending spinner and blocks unlinking another selected PR", async () => {
    let finishRemoval: (() => void) | undefined;
    const onCollapseFocus = vi.fn();
    const onRemovePR = vi.fn(
      () =>
        new Promise<void>((resolve) => {
          finishRemoval = resolve;
        }),
    );
    renderMulti(
      [makePR({ id: "a", pr_number: 1 }), makePR({ id: "b", pr_number: 2 })],
      onRemovePR,
      onCollapseFocus,
    );

    fireEvent.click(screen.getByTestId("pr-popover-tab-o-r-1"));
    openActions();
    fireEvent.click(screen.getByTestId("pr-popover-remove-o-r-1"));
    const trigger = screen.getByTestId("pr-popover-menu");
    await waitFor(() => expect(trigger.querySelector("svg.animate-spin")).not.toBeNull());

    fireEvent.click(screen.getByTestId("pr-popover-tab-o-r-2"));
    openActions();
    const secondItem = screen.getByTestId("pr-popover-remove-o-r-2");
    expect(secondItem.getAttribute("aria-disabled")).toBe("true");

    finishRemoval?.();
    await waitFor(() =>
      expect(onCollapseFocus).toHaveBeenCalledWith(expect.objectContaining({ id: "b" })),
    );
  });

  it("preserves a tab selected while unlink is in flight", async () => {
    let finishRemoval: (() => void) | undefined;
    const onRemovePR = vi.fn(
      () =>
        new Promise<void>((resolve) => {
          finishRemoval = resolve;
        }),
    );
    renderMulti(
      [
        makePR({ id: "a", pr_number: 1 }),
        makePR({ id: "b", pr_number: 2 }),
        makePR({ id: "c", pr_number: 3 }),
      ],
      onRemovePR,
    );

    openActions();
    fireEvent.click(screen.getByTestId("pr-popover-remove-o-r-1"));
    fireEvent.click(screen.getByTestId("pr-popover-tab-o-r-3"));
    finishRemoval?.();

    await waitFor(() =>
      expect(screen.getByTestId("pr-popover-tab-o-r-3").getAttribute(ARIA_SELECTED)).toBe("true"),
    );
    expect(screen.getByTestId("pr-popover-tab-o-r-2").getAttribute(ARIA_SELECTED)).toBe("false");
  });
});

describe("MultiPRCIPopover unlink recovery", () => {
  beforeEach(() => {
    hookMocks.options = null;
  });
  afterEach(cleanup);

  it("keeps a failed unlink available and retries after showing an error", async () => {
    const onRemovePR = vi.fn().mockRejectedValue(new Error(BACKEND_UNAVAILABLE));
    renderMulti([makePR({ id: "a", pr_number: 1 }), makePR({ id: "b", pr_number: 2 })], onRemovePR);

    openActions();
    fireEvent.click(screen.getByRole("menuitem", { name: REMOVE_FIRST_PR_LABEL }));
    await waitFor(() =>
      expect(screen.getByTestId("toast-message").textContent).toContain(BACKEND_UNAVAILABLE),
    );
    expect(screen.getByRole("tab", { name: /o\/r #1/ })).not.toBeNull();
    expect(onRemovePR).toHaveBeenCalledWith(expect.objectContaining({ id: "a" }));

    onRemovePR.mockResolvedValueOnce(undefined);
    openActions();
    fireEvent.click(screen.getByRole("menuitem", { name: REMOVE_FIRST_PR_LABEL }));
    await waitFor(() => expect(onRemovePR).toHaveBeenCalledTimes(2));
  });

  it("focuses the next adjacent tab when the selected tab is removed", async () => {
    function RemovablePopover() {
      const [prs, setPrs] = useState([
        makePR({ id: "a", pr_number: 1 }),
        makePR({ id: "b", pr_number: 2, checks_state: "failure" }),
        makePR({ id: "c", pr_number: 3 }),
      ]);
      return (
        <MultiPRCIPopover
          prs={prs}
          enabled={true}
          onRemovePR={async (pr) =>
            setPrs((current) => current.filter((item) => item.id !== pr.id))
          }
        />
      );
    }
    renderMultiMount(<RemovablePopover />);

    const selectedTab = screen.getByRole("tab", { name: /o\/r #2/ });
    expect(selectedTab.getAttribute(ARIA_SELECTED)).toBe("true");
    openActions();
    fireEvent.click(screen.getByRole("menuitem", { name: REMOVE_SECOND_PR_LABEL }));

    await waitFor(() => expect(screen.queryByRole("tab", { name: /o\/r #2/ })).toBeNull());
    const nextTab = screen.getByRole("tab", { name: /o\/r #3/ });
    expect(nextTab.getAttribute(ARIA_SELECTED)).toBe("true");
    expect(document.activeElement).toBe(nextTab);
  });
});

function openActions() {
  fireEvent.keyDown(screen.getByTestId("pr-popover-menu"), { key: "Enter" });
}

function renderMultiMount(ui: ReactNode) {
  return render(
    <TooltipProvider>
      <StateProvider>
        <ToastProvider>{ui}</ToastProvider>
      </StateProvider>
    </TooltipProvider>,
  );
}

describe("MultiPRCIPopover tab context menu", () => {
  beforeEach(() => {
    hookMocks.options = null;
  });
  afterEach(cleanup);

  it("unlinks the right-clicked PR without selecting it", async () => {
    const onRemovePR = vi.fn().mockResolvedValue(undefined);
    renderMulti([makePR({ id: "a", pr_number: 1 }), makePR({ id: "b", pr_number: 2 })], onRemovePR);
    const selected = screen.getByTestId("pr-popover-tab-o-r-1");

    fireEvent.contextMenu(screen.getByTestId("pr-popover-tab-o-r-2"));
    fireEvent.click(await screen.findByRole("menuitem", { name: REMOVE_SECOND_PR_LABEL }));

    await waitFor(() =>
      expect(onRemovePR).toHaveBeenCalledWith(expect.objectContaining({ id: "b" })),
    );
    expect(selected.getAttribute(ARIA_SELECTED)).toBe("true");
  });
});
