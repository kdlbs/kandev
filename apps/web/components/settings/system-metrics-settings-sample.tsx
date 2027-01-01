"use client";

import { MetricIcon } from "@/components/system-metrics/metric-icon";
import {
  CPU_TONE,
  MEMORY_TONE,
  UsageRing,
  usageTone,
} from "@/components/system-metrics/usage-graphics";
import type { SystemMetricIndicator, SystemMetricLabels } from "@/lib/types/system";

const SAMPLE_METRICS = [
  { id: "cpu_percent", key: "cpu", value: 42, share: 0.42, tone: CPU_TONE },
  { id: "memory_percent", key: "memory", value: 64, share: 0.64, tone: MEMORY_TONE },
  { id: "disk_percent", key: "disk", value: 12, share: 0.12, tone: "text-sky-500" },
] as const;

function SampleIndicator({
  id,
  indicator,
  label,
}: {
  id: string;
  indicator: SystemMetricIndicator;
  label: string;
}) {
  if (indicator === "icons") return <MetricIcon id={id} className="size-3.5" />;
  if (indicator === "labels" && label) {
    return <span className="text-xs text-muted-foreground">{label}</span>;
  }
  return null;
}

export function MeterSample({
  indicator,
  rings,
  values,
  labels,
  testId,
}: {
  indicator: SystemMetricIndicator;
  rings: boolean;
  values: boolean;
  labels: SystemMetricLabels;
  testId: string;
}) {
  const showValue = values || !rings;
  return (
    <span
      data-testid={testId}
      aria-hidden="true"
      className="inline-flex shrink-0 items-center gap-2.5"
    >
      {SAMPLE_METRICS.map((metric) => (
        <span key={metric.id} className="inline-flex items-center gap-1 tabular-nums">
          <SampleIndicator id={metric.id} indicator={indicator} label={labels[metric.key]} />
          {rings ? (
            <UsageRing
              share={metric.share}
              tone={usageTone(metric.share, metric.tone)}
              testId="system-metric-meter"
              className="size-3.5"
            />
          ) : null}
          {showValue ? (
            <span className="text-xs font-medium text-foreground">{metric.value}%</span>
          ) : null}
        </span>
      ))}
    </span>
  );
}
