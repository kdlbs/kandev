"use client";
import { TaskCreateBuiltinPackages } from "./task-create-builtin-packages";

import {
  FormEvent,
  useCallback,
  useEffect,
  useLayoutEffect,
  useMemo,
  useRef,
  useState,
} from "react";
import type { ReactNode } from "react";
import { useTranslation } from "react-i18next";
import { Dialog, DialogContent, DialogHeader } from "@kandev/ui/dialog";
import { Button } from "@kandev/ui/button";
import { IconAlertTriangle, IconLoader2 } from "@tabler/icons-react";
import type { TaskCreateLastUsedState } from "@/lib/state/slices/settings/types";
import { isNativeSubmitDisabled } from "@/components/task-create-dialog-footer";
import { TaskCreateDialogFooterSlot } from "@/components/task-create-dialog-footer-slot";
import {
  TaskCreateDialogShortViewportContent,
  TaskCreateDialogSubmitErrorInForm,
} from "@/components/task-create-dialog-short-viewport-content";
import { DialogHeaderContent } from "@/components/task-create-dialog-header";
import { TaskCreateDialogPendingDiscardModal } from "@/components/task-create-dialog-pending-discard-modal";
import {
  SessionSelectors,
  WorkflowSection,
  DialogPromptSection,
} from "@/components/task-create-dialog-form-body";
import { CreateModeSelectors } from "@/components/task-create-dialog-create-mode-selectors";
import {
  AgentSelector,
  ExecutorProfileSelector,
  InlineTaskName,
} from "@/components/task-create-dialog-selectors";
import { RepoChipsRow } from "@/components/task-create-dialog-repo-chips";
import { TaskCreateAdvancedSettings } from "@/components/task-create-dialog-advanced-settings";
import { TaskEditDialogDependencies } from "@/components/task-edit-dialog-dependencies";
import { MCPSelectionSaveFeedback } from "@/components/mcp/mcp-selection-save-feedback";
import { MCPSessionSelector } from "@/components/task/mcp-session-selector";
import type {
  DialogFormBodyProps,
  TaskCreateDialogProps,
} from "@/components/task-create-dialog-types";
import {
  buildDialogFooterProps,
  buildDialogFormBodyProps,
} from "@/components/task-create-dialog-prop-builders";
import { resetTaskCreateLastUsedSync } from "@/components/task-create-dialog-handlers";
import { findTaskInSnapshots } from "@/lib/kanban/find-task";
import { useAppStore } from "@/components/state-provider";
import { TaskCreateDialogPopoverContainerProvider } from "@/hooks/use-task-create-dialog-popover-container";
import {
  createTaskCreatedHandlerRegistry,
  notifyTaskCreatedHandlers,
  TaskCreateDialogTaskCreatedContext,
} from "./task-create-dialog-task-created";
import { shouldShowTaskTitleField } from "@/components/task-create-dialog-helpers";
import { useTaskCreateDialogSetup } from "@/components/task-create-dialog-setup";
import { useVisualViewportOffset } from "@/hooks/use-visual-viewport-offset";
import { useKeepFocusedTaskPromptCaretVisible } from "@/hooks/use-keep-focused-task-prompt-caret-visible";
import { useResponsiveBreakpoint } from "@/hooks/use-responsive-breakpoint";
import { isRecoverySubmitBlocked } from "@/components/task-create-dialog-recovery";
import { TaskCreateDialogMobileHeader } from "@/components/task-create-dialog-mobile-header";
import {
  shouldUseCompactPhoneViewport,
  taskCreateDialogViewportStyle,
} from "@/components/task-create-dialog-viewport";

export type { TaskCreateDialogProps } from "@/components/task-create-dialog-types";

