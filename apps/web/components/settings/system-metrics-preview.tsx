"use client";

import { useTranslation } from "react-i18next";
import { MachineMetricsView } from "@/components/system-metrics/machine-metrics";
import { SessionResourcePreview } from "@/components/system-metrics/session-resources";
import type { TrendData } from "@/components/system-metrics/usage-graphics";
import {
  resolveMetricDisplay,
  type ResolvedMetricDisplay,
  type SystemMetricsDisplayPreference,
} from "@/lib/system-metric-display";
import type { SystemMetricLabels, SystemMetricsSource } from "@/lib/types/system";

// Preview-only source text stays empty so localized metric labels resolve at render.
const SAMPLE_SOURCE: SystemMetricsSource = {
  id: "preview-backend",
  label: "",
  kind: "backend",
  metrics: [
    { id: "cpu_percent", label: "", unit: "%", value: 42, available: true },
    { id: "memory_percent", label: "", unit: "%", value: 64, available: true },
    { id: "disk_percent", label: "", unit: "%", value: 12, available: true },
  ],
};

function sampleTrends(now: number): Record<string, TrendData> {
  const points = (values: number[]) =>
    values.map((value, index) => ({
      time: now - (values.length - index) * 20_000,
      value,
    }));
  return {
    cpu_percent: { points: points([28, 35, 42, 38, 42]), end: now },
    memory_percent: { points: points([58, 60, 62, 64, 64]), end: now },
  };
}

export function SystemMetricsPreview({
  indicator,
  rings,
  sessionDetailsTrigger,
  labels,
}: {
  indicator: SystemMetricsDisplayPreference["indicator"];
  rings: boolean;
  sessionDetailsTrigger: SystemMetricsDisplayPreference["sessionDetailsTrigger"];
  labels: SystemMetricLabels;
}) {
  const { t } = useTranslation();
  const display: ResolvedMetricDisplay = resolveMetricDisplay({
    indicator,
    rings,
    sessionDetailsTrigger,
    labels,
  });
  const now = Date.now();
  return (
    <div
      data-testid="system-metrics-preview"
      className="flex flex-wrap items-center gap-x-6 gap-y-3 rounded-md border bg-muted/20 px-3 py-2.5"
    >
      <div className="min-w-0 space-y-1">
        <p className="text-[10px] font-semibold uppercase tracking-[0.12em] text-muted-foreground">
          {t("settings:resourcePreviewComposer")}
        </p>
        <SessionResourcePreview
          display={{
            indicator: display.indicator,
            rings: display.rings,
            labels: display.labels,
            sessionDetailsTrigger: display.sessionDetailsTrigger,
          }}
        />
      </div>
      <div className="min-w-0 space-y-1">
        <p className="text-[10px] font-semibold uppercase tracking-[0.12em] text-muted-foreground">
          {t("settings:resourcePreviewBar")}
        </p>
        <div className="flex h-7 items-center text-foreground">
          <MachineMetricsView
            source={SAMPLE_SOURCE}
            remote={false}
            unavailableReason={null}
            updatedAt={new Date(now).toISOString()}
            metricLimit={3}
            display={display}
            iconSize="size-3.5"
            trends={sampleTrends(now)}
            testId="system-metrics-preview-bar"
            popoverTestId="system-metrics-preview-popover"
          />
        </div>
      </div>
    </div>
  );
}
