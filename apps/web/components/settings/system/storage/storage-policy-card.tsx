"use client";

import { useEffect, useRef, useState } from "react";
import { Card, CardContent } from "@kandev/ui/card";
import { Switch } from "@kandev/ui/switch";
import { useTranslation } from "react-i18next";
import type { StorageCapabilities, StorageMaintenanceSettings } from "@/lib/types/system";
import { SettingsTarget } from "../../settings-target";
import { SYSTEM_SETTINGS_TARGETS } from "@/lib/settings-discovery/catalog/system";
import { NumberField, SWITCH_TOUCH_TARGET_CLASS } from "./storage-policy-fields";
import { PolicyRules, type PolicyRulesProps } from "./storage-policy-card-rules";
import { PresetSelector } from "./storage-policy-disclosure";
import { StorageSettingHelp } from "./storage-setting-help";
import {
  applyStoragePreset,
  matchingStoragePreset,
  storageFieldError,
  storageFormatDuration,
  storageFormatMinutes,
  storageTiming,
  validateStorageSettings,
  type StoragePresetId,
  type StorageRuleId,
  type StorageRuleSection,
  type StorageValidationIssue,
} from "./storage-presets";

export type { StorageRuleId };

export interface StorageRuleSizes {
  goCache?: number;
  workspaces?: number;
  docker?: number;
  temporaryArtifacts?: number;
  quarantine?: number;
}

export interface StoragePolicyCardProps {
  settings: StorageMaintenanceSettings;
  savedSettings: StorageMaintenanceSettings;
  capabilities: StorageCapabilities;
  pending: boolean;
  pendingReason?: string;
  onChange: (settings: StorageMaintenanceSettings) => void;
  onAdopt: (path: string) => Promise<void>;
  onCleanDependencies?: () => void;
  onCleanTemporaryArtifacts?: () => void;
  onReviewCleanup?: (resources: string[]) => void;
  sizes?: StorageRuleSizes;
  validationIssues?: StorageValidationIssue[];
  revealIssue?: { fieldId: string; sectionId: StorageRuleSection; nonce: number } | null;
  reviewDisabledReason?: string;
  resetRevision?: number;
}

export type PolicySectionProps = Pick<
  StoragePolicyCardProps,
  | "settings"
  | "savedSettings"
  | "capabilities"
  | "onChange"
  | "pending"
  | "pendingReason"
  | "validationIssues"
  | "sizes"
  | "onReviewCleanup"
  | "reviewDisabledReason"
>;

function PolicySummary({
  settings,
  savedSettings,
}: {
  settings: StorageMaintenanceSettings;
  savedSettings: StorageMaintenanceSettings;
}) {
  const { t } = useTranslation();
  const timing = storageTiming(settings);
  const savedTiming = storageTiming(savedSettings);
  const timingsChanged = JSON.stringify(timing) !== JSON.stringify(savedTiming);
  const scheduleSummary = settings.enabled
    ? t("system:storageScheduleSummary", {
        interval: storageFormatDuration(t, settings.check_interval_hours),
        idle: storageFormatMinutes(t, settings.idle_for_minutes),
        quarantine: storageFormatDuration(t, settings.quarantine_retention_hours),
      })
    : t("system:storageScheduleOffSummary", {
        quarantine: storageFormatDuration(t, settings.quarantine_retention_hours),
      });
  const draftSummary = t("system:storagePresetDraftSummary", {
    interval: storageFormatDuration(t, settings.check_interval_hours),
    idle: storageFormatMinutes(t, settings.idle_for_minutes),
    orphan: storageFormatDuration(t, settings.orphan_grace_hours),
    quarantine: storageFormatDuration(t, settings.quarantine_retention_hours),
  });
  return (
    <>
      <p className="text-xs text-muted-foreground" data-testid="storage-schedule-summary">
        {scheduleSummary}
      </p>
      {timingsChanged && (
        <p className="text-xs text-muted-foreground" data-testid="storage-preset-draft-summary">
          {draftSummary}
        </p>
      )}
    </>
  );
}

