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

const SWITCH_TOUCH_CLASS =
  "max-md:!h-11 max-md:!w-11 max-md:!bg-transparent max-md:justify-start max-md:pl-[10px] [@media(pointer:coarse)]:!h-11 [@media(pointer:coarse)]:!w-11 [@media(pointer:coarse)]:!bg-transparent [@media(pointer:coarse)]:justify-start [@media(pointer:coarse)]:pl-[10px] before:absolute before:left-2 before:top-1/2 before:h-[16.6px] before:w-7 before:-translate-y-1/2 before:rounded-full before:bg-input before:content-[''] data-checked:before:bg-primary dark:data-unchecked:before:bg-input/80 [&_[data-slot=switch-thumb]]:z-10";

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
          isDirty={isDirty(settings, savedSettings, (value) => value.go_cache.max_bytes)}
          error={storageFieldError(t, issues, "storage-go-cache-max")}
        />
      </div>
      <p className="pb-3 text-xs text-muted-foreground" data-testid="storage-go-cache-goal">
        <span className="hidden md:inline">
          {t("system:storageGoCacheGoalLong", { size: targetLabel })}
        </span>
        <span className="md:hidden">
          {t("system:storageGoCacheGoalShort", { size: targetLabel })}
        </span>
      </p>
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
            className={SWITCH_TOUCH_CLASS}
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
  adoptionPath,
  setAdoptionPath,
  pending,
  pendingReason,
  enabled,
  onOpenAdoption,
  advancedOpen,
  setAdvancedOpen,
}: {
  adoptionPath: string;
  setAdoptionPath: (path: string) => void;
  pending: boolean;
  pendingReason?: string;
  enabled: boolean;
  onOpenAdoption: () => void;
  advancedOpen: boolean;
  setAdvancedOpen: (open: boolean) => void;
}) {
  const { t } = useTranslation();
  return (
    <>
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
      <div
        id="storage-go-cache-advanced-content"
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
    </>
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
      {capabilities.go_cache_adoption_available && (
        <GoCacheAdvanced
          adoptionPath={adoptionPath}
          setAdoptionPath={setAdoptionPath}
          pending={pending}
          pendingReason={pendingReason}
          enabled={settings.go_cache.enabled}
          onOpenAdoption={onOpenAdoption}
          advancedOpen={advancedOpen}
          setAdvancedOpen={setAdvancedOpen}
        />
      )}
      {onReviewCleanup && (
        <div className="pt-3">
          <StorageActionButton
            variant="outline"
            disabledReason={reviewDisabled}
            onClick={() => onReviewCleanup(["go_cache"])}
            data-testid="storage-go-cache-review-cleanup"
          >
            <IconTrash className="size-4" /> {t("system:storageReviewCleanup")}
          </StorageActionButton>
        </div>
      )}
    </div>
  );
}
