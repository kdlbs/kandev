import { act, renderHook } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

const WORKFLOW_A = "workflow-a";
const WORKFLOW_B = "workflow-b";
const WORKSPACE_TWO = "workspace-2";

const mocks = vi.hoisted(() => {
  const workspaceId = "workspace-1";
  const workflowId = "workflow-1";
  const workflowTwo = "workflow-2";
  return {
    workspaceId,
    workflowId,
    workflowTwo,
    activeWorkspaceId: workspaceId as string | null,
    activeWorkflowId: workflowId as string | null,
    setActiveWorkspace: vi.fn(),
    setActiveWorkflow: vi.fn(),
    commitSettings: vi.fn(),
    setView: vi.fn(),
    workflows: [
      { id: workflowId, workspaceId },
      { id: workflowTwo, workspaceId: "workspace-2" },
    ] as { id: string; workspaceId: string; hidden?: boolean }[],
    snapshots: {} as Record<string, unknown>,
    repositoryIds: [] as string[],
    hiddenWorkflowStepIds: {} as Record<string, string[]>,
    kanbanSort: "created_desc" as "created_desc" | "priority_desc",
    kanbanPriorityFilterTokens: [] as string[],
    storedWorkflowFilterIds: ["workflow-1"] as string[],
    hiddenLoaded: false,
  };
});

function mockState() {
  return {
    workspaces: { items: [], activeId: mocks.activeWorkspaceId },
    workflows: {
      items: mocks.workflows,
      activeId: mocks.activeWorkflowId,
      hiddenLoadedByWorkspaceId: mocks.hiddenLoaded ? { [mocks.workspaceId]: true } : {},
    },
    kanbanMulti: { snapshots: mocks.snapshots },
    setActiveWorkspace: mocks.setActiveWorkspace,
    setActiveWorkflow: mocks.setActiveWorkflow,
    userSettings: {
      enablePreviewOnClick: false,
      workspaceId: mocks.workspaceId,
      selectionWorkspaceId: mocks.workspaceId,
      workflowFilterIds: mocks.storedWorkflowFilterIds,
      repositoryIds: mocks.repositoryIds,
      hiddenWorkflowStepIds: mocks.hiddenWorkflowStepIds,
      kanbanSort: mocks.kanbanSort,
      kanbanPriorityFilterTokens: mocks.kanbanPriorityFilterTokens,
    },
  };
}

vi.mock("@/components/state-provider", () => ({
  useAppStore: (selector: (state: unknown) => unknown) => selector(mockState()),
  useAppStoreApi: () => ({ getState: mockState }),
}));
vi.mock("@/hooks/use-task-listing-view", () => ({
  useTaskListingView: () => ({ effectiveView: "kanban", setView: mocks.setView }),
}));
vi.mock("@/hooks/use-user-display-settings", () => ({
  useUserDisplaySettings: () => ({
    workflowFilterIds: mocks.storedWorkflowFilterIds,
    repositoryIds: mocks.repositoryIds,
    settings: {
      workspaceId: mocks.workspaceId,
      workflowFilterIds: mocks.storedWorkflowFilterIds,
      repositoryIds: mocks.repositoryIds,
      tasksListShowDetails: false,
      hiddenWorkflowStepIds: mocks.hiddenWorkflowStepIds,
      kanbanSort: mocks.kanbanSort,
      kanbanPriorityFilterTokens: mocks.kanbanPriorityFilterTokens,
    },
    commitSettings: mocks.commitSettings,
    repositories: [],
    repositoriesLoading: false,
    allRepositoriesSelected: true,
  }),
}));

import { useKanbanDisplaySettings } from "./use-kanban-display-settings";

function resetMocks() {
  mocks.activeWorkspaceId = mocks.workspaceId;
  mocks.activeWorkflowId = mocks.workflowId;
  mocks.setActiveWorkspace.mockReset();
  mocks.setActiveWorkflow.mockReset();
  mocks.setActiveWorkspace.mockImplementation((workspaceId: string | null) => {
    mocks.activeWorkspaceId = workspaceId;
  });
  mocks.setActiveWorkflow.mockImplementation((workflowId: string | null) => {
    mocks.activeWorkflowId = workflowId;
  });
  mocks.commitSettings.mockReset();
  mocks.setView.mockReset();
  mocks.snapshots = {};
  mocks.storedWorkflowFilterIds = [mocks.workflowId];
  mocks.repositoryIds = [];
  mocks.hiddenWorkflowStepIds = {};
  mocks.kanbanSort = "created_desc";
  mocks.kanbanPriorityFilterTokens = [];
  mocks.hiddenLoaded = false;
  window.history.replaceState({}, "", "/");
}

beforeEach(resetMocks);
afterEach(resetMocks);

