"use client";

import { createContext, useContext, type ReactNode } from "react";
import { useTranslation } from "react-i18next";
import { Badge } from "@kandev/ui/badge";
import { cn } from "@kandev/ui/utils";
import { useResponsiveBreakpoint } from "@/hooks/use-responsive-breakpoint";
import { formatRelativeTime } from "@/lib/i18n/formats";
import { useTouchTargets } from "./use-touch-targets";

export type TaskRowData = {
  readonly id: string;
  readonly title: string;
  readonly stateLabel: string;
  readonly stepName: string;
  readonly stepOrder: number;
  readonly activityLabel: string;
  readonly updatedAt: string;
};

export type TaskStep = {
  readonly name: string;
  readonly order: number;
  readonly tasks: readonly TaskRowData[];
};

export type TaskRowProps = {
  task: TaskRowData;
  onOpen?: (id: string) => void;
};

export type TaskListProps = {
  children?: ReactNode;
};

export type ColumnsProps = {
  children?: ReactNode;
};

export type ColumnProps = {
  title: string;
  count?: number;
  children?: ReactNode;
};

const InsideColumn = createContext(false);

export function TaskList({ children }: TaskListProps) {
  return <div className="flex min-w-0 flex-col gap-1.5">{children}</div>;
}

export function Columns({ children }: ColumnsProps) {
  const { t } = useTranslation("plugins");
  const { isMobile } = useResponsiveBreakpoint();
  if (isMobile) {
    return <div className="flex min-w-0 flex-col gap-3">{children}</div>;
  }
  return (
    <div
      role="region"
      aria-label={t("tasksFrameColumnsLabel")}
      tabIndex={0}
      className="flex min-w-0 gap-2 overflow-x-auto rounded-md pb-1 focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring"
    >
      {children}
    </div>
  );
}

export function Column({ title, count, children }: ColumnProps) {
  const { isMobile } = useResponsiveBreakpoint();
  return (
    <section
      className={cn(
        "flex min-w-0 flex-col gap-2 rounded-md border border-border bg-muted/30 p-2",
        isMobile ? "w-full" : "w-56 shrink-0",
      )}
    >
      <div className="flex min-w-0 items-center justify-between gap-2 px-0.5">
        <h3 className="truncate text-xs font-medium text-muted-foreground">{title}</h3>
        {count === undefined ? null : (
          <span className="shrink-0 text-xs tabular-nums text-muted-foreground">{count}</span>
        )}
      </div>
      <div
        className={cn("flex min-w-0 flex-col gap-1.5", isMobile ? "" : "max-h-80 overflow-y-auto")}
      >
        <InsideColumn.Provider value={true}>{children}</InsideColumn.Provider>
      </div>
    </section>
  );
}

export function TaskRow({ task, onOpen }: TaskRowProps) {
  const touchTargets = useTouchTargets();
  const insideColumn = useContext(InsideColumn);
  const time = formatRelativeTime(task.updatedAt);
  const content = (
    <>
      <span className="line-clamp-2 break-words text-sm font-medium text-foreground">
        {task.title}
      </span>
      <span className="flex flex-wrap items-center gap-x-1.5 gap-y-1">
        <Badge variant="secondary">{task.stateLabel}</Badge>
        {task.activityLabel ? (
          <span className="text-xs text-muted-foreground">{task.activityLabel}</span>
        ) : null}
        {!insideColumn && task.stepName ? (
          <span className="text-xs text-muted-foreground">{task.stepName}</span>
        ) : null}
        {time ? (
          <time dateTime={task.updatedAt} className="text-xs text-muted-foreground">
            {time}
          </time>
        ) : null}
      </span>
    </>
  );
  const classes = cn(
    "flex w-full min-w-0 flex-col gap-1 rounded-md border border-border bg-card px-2.5 py-2 text-left text-card-foreground",
    touchTargets && "min-h-11",
  );
  if (!onOpen) {
    return <div className={classes}>{content}</div>;
  }
  return (
    <button
      type="button"
      onClick={() => onOpen(task.id)}
      className={cn(
        classes,
        "cursor-pointer transition-colors hover:bg-muted/50 focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring",
      )}
    >
      {content}
    </button>
  );
}
