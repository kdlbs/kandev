"use client";

import { Switch } from "@kandev/ui/switch";
import type { TFunction } from "i18next";
import { useTranslation } from "react-i18next";
import { settingsWithDockerAcknowledgement } from "@/hooks/domains/system/use-storage-maintenance";
import type { StorageCapabilities, StorageMaintenanceSettings } from "@/lib/types/system";
import { NumberField, SettingRow, SWITCH_TOUCH_TARGET_CLASS } from "./storage-policy-fields";
import { storageFieldError, type StorageValidationIssue } from "./storage-presets";
import { bytesToGigabytes, gigabytesToBytes } from "./storage-units";

function DockerBuildCacheFields({
  docker,
  savedDocker,
  disabledReason,
  updateDocker,
  issues,
  t,
}: {
  docker: StorageMaintenanceSettings["docker"];
  savedDocker: StorageMaintenanceSettings["docker"];
  disabledReason?: string;
  updateDocker: (docker: StorageMaintenanceSettings["docker"]) => void;
  issues?: StorageValidationIssue[];
  t: TFunction;
}) {
  return (
    <>
      <SettingRow
        title={t("system:storageDockerBuildCache")}
        description={t("system:storageDockerBuildCacheDescription")}
        help={t("system:storageDockerBuildCacheHelp")}
        control={
          <Switch
            checked={docker.build_cache_enabled}
            disabled={Boolean(disabledReason)}
            onCheckedChange={(build_cache_enabled) =>
              updateDocker({ ...docker, build_cache_enabled })
            }
            aria-label={t("system:storageCleanDockerBuildCacheAria")}
            data-testid="storage-docker-build-cache"
            data-settings-dirty={docker.build_cache_enabled !== savedDocker.build_cache_enabled}
            className={SWITCH_TOUCH_TARGET_CLASS}
          />
        }
      />
      <div className="grid min-w-0 grid-cols-1 gap-3 py-3 sm:grid-cols-2">
        <NumberField
          label={t("system:storageBuildCacheKeepLabel")}
          help={t("system:storageBuildCacheKeepHelp")}
          value={bytesToGigabytes(docker.build_cache_keep_bytes)}
          min={1}
          disabled={Boolean(disabledReason) || !docker.build_cache_enabled}
          onChange={(gigabytes) =>
            updateDocker({ ...docker, build_cache_keep_bytes: gigabytesToBytes(gigabytes) })
          }
          testId="storage-docker-build-cache-keep-bytes"
          compact
          isDirty={docker.build_cache_keep_bytes !== savedDocker.build_cache_keep_bytes}
          error={storageFieldError(t, issues, "storage-docker-build-cache-keep-bytes")}
        />
        <NumberField
          label={t("system:storageBuildCacheUnusedLabel")}
          help={t("system:storageBuildCacheUnusedHelp")}
          value={docker.build_cache_unused_hours}
          min={24}
          max={2562047}
          disabled={Boolean(disabledReason) || !docker.build_cache_enabled}
          onChange={(build_cache_unused_hours) =>
            updateDocker({ ...docker, build_cache_unused_hours })
          }
          testId="storage-docker-build-cache-unused-hours"
          compact
          isDirty={docker.build_cache_unused_hours !== savedDocker.build_cache_unused_hours}
          error={storageFieldError(t, issues, "storage-docker-build-cache-unused-hours")}
        />
      </div>
    </>
  );
}

function DockerImagesFields({
  docker,
  savedDocker,
  disabledReason,
  updateDocker,
  issues,
  t,
}: {
  docker: StorageMaintenanceSettings["docker"];
  savedDocker: StorageMaintenanceSettings["docker"];
  disabledReason?: string;
  updateDocker: (docker: StorageMaintenanceSettings["docker"]) => void;
  issues?: StorageValidationIssue[];
  t: TFunction;
}) {
  return (
    <>
      <SettingRow
        title={t("system:storageUnusedDockerImages")}
        description={t("system:storageUnusedImagesDescription")}
        help={t("system:storageUnusedImagesHelp")}
        control={
          <Switch
            checked={docker.unused_images_enabled}
            disabled={Boolean(disabledReason)}
            onCheckedChange={(unused_images_enabled) =>
              updateDocker({ ...docker, unused_images_enabled })
            }
            aria-label={t("system:storageCleanUnusedImagesAria")}
            data-testid="storage-docker-unused-images"
            data-settings-dirty={docker.unused_images_enabled !== savedDocker.unused_images_enabled}
            className={SWITCH_TOUCH_TARGET_CLASS}
          />
        }
      />
      <div className="grid min-w-0 grid-cols-1 gap-3 pb-3 sm:grid-cols-2">
        <NumberField
          label={t("system:storageUnusedImagesHoursLabel")}
          help={t("system:storageUnusedImagesHoursHelp")}
          value={docker.unused_images_hours}
          min={24}
          max={2562047}
          disabled={Boolean(disabledReason) || !docker.unused_images_enabled}
          onChange={(unused_images_hours) => updateDocker({ ...docker, unused_images_hours })}
          testId="storage-docker-unused-images-hours"
          compact
          isDirty={docker.unused_images_hours !== savedDocker.unused_images_hours}
          error={storageFieldError(t, issues, "storage-docker-unused-images-hours")}
        />
      </div>
    </>
  );
}