function CustomSchedule({
  settings,
  savedSettings,
  pending,
  onChange,
  issues,
}: {
  settings: StorageMaintenanceSettings;
  savedSettings: StorageMaintenanceSettings;
  pending: boolean;
  onChange: (settings: StorageMaintenanceSettings) => void;
  issues?: StorageValidationIssue[];
}) {
  const { t } = useTranslation();
  return (
    <div
      className="grid min-w-0 grid-cols-1 gap-3 rounded-md border p-3 sm:grid-cols-2"
      data-testid="storage-custom-schedule"
    >
      <NumberField
        label={t("system:storageCheckIntervalLabel")}
        help={t("system:storageCheckIntervalHelp")}
        value={settings.check_interval_hours}
        min={1}
        max={168}
        disabled={pending}
        onChange={(check_interval_hours) => onChange({ ...settings, check_interval_hours })}
        testId="storage-check-interval"
        isDirty={settings.check_interval_hours !== savedSettings.check_interval_hours}
        error={storageFieldError(t, issues, "storage-check-interval")}
      />
      <NumberField
        label={t("system:storageIdleLabel")}
        help={t("system:storageIdleHelp")}
        value={settings.idle_for_minutes}
        min={1}
        max={1440}
        disabled={pending}
        onChange={(idle_for_minutes) => onChange({ ...settings, idle_for_minutes })}
        testId="storage-idle-period"
        isDirty={settings.idle_for_minutes !== savedSettings.idle_for_minutes}
        error={storageFieldError(t, issues, "storage-idle-period")}
      />
    </div>
  );
}

function usePresetSelection(
  settings: StorageMaintenanceSettings,
  savedSettings: StorageMaintenanceSettings,
  resetRevision?: number,
) {
  const savedTimingKey = JSON.stringify(storageTiming(savedSettings));
  const timingKey = JSON.stringify(storageTiming(settings));
  const [preset, setPreset] = useState<StoragePresetId>(() => matchingStoragePreset(savedSettings));
  const previousTiming = useRef(timingKey);
  const previousSavedTiming = useRef(savedTimingKey);
  const previousResetRevision = useRef(resetRevision);
  useEffect(() => {
    if (resetRevision !== previousResetRevision.current) {
      previousResetRevision.current = resetRevision;
      previousSavedTiming.current = savedTimingKey;
      previousTiming.current = timingKey;
      setPreset(matchingStoragePreset(savedSettings));
      return;
    }
    if (savedTimingKey !== previousSavedTiming.current) {
      previousSavedTiming.current = savedTimingKey;
      previousTiming.current = timingKey;
      setPreset(matchingStoragePreset(savedSettings));
      return;
    }
    if (timingKey === previousTiming.current) return;
    previousTiming.current = timingKey;
    setPreset("custom");
  }, [resetRevision, savedSettings, savedTimingKey, timingKey]);
  const choosePreset = (choice: StoragePresetId) => {
    const next = applyStoragePreset(settings, choice);
    previousTiming.current = JSON.stringify(storageTiming(next));
    setPreset(choice);
    return next;
  };
  return { preset, choosePreset };
}