describe("useKanbanDisplaySettings", () => {
  it("keeps workspace and workflow scope in task overview history", () => {
    const { result, rerender } = renderHook(() => useKanbanDisplaySettings());

    act(() => result.current.onWorkspaceChange(WORKSPACE_TWO));
    expect(window.location.search).toBe("?home=overview&workspaceId=workspace-2");
    rerender();

    act(() => result.current.onWorkflowChange(mocks.workflowTwo));
    expect(window.location.search).toBe(
      "?home=overview&workspaceId=workspace-2&workflowId=workflow-2",
    );
    rerender();

    act(() => result.current.onWorkflowChange(null));
    expect(window.location.search).toBe("?home=overview&workspaceId=workspace-2");
  });
});

describe("useKanbanDisplaySettings — view mode", () => {
  it("stores each listing view under its own name", () => {
    const { result } = renderHook(() => useKanbanDisplaySettings());

    act(() => result.current.onViewModeChange("threads"));
    expect(mocks.setView).toHaveBeenCalledWith("threads");

    act(() => result.current.onViewModeChange("graph2"));
    expect(mocks.setView).toHaveBeenCalledWith("pipeline");

    act(() => result.current.onViewModeChange("list"));
    expect(mocks.setView).toHaveBeenCalledWith("list");
  });
});

describe("useKanbanDisplaySettings — step visibility", () => {
  it("derives eligibleWorkflows from selectWorkflowSwimlanes' eligible set, not the post-filter board", () => {
    mocks.snapshots = { [mocks.workflowId]: { steps: [], tasks: [] } };
    mocks.activeWorkflowId = null; // "All Workflows"

    const { result } = renderHook(() => useKanbanDisplaySettings());

    // workflow-2 has no loaded snapshot, so it is correctly excluded; only the
    // workflow with a snapshot is eligible — same source the board renders from.
    expect(result.current.eligibleWorkflows.map((wf) => wf.id)).toEqual([mocks.workflowId]);
  });

  it("unticking a shown step adds it to that workflow's hidden set and preserves other settings", () => {
    mocks.repositoryIds = ["repo-1"];
    const { result } = renderHook(() => useKanbanDisplaySettings());

    act(() => result.current.onToggleStepVisibility(mocks.workflowId, "step-a"));

    expect(mocks.commitSettings).toHaveBeenCalledWith({
      workspaceId: mocks.workspaceId,
      workflowFilterIds: [mocks.workflowId],
      repositoryIds: ["repo-1"],
      hiddenWorkflowStepIds: { [mocks.workflowId]: ["step-a"] },
      workflowIdsWithAutoHideEmptySteps: undefined,
      kanbanSort: mocks.kanbanSort,
      kanbanPriorityFilterTokens: mocks.kanbanPriorityFilterTokens,
    });
  });

  it("re-ticking a hidden step removes only that id, idempotently", () => {
    mocks.hiddenWorkflowStepIds = { [mocks.workflowId]: ["step-a", "step-b"] };
    const { result } = renderHook(() => useKanbanDisplaySettings());

    act(() => result.current.onToggleStepVisibility(mocks.workflowId, "step-a"));

    expect(mocks.commitSettings).toHaveBeenCalledWith(
      expect.objectContaining({
        hiddenWorkflowStepIds: { [mocks.workflowId]: ["step-b"] },
      }),
    );
  });

  it("scopes the toggle to the given workflow, leaving other workflows' hidden sets untouched", () => {
    mocks.hiddenWorkflowStepIds = { [mocks.workflowTwo]: ["step-z"] };
    const { result } = renderHook(() => useKanbanDisplaySettings());

    act(() => result.current.onToggleStepVisibility(mocks.workflowId, "step-a"));

    expect(mocks.commitSettings).toHaveBeenCalledWith(
      expect.objectContaining({
        hiddenWorkflowStepIds: { [mocks.workflowTwo]: ["step-z"], [mocks.workflowId]: ["step-a"] },
      }),
    );
  });
});

