"use client";

import { useRouter } from "@/lib/routing/client-router";
import { IconChevronRight, IconLoader2 } from "@tabler/icons-react";
import { cn, formatRelativeTime } from "@/lib/utils";
import { CompositorSpin } from "@kandev/ui/compositor-spin";
import { useAppStore } from "@/components/state-provider";
import { selectOfficeTaskIsRunning } from "@/lib/state/slices/office/selectors";
import type { OfficeTask } from "@/lib/state/slices/office/types";
import { StatusIcon } from "./status-icon";
import { ExecutionIndicator } from "../components/execution-indicator";
import { useTranslation } from "react-i18next";
import { useResponsiveBreakpoint } from "@/hooks/use-responsive-breakpoint";
import { TaskRowProperties } from "./task-row-properties";
import { STATUS_LABEL_KEYS } from "../lib/label-keys";
import {
  TASK_ROW_WIDE_GRID,
  TASK_ROW_WIDE_GRID_COLUMNS,
  TASK_ROW_WIDE_HIDDEN,
  TASK_ROW_WIDE_VISIBLE,
} from "./task-row-layout";

type TaskLabel = { name: string; color?: string } | string;

function TaskLabelChip({
  label,
  compact = false,
  testId,
}: {
  label: TaskLabel;
  compact?: boolean;
  testId?: string;
}) {
  const name = typeof label === "string" ? label : label.name;
  const color = typeof label === "string" ? undefined : label.color;
  return (
    <span
      data-testid={testId}
      className={cn(
        "inline-flex min-w-0 items-center truncate rounded-full border border-border/80 bg-background/70 font-medium text-foreground/80",
        compact
          ? "max-w-24 shrink gap-1 px-1 py-0 text-[10px] leading-4"
          : "max-w-28 shrink-0 gap-1.5 px-1.5 py-0.5 text-[11px]",
      )}
    >
      <span
        className={cn("size-1.5 shrink-0 rounded-full", !color && "bg-muted-foreground/60")}
        style={color ? { backgroundColor: color } : undefined}
        data-label-color={color ?? "muted"}
        aria-hidden="true"
      />
      <span className="min-w-0 truncate">{name}</span>
    </span>
  );
}

function TaskLabels({ labels, taskId }: { labels: unknown; taskId?: string }) {
  if (!Array.isArray(labels) || labels.length === 0) return null;
  return (
    <span className="flex min-w-0 shrink-0 items-center gap-1 overflow-hidden">
      {labels.map((label: TaskLabel, index: number) => (
        <TaskLabelChip
          key={`${typeof label === "string" ? label : label.name}-${index}`}
          label={label}
          testId={taskId ? `office-task-label-chip-${taskId}-${index}` : undefined}
        />
      ))}
    </span>
  );
}

function TaskLabelPreview({ task }: { task: OfficeTask }) {
  const firstLabel = Array.isArray(task.labels) ? task.labels[0] : undefined;
  if (!firstLabel) return null;
  return (
    <TaskLabelChip
      label={firstLabel as TaskLabel}
      compact
      testId={`office-task-label-preview-${task.id}`}
    />
  );
}

function TaskDisclosure({
  hasChildren,
  expanded,
  touchSized,
  onToggle,
}: {
  hasChildren: boolean;
  expanded: boolean;
  touchSized: boolean;
  onToggle: (event: React.MouseEvent) => void;
}) {
  const { t } = useTranslation();
  const slot = touchSized ? "size-11" : "size-4";
  if (!hasChildren) return <span aria-hidden="true" className={cn("shrink-0", slot)} />;
  return (
    <button
      type="button"
      onClick={onToggle}
      className={cn(
        "inline-flex shrink-0 cursor-pointer items-center justify-center border-0 bg-transparent p-0",
        slot,
        touchSized && "items-start pt-2",
      )}
      aria-label={expanded ? t("office:collapse") : t("office:expand")}
      aria-expanded={expanded}
    >
      <IconChevronRight
        className={cn(
          "size-3.5 text-muted-foreground transition-transform",
          expanded && "rotate-90",
        )}
      />
    </button>
  );
}

