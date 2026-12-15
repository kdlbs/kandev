"use client";

import { useTranslation } from "react-i18next";
import {
  IconAlertTriangle,
  IconBrandGit,
  IconCircleDashedX,
  IconFilter,
  IconHourglass,
  IconRefresh,
} from "@tabler/icons-react";
import { cn } from "@/lib/utils";
import {
  ENVIRONMENT_FILTERS,
  type EnvironmentFilter,
  type EnvironmentStateCounts,
} from "./environment-filter";
import { IconAction } from "./environment-row-actions";

const CHIPS: Record<
  EnvironmentFilter,
  { Icon: typeof IconHourglass; tone: string; label: string; status: string }
> = {
  pending: {
    Icon: IconHourglass,
    tone: "text-warning",
    label: "task:envPanelPendingCount",
    status: "task:envPanelFilterPending",
  },
  conflict: {
    Icon: IconAlertTriangle,
    tone: "text-destructive",
    label: "task:envPanelChipConflict",
    status: "task:envPanelFilterConflict",
  },
  missing: {
    Icon: IconCircleDashedX,
    tone: "text-destructive",
    label: "task:envPanelChipMissing",
    status: "task:envPanelFilterMissing",
  },
  git: {
    Icon: IconBrandGit,
    tone: "text-warning",
    label: "task:envPanelChipGit",
    status: "task:envPanelFilterGit",
  },
};

/** One count chip per non-zero state; selecting a chip filters the panel to it. */
export function EnvironmentToolbar({
  counts,
  filter,
  onSelect,
  onRefresh,
}: {
  counts: EnvironmentStateCounts;
  filter: EnvironmentFilter | null;
  onSelect: (filter: EnvironmentFilter) => void;
  onRefresh: () => void;
}) {
  const { t } = useTranslation();
  return (
    <div
      className="flex min-h-8 items-center gap-1 border-b border-border/70 pr-1.5 pl-2 pointer-coarse:min-h-11"
      data-testid="env-toolbar"
    >
      {ENVIRONMENT_FILTERS.filter((key) => counts[key] > 0).map((key) => {
        const { Icon, tone, label } = CHIPS[key];
        const pressed = filter === key;
        const name = t(label, { count: counts[key] });
        return (
          <button
            key={key}
            type="button"
            aria-pressed={pressed}
            aria-label={name}
            title={name}
            onClick={() => onSelect(key)}
            className={cn(
              "inline-flex h-[22px] items-center gap-1 rounded-[5px] border border-transparent px-1.5 text-[11.5px] tabular-nums outline-none hover:bg-muted focus-visible:ring-2 focus-visible:ring-ring pointer-coarse:h-9 pointer-coarse:px-2.5 pointer-coarse:text-[13px] [&_svg]:size-3.5",
              tone,
              pressed && "border-current/45 bg-current/14",
            )}
            data-testid={`env-chip-${key}`}
          >
            <Icon aria-hidden />
            {counts[key]}
          </button>
        );
      })}
      <span className="flex-1" />
      <IconAction
        label={t("task:envPanelRefresh")}
        onClick={onRefresh}
        testId="environment-panel-refresh"
      >
        <IconRefresh aria-hidden />
      </IconAction>
    </div>
  );
}

/** One-line statement of the active filter with the way back to every row. */
export function EnvironmentFilterStatus({
  filter,
  onClear,
}: {
  filter: EnvironmentFilter;
  onClear: () => void;
}) {
  const { t } = useTranslation();
  return (
    <div
      className="flex items-center gap-1.5 border-b border-border/70 px-3 py-1.5 text-xs text-muted-foreground"
      role="status"
      data-testid="env-filter-status"
    >
      <IconFilter className="size-3.5 shrink-0" aria-hidden />
      <span className="min-w-0 flex-1 truncate">{t(CHIPS[filter].status)}</span>
      <button
        type="button"
        onClick={onClear}
        className="text-foreground underline underline-offset-2 pointer-coarse:min-h-11"
        data-testid="env-filter-show-all"
      >
        {t("task:envPanelShowAll")}
      </button>
    </div>
  );
}
