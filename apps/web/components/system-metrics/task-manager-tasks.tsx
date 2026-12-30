"use client";

import { useState } from "react";
import { useTranslation } from "react-i18next";
import { Button } from "@kandev/ui/button";
import { useResponsiveBreakpoint } from "@/hooks/use-responsive-breakpoint";
import { formatBytes } from "@/lib/utils/format-bytes";
import type { SessionResourceEntry, ResourceSessionRow } from "@/lib/types/session-resources";
import { cn } from "@/lib/utils";
import { useResourceFormat } from "./session-resource-details";
import {
  filterTaskRows,
  rowCpu,
  rowDisk,
  rowMemory,
  sortTaskRows,
  type SortDirection,
  type TaskSortKey,
} from "./task-manager-model";

type SortState = { key: TaskSortKey | null; direction: SortDirection };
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

function sortIndicator(direction: SortDirection) {
  return direction === "asc" ? "v" : "^";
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
        {active && <span aria-hidden="true">{sortIndicator(sort.direction)}</span>}
      </button>
    </th>
  );
}

function TaskTitleButton({
  title,
  expanded,
  onExpand,
}: {
  title: string;
  expanded: boolean;
  onExpand: () => void;
}) {
  return (
    <button
      type="button"
      onClick={onExpand}
      aria-expanded={expanded}
      className="flex min-h-8 min-w-0 cursor-pointer items-center gap-1.5 text-left font-medium hover:text-primary focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring"
    >
      <span aria-hidden="true" className="w-3 shrink-0 text-muted-foreground">
        {expanded ? "v" : ">"}
      </span>
      <span className="truncate">{title}</span>
    </button>
  );
}

function TaskDetailContent({
  row,
  command,
  onOpenProcesses,
  onOpenTask,
}: {
  row: ResourceSessionRow;
  command: string | undefined;
  onOpenProcesses: () => void;
  onOpenTask: () => void;
}) {
  const { t } = useTranslation();
  return (
    <div className="flex flex-wrap items-center justify-between gap-2">
      <div className="min-w-0 space-y-0.5">
        <p className="truncate text-foreground">
          {t("system:taskManagerExpandedSession")}: {row.session_name || row.task_title}
        </p>
        {command && (
          <p className="truncate font-mono text-[11px] text-muted-foreground">{command}</p>
        )}
      </div>
      <div className="flex shrink-0 gap-1.5">
        <Button
          type="button"
          variant="outline"
          size="sm"
          onClick={onOpenProcesses}
          className="min-h-8 cursor-pointer"
        >
          {t("system:taskManagerTabProcesses")}
        </Button>
        <Button
          type="button"
          variant="outline"
          size="sm"
          onClick={onOpenTask}
          className="min-h-8 cursor-pointer"
        >
          {t("system:taskManagerOpenTask")}
        </Button>
      </div>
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
  const command = entry?.frame.processes?.[0]?.command;
  const memory = rowMemory(entry);
  return (
    <>
      <tr
        className="border-b border-border/70 align-middle"
        data-testid={`task-manager-row-${row.session_id}`}
      >
        <td className="px-2 py-1.5">
          <TaskTitleButton title={row.task_title} expanded={expanded} onExpand={onExpand} />
        </td>
        <td className="truncate px-2 py-1.5 text-muted-foreground">
          {row.executor_label || row.executor_type || "-"}
        </td>
        <td
          className="whitespace-nowrap px-2 py-1.5 text-right tabular-nums"
          data-testid={`task-manager-cpu-${row.session_id}`}
        >
          {format.cores(rowCpu(entry))}
        </td>
        <td
          className="whitespace-nowrap px-2 py-1.5 text-right tabular-nums"
          data-testid={`task-manager-ram-${row.session_id}`}
        >
          {memory == null ? "-" : format.bytes(memory)}
        </td>
        <td
          className="whitespace-nowrap px-2 py-1.5 text-right tabular-nums"
          data-testid={`task-manager-disk-${row.session_id}`}
        >
          {formatDisk(rowDisk(entry), t)}
        </td>
      </tr>
      {expanded && (
        <tr
          className="border-b border-border/70 bg-muted/30"
          data-testid={`task-manager-detail-${row.session_id}`}
        >
          <td colSpan={COLUMNS.length} className="px-4 py-2">
            <TaskDetailContent
              row={row}
              command={command}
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
  const [sort, setSort] = useState<SortState>({ key: null, direction: "asc" });
  const sorted = sortTaskRows(rows, sort.key, sort.direction, frames);
  const toggleSort = (key: TaskSortKey) =>
    setSort((current) =>
      current.key === key
        ? { key, direction: current.direction === "asc" ? "desc" : "asc" }
        : { key, direction: "asc" },
    );
  return (
    <table className="w-full min-w-[640px] border-collapse text-xs">
      <thead className="sticky top-0 z-10 bg-card text-muted-foreground">
        <tr className="border-b border-border">
          {COLUMNS.map((column) => (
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

function TaskMetric({ label, value, testId }: { label: string; value: string; testId: string }) {
  return (
    <div className="min-w-0">
      <dt className="text-[10px] uppercase tracking-wide text-muted-foreground">{label}</dt>
      <dd className="truncate tabular-nums" data-testid={testId}>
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
  const command = entry?.frame.processes?.[0]?.command;
  const memory = rowMemory(entry);
  return (
    <div
      className="rounded-md border border-border/70 p-2"
      data-testid={`task-manager-row-${row.session_id}`}
    >
      <div className="flex items-start justify-between gap-2">
        <div className="min-w-0 flex-1">
          <TaskTitleButton title={row.task_title} expanded={expanded} onExpand={onExpand} />
        </div>
        <span className="max-w-[45%] shrink-0 truncate text-right text-muted-foreground">
          {row.executor_label || row.executor_type || "-"}
        </span>
      </div>
      <dl className="mt-2 grid grid-cols-3 gap-2 border-t border-border/50 pt-2">
        <TaskMetric
          label={t("system:taskManagerColumnCpu")}
          value={format.cores(rowCpu(entry))}
          testId={`task-manager-cpu-${row.session_id}`}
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
            row={row}
            command={command}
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
  return (
    <div className="space-y-2">
      {rows.map((row) => {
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
  if (error) {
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
  if (loading && sessions.length === 0) {
    return (
      <p role="status" className="py-10 text-center text-xs text-muted-foreground">
        {t("system:taskManagerLoading")}
      </p>
    );
  }
  if (sessions.length === 0) {
    return (
      <p role="status" className="py-10 text-center text-xs text-muted-foreground">
        {t("system:taskManagerNoActiveTasks")}
      </p>
    );
  }
  const rows = filterTaskRows(sessions, query, hideIdle, frames);
  if (rows.length === 0) {
    return (
      <p role="status" className="py-10 text-center text-xs text-muted-foreground">
        {t("system:taskManagerNoActiveTasks")}
      </p>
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
  return isMobile ? (
    <TaskCards {...props} />
  ) : (
    <div className="overflow-x-auto">
      <TasksTable {...props} />
    </div>
  );
}
