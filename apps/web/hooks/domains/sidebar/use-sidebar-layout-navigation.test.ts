import { act, cleanup, renderHook } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { emitAutomationChanged } from "@/lib/automation-changed";

const mocks = vi.hoisted(() => {
  const workspaceId = "workspace-1";
  const coordinatorNodeId = "coordinators";
  const needsYouInboxNodeId = "needs-you-inbox";
  return {
    ids: { coordinatorNodeId, needsYouInboxNodeId },
    state: {
      workspaces: { activeId: workspaceId },
      userSettings: {
        sidebarLayoutsByWorkspace: {
          [workspaceId]: {
            version: 1,
            revision: 4,
            nodes: [
              { id: "home", kind: "builtin", visible: true, destination_id: "home" },
              { id: "inbox", kind: "builtin", visible: true, destination_id: "inbox" },
              {
                id: needsYouInboxNodeId,
                kind: "builtin",
                visible: false,
                destination_id: "needs_you_inbox",
              },
              {
                id: coordinatorNodeId,
                kind: "builtin",
                visible: true,
                destination_id: coordinatorNodeId,
              },
              { id: "canvases", kind: "builtin", visible: true, destination_id: "canvases" },
            ],
          },
        },
      },
    },
    flags: { coordinator: false, needsYouInbox: false, canvases: false } as Record<string, boolean>,
    officeMode: "kanban" as "office" | "kanban",
    chatCardPagesLoading: false,
  };
});

vi.mock("@/hooks/use-workspace-apps", () => ({ useKanbanOff: () => true }));
vi.mock("@/components/state-provider", () => ({
  useAppStore: (selector: (state: typeof mocks.state) => unknown) => selector(mocks.state),
}));
vi.mock("@/hooks/domains/features/use-feature", () => ({
  useFeature: (feature: string) => mocks.flags[feature] ?? false,
}));
vi.mock("@/hooks/use-in-office", () => ({
  useOfficeModeState: () => mocks.officeMode,
}));
const refreshes = vi.hoisted(() => ({
  catalog: vi.fn(),
  catalogAutomations: vi.fn(),
  activity: vi.fn(),
}));

vi.mock("@/hooks/domains/sidebar/use-sidebar-shortcut-catalog", () => ({
  useSidebarShortcutCatalog: () => ({
    catalog: [],
    chatCardPagesLoading: mocks.chatCardPagesLoading,
    automations: [],
    definitionsLoading: false,
    definitionsError: null,
    refresh: refreshes.catalog,
    refreshAutomations: refreshes.catalogAutomations,
  }),
}));
vi.mock("@/hooks/domains/sidebar/use-shortcut-activity", () => ({
  useShortcutActivity: () => ({
    getActivity: () => undefined,
    refresh: refreshes.activity,
    summaries: [],
    summariesLoading: false,
    summariesError: null,
  }),
}));
vi.mock("react-i18next", () => ({ useTranslation: () => ({ t: (key: string) => key }) }));

import { useSidebarLayoutNavigation } from "./use-sidebar-layout-navigation";
import { AUTOMATION_CHANGED_DEBOUNCE_MS } from "@/components/runs/use-automation-changed";

