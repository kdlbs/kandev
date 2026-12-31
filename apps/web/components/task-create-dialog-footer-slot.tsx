"use client";

import { DialogFooter } from "@kandev/ui/dialog";
import { TaskCreateDialogFooter } from "@/components/task-create-dialog-footer";
import {
  TaskHostSetupAction,
  type TaskHostSetupActionProps,
} from "@/components/task-create-dialog-host-setup-action";
import { ForkReviewStartWarning } from "@/components/task/fork-review-start-warning";
import {
  TaskCreateDialogRecoveryFooter,
  TaskCreateDialogRecoveryPanel,
} from "@/components/task-create-dialog-recovery-panel";
import { buildDialogFooterProps } from "@/components/task-create-dialog-prop-builders";
import type { TaskCreateDialogProps } from "@/components/task-create-dialog-types";
import { useTaskCreateDialogSetup } from "@/components/task-create-dialog-setup";

type HostSetupActionInput = Omit<
  TaskHostSetupActionProps,
  "executorHint" | "executorSourceNotice" | "className"
>;

export function TaskCreateDialogFooterSlot({
  setup,
  props,
  recoveryActive,
  pendingAttachmentReason,
  compactPhone,
  isMobileViewport,
  hostSetupActionProps,
}: {
  setup: ReturnType<typeof useTaskCreateDialogSetup>;
  props: TaskCreateDialogProps;
  recoveryActive: boolean;
  pendingAttachmentReason: string | null;
  compactPhone: boolean;
  isMobileViewport: boolean;
  hostSetupActionProps: HostSetupActionInput;
}) {
  const footerProps = buildDialogFooterProps(setup, props, pendingAttachmentReason);
  const showSupport = !footerProps.isSessionMode && !footerProps.isTaskStarted;
  return (
    <>
      {recoveryActive ? <TaskCreateDialogRecoveryPanel recovery={setup.recovery} /> : null}
      {props.editingTask?.manualStartRequired && <ForkReviewStartWarning />}
      <DialogFooter
        className={
          compactPhone
            ? "min-w-0 shrink-0 flex-row flex-wrap items-center gap-2 border-t border-border pt-2 pb-[env(safe-area-inset-bottom,0px)]"
            : "min-w-0 shrink-0 border-t border-border pt-3 pb-[env(safe-area-inset-bottom,0px)] flex-col gap-3 sm:flex-col md:flex-row md:gap-2"
        }
        data-testid="task-create-dialog-footer"
      >
        {recoveryActive ? (
          <TaskCreateDialogRecoveryFooter recovery={setup.recovery} />
        ) : (
          <>
            {showSupport && (
              <TaskHostSetupAction
                {...hostSetupActionProps}
                // Compact phones show these notices in the scrolling form.
                executorHint={compactPhone ? null : footerProps.executorHint}
                executorSourceNotice={compactPhone ? null : footerProps.executorSourceNotice}
                className={compactPhone ? "contents" : "md:mr-auto md:self-center"}
              />
            )}
            <TaskCreateDialogFooter
              {...footerProps}
              compactPhone={compactPhone}
              isMobileViewport={isMobileViewport}
            />
          </>
        )}
      </DialogFooter>
    </>
  );
}
