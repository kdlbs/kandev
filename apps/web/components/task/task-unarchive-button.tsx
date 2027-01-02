"use client";

import { IconArchiveOff, IconLoader } from "@tabler/icons-react";
import { Button } from "@kandev/ui/button";
import { useTranslation } from "react-i18next";
import { useUnarchiveTask } from "@/hooks/use-unarchive-task";

export function TaskUnarchiveButton({
  taskId,
  onUnarchived,
  mobile = false,
}: {
  taskId?: string | null;
  onUnarchived?: (taskId: string) => void;
  mobile?: boolean;
}) {
  const { t } = useTranslation();
  const { pendingTaskIds, unarchive } = useUnarchiveTask();
  if (!taskId) return null;
  const isPending = pendingTaskIds.has(taskId);

  return (
    <Button
      size="sm"
      variant="outline"
      className={mobile ? "h-11 min-w-11 cursor-pointer px-2" : "h-7 cursor-pointer px-2"}
      disabled={isPending}
      onClick={() =>
        void unarchive(taskId, (settledTaskId, isActive) => {
          if (isActive) onUnarchived?.(settledTaskId);
        })
      }
      data-testid="task-unarchive-button"
    >
      {isPending ? (
        <IconLoader className="h-3.5 w-3.5 animate-spin" />
      ) : (
        <IconArchiveOff className="h-3.5 w-3.5" />
      )}
      {t("task:unarchive")}
    </Button>
  );
}
