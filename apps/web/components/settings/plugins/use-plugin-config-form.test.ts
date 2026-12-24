// @vitest-environment happy-dom
import { act, renderHook, waitFor } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

const getPluginConfig = vi.fn();
const updatePluginConfig = vi.fn();
vi.mock("@/lib/api/domains/plugins-api", () => ({
  getPluginConfig: (...args: unknown[]) => getPluginConfig(...args),
  updatePluginConfig: (...args: unknown[]) => updatePluginConfig(...args),
}));

const toastError = vi.fn();
const toastSuccess = vi.fn();
const toastWarning = vi.fn();
vi.mock("sonner", () => ({
  toast: {
    error: (...args: unknown[]) => toastError(...args),
    success: (...args: unknown[]) => toastSuccess(...args),
    warning: (...args: unknown[]) => toastWarning(...args),
  },
}));

import { SECRET_MASK } from "@/lib/plugins/config-schema";
import { usePluginConfigForm } from "./use-plugin-config-form";

const PLUGIN_ID = "kandev-plugin-github";
/** Schema default used by the unsaved-required-default cases. */
const ENDPOINT_FIELD = "endpoint";
const ENDPOINT_DEFAULT = "https://example.test";
import type { PluginRecord } from "@/lib/types/plugins";

function testPlugin(): PluginRecord {
  return {
    id: PLUGIN_ID,
    api_version: 1,
    version: "1.0.0",
    display_name: "GitHub",
    description: "",
    author: "kandev",
    categories: [],
    capabilities: {},
    status: "active",
    install_path: "/tmp/x",
    installed_at: "2026-01-01T00:00:00Z",
    restart_count: 0,
    config_schema: {
      type: "object",
      required: ["github_token"],
      properties: {
        github_token: { type: "string", secret: true },
        org: { type: "string" },
      },
    },
  };
}

beforeEach(() => {
  vi.clearAllMocks();
  getPluginConfig.mockResolvedValue({});
});

afterEach(() => {
  vi.restoreAllMocks();
});

describe("usePluginConfigForm", () => {
  it("loads the stored config into initial values", async () => {
    getPluginConfig.mockResolvedValue({ github_token: SECRET_MASK, org: "kdlbs" });

    const { result } = renderHook(() => usePluginConfigForm(testPlugin()));

    await waitFor(() => expect(result.current.configLoading).toBe(false));
    expect(getPluginConfig).toHaveBeenCalledWith(PLUGIN_ID, { cache: "no-store" });
    expect(result.current.values.github_token).toBe(SECRET_MASK);
    expect(result.current.values.org).toBe("kdlbs");
    expect(result.current.isDirty).toBe(false);
  });
});

