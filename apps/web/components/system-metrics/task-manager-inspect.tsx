"use client";

import { useMemo } from "react";
import { useTranslation } from "react-i18next";
import { Button } from "@kandev/ui/button";
import { useAppStore, useAppStoreApi } from "@/components/state-provider";
import { useRouter } from "@/lib/routing/client-router";
import { getMetricsHistory, sessionHistoryKey } from "@/lib/system-metric-history";
import type { SessionResourceEntry, ResourceSessionRow } from "@/lib/types/session-resources";
import type { WorkloadRunObservation } from "@/lib/types/background-work";
import { formatBytes } from "@/lib/utils/format-bytes";
import { formatPromptDuration } from "@/lib/turn-duration";
import { strictTimestampMs } from "@/lib/utils/strict-timestamp";
import { Trend, type TrendData } from "./usage-graphics";
import { orderProcessTree, resolveOutputWorkload } from "./task-manager-model";
import { useResourceFormat } from "./session-resource-details";

const WINDOWS = [1, 5, 15] as const;
const CHOOSE_SESSION = "system:taskManagerChooseSession";
export type PerformanceWindow = (typeof WINDOWS)[number];

export function SessionPicker({
  sessions,
  selectedSessionId,
  onChange,
}: {
  sessions: ResourceSessionRow[];
  selectedSessionId: string | null;
  onChange: (sessionId: string | null) => void;
}) {
  const { t } = useTranslation();
  return (
    <label className="flex min-w-0 items-center gap-2 text-xs text-muted-foreground">
      <span>{t(CHOOSE_SESSION)}</span>
      <select
        aria-label={t(CHOOSE_SESSION)}
        value={selectedSessionId ?? ""}
        onChange={(event) => onChange(event.target.value || null)}
        className="min-h-8 min-w-0 max-w-64 truncate rounded-md border bg-background px-2 text-xs text-foreground"
      >
        <option value="">-</option>
        {sessions.map((session) => (
          <option key={session.session_id} value={session.session_id}>
            {session.task_title}
            {session.executor_label ? ` (${session.executor_label})` : ""}
          </option>
        ))}
      </select>
    </label>
  );
}

function processDuration(seconds: number | undefined, t: ReturnType<typeof useTranslation>["t"]) {
  if (seconds == null) return "-";
  return formatPromptDuration(seconds, {
    s: t("task:durationUnitSeconds"),
    m: t("task:durationUnitMinutes"),
    h: t("task:durationUnitHours"),
  });
}

export function ProcessesPanel({
  row,
  entry,
  workloads,
  onOpenOutput,
}: {
  row: ResourceSessionRow | null;
  entry: SessionResourceEntry | undefined;
  workloads: WorkloadRunObservation[];
  onOpenOutput: (workload: WorkloadRunObservation) => void;
}) {
  const { t } = useTranslation();
  if (!row) return <WaitingMessage text={t(CHOOSE_SESSION)} />;
  const frame = entry?.frame;
  if (!frame?.available) {
    return (
      <WaitingMessage
        text={frame ? t("task:sessionResourcesUnavailable") : t("system:taskManagerWaiting")}
      />
    );
  }
  const processes = frame.processes ?? [];
  if (processes.length === 0) return <WaitingMessage text={t("system:taskManagerWaiting")} />;
  return <ProcessTable processes={processes} workloads={workloads} onOpenOutput={onOpenOutput} />;
}

