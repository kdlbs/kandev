"use client";

import { useEffect, useRef, useState, type MouseEvent, type PointerEvent } from "react";
import { useTranslation } from "react-i18next";
import { IconCloud, IconServer } from "@tabler/icons-react";
import { Button } from "@kandev/ui/button";
import { Popover, PopoverContent, PopoverTrigger } from "@kandev/ui/popover";
import { useHoverPopover } from "@/components/integrations/use-hover-popover";
import { useDateLocale } from "@/lib/i18n/date-locale";
import type { RemoteMetricsUnavailableReason } from "@/lib/remote-session-metrics";
import {
  formatMetric,
  lastUpdatedText,
  metricLabel,
  unavailableReasonText,
} from "@/lib/system-metric-display";
import { machineHistoryKey } from "@/lib/system-metric-history";
import type {
  SessionDetailsTrigger,
  SystemMetricSample,
  SystemMetricsSource,
} from "@/lib/types/system";
import { cn } from "@/lib/utils";
import { MetricIcon } from "./metric-icon";
import {
  CPU_TONE,
  MEMORY_TONE,
  Trend,
  UsageRing,
  usageTone,
  useTrend,
  type TrendData,
} from "./usage-graphics";

const OPEN_DELAY_MS = 150;
const CLOSE_DELAY_MS = 150;
const OTHER_TONE = "text-sky-500";
const TONES: Record<string, string> = { cpu_percent: CPU_TONE, memory_percent: MEMORY_TONE };

export type MachineMetricsDisplay = {
  indicator: "labels" | "icons" | "none";
  rings: boolean;
  values: boolean;
  labels: { cpu: string; memory: string; disk: string };
  showHostMarker: boolean;
  sessionDetailsTrigger: SessionDetailsTrigger;
};

export type MachineTrends = Record<string, TrendData | undefined>;

type MachineMetricsProps = {
  source: SystemMetricsSource;
  remote: boolean;
  unavailableReason: RemoteMetricsUnavailableReason | null;
  updatedAt?: string;
  metricLimit: number;
  display: MachineMetricsDisplay;
  iconSize: string;
  testId?: string;
  popoverTestId?: string;
  onViewingChange?: (active: boolean) => void;
  onOpenManager?: () => void;
};

function metricShare(metric: SystemMetricSample) {
  if (metric.unit !== "%" || !metric.available || typeof metric.value !== "number") return null;
  return Math.min(1, Math.max(0, metric.value / 100));
}

/** Temperature has no share, but the same limits apply to its degrees. */
function valueTone(metric: SystemMetricSample) {
  if (!metric.available) return "opacity-50";
  const share =
    metric.id === "cpu_temp" && typeof metric.value === "number"
      ? metric.value / 100
      : metricShare(metric);
  return usageTone(share ?? 0, "");
}

function BarMetricIndicator({
  metricId,
  label,
  indicator,
  iconSize,
}: {
  metricId: string;
  label: string;
  indicator: MachineMetricsDisplay["indicator"];
  iconSize: string;
}) {
  if (indicator === "icons") return <MetricIcon id={metricId} className={iconSize} />;
  if (indicator === "labels" && label)
    return <span className="text-muted-foreground">{label}</span>;
  return null;
}

function BarMetric({
  metric,
  label,
  indicator,
  rings,
  values,
  iconSize,
}: {
  metric: SystemMetricSample;
  label: string;
  indicator: MachineMetricsDisplay["indicator"];
  rings: boolean;
  values: boolean;
  iconSize: string;
}) {
  const { t } = useTranslation();
  const accessibleName = `${metricLabel(t, metric.id)} ${formatMetric(metric)}`;
  const ringShown = rings && metric.unit === "%";
  const hideValue = !values && ringShown && metric.available;
  return (
    <span
      role="img"
      className={cn("flex shrink-0 items-center gap-1 tabular-nums", valueTone(metric))}
      aria-label={accessibleName}
      title={hideValue ? accessibleName : undefined}
    >
      <BarMetricIndicator
        metricId={metric.id}
        label={label}
        indicator={indicator}
        iconSize={iconSize}
      />
      {ringShown && (
        <UsageRing
          share={metricShare(metric) ?? 0}
          tone={usageTone(metricShare(metric) ?? 0, TONES[metric.id] ?? OTHER_TONE)}
          testId="system-metric-meter"
          className={iconSize}
        />
      )}
      {!hideValue && <span className="font-medium">{formatMetric(metric)}</span>}
    </span>
  );
}

