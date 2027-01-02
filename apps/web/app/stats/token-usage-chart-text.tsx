"use client";

import { useTranslation } from "react-i18next";
import type {
  TokenUsageChartMetric,
  TokenUsageSeries,
  TokenUsageSeriesEntry,
  TokenUsageSeriesPoint,
} from "./token-usage-series";
import { formatCost, formatTokenPeriodRange, formatTokens } from "./token-usage-utils";
import type { UsageTranslate } from "./token-usage-metadata";
import { usageAgentLabel, type UsageAgentOption } from "./usage-agent-names";
import { usageEntryColor } from "./usage-entry-colors";

export type UsageChartPoint = TokenUsageSeriesPoint & { topEntry: number } & Record<
    `entry-${number}`,
    number
  >;

export type UsageChartText = {
  title: string;
  metric: TokenUsageChartMetric;
  unit: "day" | "week" | "month";
  currency: string;
  unavailable: string;
  agents: UsageAgentOption[];
};

export function usageSeriesColor(
  entry: TokenUsageSeriesEntry,
  colors: ReadonlyMap<string, number>,
): string {
  return entry.other ? "var(--muted-foreground)" : usageEntryColor(colors.get(entry.key) ?? -1);
}

/** Names the provider only when two listed entries share a model name. */
export function usageSeriesLabel(
  entry: TokenUsageSeriesEntry,
  entries: TokenUsageSeriesEntry[],
  agents: UsageAgentOption[],
  t: UsageTranslate,
): string {
  const shared = entries.some((other) => other.key !== entry.key && other.model === entry.model);
  return entryLabel(entry, agents, t, shared);
}

function entryLabel(
  entry: TokenUsageSeriesEntry,
  agents: UsageAgentOption[],
  t: UsageTranslate,
  withProvider: boolean,
): string {
  if (entry.other) return t("stats:other");
  if (entry.agent !== undefined) return usageAgentLabel(entry.agent, agents, t);
  const model = entry.model || t("common:unknown");
  return withProvider && entry.provider ? `${model} · ${entry.provider}` : model;
}

function EntrySwatch({ color }: { color: string }) {
  return (
    <span
      className="size-2 shrink-0 rounded-[2px]"
      style={{ backgroundColor: color }}
      aria-hidden="true"
    />
  );
}

export function ChartLegend({
  entries,
  colors,
  agents,
}: {
  entries: TokenUsageSeriesEntry[];
  colors: ReadonlyMap<string, number>;
  agents: UsageAgentOption[];
}) {
  const { t } = useTranslation();
  if (entries.length === 0) return null;
  const byAgent = entries.some((entry) => entry.agent !== undefined);
  return (
    <ul
      className="mb-2 flex min-w-0 flex-wrap gap-x-4 gap-y-1 text-xs text-muted-foreground"
      aria-label={t(byAgent ? "stats:agents" : "stats:models")}
      data-testid="token-usage-trend-legend"
    >
      {entries.map((entry) => (
        <li
          key={entry.key}
          className="flex min-w-0 items-center gap-1.5"
          data-testid={entry.agent ? `token-usage-trend-agent-${entry.agent}` : undefined}
        >
          <EntrySwatch color={usageSeriesColor(entry, colors)} />
          <span className="truncate">{usageSeriesLabel(entry, entries, agents, t)}</span>
        </li>
      ))}
    </ul>
  );
}

export function UsageChartTooltip({
  active,
  point,
  entries,
  colors,
  text,
}: {
  active?: boolean;
  point?: UsageChartPoint;
  entries: TokenUsageSeriesEntry[];
  colors: ReadonlyMap<string, number>;
  text: UsageChartText;
}) {
  const { t } = useTranslation();
  if (!active || !point?.period) return null;
  const format = (value: bigint | null) => formatAmount(value, text);
  const values = entries.flatMap((entry) => {
    const value = point.values[entry.key];
    return value && (value.amount !== null || value.incomplete) ? [{ entry, value }] : [];
  });
  return (
    <div className="max-h-64 max-w-72 overflow-y-auto rounded-md border bg-popover p-3 text-xs text-popover-foreground shadow-sm">
      <div className="mb-2 font-medium">{periodLabel(point.period, text.unit)}</div>
      <div className="flex justify-between gap-5 border-b pb-2 font-medium">
        <span>{t(text.metric === "cost" ? "stats:cost" : "stats:totalTokens")}</span>
        <span className="tabular-nums">{format(point.total)}</span>
      </div>
      {values.map(({ entry, value }) => (
        <div key={entry.key} className="flex items-center justify-between gap-5 pt-1.5">
          <span className="flex min-w-0 items-center gap-1.5">
            <EntrySwatch color={usageSeriesColor(entry, colors)} />
            <span className="truncate">{usageSeriesLabel(entry, entries, text.agents, t)}</span>
          </span>
          <span className="shrink-0 tabular-nums">{format(value.amount)}</span>
        </div>
      ))}
      {point.empty && (
        <p className="pt-2 text-muted-foreground">{t("stats:noTokenUsageInRange")}</p>
      )}
      {point.incomplete && (
        <p className="pt-2 text-amber-600 dark:text-amber-400">{t("stats:chartIncomplete")}</p>
      )}
    </div>
  );
}

/** The chart's exact values for assistive technology. */
export function ChartTextTable({
  series: { entries, points },
  text,
}: {
  series: TokenUsageSeries;
  text: UsageChartText;
}) {
  const { t } = useTranslation();
  const format = (value: bigint | null) => formatAmount(value, text);
  return (
    <div className="sr-only">
      <table data-testid="token-usage-chart-table">
        <caption>{text.title}</caption>
        <thead>
          <tr>
            <th>{t("stats:dateRange")}</th>
            <th>{t(text.metric === "cost" ? "stats:cost" : "stats:totalTokens")}</th>
            {entries.map((entry) => (
              <th key={entry.key}>{entryLabel(entry, text.agents, t, true)}</th>
            ))}
            <th>{t("stats:coverage")}</th>
          </tr>
        </thead>
        <tbody>
          {points.map((point) => (
            <tr key={point.period}>
              <th>{periodLabel(point.period, text.unit)}</th>
              <td>{format(point.total)}</td>
              {entries.map((entry) => {
                const value = point.values[entry.key];
                const amount = format(value?.amount ?? null);
                return (
                  <td key={entry.key}>
                    {value?.incomplete ? `${amount} · ${t("stats:chartIncomplete")}` : amount}
                  </td>
                );
              })}
              <td>{coverageText(point, t)}</td>
            </tr>
          ))}
        </tbody>
      </table>
    </div>
  );
}

function formatAmount(value: bigint | null, text: UsageChartText): string {
  return text.metric === "cost"
    ? formatCost(value, text.currency, text.unavailable)
    : formatTokens(value, text.unavailable);
}

function periodLabel(period: string, unit: UsageChartText["unit"]): string {
  return formatTokenPeriodRange(period, unit);
}

function coverageText(point: TokenUsageSeriesPoint, t: UsageTranslate): string {
  if (point.incomplete) return t("stats:chartIncomplete");
  if (point.empty) return t("stats:noTokenUsageInRange");
  return t("stats:coverageComplete");
}
