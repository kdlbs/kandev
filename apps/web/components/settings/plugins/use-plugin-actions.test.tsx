import { renderHook, act, waitFor } from "@testing-library/react";
import { describe, it, expect, vi, beforeEach } from "vitest";
import type { ReactNode } from "react";
import { StateProvider, useAppStore } from "@/components/state-provider";
import type { PluginRecord, MarketplaceEntry } from "@/lib/types/plugins";
import { ApiError } from "@/lib/api/client";
import type { InstallResult } from "@/lib/api/domains/plugins-api";

const removeTheme = vi.fn();
const prepareThemeURL = vi.fn();
const commitThemeReview = vi.fn();
vi.mock("@/lib/api/domains/themes-api", () => ({
  removeTheme: (...args: unknown[]) => removeTheme(...args),
  prepareThemeURL: (...args: unknown[]) => prepareThemeURL(...args),
  commitThemeReview: (...args: unknown[]) => commitThemeReview(...args),
}));

const loadPlugins = vi.fn(async () => {});
const unloadPlugin = vi.fn();
const installPluginFromUrl = vi.fn<() => Promise<InstallResult>>();
const installPluginUpload = vi.fn<() => Promise<InstallResult>>();
const enablePlugin = vi.fn(async () => ({ enabled: true }));
const disablePlugin = vi.fn(async () => ({ disabled: true, remote_resources_may_remain: false }));
const getPlugin = vi.fn<() => Promise<PluginRecord>>();
const syncPlugins = vi.fn();
const listPlugins = vi.fn(async () => []);
const uninstallPlugin = vi.fn<() => Promise<{ deleted: boolean }>>();
const { toastError, toastInfo, toastSuccess, toastWarning } = vi.hoisted(() => ({
  toastError: vi.fn(),
  toastInfo: vi.fn(),
  toastSuccess: vi.fn(),
  toastWarning: vi.fn(),
}));

vi.mock("@/lib/toast/sonner", () => ({
  toast: {
    error: (...args: unknown[]) => toastError(...args),
    info: (...args: unknown[]) => toastInfo(...args),
    success: (...args: unknown[]) => toastSuccess(...args),
    warning: (...args: unknown[]) => toastWarning(...args),
  },
}));

vi.mock("@/lib/plugins/host", () => ({
  loadPlugins: (...args: unknown[]) => loadPlugins(...(args as [])),
  unloadPlugin: (...args: unknown[]) => unloadPlugin(...(args as [])),
}));

vi.mock("@/lib/api/domains/plugins-api", async () => {
  const actual = await vi.importActual<typeof import("@/lib/api/domains/plugins-api")>(
    "@/lib/api/domains/plugins-api",
  );
  return {
    ...actual,
    installPluginFromUrl: (...args: unknown[]) => installPluginFromUrl(...(args as [])),
    installPluginUpload: (...args: unknown[]) => installPluginUpload(...(args as [])),
    enablePlugin: (...args: unknown[]) => enablePlugin(...(args as [])),
    disablePlugin: (...args: unknown[]) => disablePlugin(...(args as [])),
    getPlugin: (...args: unknown[]) => getPlugin(...(args as [])),
    syncPlugins: (...args: unknown[]) => syncPlugins(...(args as [])),
    listPlugins: (...args: unknown[]) => listPlugins(...(args as [])),
    uninstallPlugin: (...args: unknown[]) => uninstallPlugin(...(args as [])),
  };
});

import { usePluginActions } from "./use-plugin-actions";

function wrapper({ children }: { children: ReactNode }) {
  return <StateProvider>{children}</StateProvider>;
}

function activeRecord(overrides: Partial<PluginRecord> = {}): PluginRecord {
  return {
    id: "acme-tools",
    api_version: 1,
    version: "2.0.0",
    display_name: "Acme Tools",
    description: "",
    author: "",
    categories: [],
    capabilities: {},
    status: "active",
    install_path: "/home/user/.kandev/plugins/acme-tools/2.0.0",
    installed_at: "2026-01-01T00:00:00Z",
    restart_count: 0,
    ui: { bundle: "/ui/bundle.js" },
    ...overrides,
  };
}