function SourceIcon({ remote, iconSize }: { remote: boolean; iconSize: string }) {
  const { t } = useTranslation();
  const Icon = remote ? IconCloud : IconServer;
  return (
    <span
      role="img"
      className="shrink-0 text-muted-foreground"
      aria-label={remote ? t("system:remoteEnvironmentMetrics") : t("system:hostMetrics")}
      data-testid={remote ? "remote-metrics-source" : undefined}
    >
      <Icon className={iconSize} stroke={1.6} />
    </span>
  );
}

function useMachineTrends(
  source: SystemMetricsSource,
  remote: boolean,
  updatedAt?: string,
): MachineTrends {
  let key: string | null = null;
  if (remote) {
    // An unidentified remote environment must not borrow the host's history.
    key = machineHistoryKey(source.task_id ?? "", source.session_id ?? "", source.id);
  }
  const cpu = useTrend(key, "cpu", updatedAt);
  const memory = useTrend(key, "memory", updatedAt);
  return { cpu_percent: cpu, memory_percent: memory };
}

function machineMetricLabel(t: ReturnType<typeof useTranslation>["t"], metricId: string) {
  if (metricId === "memory_percent") return t("task:sessionResourcesRam");
  return metricLabel(t, metricId);
}

function MetricRow({
  metric,
  trend,
}: {
  metric: SystemMetricSample;
  trend: TrendData | undefined;
}) {
  const { t } = useTranslation();
  const share = metricShare(metric);
  const tone = usageTone(share ?? 0, TONES[metric.id] ?? OTHER_TONE);
  return (
    <div className="contents">
      <span className="text-muted-foreground">{machineMetricLabel(t, metric.id)}</span>
      <span className={cn("text-right font-semibold tabular-nums", valueTone(metric))}>
        {formatMetric(metric)}
      </span>
      {trend && <Trend data={trend} max={100} tone={tone} className="h-5" />}
      {!trend && share !== null && (
        <span className={cn("block h-1 rounded-full bg-muted-foreground/20", tone)}>
          <span
            className="block h-full rounded-full bg-current"
            style={{ width: `${share * 100}%` }}
          />
        </span>
      )}
      {!trend && share === null && <span />}
    </div>
  );
}

function MachineDetails({
  source,
  remote,
  unavailableReason,
  updatedAt,
  trends,
  onOpenManager,
}: {
  source: SystemMetricsSource;
  remote: boolean;
  unavailableReason: RemoteMetricsUnavailableReason | null;
  updatedAt?: string;
  trends: MachineTrends;
  onOpenManager?: () => void;
}) {
  const { t } = useTranslation();
  const locale = useDateLocale();
  const errors = remote ? [] : source.metrics.filter((metric) => metric.error);
  return (
    <>
      <div className="flex items-baseline justify-between gap-2">
        <p className="min-w-0 truncate font-medium">
          {source.label || (remote ? t("system:remoteEnvironmentMetrics") : t("system:host"))}
        </p>
        <span className="shrink-0 text-[11px] text-muted-foreground">
          {remote ? t("system:remote") : t("system:host")},{" "}
          {t("system:metricsLastMinutes", { minutes: 5 })}
        </span>
      </div>
      <div className="grid grid-cols-[auto_auto_minmax(4rem,1fr)] items-center gap-x-2 gap-y-1">
        {source.metrics.map((metric) => (
          <MetricRow key={metric.id} metric={metric} trend={trends[metric.id]} />
        ))}
      </div>
      <div className="space-y-0.5 text-[11px] text-muted-foreground">
        {source.metrics.some((metric) => metric.id === "io_load") && (
          <p>{t("system:ioLoadHelp")}</p>
        )}
        {errors.map((metric) => (
          <p
            key={metric.id}
            className="break-words"
          >{`${metricLabel(t, metric.id)}: ${metric.error}`}</p>
        ))}
        {unavailableReason && <p role="status">{unavailableReasonText(t, unavailableReason)}</p>}
        <p>{lastUpdatedText(t, locale, updatedAt)}</p>
      </div>
      {onOpenManager && (
        <Button
          type="button"
          variant="outline"
          size="sm"
          className="min-h-7 w-full cursor-pointer text-xs"
          onClick={onOpenManager}
          data-testid="machine-metrics-task-manager"
        >
          {t("system:taskManagerOpen")}
        </Button>
      )}
    </>
  );
}

