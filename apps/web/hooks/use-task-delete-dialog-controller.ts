import { useEffect, useState } from "react";
import { useSubtaskCount } from "@/hooks/use-subtask-count";
import {
  useTaskDeletePreflight,
  type TaskDeletePreflightResult,
} from "@/hooks/use-task-delete-preflight";
import { useTaskInFlight } from "@/hooks/use-task-in-flight";
import { useAppStore } from "@/components/state-provider";
import { findTaskInSnapshots } from "@/lib/kanban/find-task";
import {
  getDialogCleanupSummary,
  getDiscardAcknowledgement,
} from "@/components/task/task-delete-dialog-utils";
import { getKeepFilesExplanation } from "@/components/task/task-delete-keep-files";
import { canConfirmDeletion } from "@/components/task/task-delete-dialog-validation";

type TaskDeleteDialogControllerOptions = {
  open: boolean;
  onOpenChange: (open: boolean) => void;
  taskId?: string;
  taskIds?: string[];
  isBulkOperation?: boolean;
  isDeleting?: boolean;
  executorType?: string | null;
  executorTypes?: Array<string | null | undefined>;
  sharesParentWorkspace?: boolean;
};

export function useTaskDeleteDialogController({
  open,
  onOpenChange,
  taskId,
  taskIds,
  isBulkOperation,
  isDeleting,
  executorType,
  executorTypes,
  sharesParentWorkspace,
}: TaskDeleteDialogControllerOptions) {
  const storeSharesParentWorkspace = useStoreSharesParentWorkspace(taskId, isBulkOperation);
  const [keepFilesInfoOpen, setKeepFilesInfoOpen] = useState(false);
  const state = useTaskDeleteDialogState(onOpenChange);
  const subtaskCount = useSubtaskCount(open, taskId, taskIds);
  const storeInFlight = useTaskInFlight(taskId, taskIds, open);
  const preflight = useTaskDeletePreflight(open, taskId, taskIds, state.cascade, {
    keepFiles: state.keepFiles,
    discardWorktreeChanges: state.discardWorktreeChanges,
    allowUnverifiedWorkspaceChanges: state.allowUnverifiedWorkspaceChanges,
  });
  const derived = getDialogPreflightState({
    isBulkOperation,
    isDeleting,
    taskId,
    taskIds,
    executorType,
    executorTypes,
    sharesParentWorkspace: storeSharesParentWorkspace ?? sharesParentWorkspace,
    preflight,
    state,
  });
  const { unknown } = derived;
  const handleKeepFilesChange = (checked: boolean) => {
    state.setKeepFiles(checked);
    state.setDiscardWorktreeChanges(false);
    state.setAllowUnverifiedWorkspaceChanges(false);
  };
  const handleDiscardWorktreeChange = (checked: boolean) => {
    state.setDiscardWorktreeChanges(checked);
    state.setAllowUnverifiedWorkspaceChanges(unknown && checked);
  };
  const handleCascadeChange = (checked: boolean) => {
    state.setCascade(checked);
    state.setKeepFiles(false);
    state.setDiscardWorktreeChanges(false);
    state.setAllowUnverifiedWorkspaceChanges(false);
    setKeepFilesInfoOpen(false);
  };
  const handleDialogOpenChange = (next: boolean) => {
    if (!next) setKeepFilesInfoOpen(false);
    state.handleOpenChange(next);
  };
  const handleEscapeKeyDown = (event: KeyboardEvent) => {
    if (!keepFilesInfoOpen) return;
    event.preventDefault();
    event.stopPropagation();
    setKeepFilesInfoOpen(false);
  };

  useResetDeleteChoices({
    scopeKey: preflight.scopeKey,
    open,
    keepFiles: state.keepFiles,
    setKeepFiles: state.setKeepFiles,
    setKeepFilesInfoOpen,
    setDiscardWorktreeChanges: state.setDiscardWorktreeChanges,
    setAllowUnverifiedWorkspaceChanges: state.setAllowUnverifiedWorkspaceChanges,
  });

  return {
    ...state,
    ...derived,
    preflight,
    keepFilesInfoOpen,
    setKeepFilesInfoOpen,
    storeInFlight,
    subtaskCount,
    handleCascadeChange,
    handleDialogOpenChange,
    handleEscapeKeyDown,
    handleKeepFilesChange,
    handleDiscardWorktreeChange,
  };
}

