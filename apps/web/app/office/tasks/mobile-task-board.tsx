"use client";

import { useEffect, useState } from "react";
import { IconChevronDown, IconPlus } from "@tabler/icons-react";
import { Button } from "@kandev/ui/button";
import { Drawer, DrawerContent, DrawerHeader, DrawerTitle } from "@kandev/ui/drawer";
import { useAppStore } from "@/components/state-provider";
import { cn } from "@/lib/utils";
import type { OfficeTask, OfficeTaskStatus } from "@/lib/state/slices/office/types";
import { useTranslation } from "react-i18next";
import { OFFICE_TASK_CREATION_STATUSES } from "../components/new-task-draft";
import { STATUS_LABEL_KEYS } from "../lib/label-keys";
import { StatusIcon } from "./status-icon";
import { useBoardTaskMove } from "./use-board-drag";

const FALLBACK_STATUSES: OfficeTaskStatus[] = [
  "backlog",
  "todo",
  "in_progress",
  "in_review",
  "blocked",
  "done",
  "cancelled",
];

const TASK_CARD_CLASS = "rounded-md border border-border bg-card p-2.5";

export type MobileTaskBoardColumn = { status: OfficeTaskStatus; label: string };

type MobileTaskBoardProps = {
  columns: MobileTaskBoardColumn[];
  tasks: OfficeTask[];
  onOpenTask: (taskId: string) => void;
  onAddTask?: (status: OfficeTaskStatus) => void;
  onTaskPatch?: (taskId: string, patch: Partial<OfficeTask>) => void;
};

type BoardSheetMode = "statuses" | { taskId: string } | null;

function MobileTaskCard({
  task,
  onOpenTask,
  onMove,
}: {
  task: OfficeTask;
  onOpenTask: () => void;
  onMove: () => void;
}) {
  const { t } = useTranslation();

  return (
    <article className={cn(TASK_CARD_CLASS, "flex min-w-0 items-center gap-2")}>
      <button
        type="button"
        onClick={onOpenTask}
        aria-label={task.title}
        data-testid={`mobile-task-board-card-${task.id}`}
        className="flex min-h-11 min-w-0 flex-1 flex-col justify-center gap-0.5 rounded-sm text-left focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring"
      >
        <span className="flex min-w-0 items-center gap-1.5">
          <StatusIcon status={task.status} className="h-3.5 w-3.5" />
          <span className="truncate font-mono text-[11px] text-muted-foreground">
            {task.identifier}
          </span>
        </span>
        <span className="line-clamp-2 text-sm">{task.title}</span>
      </button>
      <Button
        type="button"
        variant="outline"
        onClick={onMove}
        data-testid={`mobile-task-board-move-${task.id}`}
        aria-label={t("office:moveTaskToStatus")}
        className="min-h-11 shrink-0 gap-1.5 px-3"
      >
        {t("kanban:moveTo")}
      </Button>
    </article>
  );
}

function getMoveStatuses(
  statuses: Array<{ id: string; label: string }> | undefined,
  t: (key: string) => string,
): MobileTaskBoardColumn[] {
  if (statuses?.length) {
    return statuses.map(({ id, label }) => ({ status: id as OfficeTaskStatus, label }));
  }
  return FALLBACK_STATUSES.map((status) => ({ status, label: t(STATUS_LABEL_KEYS[status]) }));
}

function StatusControl({
  column,
  taskCount,
  pickerOpen,
  onSelect,
  onAddTask,
}: {
  column: MobileTaskBoardColumn;
  taskCount: number;
  pickerOpen: boolean;
  onSelect: () => void;
  onAddTask?: () => void;
}) {
  const { t } = useTranslation();
  return (
    <div className="flex shrink-0 items-center gap-2">
      <Button
        type="button"
        variant="outline"
        onClick={onSelect}
        data-testid="mobile-task-board-status-trigger"
        data-status={column.status}
        aria-haspopup="dialog"
        aria-expanded={pickerOpen}
        className="min-h-11 min-w-0 flex-1 justify-start gap-2 px-3"
      >
        <StatusIcon status={column.status} className="h-4 w-4" />
        <span className="min-w-0 flex-1 truncate text-left">{column.label}</span>
        <span className="shrink-0 text-xs tabular-nums text-muted-foreground">{taskCount}</span>
        <IconChevronDown className="h-4 w-4 shrink-0 text-muted-foreground" />
      </Button>
      {onAddTask && (
        <Button
          type="button"
          onClick={onAddTask}
          data-testid="mobile-task-board-add-task"
          className="min-h-11 shrink-0 gap-1.5 px-3"
        >
          <IconPlus className="h-4 w-4" />
          {t("kanban:addTask")}
        </Button>
      )}
    </div>
  );
}

