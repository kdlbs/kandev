"use client";

import { Button } from "@kandev/ui/button";
import { Switch } from "@kandev/ui/switch";
import { IconChevronRight, IconTrash } from "@tabler/icons-react";
import { useTranslation } from "react-i18next";
import type { StorageCapabilities, StorageMaintenanceSettings } from "@/lib/types/system";
import { StorageAdoptionField } from "./storage-adoption-field";
import { StorageActionButton } from "./storage-action-button";
import { NumberField, SettingRow, SWITCH_TOUCH_TARGET_CLASS } from "./storage-policy-fields";
import {
  storageFieldError,
  storageGoCacheTargetBytes,
  type StorageValidationIssue,
} from "./storage-presets";
import { bytesToGigabytes, formatGigabytes, gigabytesToBytes } from "./storage-units";

function isDirty(
  settings: StorageMaintenanceSettings,
  saved: StorageMaintenanceSettings,
  select: (value: StorageMaintenanceSettings) => unknown,
): boolean {
  return !Object.is(select(settings), select(saved));
}

function GoCacheManagement({
  settings,
  savedSettings,
  capabilities,
  pending,
  onChange,
  issues,
}: {
  settings: StorageMaintenanceSettings;
  savedSettings: StorageMaintenanceSettings;
  capabilities: StorageCapabilities;
  pending: boolean;
  onChange: (settings: StorageMaintenanceSettings) => void;
  issues?: StorageValidationIssue[];
}) {
  const { t } = useTranslation();
  const thresholdError = storageFieldError(t, issues, "storage-go-cache-max");
  const goal = storageGoCacheTargetBytes(settings.go_cache.max_bytes);
  const targetLabel = formatGigabytes(goal).replace(/\s*GB$/, " GB");
  return (
    <>
      <SettingRow
        title={t("system:storageGoCacheManage")}
        description={t("system:storageManagedGoCacheDescription", {
          path: capabilities.managed_go_cache_path,
        })}
        help={t("system:storageManagedGoCacheHelp")}
        helpTestId="storage-go-cache-enabled-help"
        control={
          <Switch
            checked={settings.go_cache.enabled}
            disabled={pending}
            onCheckedChange={(enabled) =>
              onChange({ ...settings, go_cache: { ...settings.go_cache, enabled } })
            }
            aria-label={t("system:storageEnableManagedGoCacheAria")}
            data-testid="storage-go-cache-enabled"
            data-settings-dirty={settings.go_cache.enabled !== savedSettings.go_cache.enabled}
            className={SWITCH_TOUCH_TARGET_CLASS}
          />
        }
      />
      <div className="grid min-w-0 grid-cols-1 gap-3 py-3 sm:grid-cols-2">
        <div className="min-w-0 sm:col-span-2">
          <NumberField
            label={t("system:storageGoCacheStartAboveLabel")}
            help={t("system:storageGoCacheMaxHelp")}
            value={bytesToGigabytes(settings.go_cache.max_bytes)}
            min={1}
            disabled={pending || !settings.go_cache.enabled}
            onChange={(gigabytes) =>
              onChange({
                ...settings,
                go_cache: { ...settings.go_cache, max_bytes: gigabytesToBytes(gigabytes) },
              })
            }
            testId="storage-go-cache-max"
            compact
            isDirty={isDirty(settings, savedSettings, (value) => value.go_cache.max_bytes)}
            error={thresholdError}
          />
        </div>
      </div>
      {!thresholdError && (
        <p className="pb-3 text-xs text-muted-foreground" data-testid="storage-go-cache-goal">
          <span className="hidden md:inline">
            {t("system:storageGoCacheGoalLong", { size: targetLabel })}
          </span>
          <span className="md:hidden">
            {t("system:storageGoCacheGoalShort", { size: targetLabel })}
          </span>
        </p>
      )}
    </>
  );
}

function GoCacheBusyRow({
  settings,
  savedSettings,
  pending,
  onChange,
}: {
  settings: StorageMaintenanceSettings;
  savedSettings: StorageMaintenanceSettings;
  pending: boolean;
  onChange: (settings: StorageMaintenanceSettings) => void;
}) {
  const { t } = useTranslation();
  return (
    <>
      <SettingRow
        title={t("system:storageGoCacheBusyLabel")}
        description={t("system:storageGoCacheAllowBusyDescription")}
        help={t("system:storageGoCacheAllowBusyHelp")}
        helpTestId="storage-go-cache-allow-busy-help"
        control={
          <Switch
            checked={settings.go_cache.allow_cleanup_while_busy}
            disabled={pending}
            onCheckedChange={(allow_cleanup_while_busy) =>
              onChange({
                ...settings,
                go_cache: { ...settings.go_cache, allow_cleanup_while_busy },
              })
            }
            aria-label={t("system:storageGoCacheBusyLabel")}
            data-testid="storage-go-cache-allow-busy"
            data-settings-dirty={isDirty(
              settings,
              savedSettings,
              (value) => value.go_cache.allow_cleanup_while_busy,
            )}
            className={SWITCH_TOUCH_TARGET_CLASS}
          />
        }
      />
      <p
        className="py-2 text-sm text-amber-700 dark:text-amber-400"
        data-testid="storage-go-cache-busy-warning"
      >
        {t("system:storageGoCacheBusyRisk")}
      </p>
    </>
  );
}

