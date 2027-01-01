"use client";

import type { RefObject } from "react";
import { IconLoader } from "@tabler/icons-react";
import { Button } from "@kandev/ui/button";
import {
  AlertDialog,
  AlertDialogAction,
  AlertDialogCancel,
  AlertDialogContent,
  AlertDialogFooter,
} from "@kandev/ui/alert-dialog";
import { Checkbox } from "@kandev/ui/checkbox";
import { useResponsiveBreakpoint } from "@/hooks/use-responsive-breakpoint";
import { type TaskDeletePreflightStatus } from "@/hooks/use-task-delete-preflight";
import { StillWorkingWarning } from "./task-still-working-warning";
import { useTaskDeleteDialogController } from "@/hooks/use-task-delete-dialog-controller";
import {
  KeepFilesOption,
  TaskDeleteDialogBody,
  TaskDeleteDialogTitle,
} from "./task-delete-dialog-presentation";
import {
  TASK_CONFIRM_ACTION_CLASS,
  TASK_CONFIRM_BODY_CLASS,
  TASK_CONFIRM_CLASS,
  TASK_CONFIRM_FOOTER_CLASS,
  stopDialogPropagation,
} from "./task-confirm-dialog-shared";
import { useTranslation } from "react-i18next";
import { createFocusReturnHandler } from "@/lib/dialog-focus-return";

type TaskDeleteConfirmDialogProps = {
  open: boolean;
  onOpenChange: (open: boolean) => void;
  taskTitle?: string;
  isBulkOperation?: boolean;
  count?: number;
  isDeleting?: boolean;
  taskId?: string;
  taskIds?: string[];
  isInFlight?: boolean;
  /** Executor type of the task being deleted (single). */
  executorType?: string | null;
  /** Executor types of the tasks being deleted (bulk). */
  executorTypes?: Array<string | null | undefined>;
  /** Whether the single task borrows its workspace from its parent. */
  sharesParentWorkspace?: boolean;
  onConfirm: (opts: {
    cascade: boolean;
    discardWorktreeChanges: boolean;
    confirmationId: string;
    workspaceCleanup?: "delete" | "retain";
    allowUnverifiedWorkspaceChanges?: boolean;
  }) => void;
  confirmTestId?: string;
  /** Overrides default focus restoration when the original trigger may disappear. */
  onCloseAutoFocus?: (event: Event) => void;
  /** Returns focus on close; omitted callers keep Radix's default restoration. */
  focusReturnRef?: RefObject<HTMLElement | null>;
};

type DiscardWorktreeChangesOptionProps = {
  unknown?: boolean;
  enabled: boolean;
  checked: boolean;
  disabled?: boolean;
  onCheckedChange: (checked: boolean) => void;
};

export function DiscardWorktreeChangesOption({
  unknown,
  enabled,
  checked,
  disabled,
  onCheckedChange,
}: DiscardWorktreeChangesOptionProps) {
  const { t } = useTranslation();
  const { isFinePointer } = useResponsiveBreakpoint();
  if (!enabled) return null;
  return (
    <label
      className={`flex ${isFinePointer ? "min-h-7" : "min-h-11"} cursor-pointer items-start gap-2 text-sm`}
    >
      <Checkbox
        checked={checked}
        onCheckedChange={(value) => onCheckedChange(value === true)}
        disabled={disabled}
        data-testid={
          unknown ? "delete-unverified-workspace-checkbox" : "delete-discard-worktree-checkbox"
        }
      />
      <span>
        {t(unknown ? "task:deleteUnverifiedWorkspaceOption" : "task:discardWorktreeChanges")}
        <span className="block text-sm text-muted-foreground">
          {t(
            unknown
              ? "task:deleteUnverifiedWorkspaceDescription"
              : "task:discardWorktreeChangesDescription",
          )}
        </span>
      </span>
    </label>
  );
}

type CascadeOptionProps = {
  count: number;
  checked: boolean;
  disabled?: boolean;
  onCheckedChange: (checked: boolean) => void;
};

