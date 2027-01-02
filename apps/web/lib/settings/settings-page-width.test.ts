import { describe, expect, it } from "vitest";
import { settingsPageWidthClass } from "./settings-page-width";

describe("settings page width", () => {
  it("widens only Layouts and keeps standard routes on the shared column", () => {
    expect(settingsPageWidthClass("/settings/preferences/layouts")).toBe("max-w-7xl");
    expect(settingsPageWidthClass("/settings/layouts")).toBe("max-w-4xl");
    expect(settingsPageWidthClass("/settings/preferences/appearance")).toBe("max-w-4xl");
    expect(settingsPageWidthClass("/settings/workspaces/ws-1/repositories")).toBe("max-w-4xl");
    expect(settingsPageWidthClass("/settings/plugins/kandev-plugin-e2e")).toBe("max-w-4xl");
  });
});