function GoCacheAdvanced({
  pending,
  advancedOpen,
  setAdvancedOpen,
}: {
  pending: boolean;
  advancedOpen: boolean;
  setAdvancedOpen: (open: boolean) => void;
}) {
  const { t } = useTranslation();
  return (
    <Button
      type="button"
      variant="ghost"
      aria-expanded={advancedOpen}
      aria-controls="storage-go-cache-advanced-content"
      onClick={() => setAdvancedOpen(!advancedOpen)}
      disabled={pending}
      data-testid="storage-go-cache-advanced"
      className="h-7 min-h-7 cursor-pointer px-0 text-xs max-md:h-11 max-md:min-h-11 [@media(pointer:coarse)]:h-11 [@media(pointer:coarse)]:min-h-11"
    >
      <IconChevronRight
        className={`size-3.5 transition-transform ${advancedOpen ? "rotate-90" : ""}`}
        aria-hidden="true"
      />
      {t("system:storageAdvancedOptions")}
    </Button>
  );
}

function GoCacheAdoptionContent({
  adoptionPath,
  setAdoptionPath,
  pending,
  pendingReason,
  enabled,
  onOpenAdoption,
  advancedOpen,
}: {
  adoptionPath: string;
  setAdoptionPath: (path: string) => void;
  pending: boolean;
  pendingReason?: string;
  enabled: boolean;
  onOpenAdoption: () => void;
  advancedOpen: boolean;
}) {
  return (
    <div
      id="storage-go-cache-advanced-content"
      className="min-w-0 pt-2"
      hidden={!advancedOpen}
      data-testid="storage-go-cache-advanced-content"
    >
      <StorageAdoptionField
        path={adoptionPath}
        setPath={setAdoptionPath}
        pending={pending}
        pendingReason={pendingReason}
        enabled={enabled}
        onOpen={onOpenAdoption}
      />
    </div>
  );
}

export function GoRuleDetails({
  settings,
  savedSettings,
  capabilities,
  pending,
  pendingReason,
  reviewDisabledReason,
  onChange,
  issues,
  onReviewCleanup,
  adoptionPath,
  setAdoptionPath,
  onOpenAdoption,
  advancedOpen,
  setAdvancedOpen,
}: {
  settings: StorageMaintenanceSettings;
  savedSettings: StorageMaintenanceSettings;
  capabilities: StorageCapabilities;
  pending: boolean;
  pendingReason?: string;
  reviewDisabledReason?: string;
  onChange: (settings: StorageMaintenanceSettings) => void;
  issues?: StorageValidationIssue[];
  onReviewCleanup?: (resources: string[]) => void;
  adoptionPath: string;
  setAdoptionPath: (path: string) => void;
  onOpenAdoption: () => void;
  advancedOpen: boolean;
  setAdvancedOpen: (open: boolean) => void;
}) {
  const { t } = useTranslation();
  const reviewDisabled = pending
    ? (pendingReason ?? t("system:storageActionPending"))
    : (pendingReason ?? reviewDisabledReason);
  return (
    <div className="min-w-0 space-y-1">
      <GoCacheManagement
        settings={settings}
        savedSettings={savedSettings}
        capabilities={capabilities}
        pending={pending}
        onChange={onChange}
        issues={issues}
      />
      <GoCacheBusyRow
        settings={settings}
        savedSettings={savedSettings}
        pending={pending}
        onChange={onChange}
      />
      <div className="flex flex-col gap-1 pt-3 md:flex-row md:items-center md:justify-between">
        {capabilities.go_cache_adoption_available && (
          <GoCacheAdvanced
            pending={pending}
            advancedOpen={advancedOpen}
            setAdvancedOpen={setAdvancedOpen}
          />
        )}
        {onReviewCleanup && (
          <StorageActionButton
            variant="outline"
            focusId="storage-go-cache-review-cleanup"
            disabledReason={reviewDisabled}
            onClick={() => onReviewCleanup(["go_cache"])}
            data-testid="storage-go-cache-review-cleanup"
          >
            <IconTrash className="size-4" /> {t("system:storageReviewCleanup")}
          </StorageActionButton>
        )}
      </div>
      {capabilities.go_cache_adoption_available && (
        <GoCacheAdoptionContent
          adoptionPath={adoptionPath}
          setAdoptionPath={setAdoptionPath}
          pending={pending}
          pendingReason={pendingReason}
          enabled={settings.go_cache.enabled}
          onOpenAdoption={onOpenAdoption}
          advancedOpen={advancedOpen}
        />
      )}
    </div>
  );
}
