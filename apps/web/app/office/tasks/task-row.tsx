"use client";

import { useRouter } from "@/lib/routing/client-router";
import { IconChevronRight, IconLoader2 } from "@tabler/icons-react";
import { cn } from "@/lib/utils";
import { CompositorSpin } from "@kandev/ui/compositor-spin";
import { formatRelativeTime } from "@/lib/utils";
import { useAppStore } from "@/components/state-provider";
import { selectOfficeTaskIsRunning } from "@/lib/state/slices/office/selectors";
import type { OfficeTask } from "@/lib/state/slices/office/types";
import { StatusIcon } from "./status-icon";
import { ExecutionIndicator } from "../components/execution-indicator";
import { useTranslation } from "react-i18next";
import { useResponsiveBreakpoint } from "@/hooks/use-responsive-breakpoint";
import { TaskRowProperties } from "./task-row-properties";
import { STATUS_LABEL_KEYS } from "../lib/label-keys";

type TaskLabel = { name: string; color: string } | string;

function TaskLabels({ labels }: { labels: unknown }) {
  if (!Array.isArray(labels) || labels.length === 0) return null;
  return (
    <span className="flex shrink-0 items-center gap-1">
      {labels.map((label: TaskLabel) => {
        const name = typeof label === "string" ? label : label.name;
        const color = typeof label === "string" ? undefined : label.color;
        return (
          <span
            key={name}
            className="inline-flex items-center rounded-full px-2 py-0.5 text-xs font-medium"
            style={color ? { backgroundColor: `${color}20`, color } : undefined}
          >
            {name}
          </span>
        );
      })}
    </span>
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
  if (!hasChildren) return <span className="w-3.5 shrink-0" />;
  return (
    <button
      type="button"
      onClick={onToggle}
      className={cn(
        "shrink-0 cursor-pointer border-0 bg-transparent p-0",
        touchSized && "flex min-h-11 min-w-11 items-center justify-center",
      )}
      aria-label={expanded ? t("office:collapse") : t("office:expand")}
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

function TaskRowStatus({ task }: { task: OfficeTask }) {
  const { t } = useTranslation();
  const statuses = useAppStore((state) => state.office.meta?.statuses);
  const label =
    statuses?.find((status) => status.id === task.status)?.label ??
    t(STATUS_LABEL_KEYS[task.status]);
  return <span className="truncate text-xs text-muted-foreground">{label}</span>;
}

function TaskRowContent({
  task,
  isMobile,
  isRunning,
  selected,
  touchSized,
  onTaskOpen,
  onTaskPatch,
}: {
  task: OfficeTask;
  isMobile: boolean;
  isRunning: boolean;
  selected: boolean;
  touchSized: boolean;
  onTaskOpen: () => void;
  onTaskPatch?: (taskId: string, patch: Partial<OfficeTask>) => void;
}) {
  const { t } = useTranslation();
  return (
    <div className="flex min-w-0 flex-1 items-start gap-2">
      <div className="min-w-0 flex-1">
        <button
          type="button"
          data-office-task-open={task.id}
          className="flex min-h-6 w-full min-w-0 cursor-pointer items-center gap-2 bg-transparent p-0 text-left"
          aria-pressed={selected}
          onClick={(event) => {
            event.stopPropagation();
            onTaskOpen();
          }}
        >
          <span className="min-w-0 flex-1 truncate font-medium">{task.title}</span>
          {!isMobile && (
            <span className="shrink-0 font-mono text-xs text-muted-foreground">
              {task.identifier}
            </span>
          )}
          {task.isSystem && !isMobile && (
            <span className="shrink-0 rounded-md border border-border px-1.5 py-0.5 text-[10px] font-medium uppercase tracking-wide text-muted-foreground">
              {t("common:system")}
            </span>
          )}
        </button>
        {isMobile ? (
          <div className="mt-1 flex min-w-0 flex-wrap items-center gap-x-2 gap-y-1">
            <span className="shrink-0 font-mono text-[10px] text-muted-foreground">
              {task.identifier}
            </span>
            <TaskRowStatus task={task} />
            <TaskRowProperties task={task} onTaskPatch={onTaskPatch} touchSized={touchSized} />
            {isRunning && <ExecutionIndicator status={task.status} isRunning={isRunning} />}
          </div>
        ) : (
          <TaskLabels labels={task.labels} />
        )}
      </div>
      {!isMobile && (
        <TaskRowProperties task={task} onTaskPatch={onTaskPatch} touchSized={touchSized} />
      )}
    </div>
  );
}

function TaskRowDesktopMetadata({
  task,
  agentName,
  isRunning,
  isMobile,
}: {
  task: OfficeTask;
  agentName?: string;
  isRunning: boolean;
  isMobile: boolean;
}) {
  if (isMobile) return null;
  return (
    <>
      <ExecutionIndicator status={task.status} isRunning={isRunning} />
      {agentName && (
        <span className="max-w-[100px] shrink-0 truncate text-xs text-muted-foreground">
          {agentName}
        </span>
      )}
      <span className="shrink-0 text-xs text-muted-foreground">
        {formatRelativeTime(task.updatedAt)}
      </span>
    </>
  );
}

export function TaskRow({
  task,
  level,
  hasChildren,
  expanded,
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

  const handleClick = () => {
    if (onOpenTask) onOpenTask(task.id);
    else router.push(`/office/tasks/${encodeURIComponent(task.id)}`);
  };
  const handleToggle = (event: React.MouseEvent) => {
    event.stopPropagation();
    onToggleExpand(task.id);
  };

  return (
    <div
      data-office-task-id={task.id}
      data-testid={`office-task-row-${task.id}`}
      className={cn(
        "flex min-h-11 items-start gap-2 rounded-md px-3 py-2 text-sm transition-colors hover:bg-muted/60",
        touchSized && "py-2.5",
        selectedTaskId === task.id && "bg-muted ring-1 ring-primary/40",
      )}
      style={{ paddingLeft: `${isMobile ? 8 + Math.min(level, 2) * 12 : 16 + level * 24}px` }}
      data-selected={selectedTaskId === task.id || undefined}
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
        onToggle={handleToggle}
      />
      <RunningStatus task={task} isRunning={isRunning} />
      <TaskRowContent
        task={task}
        isMobile={isMobile}
        isRunning={isRunning}
        selected={selectedTaskId === task.id}
        touchSized={touchSized}
        onTaskOpen={handleClick}
        onTaskPatch={onTaskPatch}
      />
      <TaskRowDesktopMetadata
        task={task}
        agentName={agentName}
        isRunning={isRunning}
        isMobile={isMobile}
      />
    </div>
  );
}
