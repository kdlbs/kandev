import { describe, expect, it } from "vitest";
import { isBuiltinMCPManifest, validBuiltinServer } from "./builtin-mcp-validation";

const taskManifest = {
  version: 1,
  catalog_version: 1,
  workspace_id: "workspace",
  task_id: "task",
  surface: "kanban-task",
  workspace_revision: 0,
  task_revision: 0,
  packages: ["core", "subscriptions"],
  origins: { core: "required", subscriptions: "workspace" },
};

describe("subscriptions built-in package validation", () => {
  it("accepts the task package and its canonical server identity", () => {
    expect(isBuiltinMCPManifest(taskManifest)).toBe(true);
    expect(
      validBuiltinServer({
        source: "kandev",
        name: "kandev-subscriptions",
        builtin_package: "subscriptions",
      }),
    ).toBe(true);
  });

  it("accepts the package on automation and rejects excluded surfaces", () => {
    expect(
      isBuiltinMCPManifest({
        ...taskManifest,
        version: 2,
        surface: "automation",
        automation_id: "automation",
        automation_revision: 1,
        origins: { core: "required", subscriptions: "automation" },
      }),
    ).toBe(true);
    expect(
      isBuiltinMCPManifest({
        ...taskManifest,
        surface: "office-task",
        origins: { core: "required", subscriptions: "workspace" },
      }),
    ).toBe(false);
    expect(
      isBuiltinMCPManifest({
        ...taskManifest,
        surface: "configuration",
        origins: { core: "required", subscriptions: "required" },
      }),
    ).toBe(false);
  });
});
