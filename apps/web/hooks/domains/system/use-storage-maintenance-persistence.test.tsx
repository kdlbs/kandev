import { act, cleanup, renderHook, waitFor } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { ApiError } from "@/lib/api/client";
import type { StorageMaintenanceSettings, StoragePolicyResponse } from "@/lib/types/system";
import {
  deferred,
  disk,
  overview,
  settings,
  wrapper,
} from "./use-storage-maintenance.test-fixtures";

const mocks = vi.hoisted(() => ({
  adopt: vi.fn(),
  analyze: vi.fn(),
  deleteEntry: vi.fn(),
  purge: vi.fn(),
  fetchOverview: vi.fn(),
  fetchDisk: vi.fn(),
  fetchPolicy: vi.fn(),
  fetchQuarantine: vi.fn(),
  fetchRuns: vi.fn(),
  restore: vi.fn(),
  run: vi.fn(),
  save: vi.fn(),
  toast: vi.fn(),
}));
const ADOPTED_GO_CACHE_PATH = "/custom/go-build";
const CAPABILITY_REFRESH_ERROR = "capability refresh unavailable";

vi.mock("@/components/toast-provider", () => ({
  useToast: () => ({ toast: mocks.toast }),
}));

vi.mock("@/lib/api/domains/system-api", () => ({
  adoptStorageGoCache: mocks.adopt,
  analyzeStorage: mocks.analyze,
  deleteStorageQuarantine: mocks.deleteEntry,
  purgeStorageQuarantine: mocks.purge,
  fetchStorageOverview: mocks.fetchOverview,
  fetchStorageDisk: mocks.fetchDisk,
  fetchStoragePolicy: mocks.fetchPolicy,
  fetchStorageQuarantine: mocks.fetchQuarantine,
  fetchStorageRuns: mocks.fetchRuns,
  restoreStorageQuarantine: mocks.restore,
  runStorageMaintenance: mocks.run,
  saveStorageSettings: mocks.save,
}));

vi.mock("@/hooks/domains/system/use-system-jobs", () => ({
  useSystemJob: () => undefined,
}));

import { useStorageMaintenance } from "./use-storage-maintenance";

afterEach(() => {
  cleanup();
  vi.useRealTimers();
});

beforeEach(() => {
  vi.resetAllMocks();
  mocks.fetchOverview.mockResolvedValue(overview);
  mocks.fetchDisk.mockResolvedValue(disk);
  mocks.fetchPolicy.mockResolvedValue({
    settings,
    capabilities: overview.capabilities,
  });
  mocks.fetchRuns.mockResolvedValue([]);
  mocks.fetchQuarantine.mockResolvedValue([]);
  mocks.save.mockResolvedValue({ settings });
  mocks.adopt.mockResolvedValue({ settings, capabilities: overview.capabilities });
});

async function loadStorageMaintenance() {
  const hook = renderHook(() => useStorageMaintenance(false), { wrapper });
  await waitFor(() => expect(hook.result.current.policy?.settings).toEqual(settings));
  return hook;
}

function persistenceUnavailable() {
  return new ApiError("Kandev is busy", 503, { code: "persistence_unavailable" });
}

