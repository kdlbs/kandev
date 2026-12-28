"use client";

import { useTranslation } from "react-i18next";
import { Checkbox } from "@kandev/ui/checkbox";
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from "@kandev/ui/select";
import {
  CLEANUP_CATEGORY_ORDER,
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

type ScopeProps = {
  draft: CleanupSelection;
  onDraftChange: (next: CleanupDraft) => void;
  disabled: boolean;
};

type PeriodProps = ScopeProps & { onOpenCustom: () => void };

export function PeriodAndScope(props: PeriodProps) {
  return (
    <div className="flex flex-col gap-3 sm:flex-row sm:flex-wrap sm:items-end">
      <PeriodSelect {...props} />
      <ScopeSelect {...props} />
    </div>
  );
}

export function PeriodSelect({ draft, onDraftChange, onOpenCustom, disabled }: PeriodProps) {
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
    <label className="flex min-w-0 items-center gap-2 text-sm font-medium">
      <span className="shrink-0">{t("system:databaseCleanup.period")}</span>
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
  );
}

export function ScopeSelect({ draft, onDraftChange, disabled }: ScopeProps) {
  const { t } = useTranslation();
  return (
    <label className="flex min-w-0 flex-col gap-1 text-sm font-medium sm:flex-row sm:items-center sm:gap-2">
      <span className="shrink-0">{t("system:databaseCleanup.scope")}</span>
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

function CategoryRow({
  id,
  draft,
  outcome,
  disabled,
  onToggle,
}: {
  id: CleanupCategoryId;
  draft: CleanupSelection;
  outcome: CleanupAnalysisOutcome;
  disabled: boolean;
  onToggle: (enabled: boolean) => void;
}) {
  const { t } = useTranslation();
  const selected = draft.categories.find((category) => category.id === id);
  const enabled = selected?.enabled ?? false;
  const estimate = categoryEstimate(id, enabled, outcome);
  return (
    <label className="flex min-h-7 min-w-0 cursor-pointer items-start gap-2 py-1 max-md:min-h-11 [@media(pointer:coarse)]:min-h-11">
      <Checkbox
        className="mt-0.5"
        checked={enabled}
        disabled={disabled}
        onCheckedChange={(checked) => onToggle(checked === true)}
        data-testid={`database-cleanup-category-${id}`}
        aria-label={categoryLabel(id, t)}
      />
      <span className="min-w-0 break-words text-sm">
        {categoryLabel(id, t)}
        {selected?.age && (
          <span className="block text-xs text-muted-foreground">
            {formatCleanupAge(selected.age, t)}
          </span>
        )}
        {estimate && (
          <span className="flex flex-wrap gap-x-2 text-xs tabular-nums text-muted-foreground">
            <span data-testid={`database-cleanup-category-estimate-count-${id}`}>
              {t("system:databaseCleanup.selectedItems", { count: estimate.rows })}
            </span>
            <span data-testid={`database-cleanup-category-estimate-${id}`}>{estimate.size}</span>
          </span>
        )}
      </span>
    </label>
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
  const capabilities = capabilityMap(status?.capabilities ?? []);
  // A category that cannot be selected is left out rather than explained.
  const shown = CLEANUP_CATEGORY_ORDER.filter((id) => capabilities.get(id)?.available !== false);
  return (
    <div
      className="grid gap-x-4 sm:grid-cols-2 lg:grid-cols-3"
      data-testid="database-cleanup-categories"
    >
      {shown.map((id) => (
        <CategoryRow
          key={id}
          id={id}
          draft={draft}
          outcome={outcome}
          disabled={disabled}
          onToggle={(enabled) => onDraftChange(setCategoryEnabled(draft, id, enabled))}
        />
      ))}
    </div>
  );
}
