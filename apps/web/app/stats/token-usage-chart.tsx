"use client";

import { useEffect, useMemo, useState } from "react";
import { Bar, BarChart, CartesianGrid, Tooltip, XAxis, YAxis } from "recharts";
import type { ChartConfig } from "@kandev/ui/chart";
import { ChartContainer } from "@kandev/ui/chart";
import { Button } from "@kandev/ui/button";
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from "@kandev/ui/select";
import { useTranslation } from "react-i18next";
import { useOptionalAppStore } from "@/components/state-provider";
import type { TokenUsageRow } from "@/lib/types/http";
import type { RangeKey } from "./stats-utils";
import {
  buildTokenUsageSeries,
  type TokenUsageChartMetric,
  type TokenUsageChartUnit,
  type TokenUsageSeriesEntry,
  type TokenUsageSeriesPoint,
} from "./token-usage-series";
import { usageEntryColor } from "./usage-entry-colors";
import { formatCost, formatTokenPeriod, formatTokens } from "./token-usage-utils";
import { usageAgentLabel } from "./usage-agent-names";

type TokenUsageChartProps = {
  rows: TokenUsageRow[];
  range: RangeKey;
  rangeStart?: string | null;
  rangeEnd?: string | null;
  entryColors: ReadonlyMap<string, number>;
  split?: "model" | "agent";
  selectedEntryKey?: string | null;
};

type ChartPoint = TokenUsageSeriesPoint & Record<string, unknown>;
const ZERO = BigInt(0);
const MILLION = BigInt(1_000_000);

export function TokenUsageChart({
  rows,
  range,
  rangeStart,
  rangeEnd,
  entryColors,
  split = "model",
  selectedEntryKey,
}: TokenUsageChartProps) {
  const { t } = useTranslation();
  const agents = useOptionalAppStore((state) => state.availableAgents.items, []);
  const [metric, setMetric] = useState<TokenUsageChartMetric>("cost");
  const [selectedUnit, setSelectedUnit] = useState<TokenUsageChartUnit | null>(null);
  const [selectedCurrency, setSelectedCurrency] = useState<string | null>(null);
  const unit = selectedUnit ?? defaultUnit(rows, rangeStart, rangeEnd, range);

  useEffect(() => {
    setSelectedUnit(null);
    setSelectedCurrency(null);
  }, [range]);

  const series = useMemo(
    () =>
      buildTokenUsageSeries(rows, {
        unit,
        metric,
        currency: selectedCurrency,
        start: rangeStart,
        end: rangeEnd,
        split,
      }),
    [metric, rangeEnd, rangeStart, rows, selectedCurrency, split, unit],
  );
  const unavailable = t("common:unavailable");
  const currency = series.currency ?? "";

  return (
    <section className="space-y-3" data-testid="token-usage-trend">
      <ChartControls
        metric={metric}
        unit={unit}
        currencies={series.currencies}
        currency={currency}
        onMetricChange={setMetric}
        onUnitChange={setSelectedUnit}
        onCurrencyChange={setSelectedCurrency}
      />
      {series.entries.length > 0 && (
        <ChartLegend entries={series.entries} colors={entryColors} agents={agents} t={t} />
      )}
      <StackedUsageBars
        series={series}
        entryColors={entryColors}
        metric={metric}
        unit={unit}
        currency={currency}
        unavailable={unavailable}
        selectedEntryKey={selectedEntryKey}
        agents={agents}
      />
      <ChartTextTable
        entries={series.entries}
        points={series.points}
        metric={metric}
        unit={unit}
        currency={currency}
        unavailable={unavailable}
        t={t}
        agents={agents}
      />
    </section>
  );
}