describe("usePluginConfigForm unsaved required defaults", () => {
  it("offers Save defaults without marking an untouched required default dirty", async () => {
    const plugin = testPlugin();
    plugin.config_schema = {
      type: "object",
      required: [ENDPOINT_FIELD],
      properties: { endpoint: { type: "string", default: ENDPOINT_DEFAULT } },
    };
    getPluginConfig.mockResolvedValue({});
    const { result } = renderHook(() => usePluginConfigForm(plugin));

    await waitFor(() => expect(result.current.values.endpoint).toBe(ENDPOINT_DEFAULT));
    expect(result.current.isDirty).toBe(false);
    expect(result.current.showSaveDefaults).toBe(true);
    expect(result.current.canSave).toBe(true);
  });

  it("offers Save defaults for a required boolean that was never stored", async () => {
    const plugin = testPlugin();
    plugin.config_schema = {
      type: "object",
      required: ["verbose"],
      properties: { verbose: { type: "boolean" } },
    };
    getPluginConfig.mockResolvedValue({});
    const { result } = renderHook(() => usePluginConfigForm(plugin));

    await waitFor(() => expect(result.current.values.verbose).toBe(false));
    expect(result.current.isDirty).toBe(false);
    expect(result.current.showSaveDefaults).toBe(true);
  });

  it("clears Save defaults once the required key is stored", async () => {
    const plugin = testPlugin();
    plugin.config_schema = {
      type: "object",
      required: [ENDPOINT_FIELD],
      properties: { endpoint: { type: "string", default: ENDPOINT_DEFAULT } },
    };
    getPluginConfig.mockResolvedValue({ endpoint: ENDPOINT_DEFAULT });
    const { result } = renderHook(() => usePluginConfigForm(plugin));

    await waitFor(() => expect(result.current.values.endpoint).toBe(ENDPOINT_DEFAULT));
    expect(result.current.isDirty).toBe(false);
    expect(result.current.showSaveDefaults).toBe(false);
  });

  it("saves defaults through the existing validation and storage flow", async () => {
    const plugin = testPlugin();
    plugin.config_schema = {
      type: "object",
      required: [ENDPOINT_FIELD],
      properties: { endpoint: { type: "string", default: ENDPOINT_DEFAULT } },
    };
    getPluginConfig.mockResolvedValue({});
    updatePluginConfig.mockResolvedValue({ updated: true });
    const { result } = renderHook(() => usePluginConfigForm(plugin));
    await waitFor(() => expect(result.current.showSaveDefaults).toBe(true));

    getPluginConfig.mockResolvedValue({ endpoint: ENDPOINT_DEFAULT });
    await act(() => result.current.handleSave());

    expect(updatePluginConfig).toHaveBeenCalledWith(PLUGIN_ID, {
      endpoint: ENDPOINT_DEFAULT,
    });
    expect(result.current.showSaveDefaults).toBe(false);
    expect(result.current.isDirty).toBe(false);
  });

  it("keeps Save defaults available for retry after a failed save", async () => {
    const plugin = testPlugin();
    plugin.config_schema = {
      type: "object",
      required: [ENDPOINT_FIELD],
      properties: { endpoint: { type: "string", default: ENDPOINT_DEFAULT } },
    };
    getPluginConfig.mockResolvedValue({});
    updatePluginConfig.mockRejectedValue(new Error("boom"));
    const { result } = renderHook(() => usePluginConfigForm(plugin));
    await waitFor(() => expect(result.current.showSaveDefaults).toBe(true));

    await act(async () => {
      await result.current.handleSave().catch(() => undefined);
    });
    expect(result.current.showSaveDefaults).toBe(true);
    expect(result.current.saveStatus).toBe("error");
    expect(result.current.savedRevision).toBe(0);
  });

  it("leaves a blank required field clean: there is nothing to persist yet", async () => {
    getPluginConfig.mockResolvedValue({});
    const { result } = renderHook(() => usePluginConfigForm(testPlugin()));

    await waitFor(() => expect(result.current.values.github_token).toBe(""));
    expect(result.current.isDirty).toBe(false);
    expect(result.current.canSave).toBe(false);
  });
});

