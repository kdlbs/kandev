"use client";

import { useTranslation } from "react-i18next";
import { Button } from "@kandev/ui/button";
import { sessionHistoryKey } from "@/lib/system-metric-history";
import type { SessionResourceFrame, SessionResourceProcess } from "@/lib/types/session-resources";
import { formatBytes } from "@/lib/utils/format-bytes";
import {
  CPU_TONE,
  MEMORY_TONE,
  Trend,
  usageTone,
  useTrend,
  type TrendData,
} from "./usage-graphics";
import { displayProcessCommand } from "./process-command";

const TOP_PROCESS_LIMIT = 5;
export type SessionResourceTrends = { cpu: TrendData; memory: TrendData };

export function useResourceFormat() {
  const { t, i18n } = useTranslation();
  const missing = "-";
  return {
    cores: (value: number | null | undefined) =>
      value == null
        ? missing
        : t("task:sessionResourcesCores", {
            value: value.toLocaleString(i18n.language, { maximumFractionDigits: 2 }),
          }),
    bytes: formatBytes,
    rate: (value: number | null | undefined) =>
      value == null ? missing : t("task:sessionResourcesPerSecond", { size: formatBytes(value) }),
  };
}

function topProcesses(processes: SessionResourceProcess[]) {
  return [...processes]
    .sort(
      (a, b) =>
        (b.cpu_cores ?? 0) - (a.cpu_cores ?? 0) || (b.memory_bytes ?? 0) - (a.memory_bytes ?? 0),
    )
    .slice(0, TOP_PROCESS_LIMIT);
}

function ProcessRow({ process }: { process: SessionResourceProcess }) {
  const { t, i18n } = useTranslation();
  const { program, args, full } = displayProcessCommand(process);
  return (
    <tr className="h-6">
      <td className="w-full max-w-0 pr-6 max-sm:py-1">
        <span className="flex min-w-0 items-center gap-1.5">
          <span className="min-w-0 truncate font-mono" title={full}>
            {program}
            {args && <span className="text-muted-foreground"> {args}</span>}
          </span>
          {process.overhead && (
            <span className="shrink-0 rounded bg-muted px-1 text-[10px] text-muted-foreground">
              {t("task:sessionResourcesAgent")}
            </span>
          )}
        </span>
      </td>
      <td className="pr-5 text-right tabular-nums">
        {process.cpu_cores?.toLocaleString(i18n.language, {
          minimumFractionDigits: 2,
          maximumFractionDigits: 2,
        }) ?? "-"}
      </td>
      <td className="whitespace-nowrap text-right tabular-nums">
        {formatBytes(process.memory_bytes)}
      </td>
    </tr>
  );
}

/** Commands can be very long, so their column is what the popover grows for. */
function ProcessTable({ processes }: { processes: SessionResourceProcess[] }) {
  const { t } = useTranslation();
  const rest = processes.length - TOP_PROCESS_LIMIT;
  const widest = Math.max(
    ...topProcesses(processes).map((process) => {
      const { program, args } = displayProcessCommand(process);
      return program.length + args.length + 1;
    }),
  );
  return (
    <table
      className="w-full border-t"
      style={{ minWidth: `min(${widest}ch + 14rem, 48rem, 100vw - 4rem)` }}
    >
      <thead className="text-muted-foreground">
        <tr className="h-7">
          <th className="text-left font-normal">{t("task:sessionResourcesTopCommands")}</th>
          <th className="whitespace-nowrap pr-5 text-right font-normal">
            {t("task:sessionResourcesCpuCores")}
          </th>
          <th className="text-right font-normal">{t("task:sessionResourcesRam")}</th>
        </tr>
      </thead>
      <tbody>
        {topProcesses(processes).map((process) => (
          <ProcessRow key={`${process.pid}-${process.birth}`} process={process} />
        ))}
        {rest > 0 && (
          <tr className="h-6 text-muted-foreground">
            <td>{t("task:sessionResourcesMore", { count: rest })}</td>
          </tr>
        )}
      </tbody>
    </table>
  );
}