function ChartControls({
  metric,
  unit,
  currencies,
  currency,
  onMetricChange,
  onUnitChange,
  onCurrencyChange,
}: {
  metric: TokenUsageChartMetric;
  unit: TokenUsageChartUnit;
  currencies: string[];
  currency: string;
  onMetricChange: (metric: TokenUsageChartMetric) => void;
  onUnitChange: (unit: TokenUsageChartUnit) => void;
  onCurrencyChange: (currency: string) => void;
}) {
  const { t } = useTranslation();
  return (
    <div className="flex flex-wrap items-center justify-between gap-2">
      <h2 className="text-sm font-medium text-muted-foreground">{t("stats:usageOverTime")}</h2>
      <div className="flex flex-wrap items-center gap-2">
        <ChartChoiceGroup
          label={t("stats:chartMetric")}
          value={metric}
          choices={["cost", "tokens"]}
          onChange={onMetricChange}
          labelFor={(value) => t(value === "cost" ? "stats:cost" : "stats:tokens")}
        />
        <ChartChoiceGroup
          label={t("stats:chartUnit")}
          value={unit}
          choices={["day", "week", "month"]}
          onChange={onUnitChange}
          labelFor={(value) => unitLabelFor(value, t)}
        />
        {metric === "cost" && currencies.length > 1 && (
          <Select value={currency} onValueChange={onCurrencyChange}>
            <SelectTrigger className="min-h-11 w-24" aria-label={t("stats:currency")}>
              <SelectValue />
            </SelectTrigger>
            <SelectContent>
              {currencies.map((value) => (
                <SelectItem key={value} value={value}>
                  {value}
                </SelectItem>
              ))}
            </SelectContent>
          </Select>
        )}
      </div>
    </div>
  );
}

function ChartChoiceGroup<T extends string>({
  label,
  value,
  choices,
  onChange,
  labelFor,
}: {
  label: string;
  value: T;
  choices: readonly T[];
  onChange: (value: T) => void;
  labelFor: (value: T) => string;
}) {
  return (
    <div className="flex items-center gap-1" role="group" aria-label={label}>
      {choices.map((choice) => (
        <Button
          key={choice}
          type="button"
          size="sm"
          variant={value === choice ? "secondary" : "outline"}
          className="min-h-11 cursor-pointer px-3 text-xs md:min-h-0"
          aria-pressed={value === choice}
          onClick={() => onChange(choice)}
        >
          {labelFor(choice)}
        </Button>
      ))}
    </div>
  );
}

function StackedUsageBars({
  series,
  entryColors,
  metric,
  unit,
  currency,
  unavailable,
  selectedEntryKey,
  agents,
}: {
  series: ReturnType<typeof buildTokenUsageSeries>;
  entryColors: ReadonlyMap<string, number>;
  metric: TokenUsageChartMetric;
  unit: TokenUsageChartUnit;
  currency: string;
  unavailable: string;
  selectedEntryKey?: string | null;
  agents: Array<{ name: string; display_name: string }>;
}) {
  const { t } = useTranslation();
  if (series.points.length === 0 || !series.points.some((point) => !point.empty)) {
    return (
      <p className="py-5 text-sm text-muted-foreground" role="status">
        {t("stats:noTokenUsageInRange")}
      </p>
    );
  }
  const maxTotal = series.points.reduce<bigint>(
    (max, point) => (point.total !== null && point.total > max ? point.total : max),
    ZERO,
  );
  const data = series.points.map((point) => chartPoint(point, series.entries, maxTotal));
  const config = chartConfig(series.entries, entryColors, agents, t);
  const chartDescription = t("stats:tokenUsageChartDescription", { unit: unitLabelFor(unit, t) });
  return (
    <div className="min-w-0 overflow-x-auto" data-testid="token-usage-chart-scroll">
      <ChartContainer
        config={config}
        className="h-56 w-full min-w-[22rem] aspect-auto"
        style={{ minWidth: `${Math.max(352, series.points.length * 38)}px` }}
        aria-label={chartDescription}
      >
        <BarChart
          data={data}
          accessibilityLayer
          margin={{ top: 8, right: 12, bottom: 0, left: 0 }}
          barCategoryGap="22%"
        >
          <CartesianGrid vertical={false} />
          <XAxis
            dataKey="period"
            tickFormatter={(value: string) => formatPeriod(value, unit)}
            tickLine={false}
            axisLine={false}
            minTickGap={18}
            tickMargin={8}
          />
          <YAxis hide domain={[0, 1_000_000]} />
          <Tooltip
            cursor={{ fill: "var(--muted)", opacity: 0.35 }}
            content={(tooltip) => (
              <UsageChartTooltip
                active={tooltip.active}
                payload={
                  tooltip.payload as
                    | Array<{ payload?: { period?: string } & ChartPoint }>
                    | undefined
                }
                entries={series.entries}
                metric={metric}
                unit={unit}
                currency={currency}
                unavailable={unavailable}
                t={t}
                agents={agents}
              />
            )}
          />
          {series.entries.map((entry, index) => (
            <Bar
              key={entry.key}
              dataKey={`entry-${index}`}
              stackId="usage"
              fill={seriesEntryColor(entry, entryColors)}
              fillOpacity={selectedEntryKey && selectedEntryKey !== entry.key ? 0.25 : 1}
              radius={[3, 3, 0, 0]}
              maxBarSize={42}
              isAnimationActive={false}
            />
          ))}
        </BarChart>
      </ChartContainer>
    </div>
  );
}