// eslint-disable-next-line max-lines-per-function -- create mode keeps source, prompt, and selector order together.
function CreateModeBody(props: DialogFormBodyProps) {
  const {
    isCreateMode,
    autoTitle,
    isEditMode,
    isTaskStarted,
    editCanonicalReady,
    workspaceId,
    onJiraImport,
    onLinearImport,
    fs,
    onTaskNameChange,
    onRowRepositoryChange,
    onRowBranchChange,
    onRowPolicyChange,
    repositoryLocked,
    branchLocked,
    onToggleRemote,
    onToggleFreshBranch,
    repositories,
    onRefreshRepositories,
    repositoriesRefreshing,
    freshBranchAvailable,
    isLocalExecutor,
    executorSourcePolicy,
    folderDisabledReason,
    remoteOriginStates,
    refreshRemoteOrigins,
    onFolderSelectionAdded,
    onRepositorySelectionAdded,
    onAllWorkspaceSourcesRemoved,
    onRepositorySelectionRemoved,
    localRepositoryCreation,
  } = props;
  const showTaskName =
    shouldShowTaskTitleField(isCreateMode, isEditMode, isTaskStarted) && !autoTitle;
  const taskNameAutoFocus = !autoTitle && !isEditMode;
  return (
    <>
      <DialogPromptSection
        isSessionMode={false}
        promptReferencesEnabled={isCreateMode}
        isTaskStarted={isTaskStarted}
        descriptionDisabled={isEditMode && editCanonicalReady === false}
        initialDescription={props.initialDescription}
        fs={fs}
        onPendingAttachmentUploadsChange={fs.setHasPendingAttachmentUploads}
        handleKeyDown={props.handleKeyDown}
        enhance={props.enhance}
        launchPreview={props.launchPreview}
        workspaceId={workspaceId}
        onJiraImport={onJiraImport}
        onLinearImport={onLinearImport}
        descriptionPlaceholder={props.descriptionPlaceholder}
        aboveDescriptionSlot={props.aboveDescriptionSlot}
        extraFormSlot={props.extraFormSlot}
        mobileWritingSpace={props.mobileWritingSpace}
        autoFocusDescription={
          !isTaskStarted && (props.mobileWritingSpace || !(showTaskName && taskNameAutoFocus))
        }
        onComposerSubmit={props.onComposerSubmit}
      />
      <RepoChipsRow
        fs={fs}
        repositories={repositories}
        isTaskStarted={isTaskStarted}
        workspaceId={workspaceId}
        repositoryLocked={repositoryLocked}
        branchLocked={branchLocked}
        onRowRepositoryChange={onRowRepositoryChange}
        onRowBranchChange={onRowBranchChange}
        onRowPolicyChange={onRowPolicyChange}
        onPolicySelected={
          isLocalExecutor && freshBranchAvailable ? () => onToggleFreshBranch(true) : undefined
        }
        onToggleRemote={onToggleRemote}
        freshBranchAvailable={freshBranchAvailable}
        freshBranchEnabled={fs.freshBranchEnabled}
        onToggleFreshBranch={onToggleFreshBranch}
        isLocalExecutor={isLocalExecutor}
        executorSourcePolicy={executorSourcePolicy}
        folderDisabledReason={folderDisabledReason}
        remoteOriginStates={remoteOriginStates}
        onRefreshRemoteOrigins={refreshRemoteOrigins}
        lastUsedBranch={props.lastUsedBranch}
        userSettingsLoaded={props.userSettingsLoaded}
        onToggleNoRepository={props.onToggleNoRepository}
        onWorkspacePathChange={props.onWorkspacePathChange}
        localRepositoryCreation={localRepositoryCreation}
        onRefreshRepositories={onRefreshRepositories}
        repositoriesRefreshing={repositoriesRefreshing}
        repositorySets={props.repositorySets}
        onFolderSelectionAdded={onFolderSelectionAdded}
        onRepositorySelectionAdded={onRepositorySelectionAdded}
        onAllWorkspaceSourcesRemoved={onAllWorkspaceSourcesRemoved}
        onRepositorySelectionRemoved={onRepositorySelectionRemoved}
      />
      {showTaskName && (
        <InlineTaskName
          value={fs.taskName}
          onChange={onTaskNameChange}
          autoFocus={taskNameAutoFocus && !props.mobileWritingSpace}
        />
      )}
      <CreateModeSelectors {...props} />
      {props.bottomSlot}
    </>
  );
}