describe("storage policy retry delays", () => {
  it("retries a frozen settings snapshot after 1, 2, 4 and 8 seconds", async () => {
    const { result } = await loadStorageMaintenance();
    vi.useFakeTimers();
    const draft: StorageMaintenanceSettings = structuredClone(settings);
    draft.enabled = true;
    const submitted = structuredClone(draft);
    const normalized = { ...submitted, check_interval_hours: 5 };
    mocks.save
      .mockRejectedValueOnce(persistenceUnavailable())
      .mockRejectedValueOnce(persistenceUnavailable())
      .mockRejectedValueOnce(persistenceUnavailable())
      .mockRejectedValueOnce(persistenceUnavailable())
      .mockResolvedValueOnce({ settings: normalized });
    mocks.fetchPolicy.mockResolvedValueOnce({
      settings: normalized,
      capabilities: overview.capabilities,
    });

    let savePromise!: Promise<void>;
    await act(async () => {
      savePromise = result.current.save(draft);
      await Promise.resolve();
    });
    expect(result.current.persistenceRetrying).toBe(true);
    expect(mocks.save).toHaveBeenCalledTimes(1);
    draft.enabled = false;
    draft.go_cache.adopted_path = "/changed-during-retry";

    for (const [index, delaySeconds] of [1, 2, 4, 8].entries()) {
      await act(async () => {
        await vi.advanceTimersByTimeAsync(delaySeconds * 1_000 - 1);
      });
      expect(mocks.save).toHaveBeenCalledTimes(index + 1);
      await act(async () => {
        await vi.advanceTimersByTimeAsync(1);
      });
      expect(mocks.save).toHaveBeenCalledTimes(index + 2);
    }
    await act(async () => {
      await savePromise;
    });

    expect(mocks.save.mock.calls.map(([submittedSettings]) => submittedSettings)).toEqual(
      Array.from({ length: 5 }, () => submitted),
    );
    expect(result.current.policy?.settings).toEqual(normalized);
    expect(mocks.toast).toHaveBeenCalledWith({ title: "Storage policy saved", variant: "success" });
  });

  it("retries adoption with the same path", async () => {
    const { result } = await loadStorageMaintenance();
    vi.useFakeTimers();
    const adoptedSettings = {
      ...settings,
      go_cache: { ...settings.go_cache, adopted_path: ADOPTED_GO_CACHE_PATH },
    };
    mocks.adopt
      .mockRejectedValueOnce(persistenceUnavailable())
      .mockResolvedValueOnce({ settings: adoptedSettings, capabilities: overview.capabilities });

    let adoptPromise!: Promise<void>;
    await act(async () => {
      adoptPromise = result.current.adopt(ADOPTED_GO_CACHE_PATH);
      await Promise.resolve();
    });
    expect(result.current.persistenceRetrying).toBe(true);
    await act(async () => {
      await vi.advanceTimersByTimeAsync(999);
    });
    expect(mocks.adopt).toHaveBeenCalledTimes(1);
    await act(async () => {
      await vi.advanceTimersByTimeAsync(1);
      await adoptPromise;
    });

    expect(mocks.adopt.mock.calls).toEqual([[ADOPTED_GO_CACHE_PATH], [ADOPTED_GO_CACHE_PATH]]);
    expect(result.current.policy?.settings).toEqual(adoptedSettings);
  });
});

describe("storage policy retry failures", () => {
  it.each([
    ["a plain 503", new ApiError("server unavailable", 503, {})],
    ["a network failure", new TypeError("Failed to fetch")],
    ["a validation error", new ApiError("invalid settings", 400, { code: "invalid_settings" })],
    ["a permission error", new ApiError("forbidden", 403, {})],
  ])("does not retry %s", async (_label, error) => {
    const { result } = await loadStorageMaintenance();
    mocks.save.mockRejectedValueOnce(error);

    await expect(result.current.save(settings)).rejects.toThrow(error.message);

    expect(mocks.save).toHaveBeenCalledTimes(1);
  });

  it("shows the busy failure after the retry window ends", async () => {
    const { result } = await loadStorageMaintenance();
    vi.useFakeTimers();
    for (let attempt = 0; attempt < 5; attempt += 1) {
      mocks.save.mockRejectedValueOnce(persistenceUnavailable());
    }

    let savePromise!: Promise<void>;
    await act(async () => {
      savePromise = result.current.save(settings);
      await Promise.resolve();
    });
    const saveOutcome = savePromise.then(
      () => undefined,
      (error: unknown) => error,
    );
    for (const delaySeconds of [1, 2, 4, 8]) {
      await act(async () => {
        await vi.advanceTimersByTimeAsync(delaySeconds * 1_000);
      });
    }

    await expect(saveOutcome).resolves.toEqual(
      expect.objectContaining({
        message: "Kandev is busy. Your changes are not saved yet.",
      }),
    );
    expect(mocks.save).toHaveBeenCalledTimes(5);
    expect(result.current.error).toBe("Kandev is busy. Your changes are not saved yet.");
    expect(result.current.persistenceSaveFailed).toBe(true);
    expect(mocks.toast).not.toHaveBeenCalled();
  });

  it("stops scheduling retries when the settings page unmounts", async () => {
    const { result, unmount } = await loadStorageMaintenance();
    vi.useFakeTimers();
    mocks.save.mockRejectedValueOnce(persistenceUnavailable());

    let savePromise!: Promise<void>;
    await act(async () => {
      savePromise = result.current.save(settings);
      await Promise.resolve();
    });
    expect(mocks.save).toHaveBeenCalledTimes(1);

    unmount();
    await expect(savePromise).resolves.toBeUndefined();
    await vi.advanceTimersByTimeAsync(15_000);

    expect(mocks.save).toHaveBeenCalledTimes(1);
  });
});