function chartPoint(
  point: TokenUsageSeriesPoint,
  entries: TokenUsageSeriesEntry[],
  maxTotal: bigint,
): ChartPoint {
  const row: ChartPoint = { ...point };
  entries.forEach((entry, index) => {
    row[`entry-${index}`] = scaleForChart(point.values[entry.key]?.amount ?? null, maxTotal);
  });
  return row;
}

function chartConfig(
  entries: TokenUsageSeriesEntry[],
  colors: ReadonlyMap<string, number>,
  agents: Array<{ name: string; display_name: string }>,
  t: (key: string, options?: Record<string, unknown>) => string,
): ChartConfig {
  return Object.fromEntries(
    entries.map((entry, index) => [
      `entry-${index}`,
      { label: entryLabel(entry, agents, t), color: seriesEntryColor(entry, colors) },
    ]),
  );
}

function seriesEntryColor(
  entry: TokenUsageSeriesEntry,
  colors: ReadonlyMap<string, number>,
): string {
  return entry.other ? "var(--muted-foreground)" : usageEntryColor(colors.get(entry.key) ?? -1);
}

function ChartLegend({
  entries,
  colors,
  agents,
  t,
}: {
  entries: TokenUsageSeriesEntry[];
  colors: ReadonlyMap<string, number>;
  agents: Array<{ name: string; display_name: string }>;
  t: (key: string, options?: Record<string, unknown>) => string;
}) {
  return (
    <ul
      className="flex flex-wrap gap-x-4 gap-y-1 text-xs"
      aria-label={t(
        entries.some((entry) => entry.agent !== undefined) ? "stats:agents" : "stats:models",
      )}
    >
      {entries.map((entry) => {
        const color = colors.get(entry.key);
        return (
          <li key={entry.key} className="flex items-center gap-1.5">
            <span
              className={`size-2.5 shrink-0 rounded-sm ${entry.other ? "bg-muted-foreground" : ""}`}
              style={entry.other ? undefined : { backgroundColor: usageEntryColor(color ?? -1) }}
              aria-hidden="true"
            />
            <span>{entryLabel(entry, agents, t)}</span>
          </li>
        );
      })}
    </ul>
  );
}

function UsageChartTooltip({
  active,
  payload,
  entries,
  metric,
  unit,
  currency,
  unavailable,
  t,
  agents,
}: {
  active?: boolean;
  payload?: Array<{ payload?: { period?: string } & ChartPoint }>;
  entries: TokenUsageSeriesEntry[];
  metric: TokenUsageChartMetric;
  unit: TokenUsageChartUnit;
  currency: string;
  unavailable: string;
  t: (key: string, options?: Record<string, unknown>) => string;
  agents: Array<{ name: string; display_name: string }>;
}) {
  if (!active) return null;
  const point = payload?.[0]?.payload;
  if (!point?.period) return null;
  const formatAmount = (value: bigint | null) =>
    metric === "cost" ? formatCost(value, currency, unavailable) : formatTokens(value, unavailable);
  const values = entries.flatMap((entry) => {
    const value = point.values[entry.key];
    return value && (value.amount !== null || value.incomplete) ? [{ entry, value }] : [];
  });
  return (
    <div className="max-h-64 max-w-72 overflow-y-auto rounded-sm border bg-popover p-3 text-xs text-popover-foreground shadow-sm">
      <div className="mb-2 font-medium">
        {formatTokenPeriod(point.period, unit === "month" ? "monthly" : "daily")}
      </div>
      <div className="flex justify-between gap-5 border-b pb-2 font-medium">
        <span>{t(metric === "cost" ? "stats:cost" : "stats:totalTokens")}</span>
        <span className="tabular-nums">{formatAmount(point.total)}</span>
      </div>
      {values.map(({ entry, value }) => (
        <div key={entry.key} className="flex justify-between gap-5 pt-1.5">
          <span className="min-w-0 truncate">{entryLabel(entry, agents, t)}</span>
          <span className="shrink-0 tabular-nums">{formatAmount(value.amount)}</span>
        </div>
      ))}
      {point.empty && (
        <p className="pt-2 text-muted-foreground">{t("stats:noTokenUsageInRange")}</p>
      )}
      {point.incomplete && (
        <p className="pt-2 text-warning-foreground">{t("stats:chartIncomplete")}</p>
      )}
    </div>
  );
}