beforeEach(() => {
  prepareThemeURL.mockReset();
  commitThemeReview.mockReset();
  removeTheme.mockReset();
  loadPlugins.mockClear();
  unloadPlugin.mockClear();
  installPluginFromUrl.mockReset();
  installPluginUpload.mockReset();
  enablePlugin.mockClear();
  disablePlugin.mockReset();
  disablePlugin.mockResolvedValue({ disabled: true, remote_resources_may_remain: false });
  getPlugin.mockReset();
  syncPlugins.mockReset();
  listPlugins.mockClear();
  listPlugins.mockResolvedValue([]);
  uninstallPlugin.mockReset();
  toastError.mockReset();
  toastInfo.mockReset();
  toastSuccess.mockReset();
  toastWarning.mockReset();
});

describe("usePluginActions — install/update", () => {
  it("unloads the plugin's previous registrations before reloading it, so a failed v2 load cannot leave stale v1 UI active", async () => {
    const plugin = activeRecord();
    installPluginFromUrl.mockResolvedValue({ plugin });

    const { result } = renderHook(() => usePluginActions(), { wrapper });

    await act(async () => {
      await result.current.submitInstallUrl("https://example.com/acme-tools.tar.gz");
    });

    await waitFor(() => expect(loadPlugins).toHaveBeenCalledTimes(1));
    expect(unloadPlugin).toHaveBeenCalledWith(plugin.id, {
      evictCache: true,
      transition: "reload",
    });

    const unloadOrder = unloadPlugin.mock.invocationCallOrder[0];
    const loadOrder = loadPlugins.mock.invocationCallOrder[0];
    expect(unloadOrder).toBeLessThan(loadOrder);
    expect(loadPlugins).toHaveBeenCalledWith(
      [expect.objectContaining({ bundleUrl: "/api/plugins/acme-tools/bundle?v=2.0.0" })],
      expect.any(Function),
    );
  });
});

describe("usePluginActions — enable", () => {
  it("does not evict the cached bundle registration on plain enable, so a disable-then-re-enable cycle reuses it", async () => {
    const plugin = activeRecord();

    const { result } = renderHook(() => usePluginActions(), { wrapper });

    await act(async () => {
      await result.current.handleEnable(plugin);
    });

    await waitFor(() => expect(loadPlugins).toHaveBeenCalledTimes(1));
    expect(unloadPlugin).toHaveBeenCalledWith(plugin.id, { transition: "reload" });
    expect(unloadPlugin).not.toHaveBeenCalledWith(plugin.id, {
      evictCache: true,
      transition: "reload",
    });

    const unloadOrder = unloadPlugin.mock.invocationCallOrder[0];
    const loadOrder = loadPlugins.mock.invocationCallOrder[0];
    expect(unloadOrder).toBeLessThan(loadOrder);
    expect(loadPlugins).toHaveBeenCalledWith(
      [expect.objectContaining({ bundleUrl: "/api/plugins/acme-tools/bundle?v=2.0.0" })],
      expect.any(Function),
    );
  });

  it("clears a stale failure diagnostic after an errored plugin is enabled", async () => {
    const plugin = activeRecord({
      status: "error",
      last_error: "plugins/runtime: handshake failed",
      last_error_at: "2026-08-02T12:34:56Z",
    });

    const { result } = renderHook(
      () => ({ actions: usePluginActions(), stored: useAppStore((s) => s.plugins.items[0]) }),
      { wrapper },
    );

    await act(async () => {
      await result.current.actions.handleEnable(plugin);
    });

    await waitFor(() => expect(result.current.stored?.status).toBe("active"));
    expect(result.current.stored?.last_error).toBeUndefined();
    expect(result.current.stored?.last_error_at).toBeUndefined();
  });

  it("refreshes and upserts the replacement diagnostic after a failed enable", async () => {
    const plugin = activeRecord({
      status: "error",
      last_error: "old handshake failure",
      last_error_at: "2026-08-02T12:34:56Z",
    });
    const refreshed = activeRecord({
      status: "error",
      last_error: "new executable failure",
      last_error_at: "2026-08-02T12:35:56Z",
    });
    enablePlugin.mockRejectedValueOnce(new Error("enable failed"));
    getPlugin.mockResolvedValueOnce(refreshed);

    const { result } = renderHook(
      () => ({ actions: usePluginActions(), stored: useAppStore((s) => s.plugins.items[0]) }),
      { wrapper },
    );

    await act(async () => {
      await result.current.actions.handleEnable(plugin);
    });

    await waitFor(() => expect(result.current.stored?.last_error).toBe("new executable failure"));
    expect(result.current.stored?.last_error).not.toBe(plugin.last_error);
    expect(getPlugin).toHaveBeenCalledWith(plugin.id, { cache: "no-store" });
  });
});