function SessionModeBody(props: DialogFormBodyProps) {
  return (
    <>
      <DialogPromptSection
        isSessionMode
        isTaskStarted={props.isTaskStarted}
        initialDescription={props.initialDescription}
        fs={props.fs}
        onPendingAttachmentUploadsChange={props.fs.setHasPendingAttachmentUploads}
        handleKeyDown={props.handleKeyDown}
        enhance={props.enhance}
        workspaceId={props.workspaceId}
        onJiraImport={props.onJiraImport}
        onComposerSubmit={props.onComposerSubmit}
      />
      <SessionSelectors
        agentProfileOptions={props.agentProfileOptions}
        agentProfileId={props.fs.agentProfileId}
        onAgentProfileChange={props.onAgentProfileChange}
        agentProfilesLoading={props.agentProfilesLoading}
        isCreatingSession={props.isCreatingSession}
        executorProfileOptions={props.executorProfileOptions}
        executorProfileId={props.fs.executorProfileId}
        onExecutorProfileChange={props.onExecutorProfileChange}
        executorsLoading={props.executorsLoading}
        AgentSelectorComponent={AgentSelector}
        ExecutorProfileSelectorComponent={ExecutorProfileSelector}
      />
      <MCPSessionSelector
        workspaceId={props.workspaceId}
        definitions={props.mcpDefinitions}
        definitionsLoading={props.mcpDefinitionsLoading}
        selectedIds={props.fs.mcpServerIds}
        onSelectedIdsChange={(ids) => {
          props.fs.setMcpServerIds(ids);
          props.fs.setMcpServerIdsDirty(true);
        }}
        inherited={props.mcpInheritedSelections}
        disabled={props.isCreatingSession}
      />
    </>
  );
}

