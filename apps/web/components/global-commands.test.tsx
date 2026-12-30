import { act, cleanup, render } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import type { CommandItem } from "@/lib/commands/types";
import { activateLocale, DEFAULT_LOCALE } from "@/lib/i18n";
import { findFirstMatchingCommand } from "@/lib/commands/search";
import type { ThemeDescriptor } from "@/lib/theme/theme-types";
import { GlobalCommands } from "./global-commands";

const DEFAULT_WORKSPACE_ID = "workspace-1";

const mocks = vi.hoisted(() => {
  return {
    commands: [] as CommandItem[],
    workspaceId: "workspace-1" as string | null,
    destinations: [
      {
        id: "stats",
        label: "Stats",
        icon: () => null,
        section: "insights" as const,
        href: "/stats",
        palette: {
          id: "nav-stats",
          labelKey: "common:commandGoToStats",
          keywordsKey: "common:commandGoToStatsKeywords",
        },
      },
    ],
    push: vi.fn(),
    quickChat: vi.fn(),
    terminal: vi.fn(),
    quickChatLauncherCalls: [] as unknown[][],
    keyboardShortcutCalls: [] as unknown[][],
    setTheme: vi.fn(),
    selectTheme: vi.fn(async () => {}),
    themes: [] as ThemeDescriptor[],
    savedTheme: "system",
  };
});

vi.mock("@/components/state-provider", () => ({
  useAppStore: (selector: (state: unknown) => unknown) =>
    selector({
      userSettings: {
        keyboardShortcuts: { QUICK_TERMINAL: { key: "y", modifiers: { ctrlOrCmd: true } } },
      },
      workspaces: { activeId: mocks.workspaceId },
    }),
}));
vi.mock("@/components/theme/app-theme", () => ({
  useTheme: () => ({
    resolvedTheme: "dark",
    setTheme: mocks.setTheme,
    theme: mocks.savedTheme,
    savedTheme: mocks.savedTheme,
    selectTheme: mocks.selectTheme,
    themeInventory: { themes: mocks.themes },
  }),
}));
vi.mock("@/hooks/use-app-destinations", () => ({
  useStaticDestinations: () => mocks.destinations.map((destination) => ({ ...destination })),
}));
vi.mock("@/hooks/use-app-shortcuts", () => ({ useAppShortcuts: vi.fn() }));
vi.mock("@/hooks/use-keyboard-shortcut", () => ({
  useKeyboardShortcut: (...args: unknown[]) => mocks.keyboardShortcutCalls.push(args),
}));
vi.mock("@/hooks/use-plugin-shortcuts", () => ({ usePluginShortcuts: vi.fn() }));
vi.mock("@/hooks/use-integration-shortcuts", () => ({ useIntegrationShortcuts: vi.fn() }));
vi.mock("@/hooks/use-quick-chat-launcher", () => ({
  useQuickChatLauncher: (...args: unknown[]) => {
    mocks.quickChatLauncherCalls.push(args);
    return mocks.quickChat;
  },
}));
vi.mock("@/hooks/use-register-commands", () => ({
  useRegisterCommands: (commands: CommandItem[]) => {
    mocks.commands = commands;
  },
}));
vi.mock("@/hooks/use-quick-terminal-launcher", () => ({
  useQuickTerminalLauncher: () => mocks.terminal,
}));
vi.mock("@/lib/routing/client-router", () => ({
  useRouter: () => ({ push: mocks.push }),
}));
vi.mock("@/components/settings-discovery-commands", () => ({
  SettingsDiscoveryCommands: () => null,
}));

function navigationCommand(): CommandItem {
  const command = mocks.commands.find((item) => item.id === "nav-stats");
  if (!command) throw new Error("Missing Stats navigation command");
  return command;
}

beforeEach(async () => {
  mocks.commands = [];
  mocks.themes = [];
  mocks.savedTheme = "system";
  mocks.workspaceId = DEFAULT_WORKSPACE_ID;
  mocks.quickChatLauncherCalls = [];
  mocks.keyboardShortcutCalls = [];
  mocks.push.mockReset();
  await activateLocale(DEFAULT_LOCALE);
});

afterEach(async () => {
  cleanup();
  await activateLocale(DEFAULT_LOCALE);
});

