import { describe, expect, it } from "vitest";
import { resolveHomeHref, workspaceHomeHref } from "./workspace-home";
import { resolveWorkspaceApps } from "./workspace-apps";

// @covers AC-UI-WORKSPACE-APPS-001.1, AC-UI-WORKSPACE-APPS-001.2
describe("workspace app projection", () => {
  it.each([
    [null, true, undefined, true, true],
    ["office", true, undefined, false, false],
    ["office", false, undefined, true, true],
    [null, false, { enabled: { kanban: false, future: true }, home: "future" }, true, false],
    ["office", false, { enabled: { kanban: false } }, true, false],
  ] as const)(
    "resolves binding %s and Office availability %s",
    (binding, office, preferences, eligible, enabled) => {
      expect(
        resolveWorkspaceApps({ office_workflow_id: binding, app_preferences: preferences }, office),
      ).toEqual([expect.objectContaining({ id: "kanban", eligible, enabled })]);
    },
  );
});

it("keeps every Home intent scoped when a workspace turns Kanban off", () => {
  const workspace = { id: "ws/1&x", app_preferences: { enabled: { kanban: false } } };
  const expected = "/?workspaceId=ws%2F1%26x";
  expect(workspaceHomeHref(workspace, "threads")).toBe(expected);
  expect(resolveHomeHref({ workspaceId: workspace.id, kanbanOff: true, intent: "palette" })).toBe(
    expected,
  );
  expect(workspaceHomeHref(workspace, "last_task", "/t/allowed?sessionId=one")).toBe(
    "/t/allowed?sessionId=one",
  );
});