function DialogFormBody({
  shortViewportContent,
  showShortViewportContent,
  formBodyRef,
  ...props
}: DialogFormBodyProps & {
  formBodyRef: { current: HTMLDivElement | null };
  shortViewportContent?: ReactNode;
  showShortViewportContent: boolean;
  mobileWritingSpace: boolean;
  mobileOptionsOpen: boolean;
  onMobileOptionsOpenChange: (open: boolean) => void;
}) {
  const { isSessionMode, isCreateMode, isTaskStarted, workflows, snapshots } = props;
  return (
    <div
      ref={formBodyRef}
      className="min-h-0 flex-1 space-y-4 overflow-y-auto overscroll-contain pr-1"
      data-testid="task-create-form-body"
    >
      {showShortViewportContent && shortViewportContent ? (
        <div className="space-y-2">{shortViewportContent}</div>
      ) : null}
      {isSessionMode ? <SessionModeBody {...props} /> : <CreateModeBody {...props} />}
      <WorkflowSection
        isCreateMode={isCreateMode}
        isTaskStarted={isTaskStarted}
        workflows={workflows as Parameters<typeof WorkflowSection>[0]["workflows"]}
        snapshots={snapshots as Parameters<typeof WorkflowSection>[0]["snapshots"]}
        previewWorkspaceId={isCreateMode ? props.workspaceId : undefined}
        effectiveWorkflowId={props.effectiveWorkflowId}
        onWorkflowChange={props.onWorkflowChange}
        agentProfiles={props.agentProfiles}
        launchPreview={props.launchPreview}
        workflowLocked={props.workflowLocked}
      />
      <TaskCreateAdvancedSettings
        isCreateMode={isCreateMode}
        isEditMode={props.isEditMode}
        isTaskStarted={isTaskStarted}
        blockedBy={props.fs.blockedBy}
        onBlockedByChange={props.fs.setBlockedBy}
        parentTaskId={props.parentTaskId}
        selectedParentTaskId={props.fs.selectedParentTaskId}
        onSelectedParentTaskIdChange={props.fs.setSelectedParentTaskId}
        relatedTaskIds={props.fs.relatedTaskIds ?? []}
        onRelatedTaskIdsChange={props.fs.setRelatedTaskIds}
        contextStepId={props.defaultStepId}
        taskId={props.taskId}
        priority={props.fs.priority}
        onPriorityChange={props.fs.setPriority}
        initialWorkspaceLayout={props.fs.initialWorkspaceLayout ?? "repository"}
        onInitialWorkspaceLayoutChange={props.fs.setInitialWorkspaceLayout ?? (() => undefined)}
        initialWorkspaceLayoutMode={props.initialWorkspaceLayoutMode}
        dependenciesDisabled={props.isCreatingSession || props.isCreatingTask}
        workflowAgentOverrideRows={props.workflowAgentOverrideRows}
        workflowAgentOverrideOptions={props.workflowAgentOverrideOptions}
        workflowAgentOverridesLoading={props.workflowAgentOverridesLoading}
        workflowAgentOverridesInvalid={props.workflowAgentOverridesInvalid}
        workflowAgentOverridesError={props.workflowAgentOverridesError}
        onWorkflowAgentOverrideChange={props.onWorkflowAgentOverrideChange}
        onResetWorkflowAgentOverrides={props.onResetWorkflowAgentOverrides}
        onRetryWorkflowAgentOverrides={props.onRetryWorkflowAgentOverrides}
        builtinPackages={
          isCreateMode && props.workspaceId && props.fs.setBuiltinMCPPreferences ? (
            <TaskCreateBuiltinPackages
              key={props.workspaceId}
              workspaceId={props.workspaceId}
              draft={props.fs.builtinMCPPreferences}
              onChange={props.fs.setBuiltinMCPPreferences}
            />
          ) : null
        }
        mcpDefinitions={props.mcpDefinitions}
        mcpDefinitionsLoading={props.mcpDefinitionsLoading}
        mcpSelectionIds={props.fs.mcpServerIds}
        onMcpSelectionIdsChange={(ids) => {
          props.fs.setMcpServerIds(ids);
          props.fs.setMcpServerIdsDirty(true);
        }}
        mcpInheritedSelections={props.mcpInheritedSelections}
        mobileOpen={props.mobileOptionsOpen}
        onMobileOpenChange={props.onMobileOptionsOpenChange}
      />
      {props.mcpSelectionRecovery && <MCPSelectionSaveFeedback {...props.mcpSelectionRecovery} />}
      {props.isEditMode && (
        <TaskEditDialogDependencies
          state={props.editDependencies}
          disabled={props.isCreatingSession || props.isCreatingTask}
        />
      )}
    </div>
  );
}

// Synthetic submit event used by a plugin composer action's submit. Calling the form
// handler directly (instead of `form.requestSubmit()`) matches the chat
// composer's pattern and avoids the Safari < 16 gap where `requestSubmit` is
// missing on `HTMLFormElement`. `guardedHandleSubmit` only reads
// `preventDefault` off the event, so a stubbed shape is sufficient.
const PROGRAMMATIC_SUBMIT_EVENT = { preventDefault: () => {} } as unknown as FormEvent;

function useTaskCreateFocusReturn(props: TaskCreateDialogProps, isCreateMode: boolean) {
  const autoFocusNewTasks = useAppStore((state) => state.userSettings.autoFocusNewTasks) !== false;
  const activeElement = () =>
    document.activeElement instanceof HTMLElement ? document.activeElement : null;
  const [openingFocus, setOpeningFocus] = useState(() => ({
    open: props.open,
    target: activeElement(),
  }));
  // Capture the opener before descendants run their input-focus effects.
  if (openingFocus.open !== props.open) {
    setOpeningFocus({
      open: props.open,
      target: props.open ? activeElement() : openingFocus.target,
    });
  }
  return {
    onCloseAutoFocus: (event: Event) => {
      const target =
        props.focusReturnRef?.current ??
        (isCreateMode && !autoFocusNewTasks ? openingFocus.target : null);
      if (!target || !document.contains(target)) return;
      event.preventDefault();
      target.focus();
    },
  };
}