describe("usePluginConfigForm", () => {
  it("does not fetch for a null plugin or an empty schema", () => {
    renderHook(() => usePluginConfigForm(null));
    renderHook(() => usePluginConfigForm({ ...testPlugin(), config_schema: undefined }));
    expect(getPluginConfig).not.toHaveBeenCalled();
  });

  it("tracks dirtiness across change and save", async () => {
    getPluginConfig.mockResolvedValue({});
    updatePluginConfig.mockResolvedValue({ updated: true });

    const { result } = renderHook(() => usePluginConfigForm(testPlugin()));
    await waitFor(() => expect(result.current.configLoading).toBe(false));

    act(() => result.current.handleChange("github_token", "ghp_x"));
    expect(result.current.isDirty).toBe(true);

    getPluginConfig.mockResolvedValue({ github_token: SECRET_MASK });
    await act(() => result.current.handleSave());
    expect(result.current.isDirty).toBe(false);
    expect(result.current.saveStatus).toBe("success");
    expect(result.current.savedRevision).toBe(1);
  });

  it("rejects a save with missing required fields without calling the API", async () => {
    const { result } = renderHook(() => usePluginConfigForm(testPlugin()));
    await waitFor(() => expect(result.current.configLoading).toBe(false));

    let saveError: unknown;
    await act(async () => {
      try {
        await result.current.handleSave();
      } catch (error) {
        saveError = error;
      }
    });

    expect(updatePluginConfig).not.toHaveBeenCalled();
    expect(saveError).toEqual(new Error("Required: github_token"));
    expect(toastError).toHaveBeenCalledWith(expect.stringContaining("Required"));
  });

  it("saves, refetches the masked config, and reports success", async () => {
    updatePluginConfig.mockResolvedValue({ updated: true });
    const { result } = renderHook(() => usePluginConfigForm(testPlugin()));
    await waitFor(() => expect(result.current.configLoading).toBe(false));

    act(() => result.current.handleChange("github_token", "ghp_cleartext"));
    getPluginConfig.mockResolvedValue({ github_token: SECRET_MASK });
    await act(() => result.current.handleSave());

    expect(updatePluginConfig).toHaveBeenCalledWith(PLUGIN_ID, {
      github_token: "ghp_cleartext",
    });
    expect(result.current.values.github_token).toBe(SECRET_MASK);
    expect(result.current.saveStatus).toBe("success");
    expect(result.current.savedRevision).toBe(1);
    expect(toastSuccess).toHaveBeenCalled();
  });

  it("reports a PATCH failure as an error and keeps saveStatus=error", async () => {
    updatePluginConfig.mockRejectedValue(new Error("boom"));
    const { result } = renderHook(() => usePluginConfigForm(testPlugin()));
    await waitFor(() => expect(result.current.configLoading).toBe(false));

    act(() => result.current.handleChange("github_token", "ghp_x"));
    let saveError: unknown;
    await act(async () => {
      try {
        await result.current.handleSave();
      } catch (error) {
        saveError = error;
      }
    });

    expect(saveError).toEqual(new Error("boom"));
    expect(result.current.saveStatus).toBe("error");
    expect(result.current.savedRevision).toBe(0);
    expect(toastError).toHaveBeenCalledWith("boom");
  });

  it("discards a dirty draft back to the loaded values", async () => {
    getPluginConfig.mockResolvedValue({ github_token: SECRET_MASK, org: "kdlbs" });
    const { result } = renderHook(() => usePluginConfigForm(testPlugin()));
    await waitFor(() => expect(result.current.configLoading).toBe(false));

    act(() => result.current.handleChange("org", "changed"));
    expect(result.current.isDirty).toBe(true);
    expect(result.current.revision).not.toBe(JSON.stringify(result.current.initialValues));

    act(() => result.current.discard());
    expect(result.current.values.org).toBe("kdlbs");
    expect(result.current.isDirty).toBe(false);
  });

  it("treats a refetch failure after a successful PATCH as saved — and masks typed secrets", async () => {
    updatePluginConfig.mockResolvedValue({ updated: true });
    const { result } = renderHook(() => usePluginConfigForm(testPlugin()));
    await waitFor(() => expect(result.current.configLoading).toBe(false));

    act(() => result.current.handleChange("github_token", "ghp_cleartext"));
    getPluginConfig.mockRejectedValue(new Error("plugin restarting"));
    await act(() => result.current.handleSave());

    // The save succeeded: never report it as a failure...
    expect(result.current.saveStatus).toBe("success");
    expect(result.current.savedRevision).toBe(1);
    expect(toastWarning).toHaveBeenCalled();
    expect(toastError).not.toHaveBeenCalled();
    // ...and the cleartext secret must not linger in the form.
    expect(result.current.values.github_token).toBe(SECRET_MASK);
    // ...and the masked form is the new baseline, so it does not read dirty.
    expect(result.current.isDirty).toBe(false);
  });
});

describe("usePluginConfigForm save guard", () => {
  it("coalesces overlapping save requests into one plugin update", async () => {
    updatePluginConfig.mockResolvedValue({ updated: true });
    const { result } = renderHook(() => usePluginConfigForm(testPlugin()));
    await waitFor(() => expect(result.current.configLoading).toBe(false));

    act(() => result.current.handleChange("github_token", "ghp_once"));
    getPluginConfig.mockResolvedValue({ github_token: SECRET_MASK });
    let release!: () => void;
    updatePluginConfig.mockReturnValue(
      new Promise<{ updated: boolean }>((resolve) => {
        release = () => resolve({ updated: true });
      }),
    );

    const first = result.current.handleSave();
    const second = result.current.handleSave();
    expect(updatePluginConfig).toHaveBeenCalledTimes(1);

    await act(async () => {
      release();
      await Promise.all([first, second]);
    });
    expect(result.current.saveStatus).toBe("success");
    expect(result.current.savedRevision).toBe(1);
  });
});
