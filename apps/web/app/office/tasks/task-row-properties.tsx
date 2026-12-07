"use client";

import { useCallback, useEffect, useMemo, useState } from "react";
import { IconAdjustmentsHorizontal, IconX } from "@tabler/icons-react";
import { Button } from "@kandev/ui/button";
import {
  Drawer,
  DrawerClose,
  DrawerContent,
  DrawerDescription,
  DrawerHeader,
  DrawerTitle,
  DrawerTrigger,
} from "@kandev/ui/drawer";
import { useTranslation } from "react-i18next";
import {
  TaskOptimisticContextProvider,
  type TaskOptimisticContextValue,
} from "@/hooks/use-optimistic-task-mutation";
import { mapOfficeTaskToTask } from "./[id]/map-office-task";
import type { Task } from "./[id]/types";
import type { OfficeTask } from "@/lib/state/slices/office/types";
import { PriorityPicker } from "@/components/task/simple/components/priority-picker";
import { ProjectPicker } from "@/components/task/simple/components/project-picker";
import { cn } from "@/lib/utils";
import { TASK_ROW_WIDE_CONTENTS } from "./task-row-layout";

function toOfficeTaskPatch(patch: Partial<Task>): Partial<OfficeTask> {
  const officePatch: Partial<OfficeTask> = {};
  if (patch.priority !== undefined) officePatch.priority = patch.priority as OfficeTask["priority"];
  if (Object.prototype.hasOwnProperty.call(patch, "projectId")) {
    officePatch.projectId = patch.projectId;
  }
  return officePatch;
}

function PropertyControl({ label, children }: { label: string; children: React.ReactNode }) {
  return (
    <div className="space-y-1">
      <div className="text-xs font-medium text-muted-foreground">{label}</div>
      {children}
    </div>
  );
}

function MobilePropertiesDrawer({ task, touchSized }: { task: Task; touchSized: boolean }) {
  const { t } = useTranslation();
  const [open, setOpen] = useState(false);
  return (
    <Drawer open={open} onOpenChange={setOpen}>
      <DrawerTrigger asChild>
        <Button
          type="button"
          variant="ghost"
          size="icon"
          className="size-11 shrink-0 cursor-pointer"
          aria-label={`${t("task:properties")}: ${task.title}`}
          data-testid={`office-task-row-properties-${task.id}`}
        >
          <IconAdjustmentsHorizontal className="size-4 -translate-y-1.5" aria-hidden="true" />
        </Button>
      </DrawerTrigger>
      <DrawerContent
        className="max-h-[80dvh] pb-[calc(0.5rem+env(safe-area-inset-bottom))]"
        data-testid={`office-task-row-properties-drawer-${task.id}`}
      >
        <DrawerHeader className="shrink-0 flex-row items-center justify-between px-4 py-2 text-left">
          <div className="min-w-0">
            <DrawerTitle>{t("task:properties")}</DrawerTitle>
            <DrawerDescription className="truncate">{task.title}</DrawerDescription>
          </div>
          <DrawerClose asChild>
            <Button
              type="button"
              variant="ghost"
              size="icon"
              className="size-11 shrink-0 cursor-pointer"
              aria-label={t("common:close")}
            >
              <IconX className="size-4" aria-hidden="true" />
            </Button>
          </DrawerClose>
        </DrawerHeader>
        <div className="flex flex-col gap-3 px-4 pb-2" data-vaul-no-drag>
          <PropertyControl label={t("office:priority")}>
            <PriorityPicker
              task={task}
              allowNone
              touchSized={touchSized}
              triggerClassName="w-full justify-between"
            />
          </PropertyControl>
          <PropertyControl label={t("office:project")}>
            <ProjectPicker task={task} touchSized={touchSized} />
          </PropertyControl>
        </div>
      </DrawerContent>
    </Drawer>
  );
}

export function TaskRowProperties({
  task,
  onTaskPatch,
  touchSized,
  mobile = false,
  wideColumns,
}: {
  task: OfficeTask;
  onTaskPatch?: (taskId: string, patch: Partial<OfficeTask>) => void;
  touchSized: boolean;
  mobile?: boolean;
  wideColumns?: boolean;
}) {
  const mappedTask = useMemo(() => mapOfficeTaskToTask(task), [task]);
  const [optimisticTask, setOptimisticTask] = useState(mappedTask);
  useEffect(() => setOptimisticTask(mappedTask), [mappedTask]);

  const applyPatch = useCallback(
    (patch: Partial<Task>) => {
      setOptimisticTask((current) => ({ ...current, ...patch }));
      onTaskPatch?.(task.id, toOfficeTaskPatch(patch));
    },
    [onTaskPatch, task.id],
  );
  const restore = useCallback(
    (snapshot: Task) => {
      setOptimisticTask(snapshot);
      onTaskPatch?.(task.id, toOfficeTaskPatch(snapshot));
    },
    [onTaskPatch, task.id],
  );
  const context = useMemo<TaskOptimisticContextValue>(
    () => ({ task: optimisticTask, applyPatch, restore }),
    [optimisticTask, applyPatch, restore],
  );

  return (
    <div
      className={cn(
        mobile ? "shrink-0" : "flex shrink-0 items-center gap-1",
        !mobile && wideColumns && TASK_ROW_WIDE_CONTENTS,
      )}
      onClick={(event) => event.stopPropagation()}
      onKeyDown={(event) => event.stopPropagation()}
    >
      <TaskOptimisticContextProvider value={context}>
        {mobile ? (
          <MobilePropertiesDrawer task={optimisticTask} touchSized={touchSized} />
        ) : (
          <>
            <div
              className={cn("w-24 min-w-0 shrink-0", wideColumns && "@min-[64rem]:w-full")}
              data-testid={`office-task-row-column-priority-${task.id}`}
            >
              <PriorityPicker
                task={optimisticTask}
                allowNone
                touchSized={touchSized}
                triggerClassName={cn(
                  "w-24 justify-start gap-1.5 px-1.5 text-xs [&>svg:last-child]:ml-auto",
                  wideColumns && "@min-[64rem]:w-full",
                )}
              />
            </div>
            <div
              className={cn("w-28 min-w-0 shrink-0", wideColumns && "@min-[64rem]:w-full")}
              data-testid={`office-task-row-column-project-${task.id}`}
            >
              <ProjectPicker task={optimisticTask} touchSized={touchSized} rowTreatment />
            </div>
          </>
        )}
      </TaskOptimisticContextProvider>
    </div>
  );
}
