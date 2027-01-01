"use client";

import { useState } from "react";
import { useTranslation } from "react-i18next";
import {
  IconArrowDown,
  IconArrowUp,
  IconChevronDown,
  IconChevronRight,
  IconCloud,
  IconServer,
} from "@tabler/icons-react";
import { Button } from "@kandev/ui/button";
import { useResponsiveBreakpoint } from "@/hooks/use-responsive-breakpoint";
import { sessionHistoryKey } from "@/lib/system-metric-history";
import { formatBytes } from "@/lib/utils/format-bytes";
import type { SessionResourceEntry, ResourceSessionRow } from "@/lib/types/session-resources";
import { cn } from "@/lib/utils";
import { useResourceFormat } from "./session-resource-details";
import { TaskDetailContent } from "./task-manager-task-detail";
import {
  filterTaskRows,
  idleSummary,
  isHostExecutor,
  rowCpu,
  rowCpuShare,
  rowDisk,
  rowMemory,
  sortTaskRows,
  type SortDirection,
  type TaskSortKey,
} from "./task-manager-model";
import { CPU_TONE, Trend, usageTone, useTrend } from "./usage-graphics";

type SortState = { key: TaskSortKey; direction: SortDirection };
type Translate = ReturnType<typeof useTranslation>["t"];

const COLUMNS: Array<{ key: TaskSortKey; labelKey: string; numeric?: boolean }> = [
  { key: "task", labelKey: "system:taskManagerColumnTask" },
  { key: "executor", labelKey: "system:taskManagerColumnExecutor" },
  { key: "cpu", labelKey: "system:taskManagerColumnCpu", numeric: true },
  { key: "ram", labelKey: "system:taskManagerColumnRam", numeric: true },
  { key: "disk", labelKey: "system:taskManagerColumnDisk", numeric: true },
];

function formatDisk(value: number | null | undefined, t: Translate) {
  if (value == null) return "-";
  return t("task:sessionResourcesPerSecond", { size: formatBytes(value) });
}

function sortAria(active: boolean, direction: SortDirection): "ascending" | "descending" | "none" {
  if (!active) return "none";
  return direction === "asc" ? "ascending" : "descending";
}

function SortHeader({
  column,
  sort,
  onSort,
}: {
  column: (typeof COLUMNS)[number];
  sort: SortState;
  onSort: (key: TaskSortKey) => void;
}) {
  const { t } = useTranslation();
  const active = sort.key === column.key;
  return (
    <th
      scope="col"
      className={cn("px-2 py-2 font-medium", column.numeric ? "text-right" : "text-left")}
      aria-sort={sortAria(active, sort.direction)}
    >
      <button
        type="button"
        onClick={() => onSort(column.key)}
        className={cn(
          "inline-flex cursor-pointer items-center gap-1 rounded px-1 py-0.5 hover:text-foreground focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring",
          active && "text-foreground",
        )}
      >
        {t(column.labelKey)}
        {active &&
          (sort.direction === "asc" ? (
            <IconArrowUp className="size-3" aria-hidden="true" />
          ) : (
            <IconArrowDown className="size-3" aria-hidden="true" />
          ))}
      </button>
    </th>
  );
}

function TaskTitleButton({
  title,
  sessionName,
  expanded,
  onExpand,
}: {
  title: string;
  sessionName: string | undefined;
  expanded: boolean;
  onExpand: () => void;
}) {
  const Chevron = expanded ? IconChevronDown : IconChevronRight;
  return (
    <button
      type="button"
      onClick={onExpand}
      aria-expanded={expanded}
      className="flex min-h-8 w-full min-w-0 cursor-pointer items-center gap-2 text-left hover:text-primary focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring"
    >
      <Chevron className="size-4 shrink-0 text-muted-foreground" aria-hidden="true" />
      <span className="min-w-0">
        <span className="block truncate text-[13px] font-medium leading-tight text-foreground">
          {title}
        </span>
        {sessionName && (
          <span className="block truncate text-xs leading-tight text-muted-foreground">
            {sessionName}
          </span>
        )}
      </span>
    </button>
  );
}

