import { cleanup, render, screen } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";

vi.mock("@/hooks/use-responsive-breakpoint", () => ({
  useResponsiveBreakpoint: () => ({ isMobile: false, isTablet: false }),
}));
vi.mock("@/hooks/use-kanban-display-settings", () => ({
  useKanbanDisplaySettings: () => ({
    onToggleStepVisibility: vi.fn(),
    onToggleAutoHideEmpty: vi.fn(),
  }),
}));
vi.mock("@/hooks/domains/kanban/use-swimlane-collapse", () => ({
  useSwimlaneCollapse: () => ({ isCollapsed: () => false, toggleCollapse: vi.fn() }),
}));
vi.mock("@/lib/api", () => ({ reorderWorkflows: vi.fn() }));
vi.mock("@/lib/kanban/view-registry", () => ({
  getEffectiveView: () => ({
    id: "kanban",
    component: ({ workflowId }: { workflowId: string }) => (
      <div data-testid={`workflow-${workflowId}`} />
    ),
  }),
}));

import { StateProvider } from "@/components/state-provider";
import { defaultState } from "@/lib/state/default-state";
import { SwimlaneContainer } from "./swimlane-container";

const WORKSPACE_ID = "workspace-1";
const LOADED = "wf-loaded";
const PENDING = "wf-pending";

function renderBoard(workflowFilterIds: string[]) {
  return render(
    <StateProvider
      initialState={{
        workspaces: { ...defaultState.workspaces, activeId: WORKSPACE_ID },
        workflows: {
          activeId: null,
          items: [
            { id: LOADED, workspaceId: WORKSPACE_ID, name: "Loaded" },
            { id: PENDING, workspaceId: WORKSPACE_ID, name: "Pending" },
          ],
        },
        kanbanMulti: {
          isLoading: false,
          orderRevisionByStepId: {},
          pendingReorderBandKeys: {},
          withheldReorderByBandKey: {},
          snapshots: {
            [LOADED]: {
              workflowId: LOADED,
              workflowName: "Loaded",
              steps: [{ id: "s", title: "Todo", color: "bg-blue-500", position: 0 }],
              tasks: [],
            },
          },
        },
        repositories: { ...defaultState.repositories, itemsByWorkspaceId: {} },
        userSettings: {
          ...defaultState.userSettings,
          hiddenWorkflowStepIds: {},
          workflowIdsWithAutoHideEmptySteps: [],
        },
      }}
    >
      <SwimlaneContainer
        viewMode="kanban"
        workflowFilterIds={workflowFilterIds}
        onPreviewTask={vi.fn()}
        onOpenTask={vi.fn()}
        onEditTask={vi.fn()}
        onDeleteTask={vi.fn()}
        onWorkflowChange={vi.fn()}
      />
    </StateProvider>,
  );
}

afterEach(cleanup);

// @covers AC-UI-BOARD-MULTI-SELECT-FILTERS-003.7
describe("SwimlaneContainer loading lanes", () => {
  it("shows a skeleton body for an unloaded lane when two or more workflows are selected", () => {
    renderBoard([LOADED, PENDING]);
    expect(screen.getByTestId(`swimlane-loading-${PENDING}`)).toBeTruthy();
    expect(screen.queryByTestId(`swimlane-loading-${LOADED}`)).toBeNull();
    expect(screen.getByTestId(`workflow-lane-${PENDING}`)).toBeTruthy();
  });

  it("keeps today's plain placeholder for a single selected workflow", () => {
    renderBoard([PENDING]);
    expect(screen.queryByTestId(`swimlane-loading-${PENDING}`)).toBeNull();
  });
});