describe("useKanbanDisplaySettings — board sort and priority filter", () => {
  it("commits the selected board sort token, preserving other settings", () => {
    mocks.repositoryIds = ["repo-1"];
    const { result } = renderHook(() => useKanbanDisplaySettings());

    act(() => result.current.onBoardSortChange("priority_desc"));

    expect(mocks.commitSettings).toHaveBeenCalledWith(
      expect.objectContaining({
        repositoryIds: ["repo-1"],
        kanbanSort: "priority_desc",
      }),
    );
  });

  it("toggling a priority token adds it to an empty selection", () => {
    const { result } = renderHook(() => useKanbanDisplaySettings());

    act(() => result.current.onPriorityFilterChange("critical"));

    expect(mocks.commitSettings).toHaveBeenCalledWith(
      expect.objectContaining({ kanbanPriorityFilterTokens: ["critical"] }),
    );
  });

  it("toggling an already-selected priority token removes it", () => {
    mocks.kanbanPriorityFilterTokens = ["critical", "high"];
    const { result } = renderHook(() => useKanbanDisplaySettings());

    act(() => result.current.onPriorityFilterChange("critical"));

    expect(mocks.commitSettings).toHaveBeenCalledWith(
      expect.objectContaining({ kanbanPriorityFilterTokens: ["high"] }),
    );
  });

  it("exposes the current board sort and priority filter selection", () => {
    mocks.kanbanSort = "priority_desc";
    mocks.kanbanPriorityFilterTokens = ["low"];
    const { result } = renderHook(() => useKanbanDisplaySettings());

    expect(result.current.boardSort).toBe("priority_desc");
    expect(result.current.priorityFilterTokens).toEqual(["low"]);
  });
});

describe("useKanbanDisplaySettings: multi-select workflow and repository handlers", () => {
  it("two toggles in one tick both land because the set is read when each handler runs", () => {
    mocks.storedWorkflowFilterIds = [];
    mocks.commitSettings.mockImplementation((next: { workflowFilterIds: string[] }) => {
      mocks.storedWorkflowFilterIds = next.workflowFilterIds;
    });
    const { result } = renderHook(() => useKanbanDisplaySettings());

    act(() => {
      result.current.onWorkflowToggle(WORKFLOW_A);
      result.current.onWorkflowToggle(WORKFLOW_B);
    });

    expect(mocks.commitSettings).toHaveBeenLastCalledWith(
      expect.objectContaining({ workflowFilterIds: [WORKFLOW_A, WORKFLOW_B] }),
    );
  });

  it("the All row clears the selection and the board URL drops workflowId", () => {
    window.history.replaceState({}, "", "/?home=overview&workflowId=workflow-1");
    const { result } = renderHook(() => useKanbanDisplaySettings());

    act(() => result.current.onWorkflowClear());

    expect(mocks.commitSettings).toHaveBeenLastCalledWith(
      expect.objectContaining({ workflowFilterIds: [] }),
    );
    expect(mocks.setActiveWorkflow).toHaveBeenLastCalledWith(null);
    expect(window.location.search).toBe("?home=overview");
  });

  it("exactly one selected workflow is written to the board URL as an app-written entry", () => {
    mocks.storedWorkflowFilterIds = [];
    const { result } = renderHook(() => useKanbanDisplaySettings());

    act(() => result.current.onWorkflowToggle(mocks.workflowId));

    expect(window.location.search).toContain("workflowId=workflow-1");
    expect(window.history.state).toMatchObject({ workflowSelectionUrl: true });
    expect(mocks.setActiveWorkflow).toHaveBeenLastCalledWith(mocks.workflowId);
  });

  it("a toggle while a route override shows computes from the overridden selection and ends it", () => {
    window.history.replaceState({}, "", "/?workflowId=workflow-1");
    mocks.storedWorkflowFilterIds = [];
    const { result } = renderHook(() => useKanbanDisplaySettings());

    act(() => result.current.onWorkflowToggle(mocks.workflowTwo));

    expect(mocks.commitSettings).toHaveBeenLastCalledWith(
      expect.objectContaining({ workflowFilterIds: [mocks.workflowId, mocks.workflowTwo] }),
    );
    expect(window.location.search).not.toContain("workflowId");
  });

  it("repository toggles use the latest repository set and the All row clears it", () => {
    mocks.repositoryIds = ["repo-1"];
    const { result } = renderHook(() => useKanbanDisplaySettings());

    act(() => result.current.onRepositoryToggle("repo-2"));
    expect(mocks.commitSettings).toHaveBeenLastCalledWith(
      expect.objectContaining({ repositoryIds: ["repo-1", "repo-2"] }),
    );
    act(() => result.current.onRepositoryClear());
    expect(mocks.commitSettings).toHaveBeenLastCalledWith(
      expect.objectContaining({ repositoryIds: [] }),
    );
  });

  it("does not rewrite the URL away from the board route", () => {
    window.history.replaceState({}, "", "/tasks?workflow=workflow-1");
    const { result } = renderHook(() => useKanbanDisplaySettings());

    act(() => result.current.onWorkflowClear());

    expect(window.location.pathname + window.location.search).toBe("/tasks?workflow=workflow-1");
  });
});