function ExecutorCell({ row, className }: { row: ResourceSessionRow; className?: string }) {
  const label = row.executor_label || row.executor_type || "-";
  const remote = !isHostExecutor(row.executor_type);
  const Icon = remote ? IconCloud : IconServer;
  return (
    <span className={cn("flex min-w-0 items-center gap-1.5 text-muted-foreground", className)}>
      <Icon className="size-3.5 shrink-0" stroke={1.6} aria-hidden="true" />
      <span className="truncate">{label}</span>
    </span>
  );
}

function TaskSparkline({
  row,
  entry,
}: {
  row: ResourceSessionRow;
  entry: SessionResourceEntry | undefined;
}) {
  const frame = entry?.frame;
  const source = frame?.execution_id
    ? sessionHistoryKey(row.session_id, frame.execution_id)
    : "none";
  const trend = useTrend(source, "cpu", frame?.observed_at);
  if (!frame?.available || !frame.execution_id) {
    return <span className="text-muted-foreground">-</span>;
  }
  const peak = Math.max(1, ...trend.points.map((point) => point.value ?? 0));
  const max =
    frame.cpu_capacity_cores && frame.cpu_capacity_cores > 0 ? frame.cpu_capacity_cores : peak;
  const tone = usageTone(rowCpuShare(entry) ?? 0, CPU_TONE);
  return (
    <div className="h-6 w-24" data-testid={`task-manager-sparkline-${row.session_id}`}>
      <Trend data={trend} max={max} tone={tone} className="h-6" />
    </div>
  );
}

function TaskRow({
  row,
  entry,
  expanded,
  onExpand,
  onOpenProcesses,
  onOpenTask,
}: {
  row: ResourceSessionRow;
  entry: SessionResourceEntry | undefined;
  expanded: boolean;
  onExpand: () => void;
  onOpenProcesses: () => void;
  onOpenTask: () => void;
}) {
  const { t } = useTranslation();
  const format = useResourceFormat();
  const memory = rowMemory(entry);
  const share = rowCpuShare(entry);
  const cpuTone = share != null && share >= 0.8 ? usageTone(share, "") : "";
  return (
    <>
      <tr
        className="border-b border-border/70 align-middle"
        data-testid={`task-manager-row-${row.session_id}`}
      >
        <td className="px-2 py-2">
          <TaskTitleButton
            title={row.task_title}
            sessionName={row.session_name}
            expanded={expanded}
            onExpand={onExpand}
          />
        </td>
        <td className="px-2 py-2">
          <ExecutorCell row={row} />
        </td>
        <td className="px-2 py-2">
          <TaskSparkline row={row} entry={entry} />
        </td>
        <td
          className={cn(
            "whitespace-nowrap px-2 py-2 text-right font-semibold tabular-nums",
            cpuTone,
          )}
          data-testid={`task-manager-cpu-${row.session_id}`}
        >
          {format.cores(rowCpu(entry))}
        </td>
        <td
          className="whitespace-nowrap px-2 py-2 text-right tabular-nums"
          data-testid={`task-manager-ram-${row.session_id}`}
        >
          {memory == null ? "-" : format.bytes(memory)}
        </td>
        <td
          className="whitespace-nowrap px-2 py-2 text-right tabular-nums"
          data-testid={`task-manager-disk-${row.session_id}`}
        >
          {formatDisk(rowDisk(entry), t)}
        </td>
      </tr>
      {expanded && (
        <tr
          className="border-b border-border/70 bg-muted/20"
          data-testid={`task-manager-detail-${row.session_id}`}
        >
          <td colSpan={6} className="px-4 pb-3 pt-1 sm:pl-8">
            <TaskDetailContent
              entry={entry}
              onOpenProcesses={onOpenProcesses}
              onOpenTask={onOpenTask}
            />
          </td>
        </tr>
      )}
    </>
  );
}

