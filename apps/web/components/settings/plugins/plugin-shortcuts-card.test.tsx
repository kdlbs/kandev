import { cleanup, fireEvent, render, screen, waitFor, within } from "@testing-library/react";
import type { ReactNode } from "react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import type { PluginRecord } from "@/lib/types/plugins";
import { defaultSettingsState } from "@/lib/state/slices/settings/settings-slice";
import type { UserSettingsState } from "@/lib/state/slices/settings/types";
import { SETTINGS_TARGET_REQUEST_EVENT } from "@/lib/settings-discovery/target";
import { pluginShortcutTargetId } from "@/lib/settings-discovery/plugin-targets";
import { SettingsTargetProvider } from "../settings-target-provider";
import { SettingsSaveProvider } from "../settings-save-provider";
import { PluginShortcutsCard } from "./plugin-shortcuts-card";

const apiMocks = vi.hoisted(() => ({ updateUserSettings: vi.fn() }));
const storeMocks = vi.hoisted(() => ({
  state: {} as Record<string, unknown>,
  setUserSettings: vi.fn(),
}));

vi.mock("@/lib/api", () => ({
  updateUserSettings: (...args: unknown[]) => apiMocks.updateUserSettings(...args),
}));

vi.mock("@/components/state-provider", () => ({
  useAppStore: (selector: (state: Record<string, unknown>) => unknown) =>
    selector(storeMocks.state),
  useAppStoreApi: () => ({ getState: () => storeMocks.state }),
}));

vi.mock("@/hooks/use-nav-availability", () => ({
  useNavIntegrationPolicy: () => ({ hideDisabled: false, scopedWorkspaceId: null }),
}));

vi.mock("@kandev/ui/kbd", () => ({
  Kbd: ({ children }: { children: ReactNode }) => <kbd>{children}</kbd>,
}));

const BUNDLE = "ui/bundle.js";
const OPEN_PANEL_ID = "open-panel";
const OPEN_PANEL_LABEL = "Open panel";
const CARD_TEST_ID = "plugin-shortcuts-card";
const PLUGIN_ID = "session-cost";
const SHORTCUT_ID = `plugin:${PLUGIN_ID}:open-panel`;
const SAVE_CHANGES = "Save changes";

function plugin(overrides: Partial<PluginRecord> = {}): PluginRecord {
  return {
    id: PLUGIN_ID,
    api_version: 1,
    version: "1.0.0",
    display_name: "Session Cost",
    description: "",
    author: "",
    categories: [],
    capabilities: {},
    status: "disabled",
    install_path: "",
    installed_at: "",
    restart_count: 0,
    ui: {
      bundle: BUNDLE,
      keybindings: [{ id: OPEN_PANEL_ID, default: "mod+u", description: OPEN_PANEL_LABEL }],
    },
    ...overrides,
  };
}

function renderCard(selected: PluginRecord, plugins: PluginRecord[] = [selected]) {
  return render(
    <SettingsSaveProvider>
      <PluginShortcutsCard plugin={selected} plugins={plugins} />
    </SettingsSaveProvider>,
  );
}

function rerenderCard(
  rerender: ReturnType<typeof render>["rerender"],
  selected: PluginRecord,
  plugins: PluginRecord[] = [selected],
) {
  rerender(
    <SettingsSaveProvider>
      <PluginShortcutsCard plugin={selected} plugins={plugins} />
    </SettingsSaveProvider>,
  );
}

function updateStoreUserSettings(patch: Partial<UserSettingsState>) {
  const current = storeMocks.state.userSettings as UserSettingsState;
  storeMocks.state = {
    ...storeMocks.state,
    userSettings: { ...current, ...patch },
  };
}

function deferredResponse() {
  let resolve!: (value: {
    settings: {
      keyboard_shortcuts: Record<string, unknown>;
      revision: number;
    };
  }) => void;
  const promise = new Promise<{
    settings: {
      keyboard_shortcuts: Record<string, unknown>;
      revision: number;
    };
  }>((resolvePromise) => {
    resolve = resolvePromise;
  });

  return { promise, resolve };
}