function PolicyCardHeader({
  settings,
  savedSettings,
  pending,
  onChange,
  issues,
  resetRevision,
}: Pick<
  StoragePolicyCardProps,
  "settings" | "savedSettings" | "pending" | "onChange" | "validationIssues" | "resetRevision"
> & { issues?: StorageValidationIssue[] }) {
  const { t } = useTranslation();
  const { preset, choosePreset } = usePresetSelection(settings, savedSettings, resetRevision);
  return (
    <SettingsTarget
      targetId={SYSTEM_SETTINGS_TARGETS.storageSchedule}
      className="min-w-0 space-y-3 max-md:space-y-1.5"
    >
      <div className="grid min-w-0 grid-cols-1 items-center gap-y-1 lg:grid-cols-[minmax(0,1fr)_auto] lg:gap-x-3 lg:gap-y-3">
        <span className="flex min-w-0 items-center gap-1.5 lg:col-start-1 lg:row-start-1">
          <h2 className="text-sm font-semibold">{t("system:storageAutomaticCleanup")}</h2>
          <StorageSettingHelp
            label={t("system:storageAutomaticCleanup")}
            testId="storage-scheduling-help"
            compact
          >
            {t("system:storageScheduledMaintenanceHelp")}
          </StorageSettingHelp>
          <Switch
            checked={settings.enabled}
            disabled={pending}
            onCheckedChange={(enabled) => onChange({ ...settings, enabled })}
            aria-label={t("system:storageAutomaticCleanup")}
            data-testid="storage-scheduling-enabled"
            data-settings-dirty={settings.enabled !== savedSettings.enabled}
            className={SWITCH_TOUCH_TARGET_CLASS}
          />
        </span>
        <div className="space-y-1.5 lg:col-span-2 lg:row-start-2">
          <PolicySummary settings={settings} savedSettings={savedSettings} />
        </div>
        <div className="lg:col-start-2 lg:row-start-1">
          <PresetSelector
            preset={preset}
            pending={pending}
            onChange={(choice) => onChange(choosePreset(choice))}
          />
        </div>
      </div>
      {preset === "custom" && (
        <CustomSchedule
          settings={settings}
          savedSettings={savedSettings}
          pending={pending}
          onChange={onChange}
          issues={issues}
        />
      )}
    </SettingsTarget>
  );
}

export type StoragePolicyCardContentProps = Omit<
  StoragePolicyCardProps,
  "onAdopt" | "validationIssues" | "revealIssue"
> & {
  settings: StorageMaintenanceSettings;
  issues?: StorageValidationIssue[];
  openRules: ReadonlySet<StorageRuleId>;
  toggleRule: (rule: StorageRuleId) => void;
  advancedOpen: boolean;
  setAdvancedOpen: (open: boolean) => void;
  adoptionPath: string;
  setAdoptionPath: (path: string) => void;
  onOpenAdoption: () => void;
  onOpenDedicated: () => void;
  allDiskUsageExpanded?: boolean;
  onToggleAllDiskUsage?: () => void;
};

export function StoragePolicyCardContent({
  settings,
  savedSettings,
  capabilities,
  pending,
  pendingReason,
  onChange,
  issues,
  sizes,
  openRules,
  toggleRule,
  advancedOpen,
  setAdvancedOpen,
  adoptionPath,
  setAdoptionPath,
  onOpenAdoption,
  onOpenDedicated,
  onCleanDependencies,
  onCleanTemporaryArtifacts,
  onReviewCleanup,
  reviewDisabledReason,
  resetRevision,
  allDiskUsageExpanded,
  onToggleAllDiskUsage,
}: StoragePolicyCardContentProps) {
  const policyCardDirty = JSON.stringify(settings) !== JSON.stringify(savedSettings);
  const rulesProps: PolicyRulesProps = {
    settings,
    savedSettings,
    capabilities,
    pending,
    pendingReason,
    onChange,
    issues,
    sizes,
    openRules,
    toggleRule,
    advancedOpen,
    setAdvancedOpen,
    adoptionPath,
    setAdoptionPath,
    onOpenAdoption,
    onOpenDedicated,
    onCleanDependencies,
    onCleanTemporaryArtifacts,
    onReviewCleanup,
    reviewDisabledReason,
    allDiskUsageExpanded,
    onToggleAllDiskUsage,
  };
  return (
    <Card
      className="min-w-0 max-md:py-3"
      data-testid="storage-policy-card"
      data-settings-dirty={policyCardDirty}
    >
      <CardContent className="min-w-0 space-y-3 p-3 max-md:space-y-2 max-md:pt-1">
        <PolicyCardHeader
          settings={settings}
          savedSettings={savedSettings}
          pending={pending}
          onChange={onChange}
          issues={issues}
          resetRevision={resetRevision}
        />
        <PolicyRules {...rulesProps} />
      </CardContent>
    </Card>
  );
}

export function validatePolicyDraft(draft: StorageMaintenanceSettings): StorageValidationIssue[] {
  return validateStorageSettings(draft);
}
