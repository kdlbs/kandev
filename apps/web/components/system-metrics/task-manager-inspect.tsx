"use client";

import { useTranslation } from "react-i18next";
import { Button } from "@kandev/ui/button";
import type { SessionResourceEntry, ResourceSessionRow } from "@/lib/types/session-resources";
import type { WorkloadRunObservation } from "@/lib/types/background-work";
import { formatBytes } from "@/lib/utils/format-bytes";
import { formatPromptDuration } from "@/lib/turn-duration";
import { orderProcessTree, resolveOutputWorkload } from "./task-manager-model";
import { useResourceFormat } from "./session-resource-details";

const CHOOSE_SESSION = "system:taskManagerChooseSession";

function processDuration(seconds: number | undefined, t: ReturnType<typeof useTranslation>["t"]) {
  if (seconds == null) return "-";
  return formatPromptDuration(seconds, {
    s: t("task:durationUnitSeconds"),
    m: t("task:durationUnitMinutes"),
    h: t("task:durationUnitHours"),
  });
}

function splitProcessCommand(
  process: NonNullable<SessionResourceEntry["frame"]["processes"]>[number],
) {
  const full = process.command || process.name;
  const program = process.name || full.split(/\s+/)[0] || full;
  if (!process.command) return { full, program, args: "" };
  const trimmed = process.command.trim();
  const match = trimmed.match(/^(\S+)(?:\s+([\s\S]*))?$/);
  if (!match) return { full, program, args: "" };
  const executable = match[1];
  const rest = match[2] ?? "";
  const sameProgram =
    executable === program ||
    executable.endsWith(`/${program}`) ||
    executable.endsWith(`\\${program}`);
  return { full, program, args: sameProgram ? rest : trimmed };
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
  showOutput,
  onOpenOutput,
}: {
  process: NonNullable<SessionResourceEntry["frame"]["processes"]>[number];
  depth: number;
  output: WorkloadRunObservation | null;
  showOutput: boolean;
  onOpenOutput: (workload: WorkloadRunObservation) => void;
}) {
  const { t } = useTranslation();
  const format = useResourceFormat();
  const command = splitProcessCommand(process);
  return (
    <tr
      className="border-b border-border/70"
      data-testid={`task-manager-process-${process.pid}`}
      data-depth={depth}
    >
      <td className="w-full max-w-0 px-0.5 py-1.5 sm:px-2">
        <span
          className="flex min-w-0 items-center gap-1 font-mono sm:gap-1.5"
          style={{ paddingLeft: `${depth * 14}px` }}
        >
          {depth > 0 && (
            <span aria-hidden="true" className="shrink-0 text-muted-foreground">
              └
            </span>
          )}
          <span
            className="flex min-w-0 items-baseline gap-0.5 overflow-hidden sm:gap-1.5"
            title={command.full}
            data-testid={`task-manager-process-command-${process.pid}`}
          >
            <span className="shrink-0">{command.program}</span>
            {process.overhead && (
              <span className="shrink-0 rounded bg-muted px-0.5 text-[9px] leading-4 text-muted-foreground sm:px-1 sm:text-[10px]">
                {t("task:sessionResourcesAgent")}
              </span>
            )}
            {command.args && (
              <span className="min-w-0 truncate text-muted-foreground">{command.args}</span>
            )}
          </span>
        </span>
      </td>
      <td className="whitespace-nowrap px-1 py-1.5 text-right tabular-nums sm:px-2">
        {process.pid}
      </td>
      <td className="whitespace-nowrap px-1 py-1.5 text-right tabular-nums sm:px-2">
        {format.cores(process.cpu_cores)}
      </td>
      <td className="whitespace-nowrap px-1 py-1.5 text-right tabular-nums sm:px-2">
        {process.memory_bytes == null ? "-" : formatBytes(process.memory_bytes)}
      </td>
      <td className="whitespace-nowrap px-1 py-1.5 text-right tabular-nums sm:px-2">
        {processDuration(process.age_seconds, t)}
      </td>
      {showOutput && (
        <td className="whitespace-nowrap px-1 py-1.5 text-right sm:px-2">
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
      )}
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
  const rows = orderProcessTree(processes).map(({ process, depth }) => ({
    process,
    depth,
    output: resolveOutputWorkload(workloads, process.work_id),
  }));
  const showOutput = rows.some((row) => row.output !== null);
  return (
    <div className="overflow-x-auto">
      <table className="w-full border-collapse text-[11px] sm:text-xs">
        <thead className="text-muted-foreground">
          <tr className="border-b border-border">
            <th scope="col" className="w-full px-0.5 py-2 text-left font-medium sm:px-2">
              {t("system:taskManagerColumnCommand")}
            </th>
            <th
              scope="col"
              className="whitespace-nowrap px-0.5 py-2 text-right font-medium sm:px-2"
            >
              {t("system:taskManagerColumnPid")}
            </th>
            <th
              scope="col"
              className="whitespace-nowrap px-0.5 py-2 text-right font-medium sm:px-2"
            >
              {t("system:taskManagerColumnCpu")}
            </th>
            <th
              scope="col"
              className="whitespace-nowrap px-0.5 py-2 text-right font-medium sm:px-2"
            >
              {t("system:taskManagerColumnRam")}
            </th>
            <th
              scope="col"
              className="whitespace-nowrap px-0.5 py-2 text-right font-medium sm:px-2"
            >
              {t("system:taskManagerElapsed")}
            </th>
            {showOutput && (
              <th
                scope="col"
                className="whitespace-nowrap px-0.5 py-2 text-right font-medium sm:px-2"
              >
                {t("system:taskManagerColumnOutput")}
              </th>
            )}
          </tr>
        </thead>
        <tbody>
          {rows.map(({ process, depth, output }) => (
            <ProcessRow
              key={`${process.pid}-${process.birth}`}
              process={process}
              depth={depth}
              output={output}
              showOutput={showOutput}
              onOpenOutput={onOpenOutput}
            />
          ))}
        </tbody>
      </table>
    </div>
  );
}

export function WaitingMessage({ text }: { text: string }) {
  return (
    <p role="status" className="py-10 text-center text-xs text-muted-foreground">
      {text}
    </p>
  );
}