export function TaskCreateDialog(props: TaskCreateDialogProps) {
  const [hasOpened, setHasOpened] = useState(props.open);
  if (props.open && !hasOpened) setHasOpened(true);
  // Keep an opened form mounted for its close transition, focus return and
  // draft lifecycle; unopened forms need no subscriptions or setup.
  if (!props.open && !hasOpened) return null;
  return <TaskCreateDialogContent {...props} />;
}

function useTaskCreateDialogTaskCreatedHandlers(
  openCreateMode: boolean,
  onSuccess: TaskCreateDialogProps["onSuccess"],
) {
  const registry = useMemo(createTaskCreatedHandlerRegistry, [openCreateMode]);
  const activeRegistryRef = useRef(registry);
  useLayoutEffect(() => {
    activeRegistryRef.current = registry;
  }, [registry]);
  const notifyOnSuccess = useCallback<NonNullable<TaskCreateDialogProps["onSuccess"]>>(
    (task, mode, meta) => {
      if (openCreateMode && activeRegistryRef.current === registry) {
        notifyTaskCreatedHandlers(registry, task, mode);
      }
      onSuccess?.(task, mode, meta);
    },
    [openCreateMode, onSuccess, registry],
  );
  return { registry, onSuccess: notifyOnSuccess };
}

function useTaskCreateDialogQueuedSettingsCloseReset(
  open: boolean,
  preserveRef: { current: { syncedSettings: TaskCreateLastUsedState | null | undefined } | null },
  resetHandledRef: { current: boolean },
  reset: () => void,
) {
  useEffect(() => {
    if (open) {
      preserveRef.current = null;
      resetHandledRef.current = false;
      return reset;
    }
    if (resetHandledRef.current) {
      resetHandledRef.current = false;
      return;
    }
    reset();
  }, [open, preserveRef, resetHandledRef, reset]);
}

function TaskEditHydrationNotice({
  status,
  onRetry,
}: {
  status: ReturnType<typeof useTaskCreateDialogSetup>["editHydration"]["status"];
  onRetry: () => void;
}) {
  const { t } = useTranslation();
  if (status !== "loading" && status !== "error") return null;
  const failed = status === "error";
  return (
    <div
      className="flex min-h-11 items-center gap-2 rounded-md border border-border bg-muted/40 px-3 py-2 text-sm text-muted-foreground"
      data-testid={failed ? "edit-task-hydration-error" : "edit-task-hydration-loading"}
      role={failed ? "alert" : "status"}
    >
      {failed ? (
        <IconAlertTriangle className="h-4 w-4 shrink-0 text-amber-500" />
      ) : (
        <IconLoader2 className="h-4 w-4 shrink-0 animate-spin" />
      )}
      <span className="flex-1">
        {failed ? t("task:failedToLoadFullTaskDetails") : t("task:loadingFullTaskDetails")}
      </span>
      {failed && (
        <Button
          type="button"
          variant="outline"
          className="min-h-11 cursor-pointer"
          onClick={onRetry}
          data-testid="edit-task-hydration-retry"
        >
          {t("task:retry")}
        </Button>
      )}
    </div>
  );
}

function resolveForkReviewRunner(
  editingTask: NonNullable<TaskCreateDialogProps["editingTask"]>,
  boardTask: ReturnType<typeof findTaskInSnapshots>,
) {
  return {
    primaryExecutorProfileId:
      editingTask.primaryExecutorProfileId ?? boardTask?.primaryExecutorProfileId ?? undefined,
    runnerEditable: editingTask.runnerEditable ?? boardTask?.runnerEditable,
    runnerIneligibleReason: editingTask.runnerIneligibleReason ?? boardTask?.runnerIneligibleReason,
  };
}

