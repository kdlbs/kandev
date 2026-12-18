"use client";

import {
  IconActivity,
  IconCloud,
  IconCpu,
  IconDatabase,
  IconDisc,
  IconFlame,
  IconGauge,
  IconServer,
} from "@tabler/icons-react";
import { Tooltip, TooltipContent, TooltipTrigger } from "@kandev/ui/tooltip";
import type { Locale } from "date-fns";
import type { TFunction } from "i18next";
import { formatTimeDistance, useDateLocale } from "@/lib/i18n/date-locale";
import { useTranslation } from "react-i18next";
import { useAppStore } from "@/components/state-provider";
import { useResponsiveBreakpoint } from "@/hooks/use-responsive-breakpoint";
import { useSystemMetricsSubscription } from "@/hooks/use-system-metrics-subscription";
import { useMetricsFreshnessClock } from "@/hooks/use-metrics-freshness-clock";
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
import { cn } from "@/lib/utils";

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
  const simplified = useAppStore((state) => state.userSettings.systemMetricsDisplay.simplified);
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
  useSystemMetricsSubscription(shouldSubscribeToMetrics(enabled, isMobile, drawerOpen));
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
        simplified={simplified}
        iconSize={iconSize}
      />
    );
  }
  return (
    <BarMetricsSurface
      selection={selection}
      source={source}
      timestamp={snapshot?.timestamp}
      density={density}
      simplified={simplified}
      iconSize={iconSize}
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
  simplified,
  iconSize,
}: {
  selection: MetricsSelection;
  source: SystemMetricsSource | null;
  timestamp?: string;
  simplified: boolean;
  iconSize: string;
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
        {hostSource && !simplified ? (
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
          simplified={simplified}
          iconSize={iconSize}
          selection={selection}
        />
      )}
    </section>
  );
}

