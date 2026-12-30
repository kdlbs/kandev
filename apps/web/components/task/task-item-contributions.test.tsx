import { cleanup, render, screen } from "@testing-library/react";
import { afterEach, describe, expect, it } from "vitest";
import type { ComponentProps } from "react";
import { StateProvider } from "@/components/state-provider";
import type { HydrationState } from "@/lib/state/store";
import type { TaskPR } from "@/lib/types/github";
import type { TaskMR } from "@/lib/types/gitlab";
import { TooltipProvider } from "@kandev/ui/tooltip";
import { TaskItem } from "./task-item";

const PR_ICON_TEST_ID = "pr-task-icon-t1";
const MR_ICON_TEST_ID = "mr-task-icon-t1";

afterEach(cleanup);

function renderTaskItem(
  props: Partial<ComponentProps<typeof TaskItem>> = {},
  initialState: HydrationState = {},
) {
  return render(
    <StateProvider initialState={initialState}>
      <TooltipProvider>
        <TaskItem title="Needs answer" state="REVIEW" {...props} />
      </TooltipProvider>
    </StateProvider>,
  );
}

function makePR(overrides: Partial<TaskPR> = {}): TaskPR {
  return {
    id: "id",
    workspace_id: "workspace-1",
    task_id: "t1",
    owner: "o",
    repo: "r",
    pr_number: 1,
    pr_url: "",
    pr_title: "Test PR",
    head_branch: "feat",
    base_branch: "main",
    author_login: "alice",
    state: "open",
    review_state: "",
    checks_state: "",
    mergeable_state: "",
    review_count: 0,
    pending_review_count: 0,
    comment_count: 0,
    unresolved_review_threads: 0,
    checks_total: 0,
    checks_passing: 0,
    additions: 0,
    deletions: 0,
    created_at: "",
    merged_at: null,
    closed_at: null,
    last_synced_at: null,
    updated_at: "",
    ...overrides,
  };
}

function makeMR(overrides: Partial<TaskMR> = {}): TaskMR {
  return {
    id: "mr-1",
    task_id: "t1",
    host: "https://gitlab.com",
    project_path: "acme/api",
    mr_iid: 1,
    mr_url: "",
    mr_title: "Test MR",
    head_branch: "feat",
    base_branch: "main",
    author_username: "alice",
    state: "open",
    approval_state: "",
    pipeline_state: "",
    merge_status: "",
    draft: false,
    approval_count: 0,
    required_approvals: 0,
    pipeline_jobs_total: 0,
    pipeline_jobs_pass: 0,
    reviewer_count: 0,
    unapproved_reviewers: 0,
    unresolved_discussions: 0,
    created_at: "",
    updated_at: "",
    ...overrides,
  };
}

describe("TaskItem contribution badges", () => {
  it("renders the PR badge before the MR badge when the task has both", () => {
    renderTaskItem(
      { taskId: "t1" },
      {
        taskPRs: { byTaskId: { t1: [makePR()] } },
        taskMRs: { byWorkspaceId: { ws1: { t1: [makeMR()] } } },
        workspaces: { items: [], activeId: "ws1" },
      },
    );

    const prIcon = screen.getByTestId(PR_ICON_TEST_ID);
    const mrIcon = screen.getByTestId(MR_ICON_TEST_ID);
    expect(prIcon.getAttribute("role")).toBe("img");
    expect(prIcon.compareDocumentPosition(mrIcon) & Node.DOCUMENT_POSITION_FOLLOWING).toBeTruthy();
  });

  it("renders the MR badge alone when the task has an MR and no PR", () => {
    renderTaskItem(
      { taskId: "t1" },
      {
        taskMRs: { byWorkspaceId: { ws1: { t1: [makeMR()] } } },
        workspaces: { items: [], activeId: "ws1" },
      },
    );

    expect(screen.getByTestId(MR_ICON_TEST_ID)).not.toBeNull();
    expect(screen.queryByTestId(PR_ICON_TEST_ID)).toBeNull();
  });

  it("renders the prInfo fallback PR badge followed by the MR badge", () => {
    renderTaskItem(
      { taskId: "t1", prInfo: { number: 7, state: "Open" } },
      {
        taskMRs: { byWorkspaceId: { ws1: { t1: [makeMR()] } } },
        workspaces: { items: [], activeId: "ws1" },
      },
    );

    const prIcon = screen.getByTestId(PR_ICON_TEST_ID);
    const mrIcon = screen.getByTestId(MR_ICON_TEST_ID);
    expect(prIcon.compareDocumentPosition(mrIcon) & Node.DOCUMENT_POSITION_FOLLOWING).toBeTruthy();
  });

  it("renders no MR badge when the task has no MRs", () => {
    renderTaskItem(
      { taskId: "t1" },
      {
        taskPRs: { byTaskId: { t1: [makePR()] } },
        workspaces: { items: [], activeId: "ws1" },
      },
    );

    expect(screen.getByTestId(PR_ICON_TEST_ID)).not.toBeNull();
    expect(screen.queryByTestId(MR_ICON_TEST_ID)).toBeNull();
  });

  it("orders PR, then MR, then the issue badge", () => {
    renderTaskItem(
      { taskId: "t1", issueInfo: { url: "https://example.com/issues/42", number: 42 } },
      {
        taskPRs: { byTaskId: { t1: [makePR()] } },
        taskMRs: { byWorkspaceId: { ws1: { t1: [makeMR()] } } },
        workspaces: { items: [], activeId: "ws1" },
      },
    );

    const prIcon = screen.getByTestId(PR_ICON_TEST_ID);
    const mrIcon = screen.getByTestId(MR_ICON_TEST_ID);
    const issueIcon = screen.getByTestId("issue-task-icon");
    expect(prIcon.compareDocumentPosition(mrIcon) & Node.DOCUMENT_POSITION_FOLLOWING).toBeTruthy();
    expect(
      mrIcon.compareDocumentPosition(issueIcon) & Node.DOCUMENT_POSITION_FOLLOWING,
    ).toBeTruthy();
  });

  it("renders no MR badge with no active workspace, even when the task has MRs elsewhere", () => {
    renderTaskItem(
      { taskId: "t1" },
      {
        taskMRs: { byWorkspaceId: { ws1: { t1: [makeMR()] } } },
        workspaces: { items: [], activeId: null },
      },
    );

    expect(screen.queryByTestId(MR_ICON_TEST_ID)).toBeNull();
  });
});
