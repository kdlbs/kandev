"use client";

import { useMemo, type ReactNode } from "react";
import { useTranslation } from "react-i18next";
import { useAppStore, useAppStoreApi } from "@/components/state-provider";
import { useRouter } from "@/lib/routing/client-router";
import { getMetricsHistory, sessionHistoryKey } from "@/lib/system-metric-history";
import type { SessionResourceEntry, ResourceSessionRow } from "@/lib/types/session-resources";
import { formatBytes } from "@/lib/utils/format-bytes";
import { strictTimestampMs } from "@/lib/utils/strict-timestamp";
import { Trend, type TrendData } from "./usage-graphics";
import { useResourceFormat } from "./session-resource-details";
import type { PerformanceWindow } from "./task-manager-picker";
import { WaitingMessage } from "./task-manager-inspect";

const CHOOSE_SESSION = "system:taskManagerChooseSession";

function trendMax(points: Array<{ value: number | null }>, fallback: number | null) {
  const peak = Math.max(0, ...points.map((point) => point.value ?? 0));
  return fallback && fallback > 0 ? fallback : Math.max(1, peak);
}

function formatNumber(value: number, locale: string) {
  return value.toLocaleString(locale, { maximumFractionDigits: 2 });
}

function formatMemory(value: number) {
  return formatBytes(value).replace(/\.0 /, " ");
}

function rateText(value: number | null | undefined, t: ReturnType<typeof useTranslation>["t"]) {
  return value == null ? "-" : t("task:sessionResourcesPerSecond", { size: formatBytes(value) });
}

type PerformanceSeries = {
  cpu: Array<{ time: number; value: number | null }>;
  memory: Array<{ time: number; value: number | null }>;
  write: Array<{ time: number; value: number | null }>;
} | null;

function usePerformanceSeries(
  row: ResourceSessionRow | null,
  frame: SessionResourceEntry["frame"] | undefined,
  end: number | null,
  windowMinutes: PerformanceWindow,
): PerformanceSeries {
  const store = useAppStoreApi();
  return useMemo(() => {
    if (!row || !frame?.execution_id || end === null || !frame.available) return null;
    const history = getMetricsHistory(store);
    const key = sessionHistoryKey(row.session_id, frame.execution_id);
    const windowMs = windowMinutes * 60_000;
    return {
      cpu: history.series(key, "cpu", end, windowMs, 80),
      memory: history.series(key, "memory", end, windowMs, 80),
      write: history.series(key, "write", end, windowMs, 80),
    };
  }, [store, row, frame, end, windowMinutes]);
}

function TrendCard({
  kind,
  label,
  value,
  detail,
  data,
  max,
  tone,
  windowMinutes,
  extra,
}: {
  kind: "cpu" | "ram" | "disk";
  label: string;
  value?: string;
  detail?: string;
  data: TrendData;
  max: number;
  tone: string;
  windowMinutes: PerformanceWindow;
  extra?: ReactNode;
}) {
  const { t } = useTranslation();
  return (
    <div
      className="min-w-0 rounded-lg border p-2.5 sm:p-3"
      data-testid={`task-manager-trend-${kind}`}
    >
      <div className="flex flex-wrap items-baseline justify-between gap-x-2 gap-y-1">
        <span className="text-xs text-muted-foreground">{label}</span>
        <span className="flex min-w-0 flex-wrap items-baseline justify-end gap-x-1.5 gap-y-0.5">
          {extra ?? (
            <>
              <span className="text-lg font-semibold tabular-nums">{value}</span>
              {detail && <span className="text-xs text-muted-foreground">{detail}</span>}
            </>
          )}
        </span>
      </div>
      <Trend data={data} max={max} tone={tone} className="mt-2 h-12 sm:h-16" grid />
      <div className="mt-1 flex justify-between text-[11px] text-muted-foreground">
        <span>{t("system:taskManagerMinutesAgo", { minutes: windowMinutes })}</span>
        <span>{t("system:taskManagerNow")}</span>
      </div>
    </div>
  );
}