describe("usePluginActions — disable", () => {
  it("warns when remote environments can remain after the provider is disabled", async () => {
    const plugin = activeRecord();
    disablePlugin.mockResolvedValueOnce({ disabled: true, remote_resources_may_remain: true });

    const { result } = renderHook(() => usePluginActions(), { wrapper });

    await act(async () => {
      await result.current.handleDisable(plugin);
    });

    expect(disablePlugin).toHaveBeenCalledWith(plugin.id);
    expect(toastInfo).toHaveBeenCalledWith(expect.any(String));
    expect(unloadPlugin).toHaveBeenCalledWith(plugin.id);
  });
});

describe("usePluginActions — marketplaceInstall result", () => {
  it("resolves ok: true on a successful install", async () => {
    const plugin = activeRecord();
    installPluginFromUrl.mockResolvedValue({ plugin });

    const { result } = renderHook(() => usePluginActions(), { wrapper });

    let outcome: { ok: boolean; error?: string; pluginId?: string } | undefined;
    await act(async () => {
      outcome = await result.current.marketplaceInstall("https://example.com/acme-tools.tar.gz");
    });

    expect(outcome).toEqual({ ok: true, pluginId: plugin.id });
  });

  it("resolves ok: false with the backend's error message on a failed install, without throwing", async () => {
    installPluginFromUrl.mockRejectedValue(new Error("bad checksum"));

    const { result } = renderHook(() => usePluginActions(), { wrapper });

    let outcome: { ok: boolean; error?: string } | undefined;
    await act(async () => {
      outcome = await result.current.marketplaceInstall("https://example.com/acme-tools.tar.gz");
    });

    expect(outcome).toEqual({ ok: false, error: "bad checksum" });
  });
});

describe("usePluginActions — handleSync result", () => {
  it("resolves ok: true after a successful sync", async () => {
    syncPlugins.mockResolvedValue({ added: [], installed: [], missing: [], errors: [] });

    const { result } = renderHook(() => usePluginActions(), { wrapper });

    let outcome: { ok: boolean } | undefined;
    await act(async () => {
      outcome = await result.current.handleSync();
    });

    expect(outcome).toEqual({ ok: true });
  });

  it("resolves ok: false when the sync call fails, without throwing", async () => {
    syncPlugins.mockRejectedValue(new Error("backend unreachable"));

    const { result } = renderHook(() => usePluginActions(), { wrapper });

    let outcome: { ok: boolean } | undefined;
    await act(async () => {
      outcome = await result.current.handleSync();
    });

    expect(outcome).toEqual({ ok: false });
  });
});

describe("usePluginActions — uninstall", () => {
  it("confirms an explicitly supplied target and keeps busy state until API cleanup settles", async () => {
    const plugin = activeRecord();
    let resolveUninstall!: (result: { deleted: boolean }) => void;
    uninstallPlugin.mockReturnValueOnce(
      new Promise<{ deleted: boolean }>((resolve) => {
        resolveUninstall = resolve;
      }),
    );

    const { result } = renderHook(() => usePluginActions(), { wrapper });
    let confirmation!: Promise<boolean>;
    act(() => {
      confirmation = result.current.confirmUninstall(plugin);
    });

    await waitFor(() => expect(result.current.uninstallBusy).toBe(true));
    expect(uninstallPlugin).toHaveBeenCalledWith(plugin.id);
    expect(unloadPlugin).not.toHaveBeenCalled();

    resolveUninstall({ deleted: true });
    await act(async () => {
      await expect(confirmation).resolves.toBe(true);
    });

    expect(unloadPlugin).toHaveBeenCalledWith(plugin.id);
    await waitFor(() => expect(result.current.uninstallBusy).toBe(false));
  });

  it("keeps localized failure feedback and releases busy state when uninstall fails", async () => {
    const plugin = activeRecord();
    uninstallPlugin.mockRejectedValueOnce(new Error("API key revoke failed"));

    const { result } = renderHook(() => usePluginActions(), { wrapper });
    let confirmation!: Promise<boolean>;
    act(() => {
      confirmation = result.current.confirmUninstall(plugin);
    });

    await act(async () => {
      await expect(confirmation).resolves.toBe(false);
    });

    expect(toastError).toHaveBeenCalledWith("API key revoke failed");
    expect(unloadPlugin).not.toHaveBeenCalled();
    expect(result.current.uninstallBusy).toBe(false);
  });
});

