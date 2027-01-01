"use client";

import { useCallback, useMemo } from "react";
import { useTranslation } from "react-i18next";
import { Bar, BarChart, CartesianGrid, Line, LineChart, XAxis, YAxis } from "recharts";
import {
  ChartContainer,
  ChartTooltip,
  ChartTooltipContent,
  type ChartConfig,
} from "@kandev/ui/chart";
import { Empty, EmptyHeader, EmptyTitle } from "@kandev/ui/empty";
import { cn } from "@kandev/ui/utils";
import {
  createXAxisTickFormatter,
  formatYAxisTick,
} from "@/components/task/chat/messages/kandev/rich-output/chart-format";

export type ChartDatum = {
  readonly label: string;
  readonly value: number;
};

export type ChartProps = {
  type: "bar" | "line";
  data: readonly ChartDatum[];
  title?: string;
  valueLabel?: string;
  orientation?: "vertical" | "horizontal";
  emptyText?: string;
};

type SanitizedDatum = {
  label: string;
  value: number | null;
};

type PlotProps = {
  type: "bar" | "line";
  isHorizontal: boolean;
  data: SanitizedDatum[];
  formatCategoryTick: (value: unknown) => string;
  formatNumericTick: (value: unknown) => string;
  allowDecimals: boolean;
};

const VERTICAL_BAR_RADIUS: [number, number, number, number] = [3, 3, 0, 0];
const HORIZONTAL_BAR_RADIUS: [number, number, number, number] = [0, 3, 3, 0];
const VERTICAL_MARGIN = { left: 0, right: 8, top: 4, bottom: 4 } as const;
const HORIZONTAL_MARGIN = { left: 4, right: 12, top: 4, bottom: 4 } as const;
const SMALL_SERIES_DOT_LIMIT = 12;
const FEW_BARS_LABEL_LIMIT = 6;
const HORIZONTAL_ROW_HEIGHT = 28;
const HORIZONTAL_MIN_HEIGHT = 160;
const HORIZONTAL_PADDING = 32;

function clipTickLine(value: string, maxChars: number): string {
  const chars = Array.from(value);
  if (chars.length <= maxChars) return value;
  return `${chars.slice(0, maxChars - 1).join("")}…`;
}

function splitTickLines(raw: string, maxChars: number): string[] {
  const trimmed = raw.trim();
  const words = trimmed.split(/\s+/).filter(Boolean);
  if (words.length <= 1) {
    return [clipTickLine(trimmed, maxChars)];
  }
  const first = words[0];
  const rest = words.slice(1).join(" ");
  return [clipTickLine(first, maxChars), clipTickLine(rest, maxChars)];
}

function maxCharsForBarCount(count: number): number {
  if (count <= 2) return 14;
  if (count <= 4) return 7;
  return 5;
}

function WrappedBarTick({
  x = 0,
  y = 0,
  payload,
  maxChars,
}: {
  x?: number | string;
  y?: number | string;
  payload?: { value?: unknown };
  maxChars: number;
}) {
  const lines = splitTickLines(String(payload?.value ?? ""), maxChars);
  return (
    <g transform={`translate(${x},${y})`}>
      <text x={0} y={0} textAnchor="middle" className="fill-muted-foreground text-[10px]">
        {lines.map((line, index) => (
          <tspan key={index} x={0} dy={index === 0 ? 11 : 12}>
            {line}
          </tspan>
        ))}
      </text>
    </g>
  );
}

function renderVerticalBarPlot({
  data,
  formatCategoryTick,
  formatNumericTick,
  allowDecimals,
}: Omit<PlotProps, "type" | "isHorizontal">) {
  const isFewBars = data.length <= FEW_BARS_LABEL_LIMIT;
  const maxTickChars = maxCharsForBarCount(data.length);

  return (
    <BarChart data={data} accessibilityLayer margin={VERTICAL_MARGIN}>
      <CartesianGrid vertical={false} />
      <XAxis
        dataKey="label"
        tickFormatter={formatCategoryTick}
        tickLine={false}
        axisLine={false}
        interval={isFewBars ? 0 : "preserveEnd"}
        minTickGap={isFewBars ? 0 : 20}
        tickMargin={8}
        height={isFewBars ? 40 : 30}
        tick={
          isFewBars
            ? (tickProps) => <WrappedBarTick {...tickProps} maxChars={maxTickChars} />
            : undefined
        }
      />
      <YAxis
        tickFormatter={formatNumericTick}
        tickLine={false}
        axisLine={false}
        tickMargin={4}
        width={44}
        allowDecimals={allowDecimals}
      />
      <ChartTooltip content={<ChartTooltipContent />} />
      <Bar
        dataKey="value"
        fill="var(--color-value)"
        radius={VERTICAL_BAR_RADIUS}
        maxBarSize={48}
        isAnimationActive={false}
      />
    </BarChart>
  );
}

