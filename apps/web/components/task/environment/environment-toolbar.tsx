"use client";

import { useTranslation } from "react-i18next";
import {
  IconAlertTriangle,
  IconCircleDashedX,
  IconExternalLink,
  IconFilter,
  IconHourglass,
} from "@tabler/icons-react";
import Link from "@/components/routing/app-link";
import { cn } from "@/lib/utils";
import {
  ENVIRONMENT_FILTERS,
  type EnvironmentFilter,
  type EnvironmentStateCounts,
} from "./environment-filter";

const CHIPS: Record<
  EnvironmentFilter,
  {
    Icon: typeof IconAlertTriangle | typeof IconCircleDashedX | typeof IconHourglass;
    tone: string;
    label: string;
    status: string;
  }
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
};

/** Settings link that shows its destination as visible text. */
function LabeledSettingsLink({ href, name }: { href: string; name: string }) {
  const { t } = useTranslation();
  return (
    <Link
      href={href}
      title={t("task:envPanelOpenSettings", { name })}
      className="inline-flex h-6 min-w-6 items-center gap-1 rounded px-1.5 text-[11.5px] text-muted-foreground hover:bg-muted hover:text-foreground max-md:h-11 max-md:min-w-11 max-md:px-2.5 max-md:text-[13px] pointer-coarse:h-11 pointer-coarse:min-w-11 pointer-coarse:px-2.5 pointer-coarse:text-[13px] [&_svg]:size-3.5 [&_svg]:shrink-0"
    >
      <IconExternalLink aria-hidden />
      {name}
    </Link>
  );
}

/** One count chip per non-zero state; selecting a chip filters the panel to it. */
export function EnvironmentToolbar({
  counts,
  filter,
  onSelect,
  workspaceId,
}: {
  counts: EnvironmentStateCounts;
  filter: EnvironmentFilter | null;
  onSelect: (filter: EnvironmentFilter) => void;
  workspaceId: string | null;
}) {
  const { t } = useTranslation();
  return (
    <div
      className="flex min-h-8 flex-wrap items-center gap-1 border-b border-border/70 pr-1.5 pl-2 pointer-coarse:min-h-11"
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
      {workspaceId && (
        <LabeledSettingsLink
          href={`/settings/workspace/${workspaceId}/secrets`}
          name={t("task:envPanelGroupWorkspaceSecrets")}
        />
      )}
      <LabeledSettingsLink href="/settings/secrets" name={t("task:envPanelGroupGlobalSecrets")} />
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
