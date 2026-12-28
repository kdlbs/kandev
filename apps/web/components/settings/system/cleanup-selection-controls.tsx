"use client";

import { useState } from "react";
import { useTranslation } from "react-i18next";
import { Checkbox } from "@kandev/ui/checkbox";
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from "@kandev/ui/select";
import { IconChevronDown, IconChevronRight } from "@tabler/icons-react";
import {
  CLEANUP_ADVANCED_CATEGORIES,
  CLEANUP_STANDARD_CATEGORIES,
  type CleanupCapability,
  type CleanupCategoryId,
  type CleanupSelection,
  type DatabaseCleanupStatus,
} from "@/lib/types/database-cleanup";
import { formatBytes } from "@/lib/utils/format-bytes";
import { settingsControlClassName } from "@/components/settings/settings-control";
import {
  CLEANUP_PERIOD_PRESETS,
  CLEANUP_SCOPE_KEYS,
  categoryLabel,
  formatCleanupAge,
  setBaseAge,
  setCategoryEnabled,
  setScope,
  type CleanupAnalysisOutcome,
  type CleanupDraft,
} from "./cleanup-model";

function capabilityMap(capabilities: CleanupCapability[]) {
  return new Map(capabilities.map((capability) => [capability.id, capability]));
}

function periodValue(draft: CleanupSelection): string {
  if (draft.categories.some((category) => category.age)) return "custom";
  if (
    draft.age.unit === "days" &&
    CLEANUP_PERIOD_PRESETS.some((value) => value === draft.age.value)
  ) {
    return String(draft.age.value);
  }
  return "custom";
}

export function PeriodAndScope({
  draft,
  onDraftChange,
  onOpenCustom,
  disabled,
}: {
  draft: CleanupSelection;
  onDraftChange: (next: CleanupDraft) => void;
  onOpenCustom: () => void;
  disabled: boolean;
}) {
  const { t } = useTranslation();
  const selectedPeriod = periodValue(draft);
  const selectPeriod = (value: string) => {
    if (value === "custom") {
      onOpenCustom();
      return;
    }
    const days = Number(value);
    if (CLEANUP_PERIOD_PRESETS.some((preset) => preset === days)) {
      onDraftChange(setBaseAge(draft, { value: days, unit: "days" }));
    }
  };
  return (
    <div className="flex flex-col gap-3 sm:flex-row sm:flex-wrap sm:items-end">
      <label className="min-w-0 space-y-1 text-sm font-medium">
        <span>{t("system:databaseCleanup.period")}</span>
        <Select value={selectedPeriod} onValueChange={selectPeriod} disabled={disabled}>
          <SelectTrigger
            id="database-cleanup-period"
            className={settingsControlClassName("w-full cursor-pointer sm:w-40")}
            data-testid="database-cleanup-period"
          >
            <SelectValue />
          </SelectTrigger>
          <SelectContent>
            {CLEANUP_PERIOD_PRESETS.map((days) => (
              <SelectItem
                key={days}
                value={String(days)}
                data-testid={`database-cleanup-period-${days}`}
              >
                {t("system:databaseCleanup.presetDays", { days })}
              </SelectItem>
            ))}
            <SelectItem value="custom" data-testid="database-cleanup-period-custom">
              {t("system:databaseCleanup.custom")}
            </SelectItem>
          </SelectContent>
        </Select>
      </label>
      <label className="min-w-0 space-y-1 text-sm font-medium">
        <span>{t("system:databaseCleanup.scope")}</span>
        <Select
          value={draft.scope}
          disabled={disabled}
          onValueChange={(scope) => {
            if (scope === "finished_or_archived" || scope === "inactive") {
              onDraftChange(setScope(draft, scope));
            }
          }}
        >
          <SelectTrigger
            className={settingsControlClassName("w-full cursor-pointer sm:w-64")}
            data-testid="database-cleanup-scope"
          >
            <SelectValue />
          </SelectTrigger>
          <SelectContent>
            {(["finished_or_archived", "inactive"] as const).map((scope) => (
              <SelectItem key={scope} value={scope} data-testid={`database-cleanup-scope-${scope}`}>
                {t(CLEANUP_SCOPE_KEYS[scope])}
              </SelectItem>
            ))}
          </SelectContent>
        </Select>
      </label>
    </div>
  );
}

function categoryEstimate(
  id: CleanupCategoryId,
  enabled: boolean,
  outcome: CleanupAnalysisOutcome,
): { rows: number; size: string } | null {
  if (!enabled || (outcome.kind !== "ready" && outcome.kind !== "partial")) return null;
  const estimate = outcome.estimates[id];
  if (!estimate?.available) return null;
  return { rows: estimate.rows, size: formatBytes(estimate.logical_removal_bytes) };
}

