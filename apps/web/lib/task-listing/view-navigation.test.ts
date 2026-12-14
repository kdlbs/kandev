import { describe, expect, it } from "vitest";
import { linkToThreads } from "@/lib/links";
import { listingHistoryHref, resolveTaskListingNavigation } from "./view-navigation";

const WORKSPACE_ID = "workspace-1";
const WORKSPACE_QUERY = "/threads?workspace=workspace-1";
const WORKFLOW_ID = "workflow-1";

describe("resolveTaskListingNavigation", () => {
  it("sends Threads to its own route from the board", () => {
    expect(
      resolveTaskListingNavigation({
        view: "threads",
        currentPage: "kanban",
        workspaceId: WORKSPACE_ID,
      }),
    ).toEqual({ view: "threads", href: WORKSPACE_QUERY });
  });

  it("stays put when the target view already owns this page", () => {
    expect(resolveTaskListingNavigation({ view: "threads", currentPage: "threads" })).toEqual({
      view: "threads",
      href: null,
    });
    expect(resolveTaskListingNavigation({ view: "list", currentPage: "tasks" })).toEqual({
      view: "list",
      href: null,
    });
    expect(resolveTaskListingNavigation({ view: "kanban", currentPage: "kanban" })).toEqual({
      view: "kanban",
      href: null,
    });
  });

  it("routes both board views back to the task overview", () => {
    expect(
      resolveTaskListingNavigation({
        view: "pipeline",
        currentPage: "threads",
        workspaceId: WORKSPACE_ID,
        workflowId: WORKFLOW_ID,
      }),
    ).toEqual({
      view: "pipeline",
      href: "/?home=overview&workspaceId=workspace-1&workflowId=workflow-1",
    });
  });

  it("keeps the existing List scope when switching from Threads", () => {
    expect(
      resolveTaskListingNavigation({
        view: "list",
        currentPage: "threads",
        workspaceId: WORKSPACE_ID,
      }),
    ).toEqual({ view: "list", href: "/tasks?workspace=workspace-1" });
  });

  it("refuses Pipeline where it has no layout to render", () => {
    expect(
      resolveTaskListingNavigation({
        view: "pipeline",
        currentPage: "kanban",
        allowPipeline: false,
      }),
    ).toBeNull();
  });

  it("ignores a value that is not a listing view", () => {
    expect(resolveTaskListingNavigation({ view: "", currentPage: "kanban" })).toBeNull();
    expect(resolveTaskListingNavigation({ view: "office", currentPage: "kanban" })).toBeNull();
  });
});

describe("Board and List scope", () => {
  it("carries search and supported scope when switching between Board and List", () => {
    expect(
      resolveTaskListingNavigation({
        view: "list",
        currentPage: "kanban",
        workspaceId: WORKSPACE_ID,
        workflowId: WORKFLOW_ID,
        repositoryIds: ["repo-1"],
        searchQuery: "incident updates",
        validWorkflowIds: [WORKFLOW_ID],
        validRepositoryIds: ["repo-1", "repo-2"],
      }),
    ).toEqual({
      view: "list",
      href: "/tasks?workspace=workspace-1&q=incident+updates&workflow=workflow-1&repository=repo-1",
    });

    expect(
      resolveTaskListingNavigation({
        view: "kanban",
        currentPage: "tasks",
        workspaceId: WORKSPACE_ID,
        workflowId: WORKFLOW_ID,
        repositoryId: "repo-1",
        searchQuery: "incident updates",
        validWorkflowIds: [WORKFLOW_ID],
        validRepositoryIds: ["repo-1"],
      }),
    ).toEqual({
      view: "kanban",
      href: "/?home=overview&workspaceId=workspace-1&workflowId=workflow-1&q=incident+updates",
      boardRepositoryId: "repo-1",
    });
  });

  it("leaves Board repository preferences intact when List has no supported repository", () => {
    for (const repositoryId of [null, "stale"]) {
      expect(
        resolveTaskListingNavigation({
          view: "kanban",
          currentPage: "tasks",
          repositoryId,
          validRepositoryIds: ["repo-1"],
        }),
      ).not.toHaveProperty("boardRepositoryId");
    }
  });

  it("uses All repositories when Board has several and drops invalid workspace scope", () => {
    expect(
      resolveTaskListingNavigation({
        view: "list",
        currentPage: "kanban",
        workspaceId: WORKSPACE_ID,
        workflowId: "workflow-from-another-workspace",
        repositoryIds: ["repo-1", "repo-2"],
        searchQuery: "   ",
        validWorkflowIds: [WORKFLOW_ID],
        validRepositoryIds: ["repo-1", "repo-2"],
      }),
    ).toEqual({
      view: "list",
      href: "/tasks?workspace=workspace-1&q=+++&workflow=all&repository=all",
    });
  });
});

describe("linkToThreads", () => {
  it("preserves a focused session only alongside its task", () => {
    expect(linkToThreads(WORKSPACE_ID, "task-1", "session-1")).toBe(
      `${WORKSPACE_QUERY}&taskId=task-1&sessionId=session-1`,
    );
    expect(linkToThreads(WORKSPACE_ID, undefined, "session-1")).toBe(WORKSPACE_QUERY);
  });
  it("keeps the deck link plain when no task is focused", () => {
    expect(linkToThreads()).toBe("/threads");
    expect(linkToThreads(WORKSPACE_ID)).toBe(WORKSPACE_QUERY);
  });

  it("carries the task a caller wants the deck to scroll to", () => {
    expect(linkToThreads(undefined, "task-1")).toBe("/threads?taskId=task-1");
    expect(linkToThreads(WORKSPACE_ID, "task-1")).toBe(
      "/threads?workspace=workspace-1&taskId=task-1",
    );
  });

  it("escapes a task id rather than splicing it into the query raw", () => {
    expect(linkToThreads(undefined, "a b&c")).toBe("/threads?taskId=a+b%26c");
  });
});

describe("listingHistoryHref", () => {
  it("keeps a scope change on the Threads route", () => {
    // The board's handlers pushState directly, without telling the SPA router.
    // Rewriting the URL to Home while the deck is still mounted leaves the two
    // disagreeing until a reload or a back/forward swaps in the board.
    expect(listingHistoryHref("/threads", { workspaceId: WORKSPACE_ID })).toBe(WORKSPACE_QUERY);
  });

  it("keeps a scope change on the Tasks route", () => {
    expect(listingHistoryHref("/tasks", { workspaceId: WORKSPACE_ID })).toBe(
      "/tasks?workspace=workspace-1",
    );
  });

  it("sends every board view back to the task overview", () => {
    expect(listingHistoryHref("/", { workspaceId: WORKSPACE_ID, workflowId: WORKFLOW_ID })).toBe(
      "/?home=overview&workspaceId=workspace-1&workflowId=workflow-1",
    );
  });

  it("ignores a trailing slash rather than falling through to the board", () => {
    expect(listingHistoryHref("/threads/", { workspaceId: WORKSPACE_ID })).toBe(WORKSPACE_QUERY);
  });
});
