import { describe, expect, it } from "vitest";
import { buildExtraPanelActions } from "./dockview-extra-panel-actions";
import { makeApi, makeStore } from "./dockview-panel-actions.test-utils";
import { KNOWN_PANEL_IDS, PANEL_REGISTRY } from "./layout-manager";
import { REUSABLE_PANEL_IDS } from "./layout-manager/constants";
import { RENDERABLE_COMPONENTS } from "./layout-manager/renderable-components";

const ENVIRONMENT = "environment";

describe("addEnvironmentPanel", () => {
  it("opens one reusable Environment panel", () => {
    const api = makeApi();
    const store = makeStore(api);
    const actions = buildExtraPanelActions(store.set, store.get);
    actions.addEnvironmentPanel();
    const count = api.panels.length;
    actions.addEnvironmentPanel();

    expect(api.getPanel(ENVIRONMENT)).toMatchObject({
      id: ENVIRONMENT,
      title: "Environment",
      api: { component: ENVIRONMENT },
    });
    expect(api.panels.length).toBe(count);
  });

  it("is a known, reusable, renderable panel so saved layouts keep it", () => {
    expect(KNOWN_PANEL_IDS.has(ENVIRONMENT)).toBe(true);
    expect(REUSABLE_PANEL_IDS).toContain(ENVIRONMENT);
    expect(RENDERABLE_COMPONENTS.has(ENVIRONMENT)).toBe(true);
    expect(PANEL_REGISTRY[ENVIRONMENT]).toMatchObject({ titleKey: "task:environmentPanel" });
  });
});
