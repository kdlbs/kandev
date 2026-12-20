"use client";

import type { KeyboardEvent, ReactNode } from "react";
import { Button } from "@kandev/ui/button";
import { IconChevronDown } from "@tabler/icons-react";
import type { TFunction } from "i18next";
import { useTranslation } from "react-i18next";
import type { StorageCapabilities, StorageMaintenanceSettings } from "@/lib/types/system";
import { SettingsTarget } from "../../settings-target";
import { useExpandOnSettingsTarget } from "../../workflow-card-disclosure";
import { storageSettingsTarget } from "@/lib/settings-discovery/catalog/system";
import { storageFormatDuration, type StoragePresetId, type StorageRuleId } from "./storage-presets";
import { formatGigabytes } from "./storage-units";

const RULE_OFF_KEY = "system:storageRuleOff";

export interface RuleSummaryValues {
  goStatus: string;
  workspaceStatus: string;
  dockerStatus: string;
  dependencyStatus: string;
  temporaryStatus: string;
  quarantineStatus: string;
}

function dockerRuleStatus(
  t: TFunction,
  settings: StorageMaintenanceSettings,
  capabilities: StorageCapabilities,
): string {
  if (!capabilities.docker_available) return t("system:storageDockerUnavailableShort");
  if (!settings.docker.dedicated_daemon_acknowledged) return t(RULE_OFF_KEY);
  const build = settings.docker.build_cache_enabled;
  const images = settings.docker.unused_images_enabled;
  if (build && images) return t("system:storageDockerBuildAndImages");
  if (build) return t("system:storageDockerBuildOnly");
  if (images) return t("system:storageDockerImagesOnly");
  if (settings.kandev_containers.enabled) return t("system:storageKandevContainers");
  return t(RULE_OFF_KEY);
}

export function storageRuleSummaries(
  t: TFunction,
  settings: StorageMaintenanceSettings,
  capabilities: StorageCapabilities,
): RuleSummaryValues {
  const goStatus = settings.go_cache.enabled
    ? t("system:storageCleanAbove", { size: formatGigabytes(settings.go_cache.max_bytes) })
    : t(RULE_OFF_KEY);
  const workspaceStatus = settings.workspaces.enabled
    ? t("system:storageAfterDuration", {
        duration: storageFormatDuration(t, settings.orphan_grace_hours),
      })
    : t(RULE_OFF_KEY);
  const dependencyStatus = settings.workspaces.dependency_cleanup_enabled
    ? t("system:storageArchivedWorkspaces")
    : t(RULE_OFF_KEY);
  const temporaryStatus = settings.temporary_artifacts?.enabled
    ? t("system:storageTemporaryAfter24Hours")
    : t(RULE_OFF_KEY);
  const quarantineStatus = t("system:storageKeepFor", {
    duration: storageFormatDuration(t, settings.quarantine_retention_hours),
  });
  return {
    goStatus,
    workspaceStatus,
    dockerStatus: dockerRuleStatus(t, settings, capabilities),
    dependencyStatus,
    temporaryStatus,
    quarantineStatus,
  };
}