beforeEach(() => {
  apiMocks.updateUserSettings.mockReset();
  apiMocks.updateUserSettings.mockImplementation(
    async ({ keyboard_shortcuts }: { keyboard_shortcuts: Record<string, unknown> }) => ({
      settings: { keyboard_shortcuts, revision: 2 },
    }),
  );
  storeMocks.setUserSettings.mockReset();
  storeMocks.state = {
    userSettings: {
      ...defaultSettingsState.userSettings,
      keyboardShortcuts: {
        [SHORTCUT_ID]: { key: "u", modifiers: { ctrlOrCmd: true } },
        "plugin:other:keep": { key: "x" },
      },
      loaded: true,
      revision: 1,
    },
    setUserSettings: storeMocks.setUserSettings,
  };
});

afterEach(() => {
  cleanup();
  vi.restoreAllMocks();
});

// @covers AC-PLUGINS-PLUGIN-SHORTCUT-SETTINGS-001.5
it("direct conflict labels name only accepted peers across the Mod bridge", () => {
  vi.spyOn(navigator, "platform", "get").mockReturnValue("MacIntel");
  const mod = plugin({
    ui: { keybindings: [{ id: OPEN_PANEL_ID, default: "mod+q", description: "Open" }] },
  });
  const ctrl = plugin({
    id: "ctrl",
    display_name: "Ctrl Plugin",
    ui: { keybindings: [{ id: "open", default: "ctrl+q", description: "Control" }] },
  });
  const meta = plugin({
    id: "meta",
    display_name: "Meta Plugin",
    ui: { keybindings: [{ id: "open", default: "cmd+q", description: "Command" }] },
  });
  updateStoreUserSettings({ keyboardShortcuts: {} });
  const view = renderCard(mod, [mod, ctrl, meta]);
  expect(
    screen.getByTitle("Same shortcut as: Ctrl Plugin: Control, Meta Plugin: Command"),
  ).toBeTruthy();

  rerenderCard(view.rerender, ctrl, [mod, ctrl, meta]);
  expect(screen.getByTitle("Same shortcut as: Session Cost: Open")).toBeTruthy();
  expect(screen.queryByTitle(/Same shortcut as:.*Meta Plugin/)).toBeNull();
});

describe("PluginShortcutsCard", () => {
  it("renders only the selected plugin and keeps other plugin names in conflict labels", () => {
    const other = plugin({
      id: "other-plugin",
      display_name: "Other Plugin",
      ui: {
        bundle: BUNDLE,
        keybindings: [{ id: OPEN_PANEL_ID, default: "mod+u", description: OPEN_PANEL_LABEL }],
      },
    });

    renderCard(plugin(), [plugin(), other]);

    expect(screen.getByTestId(CARD_TEST_ID)).toBeTruthy();
    expect(screen.getByTestId(`shortcut-recorder-${SHORTCUT_ID}`)).toBeTruthy();
    expect(screen.queryByTestId("shortcut-recorder-plugin:other-plugin:open-panel")).toBeNull();
    expect(screen.getByText(OPEN_PANEL_LABEL)).toBeTruthy();
    expect(screen.getByTitle("Same shortcut as: Other Plugin: Open panel")).toBeTruthy();
  });

  it("keeps no empty card for a plugin without parseable declarations", () => {
    renderCard(
      plugin({
        ui: {
          bundle: BUNDLE,
          keybindings: [{ id: "bad", default: "banana", description: "Bad" }],
        },
      }),
    );

    expect(screen.queryByTestId(CARD_TEST_ID)).toBeNull();
  });

  it("saves the complete override map through user settings only", async () => {
    renderCard(plugin());

    const recorder = screen.getByTestId(`shortcut-recorder-${SHORTCUT_ID}`);
    fireEvent.click(recorder);
    fireEvent.keyDown(window, { key: "t", ctrlKey: true });

    expect(apiMocks.updateUserSettings).not.toHaveBeenCalled();
    fireEvent.click(await screen.findByRole("button", { name: SAVE_CHANGES }));

    await waitFor(() => expect(apiMocks.updateUserSettings).toHaveBeenCalledOnce());
    expect(apiMocks.updateUserSettings).toHaveBeenCalledWith({
      keyboard_shortcuts: {
        [SHORTCUT_ID]: { key: "t", modifiers: { ctrlOrCmd: true } },
        "plugin:other:keep": { key: "x" },
      },
    });
    expect(storeMocks.setUserSettings).toHaveBeenCalledWith(
      expect.objectContaining({
        keyboardShortcuts: {
          [SHORTCUT_ID]: { key: "t", modifiers: { ctrlOrCmd: true } },
          "plugin:other:keep": { key: "x" },
        },
      }),
    );
  });
});