function ProcessRow({
  process,
  depth,
  output,
  onOpenOutput,
}: {
  process: NonNullable<SessionResourceEntry["frame"]["processes"]>[number];
  depth: number;
  output: WorkloadRunObservation | null;
  onOpenOutput: (workload: WorkloadRunObservation) => void;
}) {
  const { t } = useTranslation();
  const format = useResourceFormat();
  return (
    <tr
      className="border-b border-border/70"
      data-testid={`task-manager-process-${process.pid}`}
      data-depth={depth}
    >
      <td className="w-full max-w-0 px-2 py-1.5">
        <span
          className="flex min-w-0 items-center gap-1.5 font-mono"
          style={{ paddingLeft: `${depth * 14}px` }}
        >
          {depth > 0 && (
            <span aria-hidden="true" className="shrink-0 text-muted-foreground">
              └
            </span>
          )}
          <span
            className="min-w-0 truncate"
            title={process.command || process.name}
            data-testid={`task-manager-process-command-${process.pid}`}
          >
            {process.command || process.name}
          </span>
        </span>
      </td>
      <td className="whitespace-nowrap px-2 py-1.5 text-right tabular-nums">{process.pid}</td>
      <td className="whitespace-nowrap px-2 py-1.5 text-right tabular-nums">
        {format.cores(process.cpu_cores)}
      </td>
      <td className="whitespace-nowrap px-2 py-1.5 text-right tabular-nums">
        {process.memory_bytes == null ? "-" : formatBytes(process.memory_bytes)}
      </td>
      <td className="whitespace-nowrap px-2 py-1.5 text-right tabular-nums">
        {processDuration(process.age_seconds, t)}
      </td>
      <td className="whitespace-nowrap px-2 py-1.5 text-right">
        {output ? (
          <Button
            type="button"
            variant="outline"
            size="sm"
            className="min-h-7 cursor-pointer"
            onClick={() => onOpenOutput(output)}
          >
            {t("system:taskManagerOpenOutput")}
          </Button>
        ) : (
          "-"
        )}
      </td>
    </tr>
  );
}

function ProcessTable({
  processes,
  workloads,
  onOpenOutput,
}: {
  processes: NonNullable<SessionResourceEntry["frame"]["processes"]>;
  workloads: WorkloadRunObservation[];
  onOpenOutput: (workload: WorkloadRunObservation) => void;
}) {
  const { t } = useTranslation();
  const ordered = orderProcessTree(processes);
  return (
    <div className="overflow-x-auto">
      <table className="w-full border-collapse text-xs">
        <thead className="text-muted-foreground">
          <tr className="border-b border-border">
            <th scope="col" className="w-full px-2 py-2 text-left font-medium">
              {t("system:taskManagerColumnCommand")}
            </th>
            <th scope="col" className="whitespace-nowrap px-2 py-2 text-right font-medium">
              {t("system:taskManagerColumnPid")}
            </th>
            <th scope="col" className="whitespace-nowrap px-2 py-2 text-right font-medium">
              {t("system:taskManagerColumnCpu")}
            </th>
            <th scope="col" className="whitespace-nowrap px-2 py-2 text-right font-medium">
              {t("system:taskManagerColumnRam")}
            </th>
            <th scope="col" className="whitespace-nowrap px-2 py-2 text-right font-medium">
              {t("system:taskManagerElapsed")}
            </th>
            <th scope="col" className="whitespace-nowrap px-2 py-2 text-right font-medium">
              {t("system:taskManagerColumnOutput")}
            </th>
          </tr>
        </thead>
        <tbody>
          {ordered.map(({ process, depth }) => (
            <ProcessRow
              key={`${process.pid}-${process.birth}`}
              process={process}
              depth={depth}
              output={resolveOutputWorkload(workloads, process.work_id)}
              onOpenOutput={onOpenOutput}
            />
          ))}
        </tbody>
      </table>
    </div>
  );
}
function WaitingMessage({ text }: { text: string }) {
  return (
    <p role="status" className="py-10 text-center text-xs text-muted-foreground">
      {text}
    </p>
  );
}

function trendMax(points: Array<{ value: number | null }>, fallback: number | null) {
  const peak = Math.max(0, ...points.map((point) => point.value ?? 0));
  return fallback && fallback > 0 ? fallback : Math.max(1, peak);
}

