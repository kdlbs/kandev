import { describe, expect, it } from "vitest";
import { buildExtraPanelActions } from "./dockview-extra-panel-actions";
import { makeApi, makeStore } from "./dockview-panel-actions.test-utils";
import { CENTER_GROUP, STRUCTURAL_COMPONENTS } from "./layout-manager/constants";
import { RENDERABLE_COMPONENTS } from "./layout-manager/renderable-components";
import { filterEphemeral } from "./layout-manager/serializer";
import type { LayoutState } from "./layout-manager/types";

const SESSION_ID = "session-1";
const CALL_ID = "call-1";
const TITLE = "Review auth changes";

describe("addSubagentPanel", () => {
  it("adds a subagent tab in the center group with its call identity", () => {
    const api = makeApi();
    const store = makeStore(api);
    const actions = buildExtraPanelActions(store.set, store.get);

    actions.addSubagentPanel({ sessionId: SESSION_ID, callId: CALL_ID, title: TITLE });

    expect(api.getPanel(`subagent:${SESSION_ID}:${CALL_ID}`)).toMatchObject({
      id: `subagent:${SESSION_ID}:${CALL_ID}`,
      title: TITLE,
      group: { id: CENTER_GROUP },
      api: { component: "subagent" },
      params: { sessionId: SESSION_ID, callId: CALL_ID, title: TITLE },
    });
  });

  it("focuses an existing subagent tab instead of adding a duplicate", () => {
    const api = makeApi();
    const store = makeStore(api);
    const actions = buildExtraPanelActions(store.set, store.get);

    actions.addSubagentPanel({ sessionId: SESSION_ID, callId: CALL_ID, title: TITLE });
    const count = api.panels.length;
    actions.addSubagentPanel({ sessionId: SESSION_ID, callId: CALL_ID, title: TITLE });

    const panel = api.getPanel(`subagent:${SESSION_ID}:${CALL_ID}`) as unknown as {
      isActive: boolean;
    };
    expect(api.panels).toHaveLength(count);
    expect(panel?.isActive).toBe(true);
  });

  it("is renderable and survives saved-layout ephemeral filtering", () => {
    expect(RENDERABLE_COMPONENTS.has("subagent")).toBe(true);
    expect(STRUCTURAL_COMPONENTS.has("subagent")).toBe(true);
    const state = {
      rootOrientation: "HORIZONTAL",
      columns: [
        {
          id: "center",
          groups: [
            {
              id: CENTER_GROUP,
              panels: [
                {
                  id: `subagent:${SESSION_ID}:${CALL_ID}`,
                  component: "subagent",
                  title: TITLE,
                  params: { sessionId: SESSION_ID, callId: CALL_ID, title: TITLE },
                },
              ],
            },
          ],
        },
      ],
    } as unknown as LayoutState;

    const kept = filterEphemeral(state);
    expect(kept.columns[0]?.groups[0]?.panels[0]?.id).toBe(`subagent:${SESSION_ID}:${CALL_ID}`);
  });
});