describe("PluginShortcutsCard hydration", () => {
  it("waits for hydration and rebases a pre-hydration edit onto the loaded map", async () => {
    updateStoreUserSettings({ keyboardShortcuts: {}, loaded: false, revision: null });
    const selected = plugin();
    const { rerender } = renderCard(selected);

    fireEvent.click(screen.getByTestId(`shortcut-recorder-${SHORTCUT_ID}`));
    fireEvent.keyDown(window, { key: "t", ctrlKey: true });

    expect(screen.queryByRole("button", { name: SAVE_CHANGES })).toBeNull();

    updateStoreUserSettings({
      keyboardShortcuts: {
        SEARCH: { key: "k", modifiers: { ctrlOrCmd: true } },
        "plugin:other:keep": { key: "y" },
      },
      loaded: true,
      revision: 4,
    });
    rerenderCard(rerender, selected);

    fireEvent.click(await screen.findByRole("button", { name: SAVE_CHANGES }));
    await waitFor(() => expect(apiMocks.updateUserSettings).toHaveBeenCalledOnce());
    expect(apiMocks.updateUserSettings).toHaveBeenCalledWith({
      keyboard_shortcuts: {
        SEARCH: { key: "k", modifiers: { ctrlOrCmd: true } },
        [SHORTCUT_ID]: { key: "t", modifiers: { ctrlOrCmd: true } },
        "plugin:other:keep": { key: "y" },
      },
    });
  });

  it("adopts a newer complete map before saving a later local edit", async () => {
    const selected = plugin();
    const { rerender } = renderCard(selected);

    updateStoreUserSettings({
      keyboardShortcuts: {
        [SHORTCUT_ID]: { key: "r", modifiers: { ctrlOrCmd: true } },
        "plugin:other:keep": { key: "y" },
        SEARCH: { key: "k", modifiers: { ctrlOrCmd: true } },
      },
      revision: 2,
    });
    rerenderCard(rerender, selected);

    fireEvent.click(screen.getByTestId(`shortcut-recorder-${SHORTCUT_ID}`));
    fireEvent.keyDown(window, { key: "t", ctrlKey: true });
    fireEvent.click(await screen.findByRole("button", { name: SAVE_CHANGES }));

    await waitFor(() => expect(apiMocks.updateUserSettings).toHaveBeenCalledOnce());
    expect(apiMocks.updateUserSettings).toHaveBeenCalledWith({
      keyboard_shortcuts: {
        [SHORTCUT_ID]: { key: "t", modifiers: { ctrlOrCmd: true } },
        "plugin:other:keep": { key: "y" },
        SEARCH: { key: "k", modifiers: { ctrlOrCmd: true } },
      },
    });
  });

  it("preserves a local reset while adopting a newer complete map", async () => {
    const selected = plugin();
    const { rerender } = renderCard(selected);

    fireEvent.click(screen.getByTestId(`shortcut-recorder-${SHORTCUT_ID}`));
    fireEvent.keyDown(window, { key: "t", ctrlKey: true });
    fireEvent.click(screen.getByRole("button", { name: "Reset to default" }));
    updateStoreUserSettings({
      keyboardShortcuts: {
        [SHORTCUT_ID]: { key: "r", modifiers: { ctrlOrCmd: true } },
        "plugin:other:keep": { key: "y" },
        SEARCH: { key: "k", modifiers: { ctrlOrCmd: true } },
      },
      revision: 2,
    });
    rerenderCard(rerender, selected);
    fireEvent.click(await screen.findByRole("button", { name: SAVE_CHANGES }));

    await waitFor(() => expect(apiMocks.updateUserSettings).toHaveBeenCalledOnce());
    expect(apiMocks.updateUserSettings).toHaveBeenCalledWith({
      keyboard_shortcuts: {
        "plugin:other:keep": { key: "y" },
        SEARCH: { key: "k", modifiers: { ctrlOrCmd: true } },
      },
    });
  });
});

