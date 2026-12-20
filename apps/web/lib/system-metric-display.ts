import type { TFunction } from "i18next";
import type { SystemMetricSample } from "@/lib/types/system";
import type { RemoteMetricsUnavailableReason } from "./remote-session-metrics";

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