function PerformanceTrends({
  frame,
  end,
  series,
  windowMinutes,
}: {
  frame: SessionResourceEntry["frame"];
  end: number;
  series: NonNullable<PerformanceSeries>;
  windowMinutes: PerformanceWindow;
}) {
  const { t, i18n } = useTranslation();
  const format = useResourceFormat();
  const windowMs = windowMinutes * 60_000;
  const cpu = frame.totals.cpu_cores;
  const capacity = frame.cpu_capacity_cores;
  const hasCapacity = capacity != null && capacity > 0;
  let cpuValue = format.cores(cpu);
  if (hasCapacity) cpuValue = cpu == null ? "-" : formatNumber(cpu, i18n.language);
  const cpuDetail = hasCapacity
    ? t("task:sessionResourcesOfTotal", {
        total: t("task:sessionResourcesCores", {
          value: formatNumber(capacity, i18n.language),
        }),
      })
    : undefined;
  const memory = frame.totals.memory_bytes;
  const limit = frame.memory_limit_bytes;
  const hasLimit = limit != null && limit > 0;
  const memoryValue = memory == null ? "-" : formatMemory(memory);
  const memoryDetail = hasLimit
    ? t("task:sessionResourcesOfTotal", { total: formatMemory(limit) })
    : undefined;
  const write = frame.totals.write_bytes_per_second;
  const read = frame.totals.read_bytes_per_second;
  return (
    <div className="grid gap-2" data-testid="task-manager-performance-cards">
      <TrendCard
        kind="cpu"
        label={t("system:taskManagerColumnCpu")}
        value={cpuValue}
        detail={cpuDetail}
        data={{ points: series.cpu, end, windowMs }}
        max={trendMax(series.cpu, capacity ?? null)}
        tone="text-emerald-500"
        windowMinutes={windowMinutes}
      />
      <TrendCard
        kind="ram"
        label={t("system:taskManagerColumnRam")}
        value={memoryValue}
        detail={memoryDetail}
        data={{ points: series.memory, end, windowMs }}
        max={trendMax(series.memory, limit ?? null)}
        tone="text-violet-500"
        windowMinutes={windowMinutes}
      />
      <TrendCard
        kind="disk"
        label={t("system:taskManagerColumnDisk")}
        data={{ points: series.write, end, windowMs }}
        max={trendMax(series.write, null)}
        tone="text-sky-500"
        windowMinutes={windowMinutes}
        extra={
          <>
            <span className="text-lg font-semibold tabular-nums">{rateText(write, t)}</span>
            <span className="text-xs text-muted-foreground">{t("task:sessionResourcesWrite")}</span>
            <span className="text-xs text-muted-foreground tabular-nums">{rateText(read, t)}</span>
            <span className="text-xs text-muted-foreground">{t("task:sessionResourcesRead")}</span>
          </>
        }
      />
    </div>
  );
}

export function PerformancePanel({
  row,
  entry,
  windowMinutes,
}: {
  row: ResourceSessionRow | null;
  entry: SessionResourceEntry | undefined;
  windowMinutes: PerformanceWindow;
}) {
  const { t } = useTranslation();
  const router = useRouter();
  const collectExecution = useAppStore(
    (state) => state.system.metrics?.collect_execution !== false,
  );
  const frame = entry?.frame;
  const end = strictTimestampMs(frame?.observed_at);
  const series = usePerformanceSeries(row, frame, end, windowMinutes);
  if (!row) return <WaitingMessage text={t(CHOOSE_SESSION)} />;
  const remote = Boolean(
    row.executor_type && row.executor_type !== "local" && row.executor_type !== "worktree",
  );
  return (
    <div className="min-w-0 space-y-2" data-testid="task-manager-performance">
      {remote && !collectExecution && (
        <p
          className="rounded border border-amber-500/30 bg-amber-500/5 px-2 py-1.5 text-xs text-muted-foreground"
          role="status"
        >
          {t("system:taskManagerCollectionOff")}{" "}
          <button
            type="button"
            className="cursor-pointer underline"
            onClick={() => router.push("/settings/preferences/appearance")}
          >
            {t("system:taskManagerAppearance")}
          </button>
        </p>
      )}
      {!frame?.available || !series || end === null ? (
        <WaitingMessage text={t("system:taskManagerWaiting")} />
      ) : (
        <PerformanceTrends frame={frame} end={end} series={series} windowMinutes={windowMinutes} />
      )}
    </div>
  );
}