describe("PluginShortcutsCard synchronization", () => {
  it("preserves a dirty shortcut while adopting unrelated newer entries", async () => {
    const selected = plugin();
    const { rerender } = renderCard(selected);

    fireEvent.click(screen.getByTestId(`shortcut-recorder-${SHORTCUT_ID}`));
    fireEvent.keyDown(window, { key: "t", ctrlKey: true });

    updateStoreUserSettings({
      keyboardShortcuts: {
        [SHORTCUT_ID]: { key: "r", modifiers: { ctrlOrCmd: true } },
        "plugin:other:keep": { key: "y" },
        SEARCH: { key: "k", modifiers: { ctrlOrCmd: true } },
      },
      revision: 2,
    });
    rerenderCard(rerender, selected);
    fireEvent.click(await screen.findByRole("button", { name: SAVE_CHANGES }));

    await waitFor(() => expect(apiMocks.updateUserSettings).toHaveBeenCalledOnce());
    expect(apiMocks.updateUserSettings).toHaveBeenCalledWith({
      keyboard_shortcuts: {
        [SHORTCUT_ID]: { key: "t", modifiers: { ctrlOrCmd: true } },
        "plugin:other:keep": { key: "y" },
        SEARCH: { key: "k", modifiers: { ctrlOrCmd: true } },
      },
    });
  });

  it("keeps edits made while a save is in flight dirty after the response", async () => {
    const deferred = deferredResponse();
    apiMocks.updateUserSettings.mockReturnValueOnce(deferred.promise);
    renderCard(plugin());

    const recorder = screen.getByTestId(`shortcut-recorder-${SHORTCUT_ID}`);
    fireEvent.click(recorder);
    fireEvent.keyDown(window, { key: "t", ctrlKey: true });
    fireEvent.click(await screen.findByRole("button", { name: SAVE_CHANGES }));
    await waitFor(() => expect(apiMocks.updateUserSettings).toHaveBeenCalledOnce());

    fireEvent.click(recorder);
    fireEvent.keyDown(window, { key: "v", ctrlKey: true });
    deferred.resolve({
      settings: {
        keyboard_shortcuts: {
          [SHORTCUT_ID]: { key: "t", modifiers: { ctrlOrCmd: true } },
          "plugin:other:keep": { key: "x" },
        },
        revision: 2,
      },
    });

    await waitFor(() => expect(recorder.textContent).toBe("Ctrl+V"));
    fireEvent.click(await screen.findByRole("button", { name: SAVE_CHANGES }));
    await waitFor(() => expect(apiMocks.updateUserSettings).toHaveBeenCalledTimes(2));
    expect(apiMocks.updateUserSettings).toHaveBeenLastCalledWith({
      keyboard_shortcuts: {
        [SHORTCUT_ID]: { key: "v", modifiers: { ctrlOrCmd: true } },
        "plugin:other:keep": { key: "x" },
      },
    });
  });

  it("does not let an older save response replace a newer store revision", async () => {
    const deferred = deferredResponse();
    apiMocks.updateUserSettings.mockReturnValueOnce(deferred.promise);
    const selected = plugin();
    const { rerender } = renderCard(selected);

    const recorder = screen.getByTestId(`shortcut-recorder-${SHORTCUT_ID}`);
    fireEvent.click(recorder);
    fireEvent.keyDown(window, { key: "t", ctrlKey: true });
    fireEvent.click(await screen.findByRole("button", { name: SAVE_CHANGES }));
    await waitFor(() => expect(apiMocks.updateUserSettings).toHaveBeenCalledOnce());

    updateStoreUserSettings({
      keyboardShortcuts: {
        [SHORTCUT_ID]: { key: "r", modifiers: { ctrlOrCmd: true } },
        "plugin:other:keep": { key: "y" },
      },
      revision: 3,
    });
    rerenderCard(rerender, selected);
    deferred.resolve({
      settings: {
        keyboard_shortcuts: {
          [SHORTCUT_ID]: { key: "t", modifiers: { ctrlOrCmd: true } },
          "plugin:other:keep": { key: "x" },
        },
        revision: 2,
      },
    });

    await waitFor(() => expect(recorder.textContent).toBe("Ctrl+R"));
    expect(storeMocks.setUserSettings).not.toHaveBeenCalled();
  });
});