function TrendCard({
  label,
  value,
  data,
  max,
  tone,
}: {
  label: string;
  value: string;
  data: TrendData;
  max: number;
  tone: string;
}) {
  return (
    <div className="min-w-0 rounded-md border p-2.5" data-testid={`task-manager-trend-${label}`}>
      <div className="flex items-baseline justify-between gap-2">
        <span className="text-muted-foreground">{label}</span>
        <span className="font-semibold tabular-nums">{value}</span>
      </div>
      <Trend data={data} max={max} tone={tone} className="mt-1 h-12" />
    </div>
  );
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

function rateText(value: number | null | undefined, t: ReturnType<typeof useTranslation>["t"]) {
  return value == null ? "-" : t("task:sessionResourcesPerSecond", { size: formatBytes(value) });
}

function PerformanceHeader({
  row,
  windowMinutes,
  onWindowChange,
}: {
  row: ResourceSessionRow;
  windowMinutes: PerformanceWindow;
  onWindowChange: (value: PerformanceWindow) => void;
}) {
  const { t } = useTranslation();
  const executor = row.executor_label || row.executor_type || "-";
  return (
    <div className="flex flex-wrap items-center justify-between gap-2">
      <div className="min-w-0">
        <p className="truncate text-sm font-medium">{row.task_title}</p>
        <p className="truncate text-xs text-muted-foreground">
          {executor}
          {row.session_name ? ` / ${row.session_name}` : ""}
        </p>
      </div>
      <div className="flex gap-1" role="group">
        {WINDOWS.map((minutes) => (
          <Button
            key={minutes}
            type="button"
            variant={windowMinutes === minutes ? "secondary" : "outline"}
            size="sm"
            onClick={() => onWindowChange(minutes)}
            className="min-h-8 cursor-pointer"
            aria-pressed={windowMinutes === minutes}
          >
            {t("system:metricsLastMinutes", { minutes })}
          </Button>
        ))}
      </div>
    </div>
  );
}

function PerformanceTrends({
  frame,
  end,
  series,
}: {
  frame: SessionResourceEntry["frame"];
  end: number;
  series: NonNullable<PerformanceSeries>;
}) {
  const { t } = useTranslation();
  const format = useResourceFormat();
  const cpuText = format.cores(frame.totals.cpu_cores);
  return (
    <>
      <div className="grid gap-2 sm:grid-cols-3">
        <TrendCard
          label={t("system:taskManagerColumnCpu")}
          value={cpuText}
          data={{ points: series.cpu, end }}
          max={trendMax(series.cpu, frame.cpu_capacity_cores ?? null)}
          tone="text-emerald-500"
        />
        <TrendCard
          label={t("system:taskManagerColumnRam")}
          value={frame.totals.memory_bytes == null ? "-" : formatBytes(frame.totals.memory_bytes)}
          data={{ points: series.memory, end }}
          max={trendMax(series.memory, frame.memory_limit_bytes ?? null)}
          tone="text-violet-500"
        />
        <TrendCard
          label={t("system:taskManagerColumnDisk")}
          value={rateText(frame.totals.write_bytes_per_second, t)}
          data={{ points: series.write, end }}
          max={trendMax(series.write, null)}
          tone="text-sky-500"
        />
      </div>
      <p className="text-xs text-muted-foreground">
        {t("task:sessionResourcesRead")}: {rateText(frame.totals.read_bytes_per_second, t)}
        {"  "}
        {t("task:sessionResourcesWrite")}: {rateText(frame.totals.write_bytes_per_second, t)}
      </p>
    </>
  );
}

export function PerformancePanel({
  row,
  entry,
  windowMinutes,
  onWindowChange,
}: {
  row: ResourceSessionRow | null;
  entry: SessionResourceEntry | undefined;
  windowMinutes: PerformanceWindow;
  onWindowChange: (value: PerformanceWindow) => void;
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
    <div className="min-w-0 space-y-3" data-testid="task-manager-performance">
      <PerformanceHeader row={row} windowMinutes={windowMinutes} onWindowChange={onWindowChange} />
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
        <PerformanceTrends frame={frame} end={end} series={series} />
      )}
    </div>
  );
}