function CascadeOption({ count, checked, disabled, onCheckedChange }: CascadeOptionProps) {
  const { t } = useTranslation();
  const { isFinePointer } = useResponsiveBreakpoint();
  return (
    <label
      className={`flex ${isFinePointer ? "min-h-7" : "min-h-11"} cursor-pointer items-start gap-2 text-sm`}
    >
      <Checkbox
        checked={checked}
        onCheckedChange={(value) => onCheckedChange(value === true)}
        disabled={disabled}
        data-testid="delete-cascade-checkbox"
      />
      <span>
        {t("task:alsoDeleteSubtasks", { count })}
        <span className="block text-sm text-muted-foreground">
          {t("task:subtasksBecomeRootTasksUnlessYou")}
        </span>
      </span>
    </label>
  );
}

type TaskDeleteActionProps = {
  isDeleting?: boolean;
  disabled: boolean;
  confirmTestId?: string;
  cascade: boolean;
  discardWorktreeChanges: boolean;
  confirmationId: string;
  workspaceCleanup?: "delete" | "retain";
  allowUnverifiedWorkspaceChanges?: boolean;
  onConfirm: (opts: {
    cascade: boolean;
    discardWorktreeChanges: boolean;
    confirmationId: string;
    workspaceCleanup?: "delete" | "retain";
    allowUnverifiedWorkspaceChanges?: boolean;
  }) => void;
  onClose: () => void;
};

function TaskDeleteAction({
  isDeleting,
  disabled,
  confirmTestId,
  cascade,
  discardWorktreeChanges,
  confirmationId,
  workspaceCleanup,
  allowUnverifiedWorkspaceChanges,
  onConfirm,
  onClose,
}: TaskDeleteActionProps) {
  const { t } = useTranslation();
  return (
    <AlertDialogAction
      variant="destructive"
      disabled={disabled}
      className={TASK_CONFIRM_ACTION_CLASS}
      data-testid={confirmTestId}
      onClick={() => {
        if (isDeleting) return;
        onConfirm({
          cascade,
          discardWorktreeChanges,
          confirmationId,
          ...(workspaceCleanup === "retain" ? { workspaceCleanup } : {}),
          ...(allowUnverifiedWorkspaceChanges ? { allowUnverifiedWorkspaceChanges: true } : {}),
        });
        onClose();
      }}
    >
      {isDeleting ? <IconLoader className="mr-2 h-4 w-4 animate-spin" /> : null}
      {t(workspaceCleanup === "retain" ? "task:deleteKeepFilesAction" : "task:delete")}
    </AlertDialogAction>
  );
}

export function PreflightStatusBanner({
  status,
  onRetry,
}: {
  status: TaskDeletePreflightStatus;
  onRetry: () => void;
}) {
  const { t } = useTranslation();
  if (status === "loading" || status === "idle") {
    return (
      <p
        role="status"
        data-testid="delete-preflight-loading"
        className="text-sm text-muted-foreground"
      >
        {t("task:deletePreflightChecking")}
      </p>
    );
  }
  if (status !== "error") return null;
  return (
    <div
      role="alert"
      data-testid="delete-preflight-error"
      className="flex flex-wrap items-center gap-2 text-sm text-destructive"
    >
      <span>{t("task:deletePreflightError")}</span>
      <Button
        type="button"
        variant="outline"
        size="sm"
        className={TASK_CONFIRM_ACTION_CLASS}
        onClick={onRetry}
      >
        {t("task:retryDeletePreflight")}
      </Button>
    </div>
  );
}

function TaskDeleteDialogOptions({
  unknown,
  isInFlight,
  isBulkOperation,
  safeCount,
  storeInFlight,
  preflightStatus,
  onRetryPreflight,
  requiresDiscardConsent,
  discardWorktreeChanges,
  setDiscardWorktreeChanges,
  isDeleting,
  subtaskCount,
  cascade,
  setCascade,
}: {
  unknown?: boolean;
  isInFlight?: boolean;
  isBulkOperation?: boolean;
  safeCount: number;
  storeInFlight: boolean;
  preflightStatus: TaskDeletePreflightStatus;
  onRetryPreflight: () => void;
  requiresDiscardConsent: boolean;
  discardWorktreeChanges: boolean;
  setDiscardWorktreeChanges: (checked: boolean) => void;
  isDeleting?: boolean;
  subtaskCount: number;
  cascade: boolean;
  setCascade: (checked: boolean) => void;
}) {
  return (
    <>
      {(isInFlight || storeInFlight) && (
        <StillWorkingWarning count={isBulkOperation ? safeCount : undefined} />
      )}
      <PreflightStatusBanner status={preflightStatus} onRetry={onRetryPreflight} />
      <DiscardWorktreeChangesOption
        unknown={unknown}
        enabled={requiresDiscardConsent}
        checked={discardWorktreeChanges}
        onCheckedChange={setDiscardWorktreeChanges}
        disabled={isDeleting}
      />
      {subtaskCount > 0 && (
        <CascadeOption
          count={subtaskCount}
          checked={cascade}
          onCheckedChange={setCascade}
          disabled={isDeleting}
        />
      )}
    </>
  );
}

