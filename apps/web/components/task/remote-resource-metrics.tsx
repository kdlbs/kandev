"use client";

import { useTranslation } from "react-i18next";
import { useAppStore } from "@/components/state-provider";
import { useSystemMetricsSubscription } from "@/hooks/use-system-metrics-subscription";
import { useMetricsFreshnessClock } from "@/hooks/use-metrics-freshness-clock";
import { findTaskInSnapshots } from "@/lib/kanban/find-task";
import { formatBinaryBytes } from "@/lib/format-binary-bytes";
import {
  selectScopedMachineFacts,
  selectStatusMetrics,
  type RemoteMetricsUnavailableReason,
} from "@/lib/remote-session-metrics";
import type { RemoteExecutionMetricsSnapshot } from "@/lib/api/domains/task-environment-api";
import type { SystemMetricSample } from "@/lib/types/system";
import { cn } from "@/lib/utils";

type MetricsSelection = ReturnType<typeof selectStatusMetrics>;

export function RemoteResourceMetrics({
  taskId,
  sessionId,
  remoteSnapshot,
}: {
  taskId?: string | null;
  sessionId?: string | null;
  remoteSnapshot?: RemoteExecutionMetricsSnapshot | null;
}) {
  const { t, i18n } = useTranslation();
  const displayEnabled = useAppStore(
    (state) => state.userSettings.systemMetricsDisplay.showInTopbar,
  );
  const snapshot = useAppStore((state) => state.system.metrics);
  const selectedTask = useAppStore((state) =>
    taskId ? findTaskInSnapshots(taskId, state.kanbanMulti.snapshots, state.kanban.tasks) : null,
  );
  const selectedSession = useAppStore((state) =>
    sessionId ? (state.taskSessions.items[sessionId] ?? null) : null,
  );
  const connectionStatus = useAppStore((state) => state.connection.status);
  const now = useMetricsFreshnessClock([
    { timestamp: snapshot?.timestamp, intervalSeconds: snapshot?.interval_seconds },
    ...(snapshot?.sources.map((source) => ({
      timestamp: source.observed_at,
      intervalSeconds: snapshot.interval_seconds,
    })) ?? []),
    { timestamp: remoteSnapshot?.timestamp, intervalSeconds: remoteSnapshot?.interval_seconds },
    {
      timestamp: remoteSnapshot?.source.observed_at,
      intervalSeconds: remoteSnapshot?.interval_seconds,
    },
  ]);
  useSystemMetricsSubscription(displayEnabled);

  if (!displayEnabled || !taskId) return null;
  const selection = selectStatusMetrics({
    taskId,
    sessionId,
    task: selectedTask,
    session: selectedSession,
    connectionStatus,
    snapshot,
    now,
  });
  if (selection.kind !== "remote") return null;
  const machine = selectRemoteMachineFacts(
    selection,
    remoteSnapshot,
    { taskId, sessionId, executionId: selectedSession?.agent_execution_id },
    now,
  );

  return (
    <section
      className="space-y-2 border-t border-border px-3 py-2"
      data-testid="remote-resource-metrics"
    >
      <div className="space-y-1">
        <h3 className="text-xs font-medium text-muted-foreground">
          {t("system:remoteMetricsHeading")}
        </h3>
        {selection.unavailableReason ? (
          <p className="text-xs text-muted-foreground">
            {unavailableReasonText(t, selection.unavailableReason)}
          </p>
        ) : null}
      </div>
      <div className="space-y-2" data-testid="remote-resource-usage">
        {selection.metrics.map((metric) => (
          <ResourceMetricRow key={metric.id} metric={metric} locale={i18n.language} t={t} />
        ))}
      </div>
      {machine ? <MachineSpecifications machine={machine} t={t} /> : null}
    </section>
  );
}

function selectRemoteMachineFacts(
  selection: MetricsSelection,
  remoteSnapshot: RemoteExecutionMetricsSnapshot | null | undefined,
  identity: {
    taskId: string;
    sessionId: string | null | undefined;
    executionId: string | undefined;
  },
  now: number,
) {
  if (selection.kind !== "remote" || selection.unavailableReason !== null) return null;
  return selectScopedMachineFacts(remoteSnapshot, identity, now);
}

