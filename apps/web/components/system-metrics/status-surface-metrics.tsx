"use client";

import { useState } from "react";
import { IconActivity, IconCloud, IconServer } from "@tabler/icons-react";
import { Tooltip, TooltipContent, TooltipTrigger } from "@kandev/ui/tooltip";
import { useDateLocale } from "@/lib/i18n/date-locale";
import { useTranslation } from "react-i18next";
import { useAppStore } from "@/components/state-provider";
import { useResponsiveBreakpoint } from "@/hooks/use-responsive-breakpoint";
import { useSystemMetricsSubscription } from "@/hooks/use-system-metrics-subscription";
import { useMetricsFreshnessClock } from "@/hooks/use-metrics-freshness-clock";
import { openTaskManager } from "@/lib/state/task-manager-dialog";
import type {
  SystemMetricSample,
  SystemMetricsSnapshot,
  SystemMetricsSource,
} from "@/lib/types/system";
import { findTaskInSnapshots } from "@/lib/kanban/find-task";
import {
  selectStatusMetrics,
  type RemoteMetricsUnavailableReason,
} from "@/lib/remote-session-metrics";
import {
  formatMetric,
  lastUpdatedText,
  metricLabel,
  unavailableReasonText,
} from "@/lib/system-metric-display";
import { cn } from "@/lib/utils";
import { MachineMetrics } from "./machine-metrics";
import { MetricIcon } from "./metric-icon";
import { UsageRing, useMetricDisplay } from "./usage-graphics";

type StatusSurfaceMetricsProps = {
  presentation: "bar" | "mobile-drawer";
  density: "full" | "compact";
  drawerOpen: boolean;
  iconSize?: "size-3.5" | "size-4";
};

type MetricsSelection = ReturnType<typeof selectStatusMetrics>;

export function StatusSurfaceMetrics({
  presentation,
  density,
  drawerOpen,
  iconSize = "size-3.5",
}: StatusSurfaceMetricsProps) {
  // Wire/storage name stays stable for existing user settings and API payloads.
  const enabled = useAppStore((state) => state.userSettings.systemMetricsDisplay.showInTopbar);
  const display = useMetricDisplay();
  const snapshot = useAppStore((state) => state.system.metrics);
  const activeTaskId = useAppStore((state) => state.tasks.activeTaskId);
  const activeSessionId = useAppStore((state) => state.tasks.activeSessionId);
  const task = useAppStore((state) =>
    activeTaskId
      ? findTaskInSnapshots(activeTaskId, state.kanbanMulti.snapshots, state.kanban.tasks)
      : null,
  );
  const session = useAppStore((state) =>
    activeSessionId ? (state.taskSessions.items[activeSessionId] ?? null) : null,
  );
  const connectionStatus = useAppStore((state) => state.connection.status);
  const now = useMetricsFreshnessClock([
    { timestamp: snapshot?.timestamp, intervalSeconds: snapshot?.interval_seconds },
    ...(snapshot?.sources.map((source) => ({
      timestamp: source.observed_at,
      intervalSeconds: snapshot.interval_seconds,
    })) ?? []),
  ]);
  const { isMobile } = useResponsiveBreakpoint();
  const [machineActive, setMachineActive] = useState(false);
  useSystemMetricsSubscription(
    shouldSubscribeToMetrics(enabled, isMobile, drawerOpen),
    machineActive || (isMobile && drawerOpen),
  );
  const selection = selectStatusMetrics({
    taskId: activeTaskId,
    sessionId: activeSessionId,
    task,
    session,
    connectionStatus,
    snapshot,
    now,
  });
  if (!shouldRenderMetricsSurface(enabled, isMobile, drawerOpen, selection, snapshot)) return null;
  const source = displaySource(selection);
  if (presentation === "mobile-drawer") {
    return (
      <MobileMetricsSurface
        selection={selection}
        source={source}
        timestamp={snapshot?.timestamp}
        display={display}
        iconSize={iconSize}
        onOpenManager={() => openTaskManager({ tab: "tasks", sessionId: activeSessionId })}
      />
    );
  }
  if (!source) return <EmptyMetrics iconSize={iconSize} />;
  return (
    <MachineMetrics
      source={source}
      remote={selection.kind === "remote"}
      unavailableReason={selection.kind === "remote" ? selection.unavailableReason : null}
      updatedAt={snapshot?.timestamp}
      metricLimit={density === "compact" ? 2 : 4}
      display={display}
      iconSize={iconSize}
      onViewingChange={setMachineActive}
      onOpenManager={() => openTaskManager({ tab: "tasks", sessionId: activeSessionId })}
    />
  );
}

