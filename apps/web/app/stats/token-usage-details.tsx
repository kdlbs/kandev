"use client";

import type { ReactNode } from "react";
import { useTranslation } from "react-i18next";
import { usageEntryColorClass } from "./usage-entry-colors";
import { Badge } from "@kandev/ui/badge";
import TaskLink from "@/components/routing/task-link";
import {
  actorAttributionLabel,
  usageCalendarLabel,
  usageCurrencyLabel,
  usageProviderLabel,
  usageRowLabel,
  usageTaskDestination,
} from "./token-usage-metadata";
import {
  costBasisLabel,
  coverageLabelKey,
  type TokenUsageAggregate,
  type TokenUsageView,
} from "./token-usage-utils";

type RowProps = { row: TokenUsageAggregate; view: TokenUsageView };

export function UsageRowIdentity({
  row,
  view,
  link = true,
  colorIndex,
}: RowProps & { link?: boolean; colorIndex?: number }) {
  const { t } = useTranslation();
  const label = usageRowLabel(row, view, t);
  const destination = link ? usageTaskDestination(row, view) : null;
  return (
    <span className="flex min-w-0 items-center gap-2">
      {colorIndex !== undefined && (
        <span
          className={`size-2 shrink-0 rounded-[2px] ${usageEntryColorClass(colorIndex)}`}
          aria-hidden="true"
        />
      )}
      {destination ? (
        <TaskLink
          {...destination}
          className="cursor-pointer truncate underline-offset-2 hover:underline"
        >
          {label}
        </TaskLink>
      ) : (
        <span className="truncate">{label}</span>
      )}
      {row.secondary && (
        <span className="max-w-32 shrink-0 truncate text-muted-foreground max-md:text-xs">
          {row.secondary}
        </span>
      )}
      {row.task_archived && row.task_available && (
        <Badge variant="outline">{t("stats:archivedTask")}</Badge>
      )}
    </span>
  );
}

/** Where the amounts come from and what they cover. */
export function UsageDetails({ row, view }: RowProps) {
  const { t } = useTranslation();
  const unknown = t("common:unknown");
  const destination = usageTaskDestination(row, view);
  const fields: Array<[string, string]> = [
    [t("stats:models"), row.model || unknown],
    [t("stats:provider"), usageProviderLabel(row.provider, t)],
    [t("stats:agentClient"), row.agent_client || unknown],
    [t("stats:tokenUserAttribution"), actorAttributionLabel(row.token_source, t)],
    [t("stats:costUserAttribution"), actorAttributionLabel(row.cost_source, t)],
    [t("stats:tokenCollector"), row.token_source?.source || unknown],
    [t("stats:costCollector"), row.cost_source?.source || unknown],
    [t("stats:costBasis"), costBasisLabel(row.cost_basis, t)],
    [t("stats:currency"), usageCurrencyLabel(row.currency, t)],
    [t("stats:costCoverage"), t(coverageLabelKey(row.cost_coverage))],
    [t("stats:calendar"), usageCalendarLabel(row, t)],
    [t("stats:coverage"), t(coverageLabelKey(row.stale ? "stale" : row.coverage))],
  ];
  return (
    <div className="min-w-0 space-y-2" data-testid="token-usage-details">
      <UsageDetailFields fields={fields} />
      {row.calendar_basis === "source" && (
        <p className="text-xs text-muted-foreground">{t("stats:calendarSourceNotice")}</p>
      )}
      {destination && (
        <TaskLink
          {...destination}
          className="inline-flex min-h-7 cursor-pointer items-center text-xs text-primary hover:underline max-md:min-h-11 pointer-coarse:min-h-11"
        >
          {usageRowLabel(row, view, t)}
        </TaskLink>
      )}
    </div>
  );
}

export function UsageDetailFields({ fields }: { fields: Array<[string, ReactNode, string?]> }) {
  return (
    <dl className="divide-y text-xs">
      {fields.map(([label, value, testId]) => (
        <div
          key={label}
          className="flex min-w-0 items-baseline justify-between gap-4 py-1.5"
          data-testid={testId}
        >
          <dt className="shrink-0 text-muted-foreground">{label}</dt>
          <dd className="min-w-0 text-right tabular-nums [overflow-wrap:anywhere]">{value}</dd>
        </div>
      ))}
    </dl>
  );
}
