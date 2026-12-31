import { beforeEach, describe, expect, it } from "vitest";
import { buildExtraPanelActions } from "./dockview-extra-panel-actions";
import { makeApi, makeStore } from "./dockview-panel-actions.test-utils";
import {
  CENTER_GROUP,
  KNOWN_PANEL_IDS,
  PANEL_REGISTRY,
  REUSABLE_PANEL_IDS,
  RIGHT_TOP_GROUP,
  STRUCTURAL_COMPONENTS,
} from "./layout-manager/constants";
import { RENDERABLE_COMPONENTS } from "./layout-manager/renderable-components";
import { filterEphemeral } from "./layout-manager/serializer";
import type { LayoutState } from "./layout-manager/types";
import {
  clearAgentsPanelAutoSession,
  getAgentsPanelAutoSession,
  markAgentsPanelClosedByUser,
  setAgentsPanelAutoSession,
  wasAgentsPanelClosedByUser,
} from "@/lib/agents-panel-storage";

const AGENTS = "subagents";
const SESSION_ID = "session-1";
const OTHER_SESSION = "session-2";

beforeEach(() => {
  window.sessionStorage.clear();
});

describe("addAgentsPanel", () => {
  it("opens the fixed Agents panel in the right top group with its session", () => {
    const api = makeApi({ extraGroupIds: [RIGHT_TOP_GROUP] });
    const store = makeStore(api);
    const actions = buildExtraPanelActions(store.set, store.get);

    actions.addAgentsPanel({ sessionId: SESSION_ID });

    expect(api.getPanel(AGENTS)).toMatchObject({
      id: AGENTS,
      title: "Agents",
      group: { id: RIGHT_TOP_GROUP },
      api: { component: AGENTS },
      params: { sessionId: SESSION_ID },
    });
  });

  it("focuses an existing panel and updates its session instead of duplicating it", () => {
    const api = makeApi({ extraGroupIds: [RIGHT_TOP_GROUP] });
    const store = makeStore(api);
    const actions = buildExtraPanelActions(store.set, store.get);

    actions.addAgentsPanel({ sessionId: SESSION_ID });
    const count = api.panels.length;
    actions.addAgentsPanel({ sessionId: OTHER_SESSION });

    const panel = api.getPanel(AGENTS) as unknown as { isActive: boolean };
    expect(api.panels).toHaveLength(count);
    expect(panel.isActive).toBe(true);
    expect(api.getPanel(AGENTS)?.params).toEqual({ sessionId: OTHER_SESSION });
  });

  it("can add the panel without activating it when quiet", () => {
    const api = makeApi({ extraGroupIds: [RIGHT_TOP_GROUP] });
    const store = makeStore(api);
    const actions = buildExtraPanelActions(store.set, store.get);

    actions.addAgentsPanel({ sessionId: SESSION_ID, quiet: true });

    const panel = api.getPanel(AGENTS) as unknown as { isActive: boolean } | undefined;
    expect(panel?.isActive).toBe(false);
  });

  it("does nothing without a dockview api or session", () => {
    const store = makeStore(null as never);
    const actions = buildExtraPanelActions(store.set, store.get);
    expect(() => actions.addAgentsPanel({ sessionId: SESSION_ID })).not.toThrow();

    const api = makeApi({ extraGroupIds: [RIGHT_TOP_GROUP] });
    const liveStore = makeStore(api);
    const liveActions = buildExtraPanelActions(liveStore.set, liveStore.get);
    liveActions.addAgentsPanel({});
    expect(api.getPanel(AGENTS)).toBeUndefined();
  });

  it("clears automatic presence and closure memory when manually opened", () => {
    const api = makeApi({ extraGroupIds: [RIGHT_TOP_GROUP] });
    const store = makeStore(api);
    const actions = buildExtraPanelActions(store.set, store.get);
    setAgentsPanelAutoSession(SESSION_ID);
    markAgentsPanelClosedByUser(SESSION_ID);

    actions.addAgentsPanel({ sessionId: SESSION_ID });

    expect(getAgentsPanelAutoSession()).toBeNull();
    expect(wasAgentsPanelClosedByUser(SESSION_ID)).toBe(false);
    clearAgentsPanelAutoSession();
  });
});

describe("Agents panel registration", () => {
  it("is known, fixed, structural, renderable, and not a reusable layout placement", () => {
    expect(KNOWN_PANEL_IDS.has(AGENTS)).toBe(true);
    expect(STRUCTURAL_COMPONENTS.has(AGENTS)).toBe(true);
    expect(RENDERABLE_COMPONENTS.has(AGENTS)).toBe(true);
    expect(REUSABLE_PANEL_IDS).not.toContain(AGENTS);
    expect(PANEL_REGISTRY[AGENTS]).toMatchObject({
      component: AGENTS,
      title: "Agents",
      titleKey: "common:agents",
    });
  });

  it("survives saved-layout ephemeral filtering", () => {
    const state = {
      rootOrientation: "HORIZONTAL",
      columns: [
        {
          id: "right",
          groups: [
            {
              id: RIGHT_TOP_GROUP,
              panels: [
                { id: AGENTS, component: AGENTS, title: "Agents" },
                {
                  id: "diff:one",
                  component: "diff-viewer",
                  title: "Diff",
                },
              ],
            },
          ],
        },
      ],
    } as unknown as LayoutState;

    const kept = filterEphemeral(state);
    expect(kept.columns[0]?.groups[0]?.panels.map((panel) => panel.id)).toEqual([AGENTS]);
  });
});

describe("Agents panel placement fallback", () => {
  it("uses a side panel beside the chat when the right top group is absent", () => {
    const api = makeApi({ extraGroupIds: [] });
    const store = makeStore(api);
    const actions = buildExtraPanelActions(store.set, store.get);

    actions.addAgentsPanel({ sessionId: SESSION_ID });

    const panel = api.getPanel(AGENTS);
    expect(panel).toMatchObject({
      id: AGENTS,
      api: { component: AGENTS },
      group: { id: CENTER_GROUP },
    });
  });
});