function useEditPropsWithManualStart(props: TaskCreateDialogProps): TaskCreateDialogProps {
  const { editingTask } = props;
  const taskId = editingTask?.id;
  const boardTask = useAppStore((state) =>
    taskId
      ? findTaskInSnapshots(taskId, state.kanbanMulti?.snapshots ?? {}, state.kanban?.tasks)
      : null,
  );
  const hasSessions = useAppStore((state) =>
    Boolean(taskId && state.taskSessionsByTask?.itemsByTaskId[taskId]?.length),
  );
  if (!editingTask) return props;
  const manualStartRequired =
    !hasSessions &&
    !boardTask?.primarySessionId &&
    !boardTask?.sessionCount &&
    (editingTask.manualStartRequired === true ||
      boardTask?.metadata?.fork_pr_requires_manual_start === true);
  if (!manualStartRequired && !editingTask.manualStartRequired) return props;
  return {
    ...props,
    editingTask: {
      ...editingTask,
      manualStartRequired,
      ...resolveForkReviewRunner(editingTask, boardTask),
    },
  };
}

// eslint-disable-next-line max-lines-per-function -- the dialog content composes its header, form, footer, and recovery surfaces.
function TaskCreateDialogContent(inputProps: TaskCreateDialogProps) {
  const viewport = useVisualViewportOffset();
  const { isMobile } = useResponsiveBreakpoint();
  const formBodyRef = useRef<HTMLDivElement>(null);
  useKeepFocusedTaskPromptCaretVisible(isMobile, viewport, formBodyRef);
  const compactPhone = shouldUseCompactPhoneViewport(isMobile, viewport.viewportHeight);
  const props = useEditPropsWithManualStart(inputProps);
  const { t } = useTranslation("chat");
  const syncedTaskCreateLastUsed = useAppStore((state) => state.userSettings.taskCreateLastUsed);
  const preserveQueuedLastUsedOnCloseRef = useRef<{
    syncedSettings: TaskCreateLastUsedState | null | undefined;
  } | null>(null);
  const queuedLastUsedResetHandledRef = useRef(false);
  const preserveQueuedLastUsedOnClose = useCallback(() => {
    preserveQueuedLastUsedOnCloseRef.current = { syncedSettings: syncedTaskCreateLastUsed };
  }, [syncedTaskCreateLastUsed]);
  const resetQueuedLastUsedOnClose = useCallback(() => {
    const preserveQueued = preserveQueuedLastUsedOnCloseRef.current;
    resetTaskCreateLastUsedSync({
      clearQueued: !preserveQueued,
      syncedSettings: preserveQueued?.syncedSettings,
    });
    preserveQueuedLastUsedOnCloseRef.current = null;
    queuedLastUsedResetHandledRef.current = true;
  }, []);
  const { registry: taskCreatedHandlers, onSuccess } = useTaskCreateDialogTaskCreatedHandlers(
    props.open && props.mode === "create",
    props.onSuccess,
  );
  const setup = useTaskCreateDialogSetup(
    { ...props, onSuccess },
    { preserveQueuedLastUsedOnClose },
  );
  const { guardedHandleSubmit } = setup;
  const recoveryActive = isRecoverySubmitBlocked(setup.recovery?.receipt ?? null);
  const focusReturn = useTaskCreateFocusReturn(props, setup.isCreateMode);
  const [popoverContainer, setPopoverContainer] = useState<HTMLDivElement | null>(null);
  const [mobileOptionsOpen, setMobileOptionsOpen] = useState(false);
  useTaskCreateDialogQueuedSettingsCloseReset(
    props.open,
    preserveQueuedLastUsedOnCloseRef,
    queuedLastUsedResetHandledRef,
    resetQueuedLastUsedOnClose,
  );
  // Programmatic submissions use the native control's preflight before
  // entering the same guarded submit handler as the form button.
  const pendingAttachmentReason = setup.fs.hasPendingAttachmentUploads
    ? t("chat:attachmentUploadPendingSubmit")
    : null;
  const footerProps = buildDialogFooterProps(setup, props, pendingAttachmentReason);
  const nativeSubmitDisabled = isNativeSubmitDisabled(footerProps);
  const handleComposerSubmit = useCallback(() => {
    if (nativeSubmitDisabled || recoveryActive) return false;
    guardedHandleSubmit(PROGRAMMATIC_SUBMIT_EVENT);
    return true;
  }, [guardedHandleSubmit, nativeSubmitDisabled, recoveryActive]);
  return (
    <Dialog open={props.open} onOpenChange={props.onOpenChange}>
      <DialogContent
        ref={setPopoverContainer}
        onEscapeKeyDown={(event) => {
          if (setup.isCreateMode) event.preventDefault();
        }}
        {...focusReturn}
        data-testid="create-task-dialog"
        data-webkit-safe-motion="true"
        showCloseButton={false}
        overlayClassName="create-task-dialog-overlay"
        className="flex h-[100dvh] w-full min-w-0 max-w-full max-h-full flex-col overflow-hidden rounded-none pt-0 sm:max-w-full md:h-auto md:w-[min(900px,calc(100vw-2rem))] md:max-w-none md:max-h-[85dvh] md:overflow-visible md:rounded-lg"
        style={taskCreateDialogViewportStyle(viewport)}
      >
        <TaskCreateDialogPopoverContainerProvider container={popoverContainer}>
          <TaskCreateDialogTaskCreatedContext.Provider
            value={props.open && setup.isCreateMode ? taskCreatedHandlers.register : null}
          >
            <DialogHeader className="shrink-0">
              {isMobile && setup.isCreateMode && (
                <TaskCreateDialogMobileHeader onOptionsClick={() => setMobileOptionsOpen(true)} />
              )}
              <DialogHeaderContent
                isCreateMode={setup.isCreateMode}
                isEditMode={setup.isEditMode}
                sessionRepoName={setup.sessionRepoName}
                initialTitle={props.initialValues?.title}
              />
            </DialogHeader>
            {setup.isEditMode && (
              <TaskEditHydrationNotice
                status={setup.editHydration.status}
                onRetry={setup.editHydration.retry}
              />
            )}
            <form
              onSubmit={guardedHandleSubmit}
              className={`flex min-h-0 min-w-0 flex-1 flex-col ${recoveryActive && compactPhone ? "overflow-x-hidden overflow-y-auto overscroll-contain" : "overflow-hidden"} ${compactPhone ? "gap-2" : "gap-4"}`}
            >
              <DialogFormBody
                formBodyRef={formBodyRef}
                {...buildDialogFormBodyProps(setup, props)}
                mobileWritingSpace={isMobile && setup.isCreateMode}
                mobileOptionsOpen={mobileOptionsOpen}
                onMobileOptionsOpenChange={setMobileOptionsOpen}
                showShortViewportContent={compactPhone}
                shortViewportContent={
                  <TaskCreateDialogShortViewportContent
                    footerProps={footerProps}
                    submitError={setup.submitError}
                  />
                }
                onComposerSubmit={handleComposerSubmit}
              />
              <TaskCreateDialogSubmitErrorInForm
                error={setup.submitError}
                compactPhone={compactPhone}
              />
              <TaskCreateDialogFooterSlot
                setup={setup}
                props={props}
                recoveryActive={recoveryActive}
                pendingAttachmentReason={pendingAttachmentReason}
                compactPhone={compactPhone}
                isMobileViewport={isMobile}
              />
            </form>
            <TaskCreateDialogPendingDiscardModal pending={setup.submitHandlers.pendingDiscard} />
          </TaskCreateDialogTaskCreatedContext.Provider>
        </TaskCreateDialogPopoverContainerProvider>
      </DialogContent>
    </Dialog>
  );
}
