"use client";

import { useTranslation } from "react-i18next";
import { IconArrowUpRight } from "@tabler/icons-react";
import { formatBytes } from "@/lib/utils/format-bytes";
import type { SessionResourceEntry, ResourceSessionRow } from "@/lib/types/session-resources";
import { machineTotals } from "./task-manager-model";

function formatCores(value: number, locale: string) {
  return value.toLocaleString(locale, { maximumFractionDigits: 2 });
}

function formatMemory(value: number) {
  return formatBytes(value).replace(/\.0 /, " ");
}

export function TaskManagerFooter({
  sessions,
  frames,
}: {
  sessions: ResourceSessionRow[];
  frames: Record<string, SessionResourceEntry>;
}) {
  const { t, i18n } = useTranslation();
  const totals = machineTotals(sessions, frames);
  if (totals.length === 0) return null;
  return (
    <div
      className="flex shrink-0 flex-wrap justify-between gap-x-4 gap-y-1 border-t px-4 py-2 text-[11px] text-muted-foreground tabular-nums"
      data-testid="task-manager-machine-footer"
    >
      {totals.map((group) => (
        <span key={group.key}>
          {t("system:taskManagerMachineTotals", {
            label: group.host ? t("system:host") : group.label,
            cpuUsed: formatCores(group.cpuUsed, i18n.language),
            cpuTotal: formatCores(group.cpuTotal, i18n.language),
            memoryUsed: formatMemory(group.memoryUsed),
            memoryTotal: formatMemory(group.memoryTotal),
          })}
        </span>
      ))}
    </div>
  );
}

export function SelectedSessionFooter({
  row,
  entry,
  onOpenTask,
}: {
  row: ResourceSessionRow | null;
  entry: SessionResourceEntry | undefined;
  onOpenTask: (row: ResourceSessionRow) => void;
}) {
  const { t, i18n } = useTranslation();
  if (!row) return null;
  const frame = entry?.frame;
  const segments: string[] = [];
  if (frame?.available) {
    // Only tabs that request process detail receive the list.
    if (frame.processes) {
      segments.push(t("system:taskManagerProcessCount", { count: frame.processes.length }));
    }
    const cpu = frame.totals.cpu_cores;
    if (cpu != null) {
      const capacity = frame.cpu_capacity_cores;
      const cpuUsed = formatCores(cpu, i18n.language);
      segments.push(
        capacity != null && capacity > 0
          ? `${cpuUsed} ${t("task:sessionResourcesOfTotal", {
              total: t("task:sessionResourcesCores", {
                value: formatCores(capacity, i18n.language),
              }),
            })}`
          : t("task:sessionResourcesCores", { value: cpuUsed }),
      );
    }
    const memory = frame.totals.memory_bytes;
    if (memory != null) {
      const limit = frame.memory_limit_bytes;
      segments.push(
        limit != null && limit > 0
          ? `${formatMemory(memory)} ${t("task:sessionResourcesOfTotal", {
              total: formatMemory(limit),
            })}`
          : formatMemory(memory),
      );
    }
  }
  return (
    <div
      className="flex shrink-0 flex-wrap items-center justify-between gap-x-4 gap-y-1 border-t px-4 py-2 text-[11px] text-muted-foreground tabular-nums"
      data-testid="task-manager-session-footer"
    >
      <span className="flex min-w-0 flex-wrap items-center gap-x-1.5">
        {segments.map((segment, index) => (
          <span key={`${index}-${segment}`} className="inline-flex items-center gap-1.5">
            {index > 0 && <span aria-hidden="true">·</span>}
            <span>{segment}</span>
          </span>
        ))}
      </span>
      <button
        type="button"
        onClick={() => onOpenTask(row)}
        className="inline-flex min-h-7 cursor-pointer items-center gap-1 rounded px-1 text-[11px] text-muted-foreground hover:text-foreground focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring max-sm:min-h-11"
      >
        {t("system:taskManagerOpenTask")}
        <IconArrowUpRight className="size-3.5" aria-hidden="true" />
      </button>
    </div>
  );
}