function ResourceMetricRow({
  metric,
  locale,
  t,
}: {
  metric: SystemMetricSample;
  locale: string;
  t: ReturnType<typeof useTranslation>["t"];
}) {
  const label = metricLabel(t, metric.id);
  const percentage =
    metric.available && typeof metric.value === "number" ? `${Math.round(metric.value)}%` : "-";
  const capacity = formatCapacity(metric, locale);
  const width =
    typeof metric.value === "number" && metric.available
      ? `${Math.max(0, Math.min(100, metric.value))}%`
      : "0%";
  return (
    <div className="space-y-1.5" aria-label={`${label} ${percentage}`}>
      <div className="flex min-w-0 items-center justify-between gap-3 text-xs">
        <span className="min-w-0 truncate text-foreground">{label}</span>
        <span className="min-w-0 text-right tabular-nums text-muted-foreground [overflow-wrap:anywhere]">
          {capacity ? `${capacity} · ` : ""}
          {percentage}
        </span>
      </div>
      <div className="h-1 overflow-hidden rounded-full bg-muted-foreground/20" aria-hidden="true">
        <div
          className={cn("h-full rounded-full bg-primary", !metric.available && "opacity-0")}
          style={{ width }}
        />
      </div>
    </div>
  );
}

function metricLabel(t: ReturnType<typeof useTranslation>["t"], id: string) {
  switch (id) {
    case "cpu_percent":
      return t("system:metricCpuPercent");
    case "memory_percent":
      return t("system:metricMemoryPercent");
    case "disk_percent":
      return t("system:metricDiskPercent");
    default:
      return id;
  }
}

function MachineSpecifications({
  machine,
  t,
}: {
  machine: NonNullable<ReturnType<typeof selectScopedMachineFacts>>;
  t: ReturnType<typeof useTranslation>["t"];
}) {
  const facts: Array<{ key: string; label: string; value: string }> = [];
  if (machine.processor_model)
    facts.push({ key: "processor", label: t("system:processor"), value: machine.processor_model });
  if (machine.cpu_family)
    facts.push({ key: "family", label: t("system:cpuFamily"), value: machine.cpu_family });
  if (machine.architecture)
    facts.push({
      key: "architecture",
      label: t("system:architecture"),
      value: machine.architecture,
    });
  if (machine.operating_system)
    facts.push({ key: "os", label: t("system:operatingSystem"), value: machine.operating_system });
  if (typeof machine.logical_cpu_count === "number" && machine.logical_cpu_count > 0) {
    facts.push({
      key: "logical-cpus",
      label: t("system:visibleLogicalCpus"),
      value: t("system:logicalCpus", { count: machine.logical_cpu_count }),
    });
  }
  if (typeof machine.cpu_quota_equivalents === "number" && machine.cpu_quota_equivalents > 0) {
    facts.push({
      key: "cpu-quota",
      label: t("system:cpuQuota"),
      value: t("system:cpuEquivalents", { count: machine.cpu_quota_equivalents }),
    });
  }
  if (facts.length === 0) return null;
  return (
    <div
      className="space-y-2 border-t border-border pt-3"
      data-testid="remote-machine-specifications"
    >
      <h4 className="text-xs font-medium text-muted-foreground">
        {t("system:machineSpecifications")}
      </h4>
      <dl className="grid min-w-0 gap-2 text-xs sm:grid-cols-[minmax(0,1fr)_minmax(0,1.5fr)]">
        {facts.map((fact) => (
          <div key={fact.key} className="contents">
            <dt className="min-w-0 text-muted-foreground">{fact.label}</dt>
            <dd className="min-w-0 break-words text-foreground [overflow-wrap:anywhere]">
              {fact.value}
            </dd>
          </div>
        ))}
      </dl>
    </div>
  );
}

function formatCapacity(metric: SystemMetricSample, locale: string) {
  if (typeof metric.total_bytes !== "number" || typeof metric.used_bytes !== "number") return null;
  return `${formatBinaryBytes(metric.used_bytes, locale)} / ${formatBinaryBytes(metric.total_bytes, locale)}`;
}

function unavailableReasonText(
  t: ReturnType<typeof useTranslation>["t"],
  reason: RemoteMetricsUnavailableReason,
) {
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