const themeRelease = {
  id: "acme-tools",
  kind: "theme",
  version: "3.0.0",
  package_url: "https://example.com/theme.tar.gz",
  package_sha256: "a".repeat(64),
} as MarketplaceEntry;

describe("marketplace theme updates", () => {
  it("prepares the exact release and commits it without loading executable UI", async () => {
    const plugin = activeRecord({
      ui: undefined,
      distribution: { schema_version: 1, kind: "theme" },
    });
    getPlugin.mockResolvedValue(plugin);
    prepareThemeURL.mockResolvedValue({ id: "review-1" });
    commitThemeReview.mockResolvedValue({ plugin: { ...plugin, version: "3.0.0" } });
    const { result } = renderHook(
      () => ({ actions: usePluginActions(), stored: useAppStore((s) => s.plugins.items[0]) }),
      { wrapper },
    );
    await act(async () => {
      expect(await result.current.actions.marketplaceUpdate(themeRelease)).toEqual({
        ok: true,
        pluginId: plugin.id,
      });
    });
    expect(prepareThemeURL).toHaveBeenCalledWith(
      themeRelease.package_url,
      themeRelease.id,
      themeRelease.version,
      themeRelease.package_sha256,
    );
    expect(commitThemeReview).toHaveBeenCalledWith("review-1");
    expect(result.current.stored?.version).toBe("3.0.0");
    expect(installPluginFromUrl).not.toHaveBeenCalled();
    expect(loadPlugins).not.toHaveBeenCalled();
  });
  it.each(["prepare", "commit", "listing-kind", "installed-kind"])(
    "preserves the installed copy on %s failure",
    async (failure) => {
      const plugin = activeRecord({
        ui: undefined,
        distribution:
          failure === "installed-kind" ? undefined : { schema_version: 1, kind: "theme" },
      });
      getPlugin.mockResolvedValue(plugin);
      prepareThemeURL.mockResolvedValue({ id: "review-1" });
      commitThemeReview.mockResolvedValue({ plugin });
      if (failure === "prepare") prepareThemeURL.mockRejectedValue(new Error("digest mismatch"));
      if (failure === "commit") commitThemeReview.mockRejectedValue(new Error("review conflict"));
      const { result } = renderHook(() => usePluginActions(), { wrapper });
      let outcome: { ok: boolean } | undefined;
      await act(async () => {
        outcome = await result.current.marketplaceUpdate({
          ...themeRelease,
          kind: failure === "listing-kind" ? "plugin" : "theme",
        });
      });
      expect(outcome?.ok).toBe(false);
      expect(installPluginFromUrl).not.toHaveBeenCalled();
      expect(loadPlugins).not.toHaveBeenCalled();
      expect(toastError).toHaveBeenCalledOnce();
      if (failure !== "commit") expect(commitThemeReview).not.toHaveBeenCalled();
    },
  );
  it("retains ordinary executable plugin updates", async () => {
    const plugin = activeRecord();
    getPlugin.mockResolvedValue(plugin);
    installPluginFromUrl.mockResolvedValue({ plugin });
    const { result } = renderHook(() => usePluginActions(), { wrapper });
    await act(async () => {
      expect((await result.current.marketplaceUpdate({ ...themeRelease, kind: "plugin" })).ok).toBe(
        true,
      );
    });
    expect(installPluginFromUrl).toHaveBeenCalledWith(themeRelease.package_url);
    expect(loadPlugins).toHaveBeenCalledOnce();
    expect(prepareThemeURL).not.toHaveBeenCalled();
  });
});