function MobileMetricValues({
  source,
  timestamp,
  simplified,
  iconSize,
  selection,
}: {
  source: SystemMetricsSource;
  timestamp?: string;
  simplified: boolean;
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
        layout="grid"
        simplified={simplified}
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

function BarMetricsSurface({
  selection,
  source,
  timestamp,
  density,
  simplified,
  iconSize,
}: {
  selection: MetricsSelection;
  source: SystemMetricsSource | null;
  timestamp?: string;
  density: "full" | "compact";
  simplified: boolean;
  iconSize: string;
}) {
  const { t } = useTranslation();
  const remote = selection.kind === "remote";
  const unavailableReason = remote ? selection.unavailableReason : null;
  return (
    <div
      data-testid="app-status-metrics"
      className="flex h-full max-w-[52vw] items-center overflow-hidden leading-none text-current"
      aria-label={t("system:systemMetrics")}
    >
      {!source ? (
        <EmptyMetrics iconSize={iconSize} />
      ) : (
        <BarSourceMetrics
          source={source}
          updatedAt={timestamp}
          showSourceLabel={density === "full"}
          metricLimit={density === "compact" ? 2 : 4}
          simplified={simplified}
          iconSize={iconSize}
          remote={remote}
          unavailableReason={unavailableReason}
        />
      )}
    </div>
  );
}

function EmptyMetrics({ drawer = false, iconSize }: { drawer?: boolean; iconSize: string }) {
  const { t } = useTranslation();
  return (
    <div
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

function BarSourceMetrics({
  source,
  updatedAt,
  showSourceLabel,
  metricLimit,
  simplified,
  iconSize,
  remote,
  unavailableReason,
}: {
  source: SystemMetricsSource;
  updatedAt?: string;
  showSourceLabel: boolean;
  metricLimit: number;
  simplified: boolean;
  iconSize: string;
  remote: boolean;
  unavailableReason: RemoteMetricsUnavailableReason | null;
}) {
  return (
    <div className="flex h-full max-w-[360px] items-center gap-3 overflow-hidden text-[11px]">
      {remote ? <RemoteSourceBadge updatedAt={updatedAt} iconSize={iconSize} /> : null}
      {!remote && !simplified ? (
        <SourceBadge
          source={source}
          updatedAt={updatedAt}
          showLabel={showSourceLabel}
          iconSize={iconSize}
        />
      ) : null}
      <MetricValues
        source={source}
        updatedAt={updatedAt}
        limit={metricLimit}
        layout="inline"
        simplified={simplified}
        iconSize={iconSize}
        remote={remote}
        unavailableReason={unavailableReason}
      />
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
  limit,
  layout,
  simplified,
  iconSize,
  remote = false,
  unavailableReason = null,
}: {
  source: SystemMetricsSource;
  updatedAt?: string;
  limit?: number;
  layout: "inline" | "grid";
  simplified: boolean;
  iconSize: string;
  remote?: boolean;
  unavailableReason?: RemoteMetricsUnavailableReason | null;
}) {
  const metrics = limit === undefined ? source.metrics : source.metrics.slice(0, limit);
  if (metrics.length === 0) return <span className="text-muted-foreground">-</span>;
  const values = metrics.map((metric) => (
    <MetricValue
      key={metric.id}
      metric={metric}
      source={source}
      updatedAt={updatedAt}
      layout={layout}
      simplified={simplified}
      iconSize={iconSize}
      remote={remote}
      unavailableReason={unavailableReason}
    />
  ));
  if (layout === "grid") {
    return <div className="grid w-full min-w-0 grid-cols-3 gap-x-3 gap-y-4">{values}</div>;
  }
  return <span className="flex min-w-0 items-center gap-3 overflow-hidden">{values}</span>;
}

function MetricValue({
  metric,
  source,
  updatedAt,
  layout,
  simplified,
  iconSize,
  remote,
  unavailableReason,
}: {
  metric: SystemMetricSample;
  source: SystemMetricsSource;
  updatedAt?: string;
  layout: "inline" | "grid";
  simplified: boolean;
  iconSize: string;
  remote: boolean;
  unavailableReason: RemoteMetricsUnavailableReason | null;
}) {
  const { t } = useTranslation();
  const locale = useDateLocale();
  const help = metric.id === "io_load" ? t("system:ioLoadHelp") : null;
  const detailedTile = layout === "grid" && !simplified;
  return (
    <Tooltip>
      <TooltipTrigger asChild>
        <span
          className={cn(
            "items-center gap-1.5 tabular-nums",
            layout === "grid" ? "flex min-h-11 w-full min-w-0" : "inline-flex shrink-0",
            detailedTile && "flex-col items-stretch gap-1",
            metricColor(metric),
          )}
          aria-label={`${metricLabel(t, metric.id)} ${formatMetric(metric)}`}
        >
          {detailedTile ? (
            <span className="flex min-h-8 items-center gap-1 text-xs text-muted-foreground">
              {metricIcon(metric.id, iconSize)}
              <span className="min-w-0 break-words">{metricLabel(t, metric.id)}</span>
            </span>
          ) : (
            metricIcon(metric.id, iconSize)
          )}
          {!simplified ? <MetricMeter metric={metric} wide={detailedTile} /> : null}
          <span
            className={cn(
              "font-medium tracking-[-0.015em] [font-family:var(--font-geist-mono)]",
              detailedTile && "min-w-0 break-words text-lg",
            )}
          >
            {formatMetric(metric)}
          </span>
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

function unavailableReasonText(t: TFunction, reason: RemoteMetricsUnavailableReason): string {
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
function metricLabel(t: TFunction, id: string) {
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

function metricIcon(id: string, iconSize: string) {
  const Icon =
    {
      cpu_percent: IconCpu,
      memory_percent: IconDatabase,
      disk_percent: IconDisc,
      cpu_temp: IconFlame,
      io_load: IconGauge,
    }[id] ?? IconActivity;
  return <Icon className={`${iconSize} shrink-0 opacity-80`} stroke={1.6} />;
}

function MetricMeter({ metric, wide = false }: { metric: SystemMetricSample; wide?: boolean }) {
  if (metric.unit !== "%" || typeof metric.value !== "number") return null;
  const width = `${Math.max(0, Math.min(100, metric.value))}%`;
  return (
    <span
      data-testid="system-metric-meter"
      className={cn(
        "h-1 shrink-0 overflow-hidden rounded-full bg-muted-foreground/20",
        wide ? "order-last mt-1 w-full" : "w-7",
      )}
      aria-hidden="true"
    >
      <span className="block h-full rounded-full bg-current opacity-65" style={{ width }} />
    </span>
  );
}

function formatMetric(metric: SystemMetricSample) {
  if (typeof metric.value !== "number") return "-";
  const value = metric.unit === "%" ? Math.round(metric.value) : Math.round(metric.value * 10) / 10;
  return `${value}${metric.unit ?? ""}`;
}

function metricColor(metric: SystemMetricSample) {
  if (!metric.available) return "text-current opacity-50";
  const thresholdValue = metric.unit === "%" || metric.id === "cpu_temp" ? metric.value : null;
  if (typeof thresholdValue !== "number") return "text-current";
  if (thresholdValue > 95) return "text-destructive";
  if (thresholdValue >= 80) return "text-yellow-500 dark:text-yellow-400";
  return "text-current";
}

// `relative` is interpolated into a translated sentence, so an unlocalized
// date-fns distance would leave "about 1 hour ago" sitting inside Portuguese
// prose. Passing the value through `values` is already the right shape; it just
// needs the active locale to reach the formatter.
function lastUpdatedText(t: TFunction, locale: Locale, updatedAt?: string) {
  const relative = formatTimeDistance(updatedAt, locale);
  if (!relative) return t("system:lastUpdateUnknown");
  return t("system:updatedRelative", { relative });
}