function RunningStatus({ task, isRunning }: { task: OfficeTask; isRunning: boolean }) {
  if (!isRunning) return <StatusIcon status={task.status} className="size-4 shrink-0" />;
  return (
    <CompositorSpin
      className="size-4 shrink-0 text-yellow-500"
      data-testid="task-row-running-spinner"
    >
      <IconLoader2 className="size-full" />
    </CompositorSpin>
  );
}

function TaskRowStatus({ task, compact = false }: { task: OfficeTask; compact?: boolean }) {
  const { t } = useTranslation();
  const statuses = useAppStore((state) => state.office.meta?.statuses);
  const label =
    statuses?.find((status) => status.id === task.status)?.label ??
    t(STATUS_LABEL_KEYS[task.status]);
  return (
    <span
      className={cn(
        "min-w-0 truncate text-[11px] leading-4 text-muted-foreground",
        compact && "max-w-20 shrink-0",
      )}
    >
      {label}
    </span>
  );
}

function TaskOpenButton({
  task,
  selected,
  isMobile,
  isRunning,
  onTaskOpen,
}: {
  task: OfficeTask;
  selected: boolean;
  isMobile: boolean;
  isRunning: boolean;
  onTaskOpen: () => void;
}) {
  const { t } = useTranslation();
  return (
    <button
      type="button"
      data-office-task-open={task.id}
      className={cn(
        "flex min-h-6 min-w-0 flex-1 cursor-pointer items-center gap-2 truncate bg-transparent p-0 text-left font-medium",
        isMobile && "min-h-11 flex-col items-stretch justify-center gap-0",
      )}
      aria-pressed={selected}
      onClick={(event) => {
        event.stopPropagation();
        onTaskOpen();
      }}
    >
      {isMobile ? (
        <span className="flex min-h-0 min-w-0 flex-1 flex-col justify-center leading-tight">
          <span className="block truncate text-[13px] leading-5">{task.title}</span>
          <span className="flex min-w-0 items-center gap-1">
            <TaskRowStatus task={task} compact />
            {isRunning && <ExecutionIndicator status={task.status} isRunning />}
            {task.identifier && (
              <span className="max-w-20 min-w-0 shrink truncate font-mono text-[10px] text-muted-foreground">
                {task.identifier}
              </span>
            )}
            <TaskLabelPreview task={task} />
          </span>
        </span>
      ) : (
        <span className="min-w-0 flex-1 truncate">{task.title}</span>
      )}
      {!isMobile && (
        <>
          <span className="shrink-0 font-mono text-xs font-normal text-muted-foreground">
            {task.identifier}
          </span>
          {task.isSystem && (
            <span className="shrink-0 rounded-md border border-border px-1.5 py-0.5 text-[10px] font-medium uppercase tracking-wide text-muted-foreground">
              {t("common:system")}
            </span>
          )}
        </>
      )}
    </button>
  );
}

