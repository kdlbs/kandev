import type { Locale } from "date-fns";
import type { TFunction } from "i18next";
import { formatTimeDistance } from "@/lib/i18n/date-locale";
import { DEFAULT_METRIC_LABELS } from "@/lib/system-metric-labels";
import type {
  SessionDetailsTrigger,
  SystemMetricIndicator,
  SystemMetricLabels,
  SystemMetricSample,
} from "@/lib/types/system";
import type { SessionResourceVisibility } from "@/lib/types/session-resources";
import type { RemoteMetricsUnavailableReason } from "./remote-session-metrics";

export type SystemMetricsDisplayPreference = {
  showInTopbar?: boolean;
  simplified?: boolean;
  sessionVisibility?: SessionResourceVisibility;
  labels?: SystemMetricLabels;
  indicator?: SystemMetricIndicator;
  rings?: boolean;
  sessionDetailsTrigger?: SessionDetailsTrigger;
};

export type ResolvedMetricDisplay = {
  indicator: SystemMetricIndicator;
  rings: boolean;
  labels: SystemMetricLabels;
  /** Legacy Compact users keep the host source icon hidden. */
  showHostMarker: boolean;
  sessionDetailsTrigger: SessionDetailsTrigger;
};

export function resolveMetricDisplay(
  display: SystemMetricsDisplayPreference | undefined,
  defaults: SystemMetricLabels = DEFAULT_METRIC_LABELS,
): ResolvedMetricDisplay {
  const simplified = display?.simplified === true;
  return {
    indicator: display?.indicator ?? (simplified ? "icons" : "labels"),
    rings: display?.rings ?? !simplified,
    labels: display?.labels ?? defaults,
    showHostMarker: !simplified,
    sessionDetailsTrigger: display?.sessionDetailsTrigger === "hover" ? "hover" : "click",
  };
}

export function unavailableReasonText(
  t: TFunction,
  reason: RemoteMetricsUnavailableReason,
): string {
  const keys: Record<RemoteMetricsUnavailableReason, string> = {
    ambiguous: "remoteMetricsUnavailableAmbiguous",
    "collection-disabled": "remoteMetricsUnavailableCollectionDisabled",
    disconnected: "remoteMetricsUnavailableDisconnected",
    "runtime-mismatch": "remoteMetricsUnavailableRuntimeMismatch",
    stale: "remoteMetricsUnavailableStale",
    unavailable: "remoteMetricsUnavailableUnavailable",
    waiting: "remoteMetricsUnavailableWaiting",
  };
  return t(`system:${keys[reason]}`);
}

// The map keys are wire metric ids and the `?? id` fallback returns an
// untranslated id on purpose — both are protocol. Only the values are copy.
export function metricLabel(t: TFunction, id: string) {
  return (
    {
      cpu_percent: t("system:metricCpuPercent"),
      memory_percent: t("system:metricMemoryPercent"),
      disk_percent: t("system:metricDiskPercent"),
      cpu_temp: t("system:metricCpuTemp"),
      io_load: t("system:metricIoLoad"),
    }[id] ?? id
  );
}

export function formatMetric(metric: SystemMetricSample) {
  if (!metric.available || typeof metric.value !== "number") return "-";
  const value = metric.unit === "%" ? Math.round(metric.value) : Math.round(metric.value * 10) / 10;
  return `${value}${metric.unit ?? ""}`;
}

// `relative` is interpolated into a translated sentence, so an unlocalized
// date-fns distance would leave "about 1 hour ago" sitting inside Portuguese
// prose. Passing the value through `values` is already the right shape; it just
// needs the active locale to reach the formatter.
export function lastUpdatedText(t: TFunction, locale: Locale, updatedAt?: string) {
  const relative = formatTimeDistance(updatedAt, locale);
  if (!relative) return t("system:lastUpdateUnknown");
  return t("system:updatedRelative", { relative });
}
