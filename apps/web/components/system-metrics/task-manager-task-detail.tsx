"use client";

import { useTranslation } from "react-i18next";
import { Button } from "@kandev/ui/button";
import { formatBytes } from "@/lib/utils/format-bytes";
import type { SessionResourceEntry, SessionResourceProcess } from "@/lib/types/session-resources";
import { useResourceFormat } from "./session-resource-details";
import { topProcesses } from "./task-manager-model";

const DETAIL_PROCESS_LIMIT = 5;

function processDisk(process: SessionResourceProcess) {
  const read = process.read_bytes_per_second;
  const write = process.write_bytes_per_second;
  if (read == null && write == null) return null;
  return (read ?? 0) + (write ?? 0);
}

function ProcessDetailRow({
  process,
  t,
}: {
  process: SessionResourceProcess;
  t: ReturnType<typeof useTranslation>["t"];
}) {
  const format = useResourceFormat();
  const disk = processDisk(process);
  return (
    <div className="grid min-h-7 grid-cols-[minmax(0,1fr)_auto_auto] items-center gap-x-3 gap-y-0.5 text-xs tabular-nums sm:grid-cols-[minmax(0,1fr)_4rem_5.5rem_5rem_6rem]">
      <div className="flex min-w-0 items-center gap-1.5">
        <span className="min-w-0 truncate font-mono sm:shrink-0" title={process.name}>
          {process.name}
        </span>
        {process.overhead && (
          <span className="shrink-0 rounded bg-muted px-1 text-[10px] leading-4 text-muted-foreground">
            {t("task:sessionResourcesAgent")}
          </span>
        )}
        <span
          className="hidden min-w-0 truncate font-mono text-muted-foreground sm:inline"
          title={process.command || process.name}
        >
          {process.command || process.name}
        </span>
      </div>
      <span className="hidden whitespace-nowrap text-right text-muted-foreground sm:block">
        {process.pid}
      </span>
      <span className="whitespace-nowrap text-right">{format.cores(process.cpu_cores)}</span>
      <span className="whitespace-nowrap text-right">
        {process.memory_bytes == null ? "-" : formatBytes(process.memory_bytes)}
      </span>
      <span className="hidden whitespace-nowrap text-right sm:block">
        {disk == null ? "-" : t("task:sessionResourcesPerSecond", { size: formatBytes(disk) })}
      </span>
    </div>
  );
}

export function TaskDetailContent({
  entry,
  onOpenProcesses,
  onOpenTask,
}: {
  entry: SessionResourceEntry | undefined;
  onOpenProcesses: () => void;
  onOpenTask: () => void;
}) {
  const { t } = useTranslation();
  const processes = entry?.frame.processes ?? [];
  const visible = topProcesses(processes, DETAIL_PROCESS_LIMIT);
  const rest = processes.length - visible.length;
  return (
    <div className="space-y-2">
      {visible.length > 0 ? (
        <div className="rounded-md bg-muted/40 px-2 py-1">
          {visible.map((process) => (
            <ProcessDetailRow key={`${process.pid}-${process.birth}`} process={process} t={t} />
          ))}
          {rest > 0 && (
            <p className="py-1 text-[11px] text-muted-foreground">
              {t("task:sessionResourcesMore", { count: rest })}
            </p>
          )}
        </div>
      ) : (
        <p className="py-1 text-xs text-muted-foreground">{t("system:taskManagerWaiting")}</p>
      )}
      <div className="flex flex-wrap justify-end gap-1.5">
        <Button
          type="button"
          variant="outline"
          size="sm"
          onClick={onOpenProcesses}
          className="min-h-7 cursor-pointer text-xs"
        >
          {t("system:taskManagerTabProcesses")}
        </Button>
        <Button
          type="button"
          variant="ghost"
          size="sm"
          onClick={onOpenTask}
          className="min-h-7 cursor-pointer text-xs"
        >
          {t("system:taskManagerOpenTask")}
        </Button>
      </div>
    </div>
  );
}