function StatusColumnOptions({
  columns,
  tasks,
  selectedStatus,
  onSelect,
}: {
  columns: MobileTaskBoardColumn[];
  tasks: OfficeTask[];
  selectedStatus?: OfficeTaskStatus;
  onSelect: (status: OfficeTaskStatus) => void;
}) {
  return columns.map((column) => {
    const active = column.status === selectedStatus;
    const count = tasks.filter((task) => task.status === column.status).length;
    return (
      <button
        key={column.status}
        type="button"
        onClick={() => onSelect(column.status)}
        data-testid={`mobile-task-board-status-option-${column.status}`}
        data-active={active}
        aria-current={active ? "true" : undefined}
        className={cn(
          "flex min-h-11 w-full items-center gap-3 rounded-lg px-3 text-left text-sm font-medium active:scale-[0.98]",
          active ? "bg-primary/10 text-foreground" : "hover:bg-muted active:bg-muted",
        )}
      >
        <StatusIcon status={column.status} className="h-4 w-4" />
        <span className="min-w-0 flex-1 truncate">{column.label}</span>
        <span className="text-xs tabular-nums text-muted-foreground">{count}</span>
      </button>
    );
  });
}

function MoveStatusOptions({
  statuses,
  currentStatus,
  onSelect,
}: {
  statuses: MobileTaskBoardColumn[];
  currentStatus?: OfficeTaskStatus;
  onSelect: (status: OfficeTaskStatus) => void;
}) {
  return statuses.map((status) => (
    <button
      key={status.status}
      type="button"
      onClick={() => onSelect(status.status)}
      disabled={status.status === currentStatus}
      data-testid={`mobile-task-board-move-option-${status.status}`}
      className="flex min-h-11 w-full items-center gap-3 rounded-lg px-3 text-left text-sm font-medium hover:bg-muted active:bg-muted disabled:cursor-not-allowed disabled:opacity-50"
    >
      <StatusIcon status={status.status} className="h-4 w-4" />
      <span className="min-w-0 flex-1 truncate">{status.label}</span>
    </button>
  ));
}

function MobileBoardSheet({
  mode,
  columns,
  tasks,
  statuses,
  selectedStatus,
  movingStatus,
  onOpenChange,
  onSelectStatus,
  onSelectMoveTarget,
}: {
  mode: BoardSheetMode;
  columns: MobileTaskBoardColumn[];
  tasks: OfficeTask[];
  statuses: MobileTaskBoardColumn[];
  selectedStatus?: OfficeTaskStatus;
  movingStatus?: OfficeTaskStatus;
  onOpenChange: (open: boolean) => void;
  onSelectStatus: (status: OfficeTaskStatus) => void;
  onSelectMoveTarget: (status: OfficeTaskStatus) => void;
}) {
  const { t } = useTranslation();
  const statusMode = mode === "statuses";
  return (
    <Drawer open={mode !== null} onOpenChange={onOpenChange}>
      <DrawerContent
        data-testid={statusMode ? "mobile-task-board-status-sheet" : "mobile-task-board-move-sheet"}
        className="max-h-[85dvh]"
      >
        <DrawerHeader className="pb-2 text-left">
          <DrawerTitle className="text-balance">
            {t(statusMode ? "common:status" : "office:moveTaskToStatus")}
          </DrawerTitle>
        </DrawerHeader>
        <div className="min-h-0 overflow-y-auto px-2 pb-[max(1rem,env(safe-area-inset-bottom))]">
          {statusMode ? (
            <StatusColumnOptions
              columns={columns}
              tasks={tasks}
              selectedStatus={selectedStatus}
              onSelect={onSelectStatus}
            />
          ) : (
            <MoveStatusOptions
              statuses={statuses}
              currentStatus={movingStatus}
              onSelect={onSelectMoveTarget}
            />
          )}
        </div>
      </DrawerContent>
    </Drawer>
  );
}

function getDefaultStatus(columns: MobileTaskBoardColumn[], tasks: OfficeTask[]) {
  return (
    columns.find((column) => tasks.some((task) => task.status === column.status))?.status ??
    columns[0]?.status
  );
}

