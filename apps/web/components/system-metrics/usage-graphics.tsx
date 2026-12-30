"use client";

import { useAppStore, useAppStoreApi } from "@/components/state-provider";
import { resolveMetricDisplay } from "@/lib/system-metric-display";
import { getMetricsHistory } from "@/lib/system-metric-history";
import type { SystemMetricIndicator } from "@/lib/types/system";
import { cn } from "@/lib/utils";
import { strictTimestampMs } from "@/lib/utils/strict-timestamp";
import { MetricIcon } from "./metric-icon";

const RADIUS = 5;
const LENGTH = 2 * Math.PI * RADIUS;
const TREND_WINDOW_MS = 5 * 60_000;
const TREND_BUCKETS = 120;

export const CPU_TONE = "text-emerald-500";
export const MEMORY_TONE = "text-violet-500";

export type TrendPoint = { time: number; value: number | null };
export type TrendData = { points: TrendPoint[]; end: number; windowMs?: number };

export function useMetricDisplay() {
  const display = useAppStore((state) => state.userSettings.systemMetricsDisplay);
  return resolveMetricDisplay(display);
}

/** Draws the chosen label, icon or nothing for one metric reading. */
export function MetricIndicatorGlyph({
  id,
  label,
  indicator,
  iconClassName,
}: {
  id: string;
  label: string;
  indicator: SystemMetricIndicator;
  iconClassName: string;
}) {
  if (indicator === "none") return null;
  if (indicator === "icons") return <MetricIcon id={id} className={iconClassName} />;
  return label ? <span className="min-w-0 truncate text-muted-foreground">{label}</span> : null;
}

/** `share` is 0 to 1. High use replaces the metric's own color. */
export function usageTone(share: number, base: string) {
  if (share > 0.95) return "text-destructive";
  if (share >= 0.8) return "text-yellow-500 dark:text-yellow-400";
  return base;
}

/** The track stays visible at rest and on hover, so an idle ring still reads as a ring. */
export function UsageRing({
  share,
  tone,
  testId,
  className = "size-3.5",
}: {
  share: number;
  tone: string;
  testId?: string;
  className?: string;
}) {
  const filled = LENGTH * Math.min(1, Math.max(0, share));
  const circle = { cx: 6, cy: 6, r: RADIUS, fill: "none", strokeWidth: 2 };
  return (
    <svg
      viewBox="0 0 12 12"
      className={cn("shrink-0 -rotate-90", className, tone)}
      aria-hidden="true"
      data-testid={testId}
    >
      <circle {...circle} className="stroke-muted-foreground/30" />
      <circle {...circle} stroke="currentColor" strokeDasharray={`${filled} ${LENGTH}`} />
    </svg>
  );
}

/**
 * Recent readings of one source; null is the Kandev host. `observedAt` is the
 * latest sample's time, so the server's clock sets the window.
 */
export function useTrend(
  source: string | null,
  channel: "cpu" | "memory",
  observedAt: string | undefined,
): TrendData {
  const history = getMetricsHistory(useAppStoreApi());
  const end = strictTimestampMs(observedAt);
  if (end === null) return { points: [], end: 0 };
  return { points: history.series(source, channel, end, TREND_WINDOW_MS, TREND_BUCKETS), end };
}

/** Splits at gaps, so missing readings are not drawn as a line. */
function trendRuns({ points, end, windowMs = TREND_WINDOW_MS }: TrendData, max: number) {
  const runs: Array<Array<[number, number]>> = [[]];
  for (const { time, value } of points) {
    if (value === null) {
      runs.push([]);
      continue;
    }
    const x = 100 - ((end - time) / windowMs) * 100;
    const y = 30 - Math.min(1, Math.max(0, value / max)) * 28;
    runs[runs.length - 1].push([x, y]);
  }
  return runs.filter((run) => run.length > 1);
}

export function Trend({
  data,
  max,
  tone,
  className,
  grid = false,
}: {
  data: TrendData;
  max: number;
  tone: string;
  className?: string;
  grid?: boolean;
}) {
  return (
    <svg
      viewBox="0 0 100 32"
      preserveAspectRatio="none"
      className={cn("w-full", tone, className)}
      aria-hidden="true"
    >
      {grid &&
        [8, 16, 24].map((y) => (
          <line
            key={y}
            x1="0"
            x2="100"
            y1={y}
            y2={y}
            className="stroke-border"
            vectorEffect="non-scaling-stroke"
          />
        ))}
      {trendRuns(data, max).map((run) => {
        const line = run.map(([x, y]) => `${x.toFixed(2)},${y.toFixed(2)}`).join("L");
        return (
          <g key={run[0][0]}>
            <path
              d={`M${line}L${run[run.length - 1][0].toFixed(2)},32L${run[0][0].toFixed(2)},32Z`}
              fill="currentColor"
              opacity="0.12"
            />
            <path
              d={`M${line}`}
              fill="none"
              stroke="currentColor"
              strokeWidth="1.5"
              vectorEffect="non-scaling-stroke"
            />
          </g>
        );
      })}
      <line
        x1="0"
        x2="100"
        y1="31.5"
        y2="31.5"
        className="stroke-border"
        vectorEffect="non-scaling-stroke"
      />
    </svg>
  );
}
