import { renderHook } from "@testing-library/react";
import { beforeEach, describe, expect, it, vi } from "vitest";

const mocks = vi.hoisted(() => ({
  authEnabled: false,
  canManageExecutorPolicy: false,
  coordinatorEnabled: false,
  officeEnabled: false,
  state: {
    auth: {
      mode: "disabled" as "disabled" | "enabled" | "setup",
      user: null as { role: string } | null,
    },
    workspaces: {
      items: [] as Array<{ id: string; name: string }>,
    },
    settingsAgents: {
      items: [] as Array<{
        name: string;
        profiles: Array<{ id: string; name: string; agentDisplayName?: string }>;
      }>,
    },
    executors: {
      items: [] as Array<{
        type: string;
        profiles?: Array<{ id: string; name: string }>;
      }>,
    },
  },
  plugins: [] as Array<{
    id: string;
    display_name: string;
    description: string;
    status: string;
    ui?: { keybindings?: Array<{ id: string; default: string; description: string }> };
  }>,
}));

vi.mock("@/hooks/domains/system/use-executor-policy", () => ({
  useExecutorAvailability: () => ({ effective: {}, can_manage: mocks.canManageExecutorPolicy }),
}));

vi.mock("@/components/state-provider", () => ({
  useAppStore: (selector: (state: typeof mocks.state) => unknown) => selector(mocks.state),
}));

vi.mock("@/hooks/domains/features/use-feature", () => ({
  useFeature: (name: string) => {
    if (name === "coordinator") return mocks.coordinatorEnabled;
    if (name === "office") return mocks.officeEnabled;
    return mocks.authEnabled;
  },
}));

vi.mock("@/hooks/domains/plugins/use-plugins", () => ({
  usePlugins: () => ({ items: mocks.plugins, loaded: true, loading: false, error: null }),
}));

import { useSettingsDiscovery } from "./use-settings-discovery";

describe("useSettingsDiscovery hook", () => {
  beforeEach(() => {
    mocks.authEnabled = false;
    mocks.canManageExecutorPolicy = false;
    mocks.coordinatorEnabled = false;
    mocks.officeEnabled = false;
    mocks.state.auth.mode = "disabled";
    mocks.state.auth.user = null;
    mocks.state.workspaces.items = [];
    mocks.state.settingsAgents.items = [];
    mocks.state.executors.items = [];
    mocks.plugins = [];
  });

  it("follows the auth feature and mode when exposing account settings", () => {
    const { result, rerender } = renderHook(() => useSettingsDiscovery());

    expect(result.current.some((entry) => entry.id === "account-security")).toBe(false);

    mocks.authEnabled = true;
    rerender();

    expect(result.current.some((entry) => entry.id === "account-security")).toBe(false);

    mocks.state.auth.mode = "enabled";
    rerender();

    expect(result.current.some((entry) => entry.id === "account-security")).toBe(true);
  });

  it("indexes executor policy only when the server allows editing", () => {
    const { result, rerender } = renderHook(() => useSettingsDiscovery());
    expect(result.current.find((entry) => entry.id === "executor-policy")).toBeUndefined();
    mocks.canManageExecutorPolicy = true;
    rerender();
    expect(result.current.find((entry) => entry.id === "executor-policy")?.href).toBe(
      "/settings/executors/executor-policy",
    );
  });

  it("exposes user administration only to admins", () => {
    mocks.authEnabled = true;
    mocks.state.auth.mode = "enabled";
    mocks.state.auth.user = { role: "member" };
    const { result, rerender } = renderHook(() => useSettingsDiscovery());

    expect(result.current.some((entry) => entry.id === "system-users")).toBe(false);

    mocks.state.auth.user = { role: "admin" };
    rerender();

    expect(result.current.some((entry) => entry.id === "system-users")).toBe(true);
  });

  it("propagates dynamic workspace, agent, and executor store updates", () => {
    const { result, rerender } = renderHook(() => useSettingsDiscovery());

    expect(result.current.some((entry) => entry.id.startsWith("workspace:"))).toBe(false);
    expect(result.current.some((entry) => entry.id.startsWith("agent-profile:"))).toBe(false);
    expect(result.current.some((entry) => entry.id.startsWith("executor-profile:"))).toBe(false);

    mocks.state.workspaces.items = [{ id: "workspace-1", name: "Product" }];
    mocks.state.settingsAgents.items = [
      {
        name: "codex",
        profiles: [{ id: "agent-1", name: "Careful", agentDisplayName: "Codex" }],
      },
    ];
    mocks.state.executors.items = [
      { type: "docker", profiles: [{ id: "executor-1", name: "Local Docker" }] },
    ];
    rerender();

    expect(result.current.find((entry) => entry.id === "workspace:workspace-1")?.label).toBe(
      "Product",
    );
    expect(result.current.find((entry) => entry.id === "agent-profile:agent-1")?.label).toBe(
      "Codex • Careful",
    );
    expect(result.current.find((entry) => entry.id === "executor-profile:executor-1")?.label).toBe(
      "Local Docker",
    );
  });

  it("adds the per-workspace Coordinators entry only when the coordinator flag is on (D1)", () => {
    mocks.state.workspaces.items = [{ id: "workspace-1", name: "Product" }];
    const { result, rerender } = renderHook(() => useSettingsDiscovery());

    expect(result.current.some((entry) => entry.id === "workspace:workspace-1:coordinators")).toBe(
      false,
    );

    mocks.coordinatorEnabled = true;
    rerender();

    expect(result.current.some((entry) => entry.id === "workspace:workspace-1:coordinators")).toBe(
      true,
    );
  });
});

