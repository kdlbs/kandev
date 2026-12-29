import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import type { DockviewApi } from "dockview-react";
import { setEnvLayout } from "@/lib/local-storage";
import { setEnvHiddenSessions } from "@/lib/env-hidden-sessions";
import {
  CENTER_GROUP,
  RIGHT_BOTTOM_GROUP,
  RIGHT_TOP_GROUP,
  applyLayout,
  clearAllPinnedTargets,
  toSerializedDockview,
  type LayoutPanel,
  type LayoutState,
} from "./layout-manager";
import { disposeDockview, mountDockview } from "./layout-manager/dockview-test-host.test-helpers";
import { useDockviewStore } from "./dockview-store";
import type { SessionListRestoreState } from "./dockview-env-switch";

vi.mock("@/lib/layout/panel-portal-manager", () => ({
  panelPortalManager: { releaseByEnv: vi.fn(), reconcile: vi.fn() },
}));

const WIDTH = 1200;
const HEIGHT = 700;
const SPLIT_GROUP = "group-split";
const PLAN: LayoutPanel = { id: "plan", component: "plan", title: "Plan" };

function agent(sessionId: string): LayoutPanel {
  return {
    id: `session:${sessionId}`,
    component: "chat",
    tabComponent: "sessionTab",
    title: sessionId,
    params: { sessionId },
  };
}

/** A task workbench whose centre column holds `groups`, each a list of tabs. */
function workbench(groups: LayoutPanel[][], activePanel?: string): LayoutState {
  return {
    columns: [
      {
        id: "center",
        width: 840,
        groups: groups.map((panels, index) => ({
          id: index === 0 ? CENTER_GROUP : SPLIT_GROUP,
          panels,
          activePanel: index === 0 && activePanel ? activePanel : panels[0].id,
        })),
      },
      {
        id: "right",
        pinned: true,
        width: 360,
        groups: [
          {
            id: RIGHT_TOP_GROUP,
            panels: [{ id: "files", component: "files", title: "Files" }],
            activePanel: "files",
          },
          {
            id: RIGHT_BOTTOM_GROUP,
            panels: [{ id: "changes", component: "changes", title: "Changes" }],
            activePanel: "changes",
          },
        ],
      },
    ],
  };
}

let api: DockviewApi;

type ReturnOptions = {
  saved: LayoutState;
  outgoing: string[];
  active: string;
  sessionIds?: string[];
  listState?: SessionListRestoreState;
};

/** Leave a task showing `outgoing` tabs and return to one saved as `saved`. */
function returnToTask({ saved, outgoing, active, sessionIds, listState }: ReturnOptions): void {
  api = mountDockview(WIDTH, HEIGHT);
  applyLayout(api, workbench([outgoing.map(agent)]), new Map(), WIDTH, HEIGHT);
  setEnvLayout("env-b", toSerializedDockview(saved, WIDTH, HEIGHT, new Map()) as unknown as object);
  useDockviewStore.setState({
    api,
    currentLayoutEnvId: "env-a",
    userDefaultLayout: null,
    pinnedWidths: new Map(),
    isRestoringLayout: false,
    preMaximizeLayout: null,
    hiddenRightPane: null,
  });
  // The task's session list deliberately disagrees with the saved tab order.
  useDockviewStore
    .getState()
    .switchEnvLayout("env-a", "env-b", active, sessionIds ?? ["b2", "b3", "b1"], {
      sessionListRestoreState: listState,
    });
}

function centerTabs(): string[][] {
  return api.groups
    .filter((group) => group.id !== RIGHT_TOP_GROUP && group.id !== RIGHT_BOTTOM_GROUP)
    .map((group) => group.panels.map((panel) => panel.id.replace("session:", "")));
}

beforeEach(() => {
  localStorage.clear();
  sessionStorage.clear();
  clearAllPinnedTargets();
});

afterEach(() => {
  if (api) disposeDockview(api);
  document.body.innerHTML = "";
});

/** @covers AC-UI-TASK-AGENT-TAB-RECONCILIATION-003.2 */
describe("Agent tab order when returning to a task", () => {
  const outgoingCases = [["a1"], ["a1", "a2", "a3"]];
  const cases = outgoingCases.flatMap((outgoing) =>
    ["b1", "b2", "b3"].map((active) => ({ outgoing, active, count: outgoing.length })),
  );

  it.each(cases)(
    "keeps the saved order with $active active after a task with $count Agent tabs",
    ({ outgoing, active }) => {
      const saved = workbench([["b3", "b1", "b2"].map(agent)], "session:b1");
      returnToTask({ saved, outgoing, active });

      expect(centerTabs()).toEqual([["b3", "b1", "b2"]]);
      expect(api.getPanel(`session:${active}`)?.group.activePanel?.id).toBe(`session:${active}`);
    },
  );

  it("keeps Agent tabs in their saved splits", () => {
    const saved = workbench([[agent("b3")], ["b1", "b2"].map(agent)]);
    returnToTask({ saved, outgoing: ["a1"], active: "b1" });

    expect(centerTabs()).toEqual([["b3"], ["b1", "b2"]]);
  });
});

/** @covers AC-UI-TASK-AGENT-TAB-RECONCILIATION-003.2, AC-UI-TASK-AGENT-TAB-RECONCILIATION-003.4 */
describe("Agent tab membership when returning to a task", () => {
  it.each([
    ["an existing session", "b1"],
    ["the new session", "b4"],
  ])("appends a new session and drops removed ones with %s active", (_case, active) => {
    setEnvHiddenSessions("env-b", ["b2"]);
    const saved = workbench([["b3", "gone", "b2", "b1"].map(agent)]);
    returnToTask({
      saved,
      outgoing: ["a1"],
      active,
      sessionIds: ["b4", "b2", "b3", "b1"],
    });

    expect(centerTabs()).toEqual([["b3", "b1", "b4"]]);
  });

  it("keeps saved tabs while the session list is not loaded", () => {
    const saved = workbench([["b3", "a1", "b1"].map(agent)]);
    returnToTask({
      saved,
      outgoing: ["a2"],
      active: "b1",
      sessionIds: [],
      listState: { loaded: false, knownForeignSessionIds: new Set(["a1", "a2"]) },
    });

    expect(centerTabs()).toEqual([["b3", "b1"]]);
  });

  it("leaves a selected non-Agent panel selected", () => {
    const saved = workbench([[agent("b3"), agent("b1"), PLAN]], PLAN.id);
    returnToTask({ saved, outgoing: ["a1"], active: "b1", sessionIds: ["b1", "b3"] });

    expect(centerTabs()).toEqual([["b3", "b1", "plan"]]);
    expect(api.getPanel(PLAN.id)?.group.activePanel?.id).toBe(PLAN.id);
  });
});
