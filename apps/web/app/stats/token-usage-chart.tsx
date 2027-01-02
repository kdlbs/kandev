"use client";

import { useEffect, useMemo, useState } from "react";
import { Bar, BarChart, CartesianGrid, Rectangle, Tooltip, XAxis, YAxis } from "recharts";
import type { ChartConfig } from "@kandev/ui/chart";
import { ChartContainer } from "@kandev/ui/chart";
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from "@kandev/ui/select";
import { useTranslation } from "react-i18next";
import { useOptionalAppStore } from "@/components/state-provider";
import type { TokenUsageRow } from "@/lib/types/http";
import type { RangeKey } from "./stats-utils";
import { formatStatPeriodRange } from "./stats-format";
import { SegmentedControl, StatsSection } from "./stats-section";
import { formatUsageAxisTick, usageAxisTicks } from "./token-usage-axis";
import {
  ChartLegend,
  ChartTextTable,
  UsageChartTooltip,
  usageSeriesColor,
  usageSeriesLabel,
  type UsageChartPoint,
  type UsageChartText,
} from "./token-usage-chart-text";
import {
  buildTokenUsageSeries,
  type TokenUsageChartMetric,
  type TokenUsageChartUnit,
  type TokenUsageSeries,
  type TokenUsageSeriesEntry,
  type TokenUsageSeriesPoint,
} from "./token-usage-series";
import { entriesWithOwnColor } from "./usage-entry-colors";

type TokenUsageChartProps = {
  rows: TokenUsageRow[];
  range: RangeKey;
  rangeStart?: string | null;
  rangeEnd?: string | null;
  timezone: string;
  entryColors: ReadonlyMap<string, number>;
  split?: "model" | "agent";
  selectedEntryKey?: string | null;
};

type Split = "model" | "agent";

const ZERO = BigInt(0);
const CHART_SCALE = 1_000_000;
const SEGMENT_GAP = 2;
const AXIS_PADDING = 14;
const AXIS_CHARACTER = 7;
const MAX_DAYS_WITHOUT_YEAR = 335;

const TITLE_KEYS: Record<
  TokenUsageChartMetric,
  Record<TokenUsageChartUnit, Record<Split, string>>
> = {
  cost: {
    day: { model: "stats:costPerDayByModel", agent: "stats:costPerDayByAgent" },
    week: { model: "stats:costPerWeekByModel", agent: "stats:costPerWeekByAgent" },
    month: { model: "stats:costPerMonthByModel", agent: "stats:costPerMonthByAgent" },
  },
  tokens: {
    day: { model: "stats:tokensPerDayByModel", agent: "stats:tokensPerDayByAgent" },
    week: { model: "stats:tokensPerWeekByModel", agent: "stats:tokensPerWeekByAgent" },
    month: { model: "stats:tokensPerMonthByModel", agent: "stats:tokensPerMonthByAgent" },
  },
};

