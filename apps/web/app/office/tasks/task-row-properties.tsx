"use client";

import { useCallback, useEffect, useMemo, useState } from "react";
import {
  TaskOptimisticContextProvider,
  type TaskOptimisticContextValue,
} from "@/hooks/use-optimistic-task-mutation";
import { mapOfficeTaskToTask } from "./[id]/map-office-task";
import type { Task } from "./[id]/types";
import type { OfficeTask } from "@/lib/state/slices/office/types";
import { PriorityPicker } from "@/components/task/simple/components/priority-picker";
import { ProjectPicker } from "@/components/task/simple/components/project-picker";

function toOfficeTaskPatch(patch: Partial<Task>): Partial<OfficeTask> {
  const officePatch: Partial<OfficeTask> = {};
  if (patch.priority !== undefined) {
    officePatch.priority = patch.priority as OfficeTask["priority"];
  }
  if (Object.prototype.hasOwnProperty.call(patch, "projectId")) {
    officePatch.projectId = patch.projectId;
  }
  return officePatch;
}

export function TaskRowProperties({
  task,
  onTaskPatch,
  touchSized,
}: {
  task: OfficeTask;
  onTaskPatch?: (taskId: string, patch: Partial<OfficeTask>) => void;
  touchSized: boolean;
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
      className="flex min-w-0 items-center gap-1.5"
      onClick={(event) => event.stopPropagation()}
      onKeyDown={(event) => event.stopPropagation()}
    >
      <TaskOptimisticContextProvider value={context}>
        <PriorityPicker task={optimisticTask} allowNone touchSized={touchSized} />
        <ProjectPicker task={optimisticTask} touchSized={touchSized} />
      </TaskOptimisticContextProvider>
    </div>
  );
}