function shouldSubscribeToMetrics(enabled: boolean, isMobile: boolean, drawerOpen: boolean) {
  return enabled && (!isMobile || drawerOpen);
}

function shouldRenderMetricsSurface(
  enabled: boolean,
  isMobile: boolean,
  drawerOpen: boolean,
  selection: MetricsSelection,
  snapshot: SystemMetricsSnapshot | null,
) {
  if (!enabled || (isMobile && !drawerOpen)) return false;
  if (selection.kind === "unresolved" && !snapshot) return false;
  if (selection.kind === "host" && !selection.source && !snapshot) return false;
  return true;
}

function MobileMetricsSurface({
  selection,
  source,
  timestamp,
  display,
  iconSize,
  onOpenManager,
}: {
  selection: MetricsSelection;
  source: SystemMetricsSource | null;
  timestamp?: string;
  display: ReturnType<typeof useMetricDisplay>;
  iconSize: string;
  onOpenManager: () => void;
}) {
  const { t } = useTranslation();
  const remote = selection.kind === "remote";
  const hostSource = selection.kind === "host" ? selection.source : null;
  return (
    <section
      data-testid="app-status-metrics"
      className="w-full min-w-0 space-y-3 rounded-lg border bg-muted/20 p-3"
      aria-label={t("system:systemMetrics")}
    >
      <div className="flex min-w-0 items-center justify-between gap-2 text-xs text-muted-foreground">
        <h3 className="text-[10px] font-semibold uppercase tracking-[0.12em]">
          {t("system:systemMetrics")}
        </h3>
        {hostSource && display.showHostMarker ? (
          <SourceBadge source={hostSource} updatedAt={timestamp} showLabel iconSize={iconSize} />
        ) : null}
        {remote ? <RemoteSourceBadge updatedAt={timestamp} iconSize={iconSize} /> : null}
      </div>
      {!source ? (
        <EmptyMetrics drawer iconSize={iconSize} />
      ) : (
        <MobileMetricValues
          source={source}
          timestamp={timestamp}
          display={display}
          iconSize={iconSize}
          selection={selection}
        />
      )}
      <button
        type="button"
        className="min-h-11 w-full cursor-pointer rounded-md border px-2 text-xs font-medium hover:bg-muted focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring"
        onClick={onOpenManager}
        data-testid="mobile-status-task-manager"
      >
        {t("system:taskManager")}
      </button>
    </section>
  );
}

function MobileMetricValues({
  source,
  timestamp,
  display,
  iconSize,
  selection,
}: {
  source: SystemMetricsSource;
  timestamp?: string;
  display: ReturnType<typeof useMetricDisplay>;
  iconSize: string;
  selection: MetricsSelection;
}) {
  const { t } = useTranslation();
  const remote = selection.kind === "remote";
  const unavailableReason = remote ? selection.unavailableReason : null;
  return (
    <>
      <MetricValues
        source={source}
        updatedAt={timestamp}
        display={display}
        iconSize={iconSize}
        remote={remote}
        unavailableReason={unavailableReason}
      />
      {remote && unavailableReason ? (
        <p
          data-testid="remote-metrics-unavailable"
          role="status"
          aria-live="polite"
          className="px-1 text-xs text-muted-foreground"
        >
          {unavailableReasonText(t, unavailableReason)}
        </p>
      ) : null}
    </>
  );
}