function TasksTable({
  rows,
  frames,
  expandedSessionId,
  onExpand,
  onOpenProcesses,
  onOpenTask,
}: {
  rows: ResourceSessionRow[];
  frames: Record<string, SessionResourceEntry>;
  expandedSessionId: string | null;
  onExpand: (id: string | null) => void;
  onOpenProcesses: (row: ResourceSessionRow) => void;
  onOpenTask: (row: ResourceSessionRow) => void;
}) {
  const { t } = useTranslation();
  const [sort, setSort] = useState<SortState>({ key: "cpu", direction: "desc" });
  const sorted = sortTaskRows(rows, sort.key, sort.direction, frames);
  const toggleSort = (key: TaskSortKey) =>
    setSort((current) =>
      current.key === key
        ? { key, direction: current.direction === "asc" ? "desc" : "asc" }
        : { key, direction: "asc" },
    );
  return (
    <table className="w-full min-w-[680px] table-fixed border-collapse text-xs">
      <colgroup>
        <col />
        <col className="w-40" />
        <col className="w-28" />
        <col className="w-24" />
        <col className="w-24" />
        <col className="w-28" />
      </colgroup>
      <thead className="sticky top-0 z-10 bg-card text-muted-foreground">
        <tr className="border-b border-border">
          {COLUMNS.slice(0, 2).map((column) => (
            <SortHeader key={column.key} column={column} sort={sort} onSort={toggleSort} />
          ))}
          <th scope="col" className="px-2 py-2 text-left font-medium">
            {t("system:taskManagerColumnLast5Min")}
          </th>
          {COLUMNS.slice(2).map((column) => (
            <SortHeader key={column.key} column={column} sort={sort} onSort={toggleSort} />
          ))}
        </tr>
      </thead>
      <tbody>
        {sorted.map((row) => {
          const expanded = expandedSessionId === row.session_id;
          return (
            <TaskRow
              key={row.session_id}
              row={row}
              entry={frames[row.session_id]}
              expanded={expanded}
              onExpand={() => onExpand(expanded ? null : row.session_id)}
              onOpenProcesses={() => onOpenProcesses(row)}
              onOpenTask={() => onOpenTask(row)}
            />
          );
        })}
      </tbody>
    </table>
  );
}

function TaskMetric({
  label,
  value,
  testId,
  className,
}: {
  label: string;
  value: string;
  testId: string;
  className?: string;
}) {
  return (
    <div className="min-w-0">
      <dt className="text-[10px] uppercase tracking-wide text-muted-foreground">{label}</dt>
      <dd className={cn("truncate tabular-nums", className)} data-testid={testId}>
        {value}
      </dd>
    </div>
  );
}

function TaskCard({
  row,
  entry,
  expanded,
  onExpand,
  onOpenProcesses,
  onOpenTask,
}: {
  row: ResourceSessionRow;
  entry: SessionResourceEntry | undefined;
  expanded: boolean;
  onExpand: () => void;
  onOpenProcesses: () => void;
  onOpenTask: () => void;
}) {
  const { t } = useTranslation();
  const format = useResourceFormat();
  const memory = rowMemory(entry);
  const share = rowCpuShare(entry);
  const cpuTone = share != null && share >= 0.8 ? usageTone(share, "") : "";
  return (
    <div
      className="cursor-pointer rounded-md border border-border/70 p-2"
      data-testid={`task-manager-row-${row.session_id}`}
      onClick={(event) => {
        if ((event.target as HTMLElement).closest("button")) return;
        onExpand();
      }}
    >
      <div className="flex items-start justify-between gap-2">
        <div className="min-w-0 flex-1">
          <TaskTitleButton
            title={row.task_title}
            sessionName={row.session_name}
            expanded={expanded}
            onExpand={onExpand}
          />
        </div>
        <ExecutorCell row={row} className="max-w-[45%] shrink-0" />
      </div>
      <dl className="mt-2 grid grid-cols-3 gap-2 border-t border-border/50 pt-2">
        <TaskMetric
          label={t("system:taskManagerColumnCpu")}
          value={format.cores(rowCpu(entry))}
          testId={`task-manager-cpu-${row.session_id}`}
          className={cpuTone}
        />
        <TaskMetric
          label={t("system:taskManagerColumnRam")}
          value={memory == null ? "-" : format.bytes(memory)}
          testId={`task-manager-ram-${row.session_id}`}
        />
        <TaskMetric
          label={t("system:taskManagerColumnDisk")}
          value={formatDisk(rowDisk(entry), t)}
          testId={`task-manager-disk-${row.session_id}`}
        />
      </dl>
      {expanded && (
        <div
          className="mt-2 border-t border-border/50 pt-2"
          data-testid={`task-manager-detail-${row.session_id}`}
        >
          <TaskDetailContent
            entry={entry}
            onOpenProcesses={onOpenProcesses}
            onOpenTask={onOpenTask}
          />
        </div>
      )}
    </div>
  );
}