function categoryReasonText(
  capability: CleanupCapability | undefined,
  t: (key: string, options?: Record<string, unknown>) => string,
): string | null {
  if (capability?.available !== false) return null;
  return t("system:databaseCleanup.categoryUnavailable", {
    reason: capability.reason ?? t("system:databaseCleanup.unknown"),
  });
}

function CategoryRow({
  id,
  draft,
  outcome,
  capability,
  disabled,
  onToggle,
}: {
  id: CleanupCategoryId;
  draft: CleanupSelection;
  outcome: CleanupAnalysisOutcome;
  capability: CleanupCapability | undefined;
  disabled: boolean;
  onToggle: (enabled: boolean) => void;
}) {
  const { t } = useTranslation();
  const selected = draft.categories.find((category) => category.id === id);
  const enabled = selected?.enabled ?? false;
  const unavailable = capability?.available === false;
  const checkboxDisabled = disabled || unavailable;
  const estimate = categoryEstimate(id, enabled, outcome);
  const reasonText = categoryReasonText(capability, t);
  return (
    <div className="space-y-0.5 py-1">
      <label className="grid min-h-11 cursor-pointer grid-cols-[auto_minmax(0,1fr)_auto] items-center gap-x-2 gap-y-0.5 sm:grid-cols-[auto_minmax(0,1fr)_minmax(4.5rem,auto)_minmax(8.5rem,auto)]">
        <Checkbox
          checked={enabled}
          disabled={checkboxDisabled}
          onCheckedChange={(checked) => onToggle(checked === true)}
          data-testid={`database-cleanup-category-${id}`}
          aria-label={categoryLabel(id, t)}
        />
        <span className="min-w-0 break-words text-sm">{categoryLabel(id, t)}</span>
        {selected?.age && (
          <span className="col-start-2 text-xs text-muted-foreground sm:col-start-3 sm:text-right">
            {formatCleanupAge(selected.age, t)}
          </span>
        )}
        {estimate && (
          <span className="col-start-2 flex min-w-0 items-center justify-between gap-2 text-xs text-muted-foreground sm:col-start-4 sm:justify-end">
            <span
              className="min-w-0 flex-1 text-right tabular-nums sm:w-24 sm:flex-none"
              data-testid={`database-cleanup-category-estimate-count-${id}`}
            >
              {t("system:databaseCleanup.selectedItems", { count: estimate.rows })}
            </span>
            <span
              className="w-16 shrink-0 text-right font-mono tabular-nums"
              data-testid={`database-cleanup-category-estimate-${id}`}
            >
              {estimate.size}
            </span>
          </span>
        )}
      </label>
      {reasonText && (
        <p
          className="pl-6 text-xs text-muted-foreground"
          data-testid={`database-cleanup-category-reason-${id}`}
        >
          {reasonText}
        </p>
      )}
    </div>
  );
}

export function CategorySelection({
  status,
  draft,
  outcome,
  disabled,
  onDraftChange,
}: {
  status: DatabaseCleanupStatus | null;
  draft: CleanupSelection;
  outcome: CleanupAnalysisOutcome;
  disabled: boolean;
  onDraftChange: (next: CleanupDraft) => void;
}) {
  const { t } = useTranslation();
  const [advancedOpen, setAdvancedOpen] = useState(false);
  const capabilities = capabilityMap(status?.capabilities ?? []);
  return (
    <div className="space-y-1" data-testid="database-cleanup-categories">
      {CLEANUP_STANDARD_CATEGORIES.map((id) => (
        <CategoryRow
          key={id}
          id={id}
          draft={draft}
          outcome={outcome}
          capability={capabilities.get(id)}
          disabled={disabled}
          onToggle={(enabled) => onDraftChange(setCategoryEnabled(draft, id, enabled))}
        />
      ))}
      <div className="pt-2">
        <button
          type="button"
          className="flex min-h-7 cursor-pointer items-center gap-1 text-sm font-medium text-muted-foreground hover:text-foreground max-md:min-h-11 [@media(pointer:coarse)]:min-h-11"
          aria-expanded={advancedOpen}
          onClick={() => setAdvancedOpen((open) => !open)}
          data-testid="database-cleanup-advanced-toggle"
        >
          {advancedOpen ? (
            <IconChevronDown className="h-4 w-4" />
          ) : (
            <IconChevronRight className="h-4 w-4" />
          )}
          {t("system:databaseCleanup.advancedCleanup")}
        </button>
        {advancedOpen && (
          <div className="space-y-1 pt-1" data-testid="database-cleanup-advanced">
            <p className="text-xs text-muted-foreground">
              {t("system:databaseCleanup.advancedHelp")}
            </p>
            {CLEANUP_ADVANCED_CATEGORIES.map((id) => (
              <CategoryRow
                key={id}
                id={id}
                draft={draft}
                outcome={outcome}
                capability={capabilities.get(id)}
                disabled={disabled}
                onToggle={(enabled) => onDraftChange(setCategoryEnabled(draft, id, enabled))}
              />
            ))}
          </div>
        )}
      </div>
    </div>
  );
}