function TaskRowContent({
  task,
  isMobile,
  grouped,
  isRunning,
  selected,
  touchSized,
  agentName,
  onTaskOpen,
  onTaskPatch,
}: {
  task: OfficeTask;
  isMobile: boolean;
  grouped: boolean;
  isRunning: boolean;
  selected: boolean;
  touchSized: boolean;
  agentName?: string;
  onTaskOpen: () => void;
  onTaskPatch?: (taskId: string, patch: Partial<OfficeTask>) => void;
}) {
  if (isMobile) {
    return (
      <div className="flex min-w-0 flex-1 items-center gap-1">
        <div className="flex min-w-0 flex-1 items-center gap-2">
          <div className="flex h-11 w-4 shrink-0 items-start justify-center pt-2">
            <RunningStatus task={task} isRunning={isRunning} />
          </div>
          <TaskOpenButton
            task={task}
            selected={selected}
            isMobile
            isRunning={isRunning}
            onTaskOpen={onTaskOpen}
          />
        </div>
        <TaskRowProperties task={task} onTaskPatch={onTaskPatch} touchSized mobile />
      </div>
    );
  }

  return (
    <div
      className={cn(
        "flex min-w-0 flex-1 items-center gap-2",
        grouped && TASK_ROW_WIDE_GRID,
        grouped && TASK_ROW_WIDE_GRID_COLUMNS,
      )}
    >
      <div
        data-testid={`office-task-row-column-title-${task.id}`}
        className={cn(
          "flex min-w-0 flex-1 items-center gap-2",
          grouped && "@min-[64rem]:pl-[var(--office-task-row-indent)]",
        )}
      >
        <RunningStatus task={task} isRunning={isRunning} />
        <TaskOpenButton
          task={task}
          selected={selected}
          isMobile={false}
          isRunning={isRunning}
          onTaskOpen={onTaskOpen}
        />
      </div>
      <div
        className={cn(
          "max-w-[140px] min-w-0 shrink-0 overflow-hidden",
          grouped && TASK_ROW_WIDE_HIDDEN,
        )}
      >
        <TaskLabels labels={task.labels} />
      </div>
      <TaskRowProperties
        task={task}
        onTaskPatch={onTaskPatch}
        touchSized={touchSized}
        wideColumns={grouped}
      />
      <div
        className={cn("hidden min-w-0 overflow-hidden", grouped && TASK_ROW_WIDE_VISIBLE)}
        data-testid={`office-task-row-column-labels-${task.id}`}
      >
        <TaskLabels labels={task.labels} taskId={task.id} />
      </div>
      <div className="flex shrink-0 items-center gap-2 @min-[46rem]:w-44 @min-[64rem]:w-44">
        <div className="flex min-w-0 flex-1 items-center gap-1.5">
          <ExecutionIndicator status={task.status} isRunning={isRunning} />
          {agentName && (
            <span className="max-w-24 truncate text-xs text-muted-foreground" title={agentName}>
              {agentName}
            </span>
          )}
        </div>
        <span className="shrink-0 text-right text-xs text-muted-foreground @min-[46rem]:w-16">
          {formatRelativeTime(task.updatedAt)}
        </span>
      </div>
    </div>
  );
}

export function TaskRow({
  task,
  level,
  hasChildren,
  expanded,
  grouped = false,
  onToggleExpand,
  agentName,
  selectedTaskId,
  onOpenTask,
  onTaskPatch,
}: {
  task: OfficeTask;
  level: number;
  hasChildren: boolean;
  expanded: boolean;
  grouped?: boolean;
  onToggleExpand: (id: string) => void;
  agentName?: string;
  selectedTaskId?: string | null;
  onOpenTask?: (taskId: string) => void;
  onTaskPatch?: (taskId: string, patch: Partial<OfficeTask>) => void;
}) {
  const router = useRouter();
  const { isMobile, isFinePointer } = useResponsiveBreakpoint();
  const touchSized = isMobile || !isFinePointer;
  const isRunning = useAppStore((state) => selectOfficeTaskIsRunning(state, task));
  const selected = selectedTaskId === task.id;
  const handleClick = () => {
    if (onOpenTask) onOpenTask(task.id);
    else router.push(`/office/tasks/${encodeURIComponent(task.id)}`);
  };

  return (
    <div
      data-office-task-id={task.id}
      data-testid={`office-task-row-${task.id}`}
      className={cn(
        "flex min-h-10 items-center gap-2 px-4 py-1.5 text-sm transition-colors hover:bg-muted/40",
        isMobile && "min-h-12 gap-2 px-3 py-1",
        grouped && "@min-[64rem]:!pl-4",
        selected && "bg-muted ring-1 ring-inset ring-primary/40",
      )}
      style={
        {
          paddingLeft: `${isMobile ? 12 + Math.min(level, 2) * 16 : 16 + level * 24}px`,
          "--office-task-row-indent": `${level * 24}px`,
        } as React.CSSProperties
      }
      data-selected={selected || undefined}
      onClick={handleClick}
      tabIndex={-1}
      onKeyDown={(event) => {
        if (event.target === event.currentTarget && (event.key === "Enter" || event.key === " ")) {
          handleClick();
        }
      }}
    >
      <TaskDisclosure
        hasChildren={hasChildren}
        expanded={expanded}
        touchSized={touchSized}
        onToggle={(event) => {
          event.stopPropagation();
          onToggleExpand(task.id);
        }}
      />
      <TaskRowContent
        task={task}
        isMobile={isMobile}
        grouped={grouped}
        isRunning={isRunning}
        selected={selected}
        touchSized={touchSized}
        agentName={agentName}
        onTaskOpen={handleClick}
        onTaskPatch={onTaskPatch}
      />
    </div>
  );
}
