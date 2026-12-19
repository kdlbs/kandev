import type { TFunction } from "i18next";
import type { StorageMaintenanceSettings } from "@/lib/types/system";

export type StoragePresetId = "conservative" | "balanced" | "aggressive" | "custom";

export type StorageTimingFields = Pick<
  StorageMaintenanceSettings,
  "check_interval_hours" | "idle_for_minutes" | "orphan_grace_hours" | "quarantine_retention_hours"
>;

export const STORAGE_PRESET_ORDER: readonly Exclude<StoragePresetId, "custom">[] = [
  "conservative",
  "balanced",
  "aggressive",
];

export const STORAGE_PRESETS: Record<Exclude<StoragePresetId, "custom">, StorageTimingFields> = {
  conservative: {
    check_interval_hours: 6,
    idle_for_minutes: 30,
    orphan_grace_hours: 168,
    quarantine_retention_hours: 336,
  },
  balanced: {
    check_interval_hours: 1,
    idle_for_minutes: 10,
    orphan_grace_hours: 72,
    quarantine_retention_hours: 168,
  },
  aggressive: {
    check_interval_hours: 1,
    idle_for_minutes: 2,
    orphan_grace_hours: 24,
    quarantine_retention_hours: 24,
  },
};

const TIMING_KEYS: readonly (keyof StorageTimingFields)[] = [
  "check_interval_hours",
  "idle_for_minutes",
  "orphan_grace_hours",
  "quarantine_retention_hours",
];

export function storageTiming(settings: StorageMaintenanceSettings): StorageTimingFields {
  return {
    check_interval_hours: settings.check_interval_hours,
    idle_for_minutes: settings.idle_for_minutes,
    orphan_grace_hours: settings.orphan_grace_hours,
    quarantine_retention_hours: settings.quarantine_retention_hours,
  };
}

export function matchingStoragePreset(settings: StorageMaintenanceSettings): StoragePresetId {
  for (const preset of STORAGE_PRESET_ORDER) {
    const candidate = STORAGE_PRESETS[preset];
    if (TIMING_KEYS.every((key) => settings[key] === candidate[key])) return preset;
  }
  return "custom";
}

export function applyStoragePreset(
  settings: StorageMaintenanceSettings,
  preset: StoragePresetId,
): StorageMaintenanceSettings {
  if (preset === "custom") return settings;
  return { ...settings, ...STORAGE_PRESETS[preset] };
}

export type StorageRuleId =
  | "go-cache"
  | "workspaces"
  | "docker"
  | "dependencies"
  | "temporary-artifacts"
  | "quarantine";

export type StorageRuleSection = "schedule" | StorageRuleId;

export interface StorageValidationIssue {
  fieldId: string;
  sectionId: StorageRuleSection;
  min: number;
  max?: number;
  unit: "hours" | "minutes" | "bytes";
}

function validRange(value: number, min: number, max: number): boolean {
  return Number.isFinite(value) && Number.isInteger(value) && value >= min && value <= max;
}

export function validateStorageSettings(
  settings: StorageMaintenanceSettings,
): StorageValidationIssue[] {
  const issues: StorageValidationIssue[] = [];
  const addRange = (
    fieldId: string,
    sectionId: StorageRuleSection,
    value: number,
    range: { min: number; max: number; unit: StorageValidationIssue["unit"] },
  ) => {
    if (!validRange(value, range.min, range.max)) {
      issues.push({ fieldId, sectionId, ...range });
    }
  };
  addRange("storage-check-interval", "schedule", settings.check_interval_hours, {
    min: 1,
    max: 168,
    unit: "hours",
  });
  addRange("storage-idle-period", "schedule", settings.idle_for_minutes, {
    min: 1,
    max: 1440,
    unit: "minutes",
  });
  addRange("storage-orphan-grace", "workspaces", settings.orphan_grace_hours, {
    min: 24,
    max: 2160,
    unit: "hours",
  });
  addRange("storage-quarantine-retention", "quarantine", settings.quarantine_retention_hours, {
    min: 24,
    max: 2160,
    unit: "hours",
  });
  if (!Number.isFinite(settings.go_cache.max_bytes) || settings.go_cache.max_bytes < 1073741824) {
    issues.push({
      fieldId: "storage-go-cache-max",
      sectionId: "go-cache",
      min: 1,
      unit: "bytes",
    });
  }
  if (settings.docker.build_cache_enabled) {
    if (
      !Number.isFinite(settings.docker.build_cache_keep_bytes) ||
      settings.docker.build_cache_keep_bytes < 1073741824
    ) {
      issues.push({
        fieldId: "storage-docker-build-cache-keep-bytes",
        sectionId: "docker",
        min: 1,
        unit: "bytes",
      });
    }
    addRange(
      "storage-docker-build-cache-unused-hours",
      "docker",
      settings.docker.build_cache_unused_hours,
      { min: 24, max: 2562047, unit: "hours" },
    );
  }
  if (settings.docker.unused_images_enabled) {
    addRange("storage-docker-unused-images-hours", "docker", settings.docker.unused_images_hours, {
      min: 24,
      max: 2562047,
      unit: "hours",
    });
  }
  return issues;
}

export function storageDurationParts(hours: number): {
  unit: "days" | "hours";
  count: number;
} {
  if (Number.isInteger(hours) && hours > 0 && hours % 24 === 0) {
    return { unit: "days", count: hours / 24 };
  }
  return { unit: "hours", count: hours };
}

export function storageGoCacheTargetBytes(maxBytes: number): number {
  if (!Number.isFinite(maxBytes) || maxBytes <= 0) return 0;
  return Math.floor((maxBytes * 3) / 4);
}

export function storageFormatDuration(t: TFunction, hours: number): string {
  const parts = storageDurationParts(hours);
  return parts.unit === "days"
    ? t("system:storageDurationDays", { count: parts.count })
    : t("system:storageDurationHours", { count: parts.count });
}

export function storageFormatMinutes(t: TFunction, minutes: number): string {
  return t("system:storageDurationMinutes", { count: minutes });
}

export function storageValidationMessage(t: TFunction, issue: StorageValidationIssue): string {
  if (issue.unit === "bytes") {
    return t("system:storageValidationMinimumGigabytes", { min: issue.min });
  }
  if (issue.unit === "minutes") {
    return t("system:storageValidationMinutesRange", { min: issue.min, max: issue.max ?? 0 });
  }
  return t("system:storageValidationHoursRange", { min: issue.min, max: issue.max ?? 0 });
}

export function storageFieldError(
  t: TFunction,
  issues: StorageValidationIssue[] | undefined,
  fieldId: string,
): string | undefined {
  const issue = issues?.find((candidate) => candidate.fieldId === fieldId);
  return issue ? storageValidationMessage(t, issue) : undefined;
}