describe("PluginShortcutsCard reset", () => {
  it("resets a customized selected-plugin shortcut in the local draft", async () => {
    renderCard(plugin());

    fireEvent.click(screen.getByTestId(`shortcut-recorder-${SHORTCUT_ID}`));
    fireEvent.keyDown(window, { key: "t", ctrlKey: true });
    fireEvent.click(screen.getByRole("button", { name: "Reset to default" }));

    expect(apiMocks.updateUserSettings).not.toHaveBeenCalled();
    fireEvent.click(await screen.findByRole("button", { name: SAVE_CHANGES }));
    await waitFor(() => expect(apiMocks.updateUserSettings).toHaveBeenCalledOnce());
    expect(apiMocks.updateUserSettings).toHaveBeenCalledWith({
      keyboard_shortcuts: { "plugin:other:keep": { key: "x" } },
    });
  });
});

it("names conflicts with host integration navigation without moving plugin actions", () => {
  updateStoreUserSettings({
    keyboardShortcuts: { "integration:github": { key: "u", modifiers: { ctrlOrCmd: true } } },
  });
  renderCard(plugin());
  expect(screen.getByTitle("Same shortcut as: Open GitHub")).toBeTruthy();
  expect(screen.queryByTestId("shortcut-recorder-integration:github")).toBeNull();
});

describe("PluginShortcutsCard inline placement", () => {
  const twoBindings = plugin({
    ui: {
      bundle: BUNDLE,
      keybindings: [
        { id: OPEN_PANEL_ID, default: "mod+u", description: OPEN_PANEL_LABEL },
        { id: "talk", default: "mod+j", description: "Talk" },
      ],
    },
  });

  function renderInline(...ids: string[]) {
    const targets = new Map(ids.map((id) => [id, document.createElement("div")]));
    for (const element of targets.values()) document.body.append(element);
    const view = render(
      <SettingsTargetProvider>
        <SettingsSaveProvider>
          <PluginShortcutsCard
            plugin={twoBindings}
            plugins={[twoBindings]}
            inlineTargets={targets}
          />
        </SettingsSaveProvider>
      </SettingsTargetProvider>,
    );
    return { targets, view };
  }

  afterEach(() => document.body.replaceChildren());

  it("moves a placed row out of the card without repeating its label", () => {
    const { targets } = renderInline(OPEN_PANEL_ID);
    const target = targets.get(OPEN_PANEL_ID)!;

    expect(within(target).getByRole("button", { name: OPEN_PANEL_LABEL })).toBeTruthy();
    expect(within(target).queryByText(OPEN_PANEL_LABEL)).toBeNull();
    const card = within(screen.getByTestId(CARD_TEST_ID));
    expect(card.queryByRole("button", { name: OPEN_PANEL_LABEL })).toBeNull();
    expect(card.getByText("Talk")).toBeTruthy();
  });

  it("saves inline edits through the shared contributor once the card is gone", async () => {
    const { targets } = renderInline(OPEN_PANEL_ID, "talk");
    expect(screen.queryByTestId(CARD_TEST_ID)).toBeNull();

    fireEvent.click(within(targets.get("talk")!).getByRole("button", { name: "Talk" }));
    fireEvent.keyDown(window, { key: "u", ctrlKey: true });
    expect(screen.getByTitle("Same shortcut as: Session Cost: Open panel")).toBeTruthy();

    fireEvent.click(await screen.findByRole("button", { name: SAVE_CHANGES }));
    await waitFor(() => expect(apiMocks.updateUserSettings).toHaveBeenCalledOnce());
    expect(apiMocks.updateUserSettings.mock.calls[0][0].keyboard_shortcuts).toMatchObject({
      "plugin:session-cost:talk": { key: "u", modifiers: { ctrlOrCmd: true } },
    });
  });

  it("reveals the inline row for a deep link", () => {
    const reveal = vi.fn();
    const target = document.createElement("div");
    document.body.append(target);
    render(
      <SettingsTargetProvider revealTarget={reveal}>
        <SettingsSaveProvider>
          <PluginShortcutsCard
            plugin={twoBindings}
            plugins={[twoBindings]}
            inlineTargets={new Map([["talk", target]])}
          />
        </SettingsSaveProvider>
      </SettingsTargetProvider>,
    );
    fireEvent(
      window,
      new CustomEvent(SETTINGS_TARGET_REQUEST_EVENT, {
        detail: { targetId: pluginShortcutTargetId(PLUGIN_ID, "talk") },
      }),
    );
    expect(target.contains(reveal.mock.lastCall![0])).toBe(true);
  });
});
