"use client";

import { Children, createContext, useContext, type ReactNode } from "react";
import { useTranslation } from "react-i18next";
import { Badge } from "@kandev/ui/badge";
import { cn } from "@kandev/ui/utils";
import { formatRelativeTime } from "@/lib/i18n/formats";
import { RecipeButtonScope } from "./recipe-control-context";
import { useTouchTargets } from "./use-touch-targets";

export type TaskRowData = {
  readonly id: string;
  readonly title: string;
  readonly stateLabel: string;
  readonly workflowName: string;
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
  error?: string;
  children?: ReactNode;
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
  const insideColumn = useContext(InsideColumn);
  return (
    <div
      className={cn(
        "flex min-w-0 flex-col",
        insideColumn ? "gap-1.5" : "-mx-2 @min-[30rem]/tasks:gap-1.5",
      )}
    >
      {children}
    </div>
  );
}

export function Columns({ children }: ColumnsProps) {
  const { t } = useTranslation("plugins");
  return (
    <div className="@container/tasks min-w-0">
      <div
        role="region"
        aria-label={t("tasksFrameColumnsLabel")}
        tabIndex={0}
        className="flex min-w-0 flex-col gap-3 focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring @min-[30rem]/tasks:flex-row @min-[30rem]/tasks:gap-2 @min-[30rem]/tasks:overflow-x-auto @min-[30rem]/tasks:rounded-md @min-[30rem]/tasks:pb-1"
      >
        {children}
      </div>
    </div>
  );
}

export function Column({ title, count, children }: ColumnProps) {
  const { t } = useTranslation("plugins");
  const empty = count === 0 || (count === undefined && Children.count(children) === 0);
  return (
    <section className="flex min-w-0 flex-col gap-2 @min-[30rem]/tasks:min-w-56 @min-[30rem]/tasks:flex-1 @min-[30rem]/tasks:basis-0 @min-[30rem]/tasks:rounded-md @min-[30rem]/tasks:bg-muted/30 @min-[30rem]/tasks:p-2">
      <div className="flex min-w-0 items-center justify-between gap-2 px-0.5">
        <h3 className="truncate text-xs font-medium text-muted-foreground">{title}</h3>
        {count === undefined ? null : (
          <span className="shrink-0 text-xs tabular-nums text-muted-foreground">{count}</span>
        )}
      </div>
      <div className="flex min-w-0 flex-col gap-1.5 @min-[30rem]/tasks:max-h-80 @min-[30rem]/tasks:overflow-y-auto">
        <InsideColumn.Provider value={true}>{children}</InsideColumn.Provider>
        {empty ? (
          <p className="px-0.5 text-xs text-muted-foreground">{t("tasksFrameNoTasks")}</p>
        ) : null}
      </div>
    </section>
  );
}

export function TaskRow({ task, onOpen, error, children }: TaskRowProps) {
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
        {task.workflowName ? (
          <span className="text-xs text-muted-foreground">{task.workflowName}</span>
        ) : null}
        {time ? (
          <time dateTime={task.updatedAt} className="text-xs text-muted-foreground">
            {time}
          </time>
        ) : null}
      </span>
    </>
  );
  const surface = insideColumn
    ? "rounded-md border border-border bg-card px-2.5 py-2"
    : "relative rounded-md px-2 py-2.5 before:pointer-events-none before:absolute before:inset-x-2 before:top-0 before:h-px before:bg-border first:before:hidden @min-[30rem]/tasks:border @min-[30rem]/tasks:border-border @min-[30rem]/tasks:bg-card @min-[30rem]/tasks:py-2 @min-[30rem]/tasks:before:hidden";
  const classes = cn(
    "flex w-full min-w-0 flex-col gap-1 text-left text-card-foreground",
    surface,
    touchTargets && "min-h-11",
  );
  if (Children.count(children) > 0) {
    const body = onOpen ? (
      <button
        type="button"
        onClick={() => onOpen(task.id)}
        className="flex min-w-0 flex-1 cursor-pointer flex-col gap-1 text-left focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring"
      >
        {content}
      </button>
    ) : (
      <div className="flex min-w-0 flex-1 flex-col gap-1">{content}</div>
    );
    return (
      <div className={cn(classes, "flex flex-col gap-2")}>
        <div className="flex min-w-0 items-center gap-2">
          {body}
          <RecipeButtonScope.Provider value="task-row">
            <div className="flex max-w-[45%] shrink-0 flex-wrap items-center justify-end gap-1">
              {children}
            </div>
          </RecipeButtonScope.Provider>
        </div>
        {error ? (
          <p role="alert" className="break-words text-xs text-destructive">
            {error}
          </p>
        ) : null}
      </div>
    );
  }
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