// Returns a Recharts chart element directly so ResponsiveContainer inside
// ChartContainer receives BarChart/LineChart rather than a wrapper component.
function renderPlot({
  type,
  isHorizontal,
  data,
  formatCategoryTick,
  formatNumericTick,
  allowDecimals,
}: PlotProps) {
  if (type === "line") {
    return (
      <LineChart data={data} accessibilityLayer margin={VERTICAL_MARGIN}>
        <CartesianGrid vertical={false} />
        <XAxis
          dataKey="label"
          tickFormatter={formatCategoryTick}
          tickLine={false}
          axisLine={false}
          minTickGap={20}
          tickMargin={8}
        />
        <YAxis
          tickFormatter={formatNumericTick}
          tickLine={false}
          axisLine={false}
          tickMargin={4}
          width={44}
          allowDecimals={allowDecimals}
        />
        <ChartTooltip content={<ChartTooltipContent />} />
        <Line
          dataKey="value"
          type="monotone"
          stroke="var(--color-value)"
          strokeWidth={2}
          dot={data.length <= SMALL_SERIES_DOT_LIMIT ? { r: 3 } : false}
          activeDot={{ r: 4 }}
          connectNulls={false}
          isAnimationActive={false}
        />
      </LineChart>
    );
  }

  if (isHorizontal) {
    return (
      <BarChart data={data} layout="vertical" accessibilityLayer margin={HORIZONTAL_MARGIN}>
        <CartesianGrid horizontal={false} />
        <XAxis
          type="number"
          tickFormatter={formatNumericTick}
          tickLine={false}
          axisLine={false}
          tickMargin={4}
          allowDecimals={allowDecimals}
        />
        <YAxis
          type="category"
          dataKey="label"
          tickFormatter={formatCategoryTick}
          tickLine={false}
          axisLine={false}
          width={108}
          interval={0}
        />
        <ChartTooltip content={<ChartTooltipContent />} />
        <Bar
          dataKey="value"
          fill="var(--color-value)"
          radius={HORIZONTAL_BAR_RADIUS}
          maxBarSize={48}
          isAnimationActive={false}
        />
      </BarChart>
    );
  }

  return renderVerticalBarPlot({ data, formatCategoryTick, formatNumericTick, allowDecimals });
}

function ChartDataTable({
  caption,
  labelHeader,
  valueHeader,
  rows,
  formatNumericTick,
}: {
  caption: string;
  labelHeader: string;
  valueHeader: string;
  rows: SanitizedDatum[];
  formatNumericTick: (value: unknown) => string;
}) {
  return (
    <table className="sr-only">
      <caption>{caption}</caption>
      <thead>
        <tr>
          <th scope="col">{labelHeader}</th>
          <th scope="col">{valueHeader}</th>
        </tr>
      </thead>
      <tbody>
        {rows.map((row, index) => (
          <tr key={`${row.label}-${index}`}>
            <td>{row.label}</td>
            <td>{row.value === null ? "-" : formatNumericTick(row.value)}</td>
          </tr>
        ))}
      </tbody>
    </table>
  );
}

function ChartCaption({ title }: { title?: string }) {
  if (!title) return null;
  return <figcaption className="text-xs font-medium text-foreground">{title}</figcaption>;
}

export function Chart({
  type,
  data,
  title,
  valueLabel,
  orientation = "vertical",
  emptyText,
}: ChartProps) {
  const { t, i18n } = useTranslation();
  const locale = i18n.resolvedLanguage ?? i18n.language;
  const resolvedValueLabel = valueLabel ?? t("plugins:chatCardChartValue");
  const resolvedLabel = title ?? t("plugins:chatCardChartLabel");
  const isHorizontal = type === "bar" && orientation === "horizontal";

  const sanitized = useMemo<SanitizedDatum[]>(
    () =>
      data.map((item) => ({
        label: item.label,
        value: Number.isFinite(item.value) ? item.value : null,
      })),
    [data],
  );

  const labels = useMemo(() => sanitized.map((item) => item.label), [sanitized]);
  const formatCategoryTick = useMemo(
    () => createXAxisTickFormatter(labels, locale),
    [labels, locale],
  );
  const formatNumericTick = useCallback(
    (value: unknown) => formatYAxisTick(value, locale),
    [locale],
  );
  const allowDecimals = useMemo(
    () => sanitized.some((item) => item.value !== null && !Number.isInteger(item.value)),
    [sanitized],
  );

  const config = useMemo<ChartConfig>(
    () => ({
      value: {
        label: resolvedValueLabel,
        color: "var(--chart-1)",
      },
    }),
    [resolvedValueLabel],
  );

  const horizontalHeight = Math.max(
    HORIZONTAL_MIN_HEIGHT,
    sanitized.length * HORIZONTAL_ROW_HEIGHT + HORIZONTAL_PADDING,
  );

  if (sanitized.length === 0) {
    return (
      <figure className="min-w-0 space-y-2">
        <ChartCaption title={title} />
        <Empty className="min-w-0 px-3 py-6 text-left">
          <EmptyHeader>
            <EmptyTitle className="text-sm">
              {emptyText ?? t("plugins:chatCardChartEmpty")}
            </EmptyTitle>
          </EmptyHeader>
        </Empty>
      </figure>
    );
  }

  return (
    <figure className="min-w-0 space-y-2">
      <ChartCaption title={title} />
      <div
        data-testid="recipe-chart-plot"
        className={cn(
          "w-full min-w-0 max-w-full",
          isHorizontal ? "max-h-80 overflow-y-auto" : "h-48 min-h-48",
        )}
      >
        <ChartContainer
          config={config}
          aria-label={resolvedLabel}
          className={cn(
            "w-full min-w-0 max-w-full aspect-auto",
            isHorizontal ? "min-h-40" : "h-full min-h-48",
          )}
          style={isHorizontal ? { height: horizontalHeight } : undefined}
        >
          {renderPlot({
            type,
            isHorizontal,
            data: sanitized,
            formatCategoryTick,
            formatNumericTick,
            allowDecimals,
          })}
        </ChartContainer>
      </div>
      <ChartDataTable
        caption={resolvedLabel}
        labelHeader={t("plugins:chatCardChartColumnLabel")}
        valueHeader={resolvedValueLabel}
        rows={sanitized}
        formatNumericTick={formatNumericTick}
      />
    </figure>
  );
}