describe("GlobalCommands navigation commands", () => {
  // @covers AC-TASKS-LIST-ARCHIVE-FILTERS-001.4
  it("disables archive navigation without a workspace and follows workspace changes", () => {
    mocks.workspaceId = null;
    const { rerender } = render(<GlobalCommands />);
    const disabled = mocks.commands.find((item) => item.id === "nav-archived-tasks");
    expect(disabled?.disabled).toBe(true);
    disabled?.action?.();
    expect(mocks.push).not.toHaveBeenCalled();
    mocks.workspaceId = "next-workspace";
    rerender(<GlobalCommands />);
    mocks.commands.find((item) => item.id === "nav-archived-tasks")?.action?.();
    expect(mocks.push).toHaveBeenCalledWith(
      "/tasks?workspace=next-workspace&archive=archived&workflow=all&repository=all",
    );
  });
  // @covers AC-TASKS-LIST-ARCHIVE-FILTERS-001.1 AC-TASKS-LIST-ARCHIVE-FILTERS-001.2
  it("opens the current workspace archive without inheriting list filters", () => {
    render(<GlobalCommands />);
    const command = mocks.commands.find((item) => item.id === "nav-archived-tasks");
    expect(command).toBeDefined();
    command?.action?.();
    expect(mocks.push).toHaveBeenCalledWith(
      "/tasks?workspace=workspace-1&archive=archived&workflow=all&repository=all",
    );
  });

  it("maps destinations to commands and navigation actions", () => {
    render(<GlobalCommands />);

    const command = navigationCommand();
    expect(command).toMatchObject({
      id: "nav-stats",
      label: "Stats",
      group: "Navigation",
      keywords: ["stats", "statistics", "analytics", "metrics"],
    });

    command.action?.();
    expect(mocks.push).toHaveBeenCalledWith("/stats");
  });

  it("does not request silent focus for global quick chat commands", () => {
    render(<GlobalCommands />);

    expect(mocks.quickChatLauncherCalls).toEqual([
      [DEFAULT_WORKSPACE_ID, "chat", { silentFocusReturn: false, toggleWhenOpen: true }],
      [DEFAULT_WORKSPACE_ID, "config", { silentFocusReturn: false }],
    ]);
  });

  it("@covers AC-UI-QUICK-TERMINAL-001.10 captures the toggle before xterm can consume it", () => {
    render(<GlobalCommands />);

    expect(mocks.keyboardShortcutCalls[0]?.[2]).toEqual({
      capture: true,
      stopPropagation: true,
    });
  });

  // @covers AC-UI-QUICK-TERMINAL-004.2
  it("captures the saved terminal chord", () => {
    render(<GlobalCommands />);
    const [shortcut, launch, options] = mocks.keyboardShortcutCalls[1]!;
    expect(shortcut).toEqual({ key: "y", modifiers: { ctrlOrCmd: true } });
    expect(options).toMatchObject({ capture: true, stopPropagation: true, enabled: true });
    const press = launch as (event: KeyboardEvent) => void;
    press(new KeyboardEvent("keydown", { repeat: true }));
    expect(mocks.terminal).not.toHaveBeenCalled();
    press(new KeyboardEvent("keydown"));
    expect(mocks.terminal).toHaveBeenCalledTimes(1);
  });

  // Drives a real locale switch rather than a stubbed `t`. The point of the
  // test is that the memo key tracks translated values, and only the real
  // catalog can show that end to end — a hand-written translation table proves
  // the memo reacts to the table, not to a locale change.
  it("keeps command identity until a translated command value changes", async () => {
    const { rerender } = render(<GlobalCommands />);
    const first = navigationCommand();

    rerender(<GlobalCommands />);
    expect(navigationCommand()).toBe(first);

    await act(async () => {
      await activateLocale("pt-pt");
    });
    rerender(<GlobalCommands />);

    const translated = navigationCommand();
    expect(translated).not.toBe(first);
    expect(translated.group).toBe("Navegação");
    expect(translated.keywords).toEqual(["estatísticas", "análises", "métricas"]);
  });
});

// @covers AC-UI-APP-THEMES-003.1 AC-UI-APP-THEMES-003.3
it("lists searchable theme variants and marks only the saved reference", async () => {
  const variant = {
    package_name: "Aurora",
    key: "night",
    label: "Night",
    base: "dark" as const,
    version: "1",
    digest: "abc",
  };
  mocks.themes = ["first", "second"].map((package_id) => ({ ...variant, package_id }));
  const { rerender } = render(<GlobalCommands />);
  const choices = () =>
    mocks.commands.find((cmd) => cmd.id === "pref-change-theme")?.children ?? [];
  expect(choices().map((item) => item.label)).toEqual([
    "System",
    "Light",
    "Dark",
    "Night",
    "Night",
  ]);
  expect(
    choices()
      .filter((item) => item.checked)
      .map((item) => item.label),
  ).toEqual(["System"]);
  const second = findFirstMatchingCommand(choices(), "second");
  expect(second?.context).toContain("second");
  expect(findFirstMatchingCommand(choices(), "Aurora")?.label).toBe("Night");
  second?.action?.();
  expect(mocks.selectTheme).toHaveBeenCalledWith("theme:second/night");
  mocks.savedTheme = "theme:second/night";
  mocks.themes = mocks.themes.slice(0, 1);
  rerender(<GlobalCommands />);
  expect(choices()).toHaveLength(4);
  expect(choices().some((item) => item.checked)).toBe(false);
  expect(mocks.commands.find((cmd) => cmd.id === "pref-theme")?.label).toBe("Switch to Light Mode");
  await act(async () => {
    await activateLocale("pt-pt");
  });
  expect(choices()[0].label).toBe("Sistema");
});