function getDialogPreflightState({
  isBulkOperation,
  isDeleting,
  taskId,
  taskIds,
  executorType,
  executorTypes,
  sharesParentWorkspace,
  preflight,
  state,
}: {
  isBulkOperation?: boolean;
  isDeleting?: boolean;
  taskId?: string;
  taskIds?: string[];
  executorType?: string | null;
  executorTypes?: Array<string | null | undefined>;
  sharesParentWorkspace?: boolean;
  preflight: TaskDeletePreflightResult;
  state: Pick<
    ReturnType<typeof useTaskDeleteDialogState>,
    "allowUnverifiedWorkspaceChanges" | "discardWorktreeChanges"
  >;
}) {
  const requiresDiscardConsent =
    preflight.status === "resolved" && preflight.requiresDiscardConsent;
  const unknown = preflight.workspaceInspection === "unknown";
  const discardAcknowledgement = getDiscardAcknowledgement(
    unknown,
    state.allowUnverifiedWorkspaceChanges,
    state.discardWorktreeChanges,
  );
  const keepFilesInfo =
    preflight.status === "resolved"
      ? getKeepFilesExplanation(Boolean(isBulkOperation), preflight.scope)
      : null;
  const cleanup = getDialogCleanupSummary({
    isBulkOperation,
    executorType,
    executorTypes,
    sharesParentWorkspace,
    preflight,
  });
  const deleteDisabled = !canConfirmDeletion(
    isDeleting,
    preflight.status === "resolved",
    preflight.confirmationId,
    requiresDiscardConsent,
    discardAcknowledgement,
  );
  const hasMultipleRoots = taskIds ? taskIds.length > 1 : Boolean(isBulkOperation && !taskId);
  const workspaceCleanup: "retain" | undefined = preflight.effectiveKeepFiles
    ? "retain"
    : undefined;
  return {
    cleanup,
    deleteDisabled,
    discardAcknowledgement,
    keepFilesInfo,
    requiresDiscardConsent,
    unknown,
    hasMultipleRoots,
    workspaceCleanup,
  };
}

function useStoreSharesParentWorkspace(taskId: string | undefined, isBulkOperation?: boolean) {
  return useAppStore((state) => {
    if (isBulkOperation || !taskId) return undefined;
    const task = findTaskInSnapshots(taskId, state.kanbanMulti.snapshots, state.kanban.tasks);
    return task ? task.workspaceMode === "inherit_parent" : undefined;
  });
}

function useTaskDeleteDialogState(onOpenChange: (open: boolean) => void) {
  const [cascade, setCascade] = useState(false);
  const [keepFiles, setKeepFiles] = useState(false);
  const [allowUnverifiedWorkspaceChanges, setAllowUnverifiedWorkspaceChanges] = useState(false);
  const [discardWorktreeChanges, setDiscardWorktreeChanges] = useState(false);
  const handleOpenChange = (next: boolean) => {
    if (!next) {
      setCascade(false);
      setKeepFiles(false);
      setAllowUnverifiedWorkspaceChanges(false);
      setDiscardWorktreeChanges(false);
    }
    onOpenChange(next);
  };
  return {
    keepFiles,
    setKeepFiles,
    allowUnverifiedWorkspaceChanges,
    setAllowUnverifiedWorkspaceChanges,
    cascade,
    setCascade,
    discardWorktreeChanges,
    setDiscardWorktreeChanges,
    handleOpenChange,
  };
}

function useResetDeleteChoices({
  scopeKey,
  open,
  keepFiles,
  setKeepFiles,
  setKeepFilesInfoOpen,
  setDiscardWorktreeChanges,
  setAllowUnverifiedWorkspaceChanges,
}: {
  scopeKey: string;
  open: boolean;
  keepFiles: boolean;
  setKeepFiles: (checked: boolean) => void;
  setKeepFilesInfoOpen: (open: boolean) => void;
  setDiscardWorktreeChanges: (checked: boolean) => void;
  setAllowUnverifiedWorkspaceChanges: (checked: boolean) => void;
}) {
  const resetKey = `${scopeKey}:${open}:${keepFiles}`;
  useResetDiscardWorktreeChanges(resetKey, setDiscardWorktreeChanges);
  useResetDiscardWorktreeChanges(resetKey, setAllowUnverifiedWorkspaceChanges);
  useEffect(() => {
    setKeepFiles(false);
    setKeepFilesInfoOpen(false);
  }, [scopeKey, open]);
}

function useResetDiscardWorktreeChanges(resetKey: string, reset: (checked: boolean) => void) {
  useEffect(() => {
    reset(false);
  }, [resetKey, reset]);
}
