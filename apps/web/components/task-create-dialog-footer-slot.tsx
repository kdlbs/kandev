"use client";

import { DialogFooter } from "@kandev/ui/dialog";
import { TaskCreateDialogFooter } from "@/components/task-create-dialog-footer";
import { ForkReviewStartWarning } from "@/components/task/fork-review-start-warning";
import {
  TaskCreateDialogRecoveryFooter,
  TaskCreateDialogRecoveryPanel,
} from "@/components/task-create-dialog-recovery-panel";
import { buildDialogFooterProps } from "@/components/task-create-dialog-prop-builders";
import type { TaskCreateDialogProps } from "@/components/task-create-dialog-types";
import { useTaskCreateDialogSetup } from "@/components/task-create-dialog-setup";

export function TaskCreateDialogFooterSlot({
  setup,
  props,
  recoveryActive,
  pendingAttachmentReason,
  compactPhone,
  isMobileViewport,
}: {
  setup: ReturnType<typeof useTaskCreateDialogSetup>;
  props: TaskCreateDialogProps;
  recoveryActive: boolean;
  pendingAttachmentReason: string | null;
  compactPhone: boolean;
  isMobileViewport: boolean;
}) {
  return (
    <>
      {recoveryActive ? <TaskCreateDialogRecoveryPanel recovery={setup.recovery} /> : null}
      {props.editingTask?.manualStartRequired && <ForkReviewStartWarning />}
      <DialogFooter
        className={
          compactPhone
            ? "min-w-0 shrink-0 flex-row items-center gap-2 border-t border-border pt-2 pb-[env(safe-area-inset-bottom,0px)]"
            : "min-w-0 shrink-0 border-t border-border pt-3 pb-[env(safe-area-inset-bottom,0px)] flex-col gap-3 sm:flex-col md:flex-row md:gap-2"
        }
        data-testid="task-create-dialog-footer"
      >
        {recoveryActive ? (
          <TaskCreateDialogRecoveryFooter recovery={setup.recovery} />
        ) : (
          <TaskCreateDialogFooter
            {...buildDialogFooterProps(setup, props, pendingAttachmentReason)}
            onFocusPrompt={() => setup.fs.descriptionInputRef.current?.focus?.()}
            compactPhone={compactPhone}
            isMobileViewport={isMobileViewport}
          />
        )}
      </DialogFooter>
    </>
  );
}