function EmptyMetrics({ drawer = false, iconSize }: { drawer?: boolean; iconSize: string }) {
  const { t } = useTranslation();
  return (
    <div
      data-testid={drawer ? undefined : "app-status-metrics"}
      className={
        drawer
          ? "flex min-h-11 items-center gap-2 rounded-md px-3 text-sm text-muted-foreground"
          : "flex h-full items-center gap-2 text-[11px] text-current opacity-70"
      }
    >
      <IconActivity className={iconSize} />
      <span>{t("system:metricsUnavailable")}</span>
    </div>
  );
}

function SourceBadge({
  source,
  updatedAt,
  showLabel,
  iconSize,
}: {
  source: SystemMetricsSource;
  updatedAt?: string;
  showLabel: boolean;
  iconSize: string;
}) {
  const { t } = useTranslation();
  const locale = useDateLocale();
  return (
    <Tooltip>
      <TooltipTrigger asChild>
        <span
          className="flex shrink-0 items-center gap-1.5 text-current"
          aria-label={t("system:hostMetrics")}
        >
          <IconServer className={iconSize} stroke={1.6} />
          {showLabel ? <span className="max-w-20 truncate">{t("system:host")}</span> : null}
        </span>
      </TooltipTrigger>
      <TooltipContent>
        <div className="space-y-1">
          <div className="font-medium">{t("system:host")}</div>
          <div className="text-xs text-muted-foreground">{source.label}</div>
          <div className="text-xs text-muted-foreground">
            {lastUpdatedText(t, locale, updatedAt)}
          </div>
        </div>
      </TooltipContent>
    </Tooltip>
  );
}

function RemoteSourceBadge({ updatedAt, iconSize }: { updatedAt?: string; iconSize: string }) {
  const { t } = useTranslation();
  const locale = useDateLocale();
  return (
    <Tooltip>
      <TooltipTrigger asChild>
        <span
          className="flex shrink-0 items-center gap-1.5 text-current"
          aria-label={t("system:remoteEnvironmentMetrics")}
          data-testid="remote-metrics-source"
        >
          <IconCloud className={iconSize} stroke={1.6} />
        </span>
      </TooltipTrigger>
      <TooltipContent>
        <div className="space-y-1">
          <div className="font-medium">{t("system:remoteEnvironmentMetrics")}</div>
          <div className="text-xs text-muted-foreground">
            {t("system:remoteMetricsDescription")}
          </div>
          {updatedAt ? (
            <div className="text-xs text-muted-foreground">
              {lastUpdatedText(t, locale, updatedAt)}
            </div>
          ) : null}
        </div>
      </TooltipContent>
    </Tooltip>
  );
}

function MetricValues({
  source,
  updatedAt,
  display,
  iconSize,
  remote,
  unavailableReason,
}: {
  source: SystemMetricsSource;
  updatedAt?: string;
  display: ReturnType<typeof useMetricDisplay>;
  iconSize: string;
  remote: boolean;
  unavailableReason: RemoteMetricsUnavailableReason | null;
}) {
  if (source.metrics.length === 0) return <span className="text-muted-foreground">-</span>;
  return (
    <div className="grid w-full min-w-0 grid-cols-3 gap-x-3 gap-y-4">
      {source.metrics.map((metric) => (
        <MetricValue
          key={metric.id}
          metric={metric}
          source={source}
          updatedAt={updatedAt}
          display={display}
          iconSize={iconSize}
          remote={remote}
          unavailableReason={unavailableReason}
        />
      ))}
    </div>
  );
}

function metricRingShare(metric: SystemMetricSample) {
  if (metric.unit !== "%" || !metric.available || typeof metric.value !== "number") return null;
  return Math.min(1, Math.max(0, metric.value / 100));
}