export function TokenUsageChart({
  rows,
  range,
  rangeStart,
  rangeEnd,
  timezone,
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
        timezone,
        split,
        visibleEntries: entriesWithOwnColor(entryColors),
      }),
    [entryColors, metric, rangeEnd, rangeStart, rows, selectedCurrency, split, timezone, unit],
  );
  const title = t(TITLE_KEYS[metric][unit][split]);
  const text: UsageChartText = {
    title,
    metric,
    unit,
    currency: series.currency ?? "",
    unavailable: t("common:unavailable"),
    agents,
  };

  return (
    <StatsSection
      title={title}
      hideTitleOnPhone
      testId="token-usage-trend"
      className="relative md:overflow-hidden"
      actions={
        <ChartControls
          metric={metric}
          unit={unit}
          currencies={series.currencies}
          currency={text.currency}
          onMetricChange={setMetric}
          onUnitChange={setSelectedUnit}
          onCurrencyChange={setSelectedCurrency}
        />
      }
    >
      <ChartLegend entries={series.entries} colors={entryColors} agents={agents} />
      <StackedUsageBars
        series={series}
        entryColors={entryColors}
        text={text}
        selectedEntryKey={selectedEntryKey}
      />
      <ChartTextTable series={series} text={text} />
    </StatsSection>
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
    <div className="flex flex-wrap items-center gap-x-3 max-md:w-full max-md:justify-between">
      {metric === "cost" && currencies.length > 1 && (
        <Select value={currency} onValueChange={onCurrencyChange}>
          <SelectTrigger className="w-20" aria-label={t("stats:currency")}>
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
      <SegmentedControl
        label={t("stats:chartMetric")}
        value={metric}
        onChange={onMetricChange}
        choices={[
          { value: "cost", label: t("stats:cost") },
          { value: "tokens", label: t("stats:tokens") },
        ]}
      />
      <SegmentedControl
        label={t("stats:chartUnit")}
        value={unit}
        onChange={onUnitChange}
        choices={[
          { value: "day", label: t("stats:bucketDay") },
          { value: "week", label: t("stats:bucketWeek") },
          { value: "month", label: t("stats:bucketMonth") },
        ]}
      />
    </div>
  );
}

function StackedUsageBars({
  series,
  entryColors,
  text,
  selectedEntryKey,
}: {
  series: TokenUsageSeries;
  entryColors: ReadonlyMap<string, number>;
  text: UsageChartText;
  selectedEntryKey?: string | null;
}) {
  const { t } = useTranslation();
  if (!series.points.some((point) => !point.empty)) {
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
  const amounts = usageAxisTicks(maxTotal);
  const top = amounts.at(-1)!;
  const ticks = new Map(amounts.map((amount) => [scaleForChart(amount, top), amount]));
  const tickLabels = amounts.map((amount) =>
    formatUsageAxisTick(amount, text.metric, text.currency),
  );
  const axisWidth = AXIS_PADDING + AXIS_CHARACTER * Math.max(...tickLabels.map((l) => l.length));
  const data = series.points.map((point) => chartPoint(point, series.entries, top));
  const withYear = spansMoreThanAYear(series.points);
  return (
    <ChartContainer
      config={chartConfig(series.entries, entryColors, (entry) =>
        usageSeriesLabel(entry, series.entries, text.agents, t),
      )}
      className="aspect-auto h-48 w-full min-w-0 md:h-52"
      aria-label={text.title}
    >
      <BarChart
        data={data}
        accessibilityLayer
        margin={{ top: 8, right: 4, bottom: 0, left: 0 }}
        barCategoryGap="20%"
      >
        <CartesianGrid vertical={false} />
        <XAxis
          dataKey="period"
          tickFormatter={(value: string) => formatStatPeriodRange(value, text.unit, withYear)}
          tickLine={false}
          axisLine={false}
          interval="equidistantPreserveStart"
          minTickGap={18}
          tickMargin={8}
        />
        <YAxis
          domain={[0, CHART_SCALE]}
          ticks={[...ticks.keys()]}
          tickFormatter={(value: number) =>
            formatUsageAxisTick(ticks.get(value) ?? ZERO, text.metric, text.currency)
          }
          tickLine={false}
          axisLine={false}
          width={axisWidth}
        />
        <Tooltip
          cursor={{ fill: "var(--muted)", opacity: 0.35 }}
          content={(tooltip) => (
            <UsageChartTooltip
              active={tooltip.active}
              point={tooltip.payload?.[0]?.payload as UsageChartPoint | undefined}
              entries={series.entries}
              colors={entryColors}
              text={text}
            />
          )}
        />
        {series.entries.map((entry, index) => (
          <Bar
            key={entry.key}
            dataKey={`entry-${index}`}
            stackId="usage"
            fill={usageSeriesColor(entry, entryColors)}
            fillOpacity={selectedEntryKey && selectedEntryKey !== entry.key ? 0.25 : 1}
            maxBarSize={36}
            isAnimationActive={false}
            shape={(props: unknown) => <UsageSegment {...(props as SegmentProps)} index={index} />}
          />
        ))}
      </BarChart>
    </ChartContainer>
  );
}

type SegmentProps = {
  x: number;
  y: number;
  width: number;
  height: number;
  fill: string;
  fillOpacity: number;
  payload: UsageChartPoint;
};

/** Only the top segment is rounded. The others end below a gap that separates them. */
function UsageSegment({
  x,
  y,
  width,
  height,
  fill,
  fillOpacity,
  payload,
  index,
}: SegmentProps & { index: number }) {
  if (!(height > 0)) return <g />;
  const isTop = payload.topEntry === index;
  const gap = isTop || height <= SEGMENT_GAP * 2 ? 0 : SEGMENT_GAP;
  return (
    <Rectangle
      x={x}
      y={y + gap}
      width={width}
      height={height - gap}
      fill={fill}
      fillOpacity={fillOpacity}
      radius={isTop ? [3, 3, 0, 0] : 0}
    />
  );
}

function chartPoint(
  point: TokenUsageSeriesPoint,
  entries: TokenUsageSeriesEntry[],
  top: bigint,
): UsageChartPoint {
  const row: UsageChartPoint = { ...point, topEntry: -1 };
  entries.forEach((entry, index) => {
    const scaled = scaleForChart(point.values[entry.key]?.amount ?? null, top);
    row[`entry-${index}`] = scaled;
    if (scaled > 0) row.topEntry = index;
  });
  return row;
}

function chartConfig(
  entries: TokenUsageSeriesEntry[],
  colors: ReadonlyMap<string, number>,
  labelFor: (entry: TokenUsageSeriesEntry) => string,
): ChartConfig {
  return Object.fromEntries(
    entries.map((entry, index) => [
      `entry-${index}`,
      { label: labelFor(entry), color: usageSeriesColor(entry, colors) },
    ]),
  );
}

function spansMoreThanAYear(points: TokenUsageSeriesPoint[]): boolean {
  const first = dateValue(points[0]!.period);
  const last = dateValue(points.at(-1)!.period);
  return first !== null && last !== null && (last - first) / 86_400_000 >= MAX_DAYS_WITHOUT_YEAR;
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
  const match = /^(\d{4}-\d{2})(-\d{2})?/.exec(value);
  if (!match) return null;
  const date = Date.parse(`${match[1]}${match[2] ?? "-01"}T00:00:00Z`);
  return Number.isFinite(date) ? date : null;
}

function scaleForChart(amount: bigint | null, max: bigint): number {
  if (amount === null || amount <= ZERO || max <= ZERO) return 0;
  return Number((amount * BigInt(CHART_SCALE)) / max);
}