describe("useKanbanDisplaySettings: route override and resolved selection", () => {
  it("two toggles in one tick under a route override end it and keep both choices", () => {
    window.history.replaceState({}, "", "/?workflowId=workflow-1");
    mocks.storedWorkflowFilterIds = [];
    mocks.commitSettings.mockImplementation((next: { workflowFilterIds: string[] }) => {
      mocks.storedWorkflowFilterIds = next.workflowFilterIds;
    });
    const { result } = renderHook(() => useKanbanDisplaySettings());

    act(() => {
      result.current.onWorkflowToggle(WORKFLOW_B);
      result.current.onWorkflowToggle("workflow-c");
    });

    expect(mocks.commitSettings).toHaveBeenLastCalledWith(
      expect.objectContaining({
        workflowFilterIds: [mocks.workflowId, WORKFLOW_B, "workflow-c"],
      }),
    );
  });

  it("the sole resolved workflow names the URL when other selected ids no longer exist", () => {
    mocks.hiddenLoaded = true;
    mocks.workflows = [
      { id: WORKFLOW_A, workspaceId: mocks.workspaceId },
      { id: WORKFLOW_B, workspaceId: mocks.workspaceId },
    ];
    mocks.storedWorkflowFilterIds = [WORKFLOW_A, "deleted-id"];
    mocks.commitSettings.mockImplementation((next: { workflowFilterIds: string[] }) => {
      mocks.storedWorkflowFilterIds = next.workflowFilterIds;
    });
    const { result } = renderHook(() => useKanbanDisplaySettings());

    act(() => result.current.onWorkflowToggle(WORKFLOW_B));
    act(() => result.current.onWorkflowToggle(WORKFLOW_B));

    expect(window.location.search).toContain("workflowId=workflow-a");
    mocks.workflows = [
      { id: mocks.workflowId, workspaceId: mocks.workspaceId },
      { id: mocks.workflowTwo, workspaceId: WORKSPACE_TWO },
    ];
  });

  it("a navigator choice keeps a repository toggle made in the same tick", () => {
    mocks.repositoryIds = [];
    mocks.commitSettings.mockImplementation((next: { repositoryIds: string[] }) => {
      mocks.repositoryIds = next.repositoryIds;
    });
    const { result } = renderHook(() => useKanbanDisplaySettings());

    act(() => {
      result.current.onRepositoryToggle("repo-1");
      result.current.onWorkflowChange(mocks.workflowId);
    });

    expect(mocks.commitSettings).toHaveBeenLastCalledWith(
      expect.objectContaining({ repositoryIds: ["repo-1"], workflowFilterIds: [mocks.workflowId] }),
    );
  });
});

describe("useKanbanDisplaySettings: board URL history and workspace scope", () => {
  afterEach(() => {
    vi.restoreAllMocks();
  });

  it("rewrites a /kanban route override when its workflow is deselected", () => {
    window.history.replaceState({}, "", "/kanban?workflowId=workflow-1");
    const { result } = renderHook(() => useKanbanDisplaySettings());

    act(() => result.current.onWorkflowToggle(mocks.workflowId));

    expect(window.location.pathname).toBe("/kanban");
    expect(window.location.search).toBe("");
  });

  it("writes a sole selection with replaceState and never adds a history entry", () => {
    mocks.storedWorkflowFilterIds = [];
    const pushState = vi.spyOn(window.history, "pushState");
    const replaceState = vi.spyOn(window.history, "replaceState");
    const { result } = renderHook(() => useKanbanDisplaySettings());

    act(() => result.current.onWorkflowToggle(mocks.workflowId));

    expect(replaceState).toHaveBeenCalled();
    expect(pushState).not.toHaveBeenCalled();
    expect(window.location.search).toContain("workflowId=workflow-1");
  });

  it("ignores a clear while nothing is selected", () => {
    mocks.storedWorkflowFilterIds = [];
    window.history.replaceState({}, "", "/kanban");
    const replaceState = vi.spyOn(window.history, "replaceState");
    const { result } = renderHook(() => useKanbanDisplaySettings());

    act(() => result.current.onWorkflowClear());

    expect(mocks.commitSettings).not.toHaveBeenCalled();
    expect(mocks.setActiveWorkflow).not.toHaveBeenCalled();
    expect(replaceState).not.toHaveBeenCalled();
  });

  it("commits to the active workspace and ignores a selection stored under another", () => {
    mocks.activeWorkspaceId = WORKSPACE_TWO;
    mocks.storedWorkflowFilterIds = [mocks.workflowId];
    const { result } = renderHook(() => useKanbanDisplaySettings());

    act(() => result.current.onWorkflowToggle(mocks.workflowTwo));

    expect(mocks.commitSettings).toHaveBeenLastCalledWith(
      expect.objectContaining({
        workspaceId: WORKSPACE_TWO,
        workflowFilterIds: [mocks.workflowTwo],
      }),
    );
    expect(window.location.search).toContain(`workspaceId=${WORKSPACE_TWO}`);
  });
});
