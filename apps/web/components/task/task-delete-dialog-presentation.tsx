import {
  AlertDialogDescription,
  AlertDialogHeader,
  AlertDialogTitle,
} from "@kandev/ui/alert-dialog";
import { Checkbox } from "@kandev/ui/checkbox";
import { useResponsiveBreakpoint } from "@/hooks/use-responsive-breakpoint";
import type { TaskDeletePreflightResult } from "@/hooks/use-task-delete-preflight";
import { useTranslation } from "react-i18next";
import { FolderOnlyDeleteNotice } from "./folder-only-delete-notice";
import { KeepFilesInfo, KeepFilesInfoDisclosure } from "./keep-files-info";
import { TaskCleanupConsequences } from "./task-cleanup-consequences";
import type { CleanupSummary } from "./task-cleanup-summary";
import { getKeepFilesExplanation } from "./task-delete-keep-files";
import { TaskDeleteContextPanel } from "./task-delete-context-panel";
import { TASK_CONFIRM_HEADER_CLASS } from "./task-confirm-dialog-shared";

export function TaskDeleteDialogTitle({
  taskTitle,
  isBulkOperation,
  count,
}: {
  taskTitle?: string;
  isBulkOperation?: boolean;
  count: number;
}) {
  const { t } = useTranslation();
  const taskTitleText = taskTitle?.trim();
  let title = t("task:deleteTaskTitle");
  if (isBulkOperation) title = t("task:deleteTasksTitle", { count });
  else if (taskTitleText) title = t("task:deleteTaskHeading", { taskTitle: taskTitleText });
  const accessibleTitle = isBulkOperation ? title : taskTitleText || title;

  return (
    <AlertDialogHeader className={`${TASK_CONFIRM_HEADER_CLASS} min-w-0`}>
      <AlertDialogTitle
        data-testid="task-delete-heading"
        title={accessibleTitle}
        className="min-w-0 max-w-full text-base font-semibold"
      >
        <span className="block min-w-0 max-w-full truncate whitespace-nowrap">{title}</span>
      </AlertDialogTitle>
    </AlertDialogHeader>
  );
}

export function TaskDeleteDialogBody({
  preflight,
  cleanup,
  hasMultipleRoots,
}: {
  preflight: TaskDeletePreflightResult;
  cleanup: CleanupSummary;
  hasMultipleRoots: boolean;
}) {
  const { t } = useTranslation();
  const loading = preflight.status === "idle" || preflight.status === "loading";
  return (
    <AlertDialogDescription asChild className="text-left text-sm leading-6">
      <div className="space-y-3">
        <p data-testid="task-confirmation-outcome">{t("task:deleteTaskCannotBeUndone")}</p>
        <TaskDeleteContextPanel
          scope={preflight.scope}
          loading={loading}
          hasMultipleRoots={hasMultipleRoots}
          keepFiles={preflight.effectiveKeepFiles}
        />
        {preflight.effectiveKeepFiles ? (
          <p>{t("task:deleteKeepFilesDescription")}</p>
        ) : (
          <TaskCleanupConsequences summary={cleanup} />
        )}
        {preflight.hideKeepFiles && preflight.scope ? (
          <FolderOnlyDeleteNotice scope={preflight.scope} />
        ) : null}
      </div>
    </AlertDialogDescription>
  );
}

export function KeepFilesOption({
  checked,
  disabled,
  info,
  infoOpen,
  onCheckedChange,
  onInfoOpenChange,
}: {
  checked: boolean;
  disabled?: boolean;
  info: ReturnType<typeof getKeepFilesExplanation> | null;
  infoOpen: boolean;
  onCheckedChange: (checked: boolean) => void;
  onInfoOpenChange: (open: boolean) => void;
}) {
  const { t } = useTranslation();
  const { isFinePointer } = useResponsiveBreakpoint();
  return (
    <div className="min-w-0 space-y-1">
      <div className="flex min-w-0 items-start gap-2">
        <label
          className={`flex ${isFinePointer ? "min-h-7" : "min-h-11"} min-w-0 flex-1 cursor-pointer items-start gap-2 text-sm`}
        >
          <Checkbox
            checked={checked}
            disabled={disabled}
            data-testid="delete-keep-files-checkbox"
            onCheckedChange={(value) => onCheckedChange(value === true)}
          />
          <span className="min-w-0">{t("task:deleteKeepFilesOption")}</span>
        </label>
        {info ? (
          <KeepFilesInfo
            explanationKey={info.key}
            executor={info.executor}
            open={infoOpen}
            onOpenChange={onInfoOpenChange}
          />
        ) : null}
      </div>
      {info && !isFinePointer && infoOpen ? (
        <KeepFilesInfoDisclosure explanationKey={info.key} executor={info.executor} />
      ) : null}
    </div>
  );
}
