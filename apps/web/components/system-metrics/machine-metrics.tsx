"use client";

import type { MouseEvent, PointerEvent } from "react";
import { useTranslation } from "react-i18next";
import { IconCloud, IconServer } from "@tabler/icons-react";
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
import type { SystemMetricSample, SystemMetricsSource } from "@/lib/types/system";
import { cn } from "@/lib/utils";
import { MetricIcon } from "./metric-icon";
import {
  CPU_TONE,
  MEMORY_TONE,
  Trend,
  UsageRing,
  usageTone,
  useMetricLabels,
  useTrend,
} from "./usage-graphics";

const OPEN_DELAY_MS = 150;
const CLOSE_DELAY_MS = 150;
const OTHER_TONE = "text-sky-500";
const TONES: Record<string, string> = { cpu_percent: CPU_TONE, memory_percent: MEMORY_TONE };

type MachineMetricsProps = {
  source: SystemMetricsSource;
  remote: boolean;
  unavailableReason: RemoteMetricsUnavailableReason | null;
  updatedAt?: string;
  metricLimit: number;
  simplified: boolean;
  iconSize: string;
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

function useCustomLabels(): Record<string, string> {
  const labels = useMetricLabels();
  return { cpu_percent: labels.cpu, memory_percent: labels.memory, disk_percent: labels.disk };
}

function BarMetric({
  metric,
  label,
  simplified,
  iconSize,
}: {
  metric: SystemMetricSample;
  /** Undefined for metrics without a configurable label. */
  label: string | undefined;
  simplified: boolean;
  iconSize: string;
}) {
  const { t } = useTranslation();
  const plain = simplified || label === undefined;
  return (
    <span
      role="img"
      className={cn("flex shrink-0 items-center gap-1 tabular-nums", valueTone(metric))}
      aria-label={`${metricLabel(t, metric.id)} ${formatMetric(metric)}`}
    >
      {plain && <MetricIcon id={metric.id} className={iconSize} />}
      {!plain && label && <span className="text-muted-foreground">{label}</span>}
      {!simplified && metric.unit === "%" && (
        <UsageRing
          share={metricShare(metric) ?? 0}
          tone={usageTone(metricShare(metric) ?? 0, TONES[metric.id] ?? OTHER_TONE)}
          testId="system-metric-meter"
          className={iconSize}
        />
      )}
      <span className="font-medium">{formatMetric(metric)}</span>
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

function useMachineTrends(source: SystemMetricsSource, remote: boolean, updatedAt?: string) {
  let key: string | null = null;
  if (remote) {
    // An unidentified remote environment must not borrow the host's history.
    key = machineHistoryKey(source.task_id ?? "", source.session_id ?? "", source.id);
  }
  return {
    cpu_percent: useTrend(key, "cpu", updatedAt),
    memory_percent: useTrend(key, "memory", updatedAt),
  } as Record<string, ReturnType<typeof useTrend> | undefined>;
}

function MetricRow({
  metric,
  trend,
}: {
  metric: SystemMetricSample;
  trend: ReturnType<typeof useTrend> | undefined;
}) {
  const { t } = useTranslation();
  const share = metricShare(metric);
  const tone = usageTone(share ?? 0, TONES[metric.id] ?? OTHER_TONE);
  return (
    <div className="contents">
      <span className="text-muted-foreground">{metricLabel(t, metric.id)}</span>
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

function MachineDetails({ source, remote, unavailableReason, updatedAt }: MachineMetricsProps) {
  const { t } = useTranslation();
  const locale = useDateLocale();
  const trends = useMachineTrends(source, remote, updatedAt);
  const errors = remote ? [] : source.metrics.filter((metric) => metric.error);
  return (
    <>
      <div className="flex items-baseline justify-between gap-2">
        <p className="min-w-0 truncate font-medium">
          {remote ? t("system:remoteEnvironmentMetrics") : source.label || t("system:host")}
        </p>
        <span className="shrink-0 text-[11px] text-muted-foreground">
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
    </>
  );
}

/** One control for the machine: compact readings, with trends on hover, focus or tap. */
export function MachineMetrics(props: MachineMetricsProps) {
  const { source, remote, metricLimit, simplified, iconSize } = props;
  const labels = useCustomLabels();
  const hover = useHoverPopover({ openDelayMs: OPEN_DELAY_MS, closeDelayMs: CLOSE_DELAY_MS });
  const byPointer = (handler: () => void) => (event: PointerEvent) => {
    if (event.pointerType !== "touch") handler();
  };
  const toggle = (event: MouseEvent) => {
    // A click keeps details that hovering already opened.
    event.preventDefault();
    const touch = (event.nativeEvent as globalThis.PointerEvent).pointerType === "touch";
    hover.onOpenChange(touch ? !hover.open : true);
  };
  return (
    <Popover open={hover.open} onOpenChange={hover.onOpenChange}>
      <PopoverTrigger asChild onClick={toggle}>
        <button
          type="button"
          data-testid="app-status-metrics"
          className="flex h-full max-w-[52vw] cursor-pointer items-center gap-2.5 overflow-hidden rounded-md px-1.5 text-[11px] leading-4 hover:bg-muted/70 focus-visible:outline-none focus-visible:ring-1 focus-visible:ring-inset focus-visible:ring-ring"
          onPointerEnter={byPointer(hover.onTriggerEnter)}
          onPointerLeave={byPointer(hover.onTriggerLeave)}
          onBlur={hover.onTriggerLeave}
        >
          {(remote || !simplified) && <SourceIcon remote={remote} iconSize={iconSize} />}
          {source.metrics.slice(0, metricLimit).map((metric) => (
            <BarMetric
              key={metric.id}
              metric={metric}
              label={labels[metric.id]}
              simplified={simplified}
              iconSize={iconSize}
            />
          ))}
          {source.metrics.length === 0 && <span className="text-muted-foreground">-</span>}
        </button>
      </PopoverTrigger>
      <PopoverContent
        align="end"
        className="w-60 gap-1.5 p-2.5 text-xs"
        data-testid="machine-metrics-popover"
        onPointerEnter={byPointer(hover.onContentEnter)}
        onPointerLeave={byPointer(hover.onContentLeave)}
        onOpenAutoFocus={(event) => event.preventDefault()}
        onCloseAutoFocus={(event) => event.preventDefault()}
      >
        <MachineDetails {...props} />
      </PopoverContent>
    </Popover>
  );
}
