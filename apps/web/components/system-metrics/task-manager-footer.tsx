"use client";

import { useTranslation } from "react-i18next";
import { formatBytes } from "@/lib/utils/format-bytes";
import type { SessionResourceEntry, ResourceSessionRow } from "@/lib/types/session-resources";
import { machineTotals } from "./task-manager-model";

function formatCores(value: number, locale: string) {
  return value.toLocaleString(locale, { maximumFractionDigits: 1 });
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
