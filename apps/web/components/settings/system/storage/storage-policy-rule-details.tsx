"use client";

import { Switch } from "@kandev/ui/switch";
import { IconTrash } from "@tabler/icons-react";
import { useTranslation } from "react-i18next";
import type { StorageMaintenanceSettings } from "@/lib/types/system";
import { StorageActionButton } from "./storage-action-button";
import { NumberField, SettingRow, SWITCH_TOUCH_TARGET_CLASS } from "./storage-policy-fields";
import { storageFieldError, type StorageValidationIssue } from "./storage-presets";
import { StorageWorkspaceDependencySettings } from "./storage-workspace-dependency-settings";

export function WorkspacesRuleDetails({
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
    <div className="space-y-1">
      <SettingRow
        title={t("system:storageOrphanWorkspaces")}
        description={t("system:storageOrphanWorkspacesDescription")}
        help={t("system:storageOrphanWorkspacesHelp")}
        control={
          <Switch
            checked={settings.workspaces.enabled}
            disabled={pending}
            onCheckedChange={(enabled) =>
              onChange({ ...settings, workspaces: { ...settings.workspaces, enabled } })
            }
            aria-label={t("system:storageCleanOrphanWorkspacesAria")}
            data-testid="storage-orphan-workspaces-enabled"
            data-settings-dirty={settings.workspaces.enabled !== savedSettings.workspaces.enabled}
            className={SWITCH_TOUCH_TARGET_CLASS}
          />
        }
      />
      <div className="grid min-w-0 grid-cols-1 gap-3 py-3 sm:grid-cols-2">
        <NumberField
          label={t("system:storageOrphanGraceLabel")}
          help={t("system:storageOrphanGraceHelp")}
          value={settings.orphan_grace_hours}
          min={24}
          max={2160}
          disabled={pending || !settings.workspaces.enabled}
          onChange={(orphan_grace_hours) => onChange({ ...settings, orphan_grace_hours })}
          testId="storage-orphan-grace"
          compact
          isDirty={settings.orphan_grace_hours !== savedSettings.orphan_grace_hours}
          error={storageFieldError(t, issues, "storage-orphan-grace")}
        />
      </div>
    </div>
  );
}

export function TemporaryRuleDetails({
  settings,
  savedSettings,
  pending,
  pendingReason,
  reviewDisabledReason,
  onChange,
  onCleanTemporaryArtifacts,
}: {
  settings: StorageMaintenanceSettings;
  savedSettings: StorageMaintenanceSettings;
  pending: boolean;
  pendingReason?: string;
  reviewDisabledReason?: string;
  onChange: (settings: StorageMaintenanceSettings) => void;
  onCleanTemporaryArtifacts?: () => void;
}) {
  const { t } = useTranslation();
  const enabled = settings.temporary_artifacts?.enabled ?? false;
  const savedEnabled = savedSettings.temporary_artifacts?.enabled ?? false;
  const cleanupDisabledReason = pending
    ? (pendingReason ?? t("system:storageActionPending"))
    : (pendingReason ?? reviewDisabledReason);
  return (
    <div className="space-y-1">
      <SettingRow
        title={t("system:storageCleanStaleTemporaryArtifacts")}
        description={t("system:storageTemporaryArtifactsPolicySummary")}
        help={t("system:storageTemporaryArtifactsPolicyHelp")}
        control={
          <div
            className="flex items-center justify-center [@media(pointer:coarse)]:h-11 [@media(pointer:coarse)]:w-11 [@media(pointer:coarse)]:cursor-pointer"
            data-testid="storage-temporary-artifacts-enabled-target"
            onClick={(event) => {
              if (event.target !== event.currentTarget) return;
              onChange({ ...settings, temporary_artifacts: { enabled: !enabled } });
            }}
          >
            <Switch
              checked={enabled}
              disabled={pending}
              onCheckedChange={(nextEnabled) =>
                onChange({ ...settings, temporary_artifacts: { enabled: nextEnabled } })
              }
              aria-label={t("system:storageCleanStaleTemporaryArtifacts")}
              data-testid="storage-temporary-artifacts-enabled"
              data-settings-dirty={enabled !== savedEnabled}
              className={SWITCH_TOUCH_TARGET_CLASS}
            />
          </div>
        }
      />
      <div className="space-y-1 pb-3 text-xs text-muted-foreground">
        <p>{t("system:storageTemporaryArtifactsPolicyQuarantine")}</p>
      </div>
      {onCleanTemporaryArtifacts && (
        <StorageActionButton
          variant="outline"
          disabledReason={cleanupDisabledReason}
          onClick={onCleanTemporaryArtifacts}
          data-testid="storage-policy-temporary-artifacts-clean"
        >
          <IconTrash className="size-4" /> {t("system:storageReviewCleanup")}
        </StorageActionButton>
      )}
    </div>
  );
}

export function DependenciesRuleDetails({
  settings,
  savedSettings,
  pending,
  pendingReason,
  reviewDisabledReason,
  onChange,
  onCleanDependencies,
}: {
  settings: StorageMaintenanceSettings;
  savedSettings: StorageMaintenanceSettings;
  pending: boolean;
  pendingReason?: string;
  reviewDisabledReason?: string;
  onChange: (settings: StorageMaintenanceSettings) => void;
  onCleanDependencies?: () => void;
}) {
  return (
    <StorageWorkspaceDependencySettings
      settings={settings}
      savedSettings={savedSettings}
      pending={pending}
      pendingReason={pendingReason}
      reviewDisabledReason={reviewDisabledReason}
      onChange={onChange}
      onCleanDependencies={onCleanDependencies}
    />
  );
}

export function QuarantineRuleDetails({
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
    <div className="grid min-w-0 grid-cols-1 gap-3 sm:grid-cols-2">
      <NumberField
        label={t("system:storageQuarantineRetentionLabel")}
        help={t("system:storageQuarantineRetentionHelp")}
        value={settings.quarantine_retention_hours}
        min={24}
        max={2160}
        disabled={pending}
        onChange={(quarantine_retention_hours) =>
          onChange({ ...settings, quarantine_retention_hours })
        }
        testId="storage-quarantine-retention"
        compact
        isDirty={settings.quarantine_retention_hours !== savedSettings.quarantine_retention_hours}
        error={storageFieldError(t, issues, "storage-quarantine-retention")}
      />
    </div>
  );
}