function MetricValueIndicator({
  metric,
  display,
  iconSize,
}: {
  metric: SystemMetricSample;
  display: ReturnType<typeof useMetricDisplay>;
  iconSize: string;
}) {
  const { t } = useTranslation();
  if (display.indicator === "labels") {
    return (
      <span className="flex min-h-8 items-center gap-1 text-xs text-muted-foreground">
        <span className="min-w-0 break-words">{metricLabel(t, metric.id)}</span>
      </span>
    );
  }
  if (display.indicator === "icons") return <MetricIcon id={metric.id} className={iconSize} />;
  return null;
}

function MetricValue({
  metric,
  source,
  updatedAt,
  display,
  iconSize,
  remote,
  unavailableReason,
}: {
  metric: SystemMetricSample;
  source: SystemMetricsSource;
  updatedAt?: string;
  display: ReturnType<typeof useMetricDisplay>;
  iconSize: string;
  remote: boolean;
  unavailableReason: RemoteMetricsUnavailableReason | null;
}) {
  const { t } = useTranslation();
  const locale = useDateLocale();
  const help = metric.id === "io_load" ? t("system:ioLoadHelp") : null;
  const detailedTile = display.indicator === "labels";
  const share = metricRingShare(metric);
  const showValue = display.values || !display.rings || share === null;
  return (
    <Tooltip>
      <TooltipTrigger asChild>
        <span
          className={cn(
            "flex min-h-11 w-full min-w-0 items-center gap-1.5 tabular-nums",
            detailedTile && "flex-col items-stretch gap-1",
            metricColor(metric),
          )}
          aria-label={`${metricLabel(t, metric.id)} ${formatMetric(metric)}`}
        >
          <MetricValueIndicator metric={metric} display={display} iconSize={iconSize} />
          {display.rings && share !== null ? (
            <UsageRing
              share={share}
              tone={metricColor(metric)}
              testId="system-metric-meter"
              className="size-4"
            />
          ) : null}
          {showValue ? (
            <span
              className={cn(
                "font-medium tracking-[-0.015em] [font-family:var(--font-geist-mono)]",
                detailedTile && "min-w-0 break-words text-lg",
              )}
            >
              {formatMetric(metric)}
            </span>
          ) : null}
        </span>
      </TooltipTrigger>
      <TooltipContent>
        <div className="space-y-1">
          <div className="font-medium">{metricLabel(t, metric.id)}</div>
          {help ? <div className="max-w-72 text-xs text-muted-foreground">{help}</div> : null}
          <div className="text-xs text-muted-foreground">
            {remote
              ? t("system:remoteEnvironmentMetrics")
              : t("system:hostWithLabel", { label: source.label })}
          </div>
          {remote && unavailableReason ? (
            <div className="text-xs text-muted-foreground">
              {unavailableReasonText(t, unavailableReason)}
            </div>
          ) : null}
          <div className="text-xs tabular-nums">{formatMetric(metric)}</div>
          {!remote && metric.error ? (
            <div className="text-xs text-muted-foreground">{metric.error}</div>
          ) : null}
          <div className="text-xs text-muted-foreground">
            {lastUpdatedText(t, locale, updatedAt)}
          </div>
        </div>
      </TooltipContent>
    </Tooltip>
  );
}

function displaySource(
  selection: ReturnType<typeof selectStatusMetrics>,
): SystemMetricsSource | null {
  if (selection.kind === "host") return selection.source;
  if (selection.kind !== "remote") return null;
  return {
    id: selection.source?.id ?? "remote-environment",
    label: selection.source?.label ?? "",
    kind: "execution",
    executor_type: selection.source?.executor_type,
    session_id: selection.source?.session_id,
    task_id: selection.source?.task_id,
    metrics: selection.metrics,
  };
}

function metricColor(metric: SystemMetricSample) {
  if (!metric.available) return "text-current opacity-50";
  const thresholdValue = metric.unit === "%" || metric.id === "cpu_temp" ? metric.value : null;
  if (typeof thresholdValue !== "number") return "text-current";
  if (thresholdValue > 95) return "text-destructive";
  if (thresholdValue >= 80) return "text-yellow-500 dark:text-yellow-400";
  return "text-current";
}