function ChartTextTable({
  entries,
  points,
  metric,
  unit,
  currency,
  unavailable,
  t,
  agents,
}: {
  entries: TokenUsageSeriesEntry[];
  points: TokenUsageSeriesPoint[];
  metric: TokenUsageChartMetric;
  unit: TokenUsageChartUnit;
  currency: string;
  unavailable: string;
  t: (key: string, options?: Record<string, unknown>) => string;
  agents: Array<{ name: string; display_name: string }>;
}) {
  const formatAmount = (value: bigint | null) =>
    metric === "cost" ? formatCost(value, currency, unavailable) : formatTokens(value, unavailable);
  return (
    <table className="sr-only" data-testid="token-usage-chart-table">
      <caption>{t("stats:tokenUsageChartDescription", { unit: unitLabelFor(unit, t) })}</caption>
      <thead>
        <tr>
          <th>{t("stats:dateRange")}</th>
          <th>{t(metric === "cost" ? "stats:cost" : "stats:totalTokens")}</th>
          {entries.map((entry) => (
            <th key={entry.key}>{entryLabel(entry, agents, t)}</th>
          ))}
          <th>{t("stats:coverage")}</th>
        </tr>
      </thead>
      <tbody>
        {points.map((point) => (
          <tr key={point.period}>
            <th>
              {formatTokenPeriod(point.period, point.period.length === 7 ? "monthly" : "daily")}
            </th>
            <td>{formatAmount(point.total)}</td>
            {entries.map((entry) => {
              const value = point.values[entry.key];
              return (
                <td key={entry.key}>
                  {value?.incomplete
                    ? `${formatAmount(value.amount)} · ${t("stats:chartIncomplete")}`
                    : formatAmount(value?.amount ?? null)}
                </td>
              );
            })}
            <td>{coverageText(point, t)}</td>
          </tr>
        ))}
      </tbody>
    </table>
  );
}

function entryLabel(
  entry: TokenUsageSeriesEntry,
  agents: Array<{ name: string; display_name: string }>,
  t: (key: string, options?: Record<string, unknown>) => string,
): string {
  if (entry.other) return t("stats:other");
  if (entry.agent !== undefined) return usageAgentLabel(entry.agent, agents, t);
  const model = entry.model || t("common:unknown");
  return entry.provider ? `${model} · ${entry.provider}` : model;
}

function unitLabelFor(
  unit: TokenUsageChartUnit,
  t: (key: string, options?: Record<string, unknown>) => string,
): string {
  const keys: Record<TokenUsageChartUnit, string> = {
    day: "stats:daily",
    week: "stats:weekly",
    month: "stats:monthly",
  };
  return t(keys[unit]);
}

function coverageText(
  point: TokenUsageSeriesPoint,
  t: (key: string, options?: Record<string, unknown>) => string,
): string {
  if (point.incomplete) return t("stats:chartIncomplete");
  if (point.empty) return t("stats:noTokenUsageInRange");
  return t("stats:coverageComplete");
}

function formatPeriod(value: string, unit: TokenUsageChartUnit): string {
  return formatTokenPeriod(value, unit === "month" ? "monthly" : "daily");
}

function defaultUnit(
  rows: TokenUsageRow[],
  start: string | null | undefined,
  end: string | null | undefined,
  range: RangeKey,
): TokenUsageChartUnit {
  const dates = rows
    .map((row) => row.period)
    .filter(Boolean)
    .sort();
  const startDate = dateValue(start ?? dates[0] ?? "");
  const endDate = dateValue(end ?? dates.at(-1) ?? "");
  if (startDate === null || endDate === null) return range === "all" ? "month" : "day";
  const days = Math.floor((endDate - startDate) / 86_400_000);
  if (days > 730) return "month";
  return days > 92 ? "week" : "day";
}

function dateValue(value: string): number | null {
  const match = /^(\d{4}-\d{2}-\d{2})/.exec(value);
  if (!match) return null;
  const date = Date.parse(`${match[1]}T00:00:00Z`);
  return Number.isFinite(date) ? date : null;
}

function scaleForChart(amount: bigint | null, max: bigint): number {
  if (amount === null || amount <= ZERO || max <= ZERO) return 0;
  return Number((amount * MILLION) / max);
}