function TrendRow({
  label,
  value,
  detail,
  ...trend
}: {
  label: string;
  value: string;
  detail?: string;
  data: ReturnType<typeof useTrend>;
  max: number;
  tone: string;
}) {
  return (
    <div className="contents">
      <span className="text-muted-foreground">{label}</span>
      <span className="whitespace-nowrap tabular-nums">
        <span className="font-semibold">{value}</span>
        {detail && <span className="text-muted-foreground"> {detail}</span>}
      </span>
      <Trend {...trend} className="h-6 min-w-24" />
    </div>
  );
}

function SessionTotals({
  frame,
  trends,
}: {
  frame: SessionResourceFrame;
  trends: SessionResourceTrends;
}) {
  const { t } = useTranslation();
  const format = useResourceFormat();
  const { cpu, memory } = trends;
  const { totals, cpu_capacity_cores: cores, memory_limit_bytes: limit } = frame;
  const of = (total: string) => t("task:sessionResourcesOfTotal", { total });
  const peak = Math.max(1, ...memory.points.map((point) => point.value ?? 0));
  return (
    <div className="grid grid-cols-[auto_auto_1fr] items-center gap-x-3 gap-y-1.5">
      <TrendRow
        label={t("task:sessionResourcesCpu")}
        value={format.cores(totals.cpu_cores)}
        detail={cores ? of(String(cores)) : undefined}
        data={cpu}
        max={cores ?? 1}
        tone={usageTone(cores ? (totals.cpu_cores ?? 0) / cores : 0, CPU_TONE)}
      />
      <TrendRow
        label={t("task:sessionResourcesRam")}
        value={format.bytes(totals.memory_bytes)}
        detail={limit ? of(format.bytes(limit)) : undefined}
        data={memory}
        max={limit ?? peak}
        tone={usageTone(limit ? (totals.memory_bytes ?? 0) / limit : 0, MEMORY_TONE)}
      />
      <span className="text-muted-foreground">{t("task:sessionResourcesDisk")}</span>
      <span className="col-span-2 whitespace-nowrap tabular-nums text-muted-foreground">
        {t("task:sessionResourcesRead")}{" "}
        <span className="text-foreground">{format.rate(totals.read_bytes_per_second)}</span>
        <span className="ml-3">{t("task:sessionResourcesWrite")}</span>{" "}
        <span className="text-foreground">{format.rate(totals.write_bytes_per_second)}</span>
      </span>
    </div>
  );
}

const EMPTY_TRENDS: SessionResourceTrends = {
  cpu: { points: [], end: 0 },
  memory: { points: [], end: 0 },
};

export function SessionResourceDetailsView({
  frame,
  trends = EMPTY_TRENDS,
  onOpenProcesses,
}: {
  frame: SessionResourceFrame | undefined;
  trends?: SessionResourceTrends;
  onOpenProcesses?: () => void;
}) {
  const { t } = useTranslation();
  if (!frame?.available) {
    return (
      <p className="text-xs text-muted-foreground">
        {frame ? t("task:sessionResourcesUnavailable") : t("task:sessionResourcesWaiting")}
      </p>
    );
  }
  return (
    <div className="space-y-3 text-xs" data-testid="session-resources-details">
      <SessionTotals frame={frame} trends={trends} />
      {frame.processes?.length ? <ProcessTable processes={frame.processes} /> : null}
      {frame.partial && (
        <p className="text-muted-foreground">{t("task:sessionResourcesPartial")}</p>
      )}
      {onOpenProcesses && (
        <div className="flex justify-end">
          <Button
            type="button"
            variant="outline"
            size="sm"
            className="min-h-7 cursor-pointer"
            onClick={onOpenProcesses}
            data-testid="session-resources-processes"
          >
            {t("system:taskManagerOpen")}
          </Button>
        </div>
      )}
    </div>
  );
}

export function SessionResourceDetails({
  frame,
  onOpenProcesses,
}: {
  frame: SessionResourceFrame | undefined;
  onOpenProcesses?: () => void;
}) {
  const source = frame ? sessionHistoryKey(frame.session_id, frame.execution_id ?? "") : "";
  const cpu = useTrend(source, "cpu", frame?.observed_at);
  const memory = useTrend(source, "memory", frame?.observed_at);
  return (
    <SessionResourceDetailsView
      frame={frame}
      trends={{ cpu, memory }}
      onOpenProcesses={onOpenProcesses}
    />
  );
}
