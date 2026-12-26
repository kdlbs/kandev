import type { TFunction } from "i18next";
import { describe, expect, it } from "vitest";
import type {
  StorageCapabilities,
  StorageMaintenanceSettings,
  StorageOverviewResponse,
} from "@/lib/types/system";
import { buildStorageReviewOptions } from "./storage-review-options";

const GIB = 1024 ** 3;
const settings = {
  workspaces: { enabled: true, dependency_cleanup_enabled: true },
  kandev_containers: { enabled: true },
  temporary_artifacts: { enabled: true },
  go_cache: { enabled: true, max_bytes: 25 * GIB },
  docker: {
    dedicated_daemon_acknowledged: true,
    build_cache_enabled: true,
    unused_images_enabled: true,
  },
} as StorageMaintenanceSettings;
const capabilities = {
  docker_available: true,
  temporary_artifacts_available: true,
} as StorageCapabilities;
const translate = ((key: string) => key) as TFunction;

function overview(
  goCache: Record<string, unknown> | undefined,
  analysis: Record<string, unknown> = { state: "ready", stale: false, error: null },
): StorageOverviewResponse {
  return {
    summary: goCache ? { go_cache: goCache } : {},
    analysis,
  } as unknown as StorageOverviewResponse;
}

function goOption(currentOverview: StorageOverviewResponse | null) {
  return buildStorageReviewOptions({
    overview: currentOverview,
    settings,
    capabilities,
    t: translate,
  }).find((option) => option.id === "go_cache")!;
}

describe("buildStorageReviewOptions Go eligibility", () => {
  it("preserves Go eligibility for below, equality, above, stale, missing, unowned and legacy size_bytes", () => {
    for (const eligibleBytes of [24 * GIB, 25 * GIB]) {
      expect(
        goOption(overview({ owned: true, cleanup_eligible_size_bytes: eligibleBytes })),
      ).toMatchObject({
        estimateBytes: null,
        unavailableReason: "system:storageGoCacheWithinLimit",
        withinLimit: { eligibleBytes, triggerBytes: 25 * GIB },
      });
    }

    expect(
      goOption(overview({ owned: true, cleanup_eligible_size_bytes: 30 * GIB })),
    ).toMatchObject({
      estimateBytes: 11.25 * GIB,
      unavailableReason: undefined,
      withinLimit: undefined,
    });
    expect(
      goOption(
        overview(
          { owned: true, cleanup_eligible_size_bytes: 24 * GIB },
          {
            state: "ready",
            stale: true,
            error: null,
          },
        ),
      ),
    ).toMatchObject({ estimateBytes: null, unavailableReason: undefined, withinLimit: undefined });
    expect(goOption(overview(undefined))).toMatchObject({
      estimateBytes: null,
      unavailableReason: undefined,
      withinLimit: undefined,
    });
    expect(
      goOption(overview({ owned: false, cleanup_eligible_size_bytes: 30 * GIB })),
    ).toMatchObject({
      estimateBytes: null,
      unavailableReason: "system:storageGoCacheNotOwned",
      withinLimit: undefined,
    });
    expect(goOption(overview({ owned: true, size_bytes: 25 * GIB }))).toMatchObject({
      estimateBytes: null,
      unavailableReason: "system:storageGoCacheWithinLimit",
      withinLimit: { eligibleBytes: 25 * GIB, triggerBytes: 25 * GIB },
    });
  });
});