describe("useSettingsDiscovery installed plugins", () => {
  beforeEach(() => {
    mocks.plugins = [];
  });

  it("finds plugins by name and description and exposes declared shortcuts", () => {
    mocks.plugins = [
      {
        id: "kandev-plugin-voice",
        display_name: "Voice Mode",
        description: "Dictate with your microphone or talk to agents with OpenAI Realtime.",
        status: "active",
        ui: {
          keybindings: [
            {
              id: "toggle-dictation",
              default: "mod+shift+m",
              description: "Start or stop dictation in the focused composer",
            },
          ],
        },
      },
    ];
    const { result } = renderHook(() => useSettingsDiscovery());

    const plugin = result.current.find((entry) => entry.id === "plugin:kandev-plugin-voice");
    expect(plugin?.label).toBe("Voice Mode");
    expect(plugin?.href).toBe("/settings/plugins/kandev-plugin-voice");
    expect(plugin?.aliases.join(" ")).toContain("microphone");

    const shortcut = result.current.find((entry) =>
      entry.id.endsWith(":shortcut:toggle-dictation"),
    );
    expect(shortcut?.label).toBe("Start or stop dictation in the focused composer");
    expect(shortcut?.href).toContain("#plugin-shortcut%3Akandev-plugin-voice%3Atoggle-dictation");
    expect(shortcut?.targetId).toBe("plugin-shortcut:kandev-plugin-voice:toggle-dictation");
  });

  it("keeps disabled plugin records discoverable and removes uninstalled ones", () => {
    mocks.plugins = [
      {
        id: "kandev-plugin-voice",
        display_name: "Voice Mode",
        description: "Dictation.",
        status: "disabled",
      },
    ];
    const { result, rerender } = renderHook(() => useSettingsDiscovery());
    expect(result.current.some((entry) => entry.id === "plugin:kandev-plugin-voice")).toBe(true);

    mocks.plugins = [];
    rerender();
    expect(result.current.some((entry) => entry.id === "plugin:kandev-plugin-voice")).toBe(false);
  });
});

// @covers AC-SYSTEM-PAGE-DATA-STORAGE-PAGES-002.7
it("updates retention discovery when Office availability changes", () => {
  mocks.officeEnabled = false;
  const { result, rerender } = renderHook(() => useSettingsDiscovery());
  const retention = () => result.current.find((entry) => entry.id === "system-retention");
  expect(retention()).toBeUndefined();
  mocks.officeEnabled = true;
  rerender();
  expect(retention()?.href).toBe(
    "/settings/system/storage?tab=office-retention#setting-system-retention",
  );
  mocks.officeEnabled = false;
  rerender();
  expect(retention()).toBeUndefined();
});
