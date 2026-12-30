"use client";

import { IconAdjustmentsHorizontal, IconX } from "@tabler/icons-react";
import { Button } from "@kandev/ui/button";
import { DialogClose } from "@kandev/ui/dialog";
import { useTranslation } from "react-i18next";
import type { DialogFormBodyProps } from "@/components/task-create-dialog-types";

export function shouldShowMobileTaskOptionsHeader(
  isMobile: boolean,
  mode: { isCreateMode: boolean; isEditMode: boolean; isTaskStarted: boolean },
) {
  return isMobile && (mode.isCreateMode || (mode.isEditMode && !mode.isTaskStarted));
}

export function TaskCreateDialogMobileHeader({
  isEditMode = false,
  onOptionsClick,
}: {
  isEditMode?: boolean;
  onOptionsClick: () => void;
}) {
  const { t } = useTranslation();
  return (
    <div className="flex min-h-[3.125rem] items-center gap-2 border-b px-1 pt-[env(safe-area-inset-top)]">
      <DialogClose asChild>
        <Button
          type="button"
          variant="ghost"
          size="icon"
          aria-label={t("common:close")}
          className="size-11 shrink-0"
        >
          <IconX className="size-5" aria-hidden />
        </Button>
      </DialogClose>
      <span className="min-w-0 flex-1 truncate text-base font-semibold">
        {isEditMode ? t("common:editTask") : t("task:newTask")}
      </span>
      <Button
        type="button"
        variant="ghost"
        className="min-h-11 shrink-0 px-0 hover:bg-transparent dark:hover:bg-transparent"
        onClick={onOptionsClick}
        aria-label={t("task:options")}
      >
        <span className="inline-flex h-9 items-center gap-2 rounded-md border border-border px-3 dark:bg-input/30 group-hover/button:bg-input/50">
          <IconAdjustmentsHorizontal className="size-4" aria-hidden />
          {t("task:options")}
        </span>
      </Button>
    </div>
  );
}

export function shouldUseMobilePrimaryChoiceRow(props: DialogFormBodyProps): boolean {
  const selectableWorkflows = props.workflows.filter((workflow) => !workflow.hidden);
  return (
    !!props.mobileWritingSpace &&
    props.isCreateMode &&
    !props.isTaskStarted &&
    !props.workflowLocked &&
    (!props.effectiveWorkflowId || selectableWorkflows.length > 1)
  );
}
