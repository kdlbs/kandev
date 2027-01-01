import { cleanup, render, screen } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import type { ReactNode } from "react";
import { PluginsSettings } from "./plugins-settings";

const mocks = vi.hoisted(() => ({
  workbench: false,
  uiItems: [] as Array<{ ID: string }>,
  actions: {
    marketplaceInstall: vi.fn(),
    installOpen: false,
    installBusy: false,
    installError: null,
    setInstallOpen: vi.fn(),
    submitInstallUrl: vi.fn(),
    submitInstallFile: vi.fn(),
    syncErrors: [] as Array<{ path: string; reason: string }>,
    syncBusy: false,
    handleSync: vi.fn(),
    themeRevision: 0,
    themeBusy: false,
    themeErrors: [] as string[],
    changeTheme: vi.fn(),
    busyId: null,
    autoUpdateBusyId: null,
    uninstallBusy: false,
    handleEnable: vi.fn(),
    handleDisable: vi.fn(),
    confirmUninstall: vi.fn(),
    handleSetAutoUpdate: vi.fn(),
  },
  updates: {
    latestById: new Map(),
    updates: new Map(),
    checked: true,
    sourcesDegraded: false,
    checking: false,
    lastCheckedAt: null,
    error: null,
    reload: vi.fn(),
    markUpdated: vi.fn(),
    checkForUpdates: vi.fn(),
  },
}));

vi.mock("@/hooks/domains/features/use-feature", () => ({
  useFeature: (name: string) => name === "workbench" && mocks.workbench,
}));
vi.mock("@/hooks/domains/auth/use-is-admin", () => ({ useIsAdmin: () => true }));
vi.mock("@/hooks/use-responsive-breakpoint", () => ({
  useResponsiveBreakpoint: () => ({ isFinePointer: true }),
}));
vi.mock("@/hooks/domains/plugins/use-plugins", () => ({
  usePlugins: () => ({ items: [], loaded: true, loading: false, error: null, reload: vi.fn() }),
}));
vi.mock("@/hooks/domains/plugins/use-plugin-setup-status", () => ({
  usePluginSetupStatus: () => new Set(),
}));
vi.mock("@/hooks/domains/plugins/use-plugin-updates", () => ({
  usePluginUpdates: () => mocks.updates,
}));
vi.mock("@/hooks/domains/plugins/use-auto-update-settings", () => ({
  useAutoUpdateSettings: () => ({ autoUpdateDefault: false, loaded: true, setDefault: vi.fn() }),
}));
vi.mock("@/components/settings/plugins/use-plugin-actions", () => ({
  usePluginActions: () => mocks.actions,
}));
vi.mock("@/components/settings/plugins/use-plugin-update-action", () => ({
  usePluginUpdateAction: () => ({
    updatingIds: new Set(),
    errorsById: new Map(),
    runUpdate: vi.fn(),
  }),
}));
vi.mock("@/lib/plugins/ui-only", () => ({
  useUIInventory: () => ({ items: mocks.uiItems, blocked: false }),
}));
vi.mock("@/lib/routing/client-router", () => ({ useSearchParams: () => new URLSearchParams() }));
vi.mock("@/components/settings/settings-page-template", () => ({
  SettingsPageTemplate: ({ children }: { children: ReactNode }) => <div>{children}</div>,
}));
vi.mock("@kandev/ui/tabs", () => ({
  Tabs: ({ children }: { children: ReactNode }) => <div>{children}</div>,
  TabsList: ({ children }: { children: ReactNode }) => <div>{children}</div>,
  TabsTrigger: ({ children }: { children: ReactNode }) => <button>{children}</button>,
  TabsContent: ({ value, children }: { value: string; children: ReactNode }) =>
    value === "installed" ? <div>{children}</div> : null,
}));
vi.mock("./ui-only-row", () => ({
  UIOnlyRow: ({ item }: { item: { ID: string } }) => <div data-testid={`ui-only-${item.ID}`} />,
}));
vi.mock("./plugin-row", () => ({ PluginRow: () => null }));
vi.mock("./plugin-update-status", () => ({ PluginUpdateStatus: () => null }));
vi.mock("./install-plugin-dialog", () => ({ InstallPluginDialog: () => null }));
vi.mock("./theme-marketplace", () => ({ ThemeMarketplace: () => null }));
vi.mock("./canvas-marketplace", () => ({ CanvasMarketplace: () => null }));
vi.mock("./marketplace-browser", () => ({ MarketplaceBrowser: () => null }));

afterEach(() => {
  cleanup();
  mocks.workbench = false;
  mocks.uiItems = [];
});

describe("PluginsSettings UI-only rows", () => {
  it("hides installed UI-only plugins while workbench is off", () => {
    mocks.uiItems = [{ ID: "ui-only" }];
    render(<PluginsSettings />);

    expect(screen.queryByTestId("ui-only-ui-only")).toBeNull();
  });

  it("shows installed UI-only plugins while workbench is on", () => {
    mocks.workbench = true;
    mocks.uiItems = [{ ID: "ui-only" }];
    render(<PluginsSettings />);

    expect(screen.getByTestId("ui-only-ui-only")).toBeTruthy();
  });
});