export type MachineMetricsViewProps = MachineMetricsProps & { trends: MachineTrends };

/** Presentational machine control shared by the top bar and status surfaces. */
export function MachineMetricsView(props: MachineMetricsViewProps) {
  const { source, remote, metricLimit, display, iconSize, updatedAt, trends } = props;
  const testId = props.testId ?? "app-status-metrics";
  const popoverTestId = props.popoverTestId ?? "machine-metrics-popover";
  const { t } = useTranslation();
  const [focused, setFocused] = useState(false);
  const triggerRef = useRef<HTMLButtonElement>(null);
  const hoverEnabled = display.sessionDetailsTrigger === "hover";
  const hover = useHoverPopover({
    openDelayMs: OPEN_DELAY_MS,
    closeDelayMs: CLOSE_DELAY_MS,
    disabled: !hoverEnabled,
  });
  useEffect(() => {
    props.onViewingChange?.(hover.open || focused);
  }, [props.onViewingChange, hover.open, focused]);
  useEffect(() => {
    return () => props.onViewingChange?.(false);
  }, [props.onViewingChange]);
  const byPointer = (handler: () => void) => (event: PointerEvent) => {
    if (event.pointerType !== "touch") handler();
  };
  const openManager = () => {
    hover.onOpenChange(false);
    props.onOpenManager?.();
  };
  const toggle = (event: MouseEvent) => {
    event.preventDefault();
    const touch = (event.nativeEvent as globalThis.PointerEvent).pointerType === "touch";
    if (touch) {
      hover.onOpenChange(!hover.open);
      return;
    }
    if (hoverEnabled && props.onOpenManager) {
      // Close any hovered or pending details before the dialog takes focus.
      triggerRef.current?.focus();
      openManager();
      return;
    }
    // A click keeps details that hovering already opened.
    hover.onOpenChange(true);
  };
  const customLabels: Record<string, string> = {
    cpu_percent: display.labels.cpu,
    memory_percent: display.labels.memory,
    disk_percent: display.labels.disk,
  };
  return (
    <Popover open={hover.open} onOpenChange={hover.onOpenChange}>
      <PopoverTrigger asChild onClick={toggle}>
        <button
          ref={triggerRef}
          type="button"
          data-testid={testId}
          className="flex h-full max-w-[52vw] cursor-pointer items-center gap-2.5 overflow-hidden rounded-md px-1.5 text-[11px] leading-4 hover:bg-muted/70 focus-visible:outline-none focus-visible:ring-1 focus-visible:ring-inset focus-visible:ring-ring"
          onPointerEnter={byPointer(hover.onTriggerEnter)}
          onPointerLeave={byPointer(hover.onTriggerLeave)}
          onFocus={() => setFocused(true)}
          onBlur={(event) => {
            setFocused(false);
            hover.onTriggerLeave(event);
          }}
        >
          {(remote || display.showHostMarker) && <SourceIcon remote={remote} iconSize={iconSize} />}
          {source.metrics.slice(0, metricLimit).map((metric) => (
            <BarMetric
              key={metric.id}
              metric={metric}
              label={customLabels[metric.id] ?? metricLabel(t, metric.id)}
              indicator={display.indicator}
              rings={display.rings}
              values={display.values}
              iconSize={iconSize}
            />
          ))}
          {source.metrics.length === 0 && <span className="text-muted-foreground">-</span>}
        </button>
      </PopoverTrigger>
      <PopoverContent
        align="end"
        className="w-60 gap-1.5 p-2.5 text-xs"
        data-testid={popoverTestId}
        onPointerEnter={byPointer(hover.onContentEnter)}
        onPointerLeave={byPointer(hover.onContentLeave)}
        onOpenAutoFocus={(event) => event.preventDefault()}
        onCloseAutoFocus={(event) => event.preventDefault()}
      >
        <MachineDetails
          source={source}
          remote={remote}
          unavailableReason={props.unavailableReason}
          updatedAt={updatedAt}
          trends={trends}
          onOpenManager={props.onOpenManager ? openManager : undefined}
        />
      </PopoverContent>
    </Popover>
  );
}

/** One control for the machine: compact readings, with trends on hover, focus or tap. */
export function MachineMetrics(props: MachineMetricsProps) {
  const trends = useMachineTrends(props.source, props.remote, props.updatedAt);
  return <MachineMetricsView {...props} trends={trends} />;
}