export function RuleDisclosure({
  id,
  label,
  summary,
  size,
  dirty,
  open,
  onToggle,
  children,
}: {
  id: StorageRuleId;
  label: string;
  summary: string;
  size?: string;
  dirty: boolean;
  open: boolean;
  onToggle: () => void;
  children: ReactNode;
}) {
  const targetId = storageSettingsTarget(id);
  useExpandOnSettingsTarget(targetId, () => {
    if (!open) onToggle();
  });
  const contentId = `storage-rule-${id}-content`;
  const content = (
    <div
      className="min-w-0 border-b last:border-b-0 md:pr-16"
      data-testid={`storage-rule-${id}`}
      data-settings-dirty={dirty}
    >
      <button
        type="button"
        aria-expanded={open}
        aria-controls={contentId}
        onClick={onToggle}
        data-testid={`storage-rule-${id}-trigger`}
        className="flex min-h-11 w-full min-w-0 cursor-pointer items-center justify-between gap-3 py-1 text-left text-sm focus-visible:ring-2 focus-visible:ring-ring focus-visible:outline-none md:min-h-7"
      >
        <span className="flex min-w-0 flex-1 flex-col gap-0.5 md:flex-row md:items-center md:justify-between md:gap-3">
          <span className="flex min-w-0 items-center gap-2 font-medium">
            <span className="min-w-0 break-words">{label}</span>
            {dirty && (
              <span
                className="inline-block size-1.5 shrink-0 rounded-full bg-primary"
                aria-hidden="true"
              />
            )}
          </span>
          <span className="flex min-w-0 flex-wrap items-center gap-x-2 gap-y-0.5 text-xs text-muted-foreground md:flex-1 md:justify-end">
            <span className="shrink-0 whitespace-nowrap">{summary}</span>
            {size && <span className="shrink-0 tabular-nums">{size}</span>}
          </span>
        </span>
        <IconChevronDown
          className={`size-4 shrink-0 text-muted-foreground transition-transform ${open ? "rotate-180" : ""}`}
          aria-hidden="true"
        />
      </button>
      {open && (
        <div
          id={contentId}
          className="min-w-0 border-s border-border pb-3 ps-3 md:ps-4"
          data-testid={contentId}
        >
          {children}
        </div>
      )}
    </div>
  );
  return targetId ? <SettingsTarget targetId={targetId}>{content}</SettingsTarget> : content;
}

const PRESET_CHOICES: { id: StoragePresetId; labelKey: string }[] = [
  { id: "conservative", labelKey: "system:storagePresetConservative" },
  { id: "balanced", labelKey: "system:storagePresetBalanced" },
  { id: "aggressive", labelKey: "system:storagePresetAggressive" },
  { id: "custom", labelKey: "system:storagePresetCustom" },
];

const PRESET_KEYS = new Set(["ArrowLeft", "ArrowRight", "ArrowUp", "ArrowDown", "Home", "End"]);

export function PresetSelector({
  preset,
  pending,
  onChange,
}: {
  preset: StoragePresetId;
  pending: boolean;
  onChange: (preset: StoragePresetId) => void;
}) {
  const { t } = useTranslation();
  const selectAt = (index: number, currentTarget: HTMLElement) => {
    const next = PRESET_CHOICES[index];
    onChange(next.id);
    const group = currentTarget.closest('[role="radiogroup"]');
    group?.querySelector<HTMLButtonElement>(`[data-testid="storage-preset-${next.id}"]`)?.focus();
  };
  const handleKeyDown = (event: KeyboardEvent<HTMLButtonElement>, index: number) => {
    if (!PRESET_KEYS.has(event.key)) return;
    event.preventDefault();
    if (pending) return;
    let nextIndex = index;
    if (event.key === "Home") nextIndex = 0;
    else if (event.key === "End") nextIndex = PRESET_CHOICES.length - 1;
    else if (event.key === "ArrowRight" || event.key === "ArrowDown") {
      nextIndex = (index + 1) % PRESET_CHOICES.length;
    } else if (event.key === "ArrowLeft" || event.key === "ArrowUp") {
      nextIndex = (index - 1 + PRESET_CHOICES.length) % PRESET_CHOICES.length;
    }
    selectAt(nextIndex, event.currentTarget);
  };
  return (
    <div
      role="radiogroup"
      aria-label={t("system:storageCleanupPresetAria")}
      className="grid min-w-0 grid-cols-2 gap-2 max-md:gap-1 md:flex md:flex-wrap"
    >
      {PRESET_CHOICES.map((choice, index) => {
        const active = choice.id === preset;
        return (
          <Button
            key={choice.id}
            type="button"
            role="radio"
            aria-checked={active}
            tabIndex={active ? 0 : -1}
            variant={active ? "default" : "outline"}
            disabled={pending}
            onClick={() => onChange(choice.id)}
            onKeyDown={(event) => handleKeyDown(event, index)}
            data-testid={`storage-preset-${choice.id}`}
            className="h-7 min-h-7 min-w-0 cursor-pointer px-3 text-xs max-md:h-11 max-md:min-h-11 [@media(pointer:coarse)]:h-11 [@media(pointer:coarse)]:min-h-11"
          >
            {t(choice.labelKey)}
          </Button>
        );
      })}
    </div>
  );
}