describe("useSidebarLayoutNavigation", () => {
  it.each([true, false])(
    "keeps a customized layout's action row visibility (%s) when Kanban is off",
    (visible) => {
      const nodes = mocks.state.userSettings.sidebarLayoutsByWorkspace["workspace-1"].nodes;
      nodes.push({ id: "new-task", kind: "builtin", visible, destination_id: "new_task" });
      try {
        const { result } = renderHook(() => useSidebarLayoutNavigation());
        expect(result.current.showWorkspaceUtilities).toBe(visible);
        expect(
          result.current.projection.nodes.some((node) => node.destinationId === "new_task"),
        ).toBe(false);
      } finally {
        nodes.pop();
      }
    },
  );

  beforeEach(() => {
    mocks.flags = { coordinator: false, needsYouInbox: false, canvases: false };
    mocks.officeMode = "kanban";
    mocks.chatCardPagesLoading = false;
  });
  afterEach(() => {
    cleanup();
    vi.useRealTimers();
  });

  it("keeps disabled choices in the saved layout but excludes them from active navigation", () => {
    const { result } = renderHook(() => useSidebarLayoutNavigation());

    expect(result.current.layout.nodes.map((node) => node.id)).toEqual([
      "home",
      "inbox",
      mocks.ids.needsYouInboxNodeId,
      mocks.ids.coordinatorNodeId,
      "canvases",
    ]);
    expect(result.current.projection.nodes.map((node) => node.id)).not.toContain(
      mocks.ids.coordinatorNodeId,
    );
    expect(result.current.projection.nodes.map((node) => node.id)).not.toContain(
      mocks.ids.needsYouInboxNodeId,
    );
    expect(result.current.projection.nodes.map((node) => node.id)).not.toContain("canvases");
  });

  it("restores Coordinator and Canvases choices when their features become eligible", () => {
    mocks.flags = { coordinator: true, needsYouInbox: false, canvases: true };

    const { result } = renderHook(() => useSidebarLayoutNavigation());

    expect(result.current.projection.nodes.map((node) => node.id)).toEqual([
      "home",
      mocks.ids.coordinatorNodeId,
      "canvases",
    ]);
  });

  it("keeps Coordinator eligible in Office while applying Office-specific Inbox eligibility", () => {
    mocks.officeMode = "office";
    mocks.flags = { coordinator: true, needsYouInbox: true, canvases: true };

    const { result } = renderHook(() => useSidebarLayoutNavigation());

    expect(result.current.projection.nodes.map((node) => node.id)).toEqual([
      "home",
      "inbox",
      mocks.ids.needsYouInboxNodeId,
      mocks.ids.coordinatorNodeId,
    ]);
  });

  it("exposes one automation refresh that reads definitions and summaries", () => {
    refreshes.catalog.mockReset();
    refreshes.activity.mockReset();
    const { result } = renderHook(() => useSidebarLayoutNavigation());

    result.current.refresh();

    expect(refreshes.catalog).toHaveBeenCalledOnce();
    expect(refreshes.activity).toHaveBeenCalledOnce();
    expect(result.current.automations).toEqual([]);
    expect(result.current.summaries).toEqual([]);
    expect(result.current.definitionsLoading).toBe(false);
    expect(result.current.summariesLoading).toBe(false);
  });

  // @covers AC-PLATFORM-IDLE-LIVE-UPDATES-003.1
  it("refreshes summaries once on a workspace change event and leaves definitions to the catalog", () => {
    vi.useFakeTimers();
    refreshes.catalog.mockReset();
    refreshes.catalogAutomations.mockReset();
    refreshes.activity.mockReset();
    renderHook(() => useSidebarLayoutNavigation());

    act(() => {
      emitAutomationChanged({ workspace_id: "workspace-1", automation_id: "a" });
      emitAutomationChanged({ workspace_id: "workspace-1", automation_id: "b" });
      emitAutomationChanged({ workspace_id: "workspace-2", automation_id: "a" });
      vi.advanceTimersByTime(AUTOMATION_CHANGED_DEBOUNCE_MS);
    });

    expect(refreshes.activity).toHaveBeenCalledOnce();
    expect(refreshes.catalogAutomations).not.toHaveBeenCalled();
    expect(refreshes.catalog).not.toHaveBeenCalled();
  });
});

describe("saved card page loading", () => {
  it("keeps a saved row visible until the current snapshot settles", () => {
    const pageId = "plugin:kandev-card-page:card-a";
    const nodes = mocks.state.userSettings.sidebarLayoutsByWorkspace["workspace-1"].nodes;
    nodes.push({ id: pageId, kind: "plugin", visible: true, destination_id: pageId });
    mocks.chatCardPagesLoading = true;
    try {
      const { result, rerender } = renderHook(() => useSidebarLayoutNavigation());
      expect(result.current.projection.nodes.find((node) => node.id === pageId)).toMatchObject({
        label: "common:loading",
        available: true,
      });
      mocks.chatCardPagesLoading = false;
      rerender();
      expect(result.current.projection.nodes.some((node) => node.id === pageId)).toBe(false);
    } finally {
      mocks.chatCardPagesLoading = false;
      nodes.pop();
    }
  });
});
