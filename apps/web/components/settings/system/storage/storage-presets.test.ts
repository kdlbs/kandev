import { describe, expect, it } from "vitest";
import type { StorageMaintenanceSettings } from "@/lib/types/system";
import {
  applyStoragePreset,
  matchingStoragePreset,
  STORAGE_PRESETS,
  storageDurationParts,
  storageGoCacheTargetBytes,
  validateStorageSettings,
} from "./storage-presets";

export const baselineSettings: StorageMaintenanceSettings = {
  enabled: false,
  check_interval_hours: 24,
  idle_for_minutes: 10,
  orphan_grace_hours: 168,
  quarantine_retention_hours: 168,
  workspaces: { enabled: true, dependency_cleanup_enabled: false },
  kandev_containers: { enabled: true },
  temporary_artifacts: { enabled: false },
  go_cache: {
    enabled: false,
    max_bytes: 60 * 1024 ** 3,
    adopted_path: "",
    allow_cleanup_while_busy: false,
  },
  docker: {
    dedicated_daemon_acknowledged: false,
    build_cache_enabled: false,
    build_cache_keep_bytes: 10 * 1024 ** 3,
    build_cache_unused_hours: 168,
    unused_images_enabled: false,
    unused_images_hours: 168,
  },
};

describe("storage presets", () => {
  it("maps the four timing fields without enabling permissions", () => {
    expect(STORAGE_PRESETS.conservative).toEqual({
      check_interval_hours: 6,
      idle_for_minutes: 30,
      orphan_grace_hours: 168,
      quarantine_retention_hours: 336,
    });
    expect(STORAGE_PRESETS.balanced).toEqual({
      check_interval_hours: 1,
      idle_for_minutes: 10,
      orphan_grace_hours: 72,
      quarantine_retention_hours: 168,
    });
    expect(STORAGE_PRESETS.aggressive).toEqual({
      check_interval_hours: 1,
      idle_for_minutes: 2,
      orphan_grace_hours: 24,
      quarantine_retention_hours: 24,
    });
    for (const preset of ["conservative", "balanced", "aggressive"] as const) {
      const applied = applyStoragePreset(baselineSettings, preset);
      expect(applied).toEqual({ ...baselineSettings, ...STORAGE_PRESETS[preset] });
      expect(applied.enabled).toBe(false);
      expect(applied.workspaces).toEqual(baselineSettings.workspaces);
      expect(applied.go_cache).toEqual(baselineSettings.go_cache);
      expect(applied.docker).toEqual(baselineSettings.docker);
      expect(applied.temporary_artifacts).toEqual(baselineSettings.temporary_artifacts);
      expect(matchingStoragePreset(applied)).toBe(preset);
    }
  });

  it("keeps custom timing unchanged and derives Custom for unmatched schedules", () => {
    const custom = { ...baselineSettings, check_interval_hours: 12 };
    expect(matchingStoragePreset(custom)).toBe("custom");
    expect(applyStoragePreset(custom, "custom")).toBe(custom);
  });

  it("derives the same 75 percent retention goal and duration forms", () => {
    expect(storageGoCacheTargetBytes(60 * 1024 ** 3)).toBe(45 * 1024 ** 3);
    expect(storageGoCacheTargetBytes(1)).toBe(0);
    expect(storageDurationParts(168)).toEqual({ unit: "days", count: 7 });
    expect(storageDurationParts(36)).toEqual({ unit: "hours", count: 36 });
  });

  it("identifies invalid ranges including an invalid custom interval", () => {
    const issues = validateStorageSettings({
      ...baselineSettings,
      check_interval_hours: 0,
      idle_for_minutes: 0,
    });
    expect(issues).toEqual(
      expect.arrayContaining([
        expect.objectContaining({
          fieldId: "storage-check-interval",
          sectionId: "schedule",
          min: 1,
          max: 168,
        }),
        expect.objectContaining({ fieldId: "storage-idle-period", sectionId: "schedule" }),
      ]),
    );
    expect(validateStorageSettings(baselineSettings)).toEqual([]);
  });

  it("validates disabled Docker fields independently of their enable switches", () => {
    const issues = validateStorageSettings({
      ...baselineSettings,
      docker: {
        ...baselineSettings.docker,
        build_cache_enabled: false,
        unused_images_enabled: false,
        build_cache_keep_bytes: 0,
        build_cache_unused_hours: 0,
        unused_images_hours: 0,
      },
    });
    expect(issues).toEqual(
      expect.arrayContaining([
        expect.objectContaining({ fieldId: "storage-docker-build-cache-keep-bytes" }),
        expect.objectContaining({ fieldId: "storage-docker-build-cache-unused-hours" }),
        expect.objectContaining({ fieldId: "storage-docker-unused-images-hours" }),
      ]),
    );
  });
});