function KandevContainerRule({
  settings,
  savedSettings,
  pending,
  onChange,
  t,
}: {
  settings: StorageMaintenanceSettings;
  savedSettings: StorageMaintenanceSettings;
  pending: boolean;
  onChange: (settings: StorageMaintenanceSettings) => void;
  t: TFunction;
}) {
  return (
    <div className="border-t pt-2">
      <p className="pb-1 text-xs font-medium text-muted-foreground">
        {t("system:storageKandevRulesHeading")}
      </p>
      <SettingRow
        title={t("system:storageKandevContainers")}
        description={t("system:storageContainersDescription")}
        help={t("system:storageContainersHelp")}
        control={
          <Switch
            checked={settings.kandev_containers.enabled}
            disabled={pending}
            onCheckedChange={(enabled) => onChange({ ...settings, kandev_containers: { enabled } })}
            aria-label={t("system:storageCleanContainersAria")}
            data-testid="storage-kandev-containers-enabled"
            data-settings-dirty={
              settings.kandev_containers.enabled !== savedSettings.kandev_containers.enabled
            }
            className={SWITCH_TOUCH_TARGET_CLASS}
          />
        }
      />
    </div>
  );
}

function dockerDisabledReason(
  t: TFunction,
  capabilities: StorageCapabilities,
  docker: StorageMaintenanceSettings["docker"],
  pending: boolean,
  pendingReason?: string,
): string | undefined {
  if (pending) return pendingReason ?? t("system:storageActionPending");
  if (pendingReason) return pendingReason;
  if (!capabilities.docker_available) return t("system:storageDockerUnavailable");
  if (!docker.dedicated_daemon_acknowledged) return t("system:storageAcknowledgeDedicatedFirst");
  return undefined;
}

export function DockerRuleDetails({
  settings,
  savedSettings,
  capabilities,
  pending,
  pendingReason,
  onChange,
  issues,
  onOpenDedicated,
}: {
  settings: StorageMaintenanceSettings;
  savedSettings: StorageMaintenanceSettings;
  capabilities: StorageCapabilities;
  pending: boolean;
  pendingReason?: string;
  onChange: (settings: StorageMaintenanceSettings) => void;
  issues?: StorageValidationIssue[];
  onOpenDedicated: () => void;
}) {
  const { t } = useTranslation();
  const docker = settings.docker;
  const savedDocker = savedSettings.docker;
  const unavailable = capabilities.docker_available
    ? undefined
    : t("system:storageDockerUnavailable");
  const disabledReason = dockerDisabledReason(t, capabilities, docker, pending, pendingReason);
  const updateDocker = (next: StorageMaintenanceSettings["docker"]) =>
    onChange({ ...settings, docker: next });
  const dockerDirty = JSON.stringify(docker) !== JSON.stringify(savedDocker);
  return (
    <div className="space-y-1">
      <SettingRow
        title={t("system:storageDedicatedDaemon")}
        description={t("system:storageDedicatedDaemonDescription")}
        help={t("system:storageDedicatedDaemonHelp")}
        control={
          <Switch
            checked={docker.dedicated_daemon_acknowledged}
            disabled={pending || !capabilities.docker_available}
            onCheckedChange={(checked) => {
              if (checked) onOpenDedicated();
              else onChange(settingsWithDockerAcknowledgement(settings, false));
            }}
            aria-label={t("system:storageDedicatedDaemon")}
            data-testid="storage-docker-dedicated"
            data-settings-dirty={
              docker.dedicated_daemon_acknowledged !== savedDocker.dedicated_daemon_acknowledged
            }
            className={SWITCH_TOUCH_TARGET_CLASS}
          />
        }
      />
      {unavailable && (
        <p className="py-2 text-xs text-amber-600">{t("system:storageDockerUnavailableNotice")}</p>
      )}
      <DockerBuildCacheFields
        docker={docker}
        savedDocker={savedDocker}
        disabledReason={disabledReason}
        updateDocker={updateDocker}
        issues={issues}
        t={t}
      />
      <DockerImagesFields
        docker={docker}
        savedDocker={savedDocker}
        disabledReason={disabledReason}
        updateDocker={updateDocker}
        issues={issues}
        t={t}
      />
      {disabledReason && <p className="pb-2 text-xs text-muted-foreground">{disabledReason}</p>}
      <KandevContainerRule
        settings={settings}
        savedSettings={savedSettings}
        pending={pending}
        onChange={onChange}
        t={t}
      />
      {dockerDirty && <span className="sr-only">{t("system:storageRuleDirty")}</span>}
    </div>
  );
}