export function TaskDeleteConfirmDialog({
  open,
  onOpenChange,
  taskTitle,
  isBulkOperation,
  count,
  isDeleting,
  taskId,
  taskIds,
  isInFlight,
  executorType,
  executorTypes,
  sharesParentWorkspace,
  onConfirm,
  confirmTestId,
  onCloseAutoFocus,
  focusReturnRef,
}: TaskDeleteConfirmDialogProps) {
  const { t } = useTranslation();
  const dialog = useTaskDeleteDialogController({
    open,
    onOpenChange,
    taskId,
    taskIds,
    isBulkOperation,
    isDeleting,
    executorType,
    executorTypes,
    sharesParentWorkspace,
  });
  const safeCount = count ?? 0;

  return (
    <AlertDialog open={open} onOpenChange={dialog.handleDialogOpenChange}>
      <AlertDialogContent
        size="lg"
        className={TASK_CONFIRM_CLASS}
        onClick={stopDialogPropagation}
        onEscapeKeyDown={dialog.handleEscapeKeyDown}
        onCloseAutoFocus={onCloseAutoFocus ?? createFocusReturnHandler(focusReturnRef)}
      >
        <TaskDeleteDialogTitle
          taskTitle={taskTitle}
          isBulkOperation={isBulkOperation}
          count={safeCount}
        />
        <div data-testid="task-confirmation-body" className={TASK_CONFIRM_BODY_CLASS}>
          <TaskDeleteDialogBody
            preflight={dialog.preflight}
            cleanup={dialog.cleanup}
            hasMultipleRoots={dialog.hasMultipleRoots}
          />
          {!dialog.preflight.hideKeepFiles && (
            <KeepFilesOption
              checked={dialog.preflight.effectiveKeepFiles}
              disabled={isDeleting}
              info={dialog.keepFilesInfo}
              infoOpen={dialog.keepFilesInfoOpen}
              onCheckedChange={dialog.handleKeepFilesChange}
              onInfoOpenChange={dialog.setKeepFilesInfoOpen}
            />
          )}
          <TaskDeleteDialogOptions
            unknown={dialog.unknown}
            isInFlight={isInFlight}
            isBulkOperation={isBulkOperation}
            safeCount={safeCount}
            storeInFlight={dialog.storeInFlight}
            preflightStatus={dialog.preflight.status}
            onRetryPreflight={dialog.preflight.retry}
            requiresDiscardConsent={dialog.requiresDiscardConsent}
            discardWorktreeChanges={dialog.discardAcknowledgement}
            setDiscardWorktreeChanges={dialog.handleDiscardWorktreeChange}
            isDeleting={isDeleting}
            subtaskCount={dialog.subtaskCount}
            cascade={dialog.cascade}
            setCascade={dialog.handleCascadeChange}
          />
        </div>
        <AlertDialogFooter className={TASK_CONFIRM_FOOTER_CLASS}>
          <AlertDialogCancel className={TASK_CONFIRM_ACTION_CLASS}>
            {t("common:cancel")}
          </AlertDialogCancel>
          <TaskDeleteAction
            disabled={dialog.deleteDisabled}
            isDeleting={isDeleting}
            confirmTestId={confirmTestId}
            cascade={dialog.cascade}
            discardWorktreeChanges={dialog.discardWorktreeChanges}
            confirmationId={dialog.preflight.confirmationId}
            workspaceCleanup={dialog.workspaceCleanup}
            allowUnverifiedWorkspaceChanges={dialog.allowUnverifiedWorkspaceChanges}
            onConfirm={onConfirm}
            onClose={() => dialog.handleOpenChange(false)}
          />
        </AlertDialogFooter>
      </AlertDialogContent>
    </AlertDialog>
  );
}

export { canConfirmDeletion } from "./task-delete-dialog-validation";