function useSelectedColumn(columns: MobileTaskBoardColumn[], tasks: OfficeTask[]) {
  const [selectedStatus, setSelectedStatus] = useState<OfficeTaskStatus | undefined>(
    getDefaultStatus(columns, tasks),
  );

  useEffect(() => {
    setSelectedStatus((current) =>
      current && columns.some((column) => column.status === current)
        ? current
        : getDefaultStatus(columns, tasks),
    );
  }, [columns, tasks]);

  return {
    selectedColumn: columns.find((column) => column.status === selectedStatus) ?? columns[0],
    selectedStatus,
    setSelectedStatus,
  };
}

function MobileBoardColumn({
  column,
  tasks,
  onOpenTask,
  onMoveTask,
}: {
  column?: MobileTaskBoardColumn;
  tasks: OfficeTask[];
  onOpenTask: (taskId: string) => void;
  onMoveTask: (taskId: string) => void;
}) {
  const { t } = useTranslation();
  const visibleTasks = column ? tasks.filter((task) => task.status === column.status) : [];

  return (
    <section
      aria-label={column?.label ?? t("common:status")}
      data-testid={`mobile-task-board-column-${column?.status ?? "empty"}`}
      className="min-h-0 flex-1 space-y-2 overflow-y-auto overscroll-contain pb-[max(0.75rem,env(safe-area-inset-bottom))]"
    >
      {visibleTasks.length === 0 ? (
        <p className="rounded-md border border-dashed border-border px-3 py-6 text-center text-sm text-muted-foreground">
          {t("kanban:noTasks")}
        </p>
      ) : (
        visibleTasks.map((task) => (
          <MobileTaskCard
            key={task.id}
            task={task}
            onOpenTask={() => onOpenTask(task.id)}
            onMove={() => onMoveTask(task.id)}
          />
        ))
      )}
    </section>
  );
}

export function MobileTaskBoard({
  columns,
  tasks,
  onOpenTask,
  onAddTask,
  onTaskPatch,
}: MobileTaskBoardProps) {
  const { t } = useTranslation();
  const meta = useAppStore((state) => state.office.meta);
  const { moveTaskToStatus } = useBoardTaskMove(tasks, onTaskPatch);
  const { selectedColumn, selectedStatus, setSelectedStatus } = useSelectedColumn(columns, tasks);
  const [sheetMode, setSheetMode] = useState<BoardSheetMode>(null);
  const moveStatuses = getMoveStatuses(meta?.statuses, t);
  const movingTaskId = sheetMode && sheetMode !== "statuses" ? sheetMode.taskId : undefined;
  const movingStatus = tasks.find((task) => task.id === movingTaskId)?.status;
  const addTaskAvailable = selectedColumn
    ? OFFICE_TASK_CREATION_STATUSES.some((status) => status === selectedColumn.status)
    : false;

  function selectStatus(status: OfficeTaskStatus) {
    setSelectedStatus(status);
    setSheetMode(null);
  }

  function selectMoveTarget(status: OfficeTaskStatus) {
    if (movingTaskId) void moveTaskToStatus(movingTaskId, status);
    setSheetMode(null);
  }

  function openMoveSheet(taskId: string) {
    setSheetMode({ taskId });
  }

  return (
    <div className="flex min-h-0 flex-1 flex-col gap-3" data-testid="mobile-task-board">
      {selectedColumn && (
        <StatusControl
          column={selectedColumn}
          taskCount={
            selectedColumn
              ? tasks.filter((task) => task.status === selectedColumn.status).length
              : 0
          }
          pickerOpen={sheetMode === "statuses"}
          onSelect={() => setSheetMode("statuses")}
          onAddTask={
            onAddTask && selectedColumn && addTaskAvailable
              ? () => onAddTask(selectedColumn.status)
              : undefined
          }
        />
      )}

      <MobileBoardColumn
        column={selectedColumn}
        tasks={tasks}
        onOpenTask={onOpenTask}
        onMoveTask={openMoveSheet}
      />

      <MobileBoardSheet
        mode={sheetMode}
        columns={columns}
        tasks={tasks}
        statuses={moveStatuses}
        selectedStatus={selectedStatus}
        movingStatus={movingStatus}
        onOpenChange={(open) => !open && setSheetMode(null)}
        onSelectStatus={selectStatus}
        onSelectMoveTarget={selectMoveTarget}
      />
    </div>
  );
}