describe("direct theme actions", () => {
  it("installs the chosen release once and removes the installed version even with an update", async () => {
    const plugin = activeRecord({
      ui: undefined,
      distribution: { schema_version: 1, kind: "theme" },
    });
    prepareThemeURL.mockResolvedValue({ id: "selected" });
    commitThemeReview.mockResolvedValue({ plugin });
    const { result } = renderHook(
      () => ({ actions: usePluginActions(), stored: useAppStore((s) => s.plugins.items[0]) }),
      { wrapper },
    );
    const entry = { ...themeRelease, install_state: "available" as const };
    await act(async () => {
      await Promise.all([
        result.current.actions.changeTheme(entry),
        result.current.actions.changeTheme(entry),
      ]);
    });
    expect(prepareThemeURL).toHaveBeenCalledTimes(1);
    expect(prepareThemeURL).toHaveBeenCalledWith(
      entry.package_url,
      entry.id,
      entry.version,
      entry.package_sha256,
    );
    expect(commitThemeReview).toHaveBeenCalledWith("selected", { createOnly: true });
    expect(result.current.stored?.id).toBe(plugin.id);
    expect(installPluginFromUrl).not.toHaveBeenCalled();
    await act(async () => {
      await result.current.actions.changeTheme(
        {
          ...entry,
          install_state: "update_available",
          installed_version: plugin.version,
        },
        "first-instance",
      );
    });
    expect(removeTheme).toHaveBeenCalledWith(entry.id, plugin.version, "first-instance");
    expect(result.current.stored).toBeUndefined();
    expect(uninstallPlugin).not.toHaveBeenCalled();
  });
  it("never commits or falls back to executable installation after a rejected digest", async () => {
    prepareThemeURL.mockRejectedValueOnce(new Error("digest"));
    const { result } = renderHook(() => usePluginActions(), { wrapper });
    await act(async () => {
      await result.current.changeTheme({ ...themeRelease, install_state: "available" });
    });
    expect(commitThemeReview).not.toHaveBeenCalled();
    expect(installPluginFromUrl).not.toHaveBeenCalled();
    expect(result.current.themeErrors[themeRelease.id]).toBeTruthy();
    expect(result.current.themeBusy.has(themeRelease.id)).toBe(false);
  });
});

it("reports incomplete removal targets without sending a delete", async () => {
  const { result } = renderHook(() => usePluginActions(), { wrapper });
  await act(async () => {
    await result.current.changeTheme({ ...themeRelease, install_state: "installed" });
  });
  expect(removeTheme).not.toHaveBeenCalled();
  expect(result.current.themeErrors[themeRelease.id]?.message).toBeTruthy();
});

it("explains a changed removal target and requests reconciliation", async () => {
  removeTheme.mockRejectedValueOnce(new ApiError("theme_target_changed", 409, {}));
  const { result } = renderHook(() => usePluginActions(), { wrapper });
  await act(async () => {
    await result.current.changeTheme(
      { ...themeRelease, name: "Night", install_state: "installed", installed_version: "1.0.0" },
      "old",
    );
  });
  expect(result.current.themeErrors[themeRelease.id]?.message).toContain("Night changed");
  expect(result.current.themeRevision).toBe(1);
  expect(result.current.themeBusy.size).toBe(0);
});

// @covers AC-PLUGINS-UI-ONLY-003.1
it("keeps a pending UI-only receipt out of the legacy registry", async () => {
  const plugin = {
    ...activeRecord({ status: "disabled", ui: undefined }),
    package_kind: "ui-only" as const,
  };
  installPluginUpload.mockResolvedValue({ plugin });
  const { result } = renderHook(
    () => ({ actions: usePluginActions(), items: useAppStore((s) => s.plugins.items) }),
    { wrapper },
  );
  await act(async () => result.current.actions.submitInstallFile(new File([], "trial.tar.gz")));
  expect(result.current.items).toEqual([]);
  expect(loadPlugins).not.toHaveBeenCalled();
});