function TaskCards({
  rows,
  frames,
  expandedSessionId,
  onExpand,
  onOpenProcesses,
  onOpenTask,
}: {
  rows: ResourceSessionRow[];
  frames: Record<string, SessionResourceEntry>;
  expandedSessionId: string | null;
  onExpand: (id: string | null) => void;
  onOpenProcesses: (row: ResourceSessionRow) => void;
  onOpenTask: (row: ResourceSessionRow) => void;
}) {
  const sorted = sortTaskRows(rows, "cpu", "desc", frames);
  return (
    <div className="space-y-2">
      {sorted.map((row) => {
        const expanded = expandedSessionId === row.session_id;
        return (
          <TaskCard
            key={row.session_id}
            row={row}
            entry={frames[row.session_id]}
            expanded={expanded}
            onExpand={() => onExpand(expanded ? null : row.session_id)}
            onOpenProcesses={() => onOpenProcesses(row)}
            onOpenTask={() => onOpenTask(row)}
          />
        );
      })}
    </div>
  );
}

function TasksStatus({
  kind,
  onRetry,
}: {
  kind: "error" | "loading" | "empty";
  onRetry: () => void;
}) {
  const { t } = useTranslation();
  if (kind === "error") {
    return (
      <div
        role="alert"
        className="flex flex-col items-center justify-center gap-2 py-10 text-xs text-muted-foreground"
      >
        <span>{t("system:taskManagerCouldNotRefresh")}</span>
        <Button
          type="button"
          variant="outline"
          size="sm"
          onClick={onRetry}
          className="min-h-8 cursor-pointer"
        >
          {t("system:taskManagerRetry")}
        </Button>
      </div>
    );
  }
  return (
    <p role="status" className="py-10 text-center text-xs text-muted-foreground">
      {t(kind === "loading" ? "system:taskManagerLoading" : "system:taskManagerNoActiveTasks")}
    </p>
  );
}

export function TaskManagerTasks({
  sessions,
  loading,
  error,
  onRetry,
  frames,
  query,
  hideIdle,
  expandedSessionId,
  onExpand,
  onOpenProcesses,
  onOpenTask,
}: {
  sessions: ResourceSessionRow[];
  loading: boolean;
  error: boolean;
  onRetry: () => void;
  frames: Record<string, SessionResourceEntry>;
  query: string;
  hideIdle: boolean;
  expandedSessionId: string | null;
  onExpand: (id: string | null) => void;
  onOpenProcesses: (row: ResourceSessionRow) => void;
  onOpenTask: (row: ResourceSessionRow) => void;
}) {
  const { t } = useTranslation();
  const { isMobile } = useResponsiveBreakpoint();
  if (error) return <TasksStatus kind="error" onRetry={onRetry} />;
  if (loading && sessions.length === 0) return <TasksStatus kind="loading" onRetry={onRetry} />;
  if (sessions.length === 0) return <TasksStatus kind="empty" onRetry={onRetry} />;
  const idle = idleSummary(sessions, frames);
  const idleFooter = idle.count > 0 && (
    <p
      className="border-t border-border/70 px-8 py-2 text-xs text-muted-foreground"
      data-testid="task-manager-idle-summary"
    >
      {t("system:taskManagerIdleSummary", {
        count: idle.count,
        memory: formatBytes(idle.memory),
      })}
    </p>
  );
  const rows = filterTaskRows(sessions, query, hideIdle, frames);
  if (rows.length === 0) {
    return (
      <>
        <p role="status" className="py-10 text-center text-xs text-muted-foreground">
          {t("system:taskManagerNoActiveTasks")}
        </p>
        {idleFooter}
      </>
    );
  }
  const props = {
    rows,
    frames,
    expandedSessionId,
    onExpand,
    onOpenProcesses,
    onOpenTask,
  };
  return (
    <>
      {isMobile ? (
        <TaskCards {...props} />
      ) : (
        <div className="overflow-x-auto">
          <TasksTable {...props} />
        </div>
      )}
      {idleFooter}
    </>
  );
}