describe("storage policy refresh after save", () => {
  it("keeps returned settings when the follow-up policy refresh fails", async () => {
    const { result } = await loadStorageMaintenance();
    const savedSettings = { ...settings, enabled: true };
    mocks.save.mockResolvedValueOnce({ settings: savedSettings });
    mocks.fetchPolicy.mockRejectedValueOnce(new Error(CAPABILITY_REFRESH_ERROR));

    await act(async () => {
      await result.current.save(savedSettings);
    });
    await waitFor(() => expect(result.current.sectionErrors.policy).toBe(CAPABILITY_REFRESH_ERROR));

    expect(result.current.policy?.settings).toEqual(savedSettings);
    expect(result.current.error).toBeNull();
    expect(mocks.toast).toHaveBeenCalledWith({ title: "Storage policy saved", variant: "success" });
  });

  it("preserves capabilities refreshed while a save is pending when the follow-up refresh fails", async () => {
    const { result } = await loadStorageMaintenance();
    const saveResponse = deferred<{ settings: StorageMaintenanceSettings }>();
    const savedSettings = { ...settings, enabled: true };
    const latestPolicy: StoragePolicyResponse = {
      settings,
      capabilities: {
        ...overview.capabilities,
        managed_go_cache_path: "/new-managed-cache",
        docker_available: false,
      },
    };
    mocks.save.mockReturnValueOnce(saveResponse.promise);
    mocks.fetchPolicy
      .mockResolvedValueOnce(latestPolicy)
      .mockRejectedValueOnce(new Error(CAPABILITY_REFRESH_ERROR));

    let savePromise!: Promise<void>;
    await act(async () => {
      savePromise = result.current.save(savedSettings);
      await Promise.resolve();
    });
    await act(async () => {
      await result.current.reload(["policy"]);
    });
    expect(result.current.policy?.capabilities).toEqual(latestPolicy.capabilities);

    await act(async () => {
      saveResponse.resolve({ settings: savedSettings });
      await savePromise;
    });
    await waitFor(() => expect(result.current.sectionErrors.policy).toBe(CAPABILITY_REFRESH_ERROR));

    expect(result.current.policy).toEqual({ ...latestPolicy, settings: savedSettings });
  });

  it("replaces the previous cache measurement after the cache path changes", async () => {
    const { result } = await loadStorageMaintenance();
    await waitFor(() => expect(result.current.overview).toEqual(overview));
    const scanning = {
      ...overview,
      summary: null,
      analysis: { ...overview.analysis, state: "scanning" as const },
    };
    mocks.fetchOverview.mockResolvedValue(scanning);

    await act(async () => {
      await result.current.save(settings);
    });
    expect(result.current.overview).toEqual(overview);

    await act(async () => {
      await result.current.save(settings, { detectedGoCachePath: ADOPTED_GO_CACHE_PATH });
    });
    await waitFor(() => expect(result.current.overview?.analysis.state).toBe("scanning"));

    mocks.fetchOverview.mockResolvedValue(overview);
    await act(async () => {
      await result.current.adopt(ADOPTED_GO_CACHE_PATH);
    });
    await waitFor(() => expect(result.current.overview?.analysis.state).toBe("ready"));
  });
});
