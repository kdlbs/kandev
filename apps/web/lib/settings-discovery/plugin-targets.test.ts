import { describe, expect, it } from "vitest";
import type { PluginRecord } from "@/lib/types/plugins";
import {
  declaredPluginShortcutHref,
  pluginShortcutHref,
  pluginShortcutTargetId,
} from "./plugin-targets";

const PLUGIN_ID = "kandev-plugin-voice";
const BINDING_ID = "toggle-dictation";

function plugin(overrides: Partial<PluginRecord> = {}): PluginRecord {
  return {
    id: PLUGIN_ID,
    api_version: 1,
    version: "0.3.0",
    display_name: "Voice Mode",
    description: "",
    author: "kandev",
    categories: [],
    capabilities: {},
    status: "active",
    install_path: "/tmp/voice",
    signed: true,
    installed_at: "2026-12-04T00:00:00Z",
    restart_count: 0,
    ...overrides,
  };
}

describe("plugin shortcut settings targets", () => {
  it("builds the same fragment for search, rows, and the plugin link", () => {
    const targetId = pluginShortcutTargetId(PLUGIN_ID, BINDING_ID);
    expect(targetId).toBe(`plugin-shortcut:${PLUGIN_ID}:${BINDING_ID}`);
    expect(pluginShortcutHref(PLUGIN_ID, BINDING_ID)).toBe(
      `/settings/plugins/${PLUGIN_ID}#plugin-shortcut%3Akandev-plugin-voice%3Atoggle-dictation`,
    );
  });

  it("returns a link only for a declared binding", () => {
    const record = plugin({
      ui: {
        keybindings: [{ id: BINDING_ID, default: "mod+shift+m", description: "Dictate" }],
      },
    });

    expect(declaredPluginShortcutHref(record, BINDING_ID)).toContain(BINDING_ID);
    expect(declaredPluginShortcutHref(record, "undeclared")).toBeNull();
  });
});
