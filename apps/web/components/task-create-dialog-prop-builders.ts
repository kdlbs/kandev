/**
 * Pure prop-assembly helpers for the task-create dialog. Extracted from
 * task-create-dialog.tsx so the orchestrator stays under the per-file line
 * cap — these are non-React, no-JSX projections from the setup hook's
 * result + dialog props, so they belong outside the component module.
 */
// Both names are used only in type positions (interface + `typeof` in
// ReturnType<>), so the `import type` form makes the otherwise-circular
// dependency with task-create-dialog.tsx explicitly type-only — bundlers
// and analysis tools won't treat it as a real runtime cycle.
import type { TaskCreateDialogProps } from "@/components/task-create-dialog";
import type { useTaskCreateDialogSetup } from "@/components/task-create-dialog-setup";
import type {
  TaskRemoteRepoRow,
  DialogFormBodyProps,
  DialogFormState,
  TaskCreateWorkflowStepsResult,
} from "@/components/task-create-dialog-types";
import {
  resolveTaskCreateLaunchPreview,
  type TaskCreateLaunchPreview,
} from "@/components/task-create-dialog-launch-preview";
import {
  computeRunnerEditable,
  computeRunnerIneligibleReason,
} from "@/components/task-create-dialog-helpers";
import { extractRepoName } from "@/lib/utils";
import { isPickerRemoteProviderUnavailable } from "@/components/task-create-dialog-remote-provider-readiness";
import {
  REASON_BRANCH,
  REASON_LOADING_BRANCHES,
  REASON_EMPTY_BRANCHES,
  REASON_BRANCH_ERROR,
  REASON_LOADING_PROVIDER,
  REASON_PROVIDER,
  type BranchBlockedReason,
  type TaskCreateDialogFooterProps,
} from "./task-create-dialog-footer-state";

export function computeHasAllBranches(fs: DialogFormState): boolean {
  return computeBranchBlockedReason(fs) === null;
}

function isScratchWorkspace(fs: DialogFormState): boolean {
  return fs.noRepository || fs.repositorySelections?.length === 0;
}

export function computeBranchBlockedReason(fs: DialogFormState): BranchBlockedReason | null {
  return branchGuidance(fs).branchBlockedReason;
}

type BranchGuidance = Pick<TaskCreateDialogFooterProps, "branchBlockedReason" | "blockedRemote">;

function branchGuidance(fs: DialogFormState): BranchGuidance {
  if (isScratchWorkspace(fs)) return { branchBlockedReason: null };
  if (fs.repositorySelections) {
    const selected = fs.repositorySelections.filter(hasSelectedSourceValue);
    const provider = blockedProvider(selected, fs.remoteProviderReadiness);
    if (provider) return { branchBlockedReason: provider };
    const missing = selected.find((row) => !hasSelectedSourceBranch(row));
    if (missing?.kind === "remote") return remoteBranchGuidance(fs, missing);
    return { branchBlockedReason: missing || !selected.length ? REASON_BRANCH : null };
  }
  if (fs.useRemote) {
    const rows = fs.remoteRepos.filter((r) => r.url.trim() !== "");
    const missing = rows.find((row) => !row.branch);
    if (missing) return remoteBranchGuidance(fs, missing);
    return { branchBlockedReason: rows.length ? null : REASON_BRANCH };
  }
  const ready =
    fs.repositories.length > 0 && fs.repositories.every((r) => r.baseBranch || r.branch);
  return { branchBlockedReason: ready ? null : REASON_BRANCH };
}

function remoteBranchGuidance(fs: DialogFormState, row: TaskRemoteRepoRow): BranchGuidance {
  const { url, key } = row;
  const cache = fs.branchesByUrl;
  if (!cache.settled(url) || fs.prInfoByUrl.loading(url)) {
    return { branchBlockedReason: REASON_LOADING_BRANCHES };
  }
  const failed = cache.error(url) || fs.prInfoByUrl.error(url);
  if (!failed && cache.branches(url).length) return { branchBlockedReason: REASON_BRANCH };
  const name = row.fullName || extractRepoName(url.split(/[?#]/)[0]);
  return {
    branchBlockedReason: failed ? REASON_BRANCH_ERROR : REASON_EMPTY_BRANCHES,
    blockedRemote: { key, name },
  };
}

function blockedProvider(
  selected: NonNullable<DialogFormState["repositorySelections"]>,
  readiness: DialogFormState["remoteProviderReadiness"],
): BranchBlockedReason | null {
  for (const row of selected) {
    if (
      row.kind === "remote" &&
      row.provider &&
      isPickerRemoteProviderUnavailable(row, readiness)
    ) {
      return readiness?.[row.provider] === "loading" ? REASON_LOADING_PROVIDER : REASON_PROVIDER;
    }
  }
  return null;
}

function hasSelectedSourceValue(
  selection: NonNullable<DialogFormState["repositorySelections"]>[number],
): boolean {
  if (selection.kind === "remote") return selection.url.trim() !== "";
  if (selection.kind === "folder") return Boolean(selection.localPath.trim());
  return Boolean(selection.repositoryId || selection.localPath);
}

function hasSelectedSourceBranch(
  selection: NonNullable<DialogFormState["repositorySelections"]>[number],
): boolean {
  if (selection.kind === "folder") return true;
  if (selection.kind === "local") return Boolean(selection.branch || selection.baseBranch);
  return Boolean(selection.branch);
}

export function localRepositoryCreationEnabled(isCreateMode: boolean, repoLocked: boolean) {
  return isCreateMode && !repoLocked;
}

export function resolveDialogLaunchPreview(
  isCreateMode: boolean,
  effectiveWorkflowId: string | null,
  selectedWorkflowSteps: TaskCreateWorkflowStepsResult,
  hasDescription: boolean,
): TaskCreateLaunchPreview | null {
  if (!isCreateMode) return null;
  const steps = selectedWorkflowSteps.status === "success" ? selectedWorkflowSteps.steps : null;
  return resolveTaskCreateLaunchPreview({
    effectiveWorkflowId,
    fetchedSteps: steps,
    launchIntent: hasDescription ? "start-agent" : "plan-mode",
  });
}

// eslint-disable-next-line max-lines-per-function -- one projection keeps the form contract assembled in one place.
export function buildDialogFormBodyProps(
  setup: ReturnType<typeof useTaskCreateDialogSetup>,
  props: TaskCreateDialogProps,
): DialogFormBodyProps {
  const { fs, computed, handlers } = setup;
  const repoLocked = !!props.lockedFields?.repository;
  const effectiveWorkflowId = computed.effectiveWorkflowId ?? null;
  const workflowAgentOverrideState = setup.workflowAgentOverrideValidation;
  return {
    isSessionMode: setup.isSessionMode,
    isCreateMode: setup.isCreateMode,
    isEditMode: setup.isEditMode,
    autoTitle: setup.autoTitle,
    isTaskStarted: setup.isTaskStarted,
    editCanonicalReady: setup.isEditMode ? setup.editCanonicalReady : undefined,
    onTaskNameChange: handlers.handleTaskNameChange,
    onRowRepositoryChange: handlers.handleRowRepositoryChange,
    onRowBranchChange: handlers.handleRowBranchChange,
    onRowPolicyChange: handlers.handleRowPolicyChange,
    repositoryLocked: repoLocked,
    branchLocked: !!props.lockedFields?.branch,
    initialDescription: fs.currentDefaults.description,
    workspaceId: props.workspaceId,
    taskId: props.taskId,
    parentTaskId: props.parentTaskId,
    defaultStepId: props.defaultStepId,
    onJiraImport: setup.handleJiraImport,
    onLinearImport: setup.handleLinearImport,
    agentProfileOptions: computed.agentProfileOptions,
    executorProfileOptions: computed.executorProfileOptions,
    agentProfiles: setup.agentProfiles,
    agentProfilesLoading: computed.agentProfilesLoading,
    executorsLoading: computed.executorsLoading,
    isCreatingSession: fs.isCreatingSession,
    isCreatingTask: fs.isCreatingTask,
    workflows: setup.workflows,
    snapshots: setup.snapshots,
    effectiveWorkflowId,
    launchPreview: resolveDialogLaunchPreview(
      setup.isCreateMode,
      effectiveWorkflowId,
      setup.selectedWorkflowSteps,
      fs.hasDescription,
    ),
    fs,
    editDependencies: setup.editDependencies,
    handleKeyDown: setup.handleKeyDown,
    onAgentProfileChange: handlers.handleAgentProfileChange,
    onExecutorProfileChange: handlers.handleExecutorProfileChange,
    onWorkflowChange: handlers.handleWorkflowChange,
    onToggleRemote: repoLocked ? undefined : handlers.handleToggleRemote,
    onToggleFreshBranch: handlers.handleToggleFreshBranch,
    onToggleNoRepository: repoLocked ? undefined : handlers.handleToggleNoRepository,
    onWorkspacePathChange: handlers.handleWorkspacePathChange,
    onFolderSelectionAdded: handlers.onFolderSelectionAdded,
    onRepositorySelectionAdded: handlers.onRepositorySelectionAdded,
    onAllWorkspaceSourcesRemoved: handlers.onAllWorkspaceSourcesRemoved,
    onRepositorySelectionRemoved: handlers.onRepositorySelectionRemoved,
    localRepositoryCreation: localRepositoryCreationEnabled(setup.isCreateMode, repoLocked)
      ? {
          executorSelection: handlers.directLocalExecutorSelection,
          onCreated: handlers.handleLocalRepositoryCreated,
        }
      : undefined,
    enhance: setup.enhance,
    workflowAgentLocked: computed.workflowAgentLocked,
    repositories: setup.repositories,
    onRefreshRepositories: setup.refreshRepositories,
    repositoriesRefreshing: setup.repositoriesLoading,
    lastUsedBranch: setup.taskCreateLastUsed.branch,
    userSettingsLoaded: setup.userSettingsLoaded,
    freshBranchAvailable: setup.freshBranchAvailable,
    // Applying a set writes into the same ordered draft as the repository picker.
    repositorySets: repoLocked ? undefined : setup.repositorySets,
    isLocalExecutor: computed.isLocalExecutor,
    executorSourcePolicy: computed.executorSourcePolicy,
    executorSourceNotice: computed.executorSourceNotice,
    remoteOriginStates: computed.remoteOriginStates,
    refreshRemoteOrigins: computed.refreshRemoteOrigins,
    agentCompatState: computed.agentCompatState,
    selectedAgentProfileName: computed.selectedAgentProfileName,
    effectiveWorkflowName: resolveWorkflowName(setup.workflows, computed.effectiveWorkflowId),
    executorProfileName: computed.selectedExecutorProfileName,
    extraFormSlot: props.extraFormSlot,
    aboveDescriptionSlot: props.aboveDescriptionSlot,
    bottomSlot: props.bottomSlot,
    descriptionPlaceholder: props.descriptionPlaceholder,
    workflowLocked: props.lockedFields?.workflow,
    workflowAgentOverrideRows: workflowAgentOverrideState.rows,
    workflowAgentOverrideOptions: workflowAgentOverrideState.options,
    workflowAgentOverridesLoading: workflowAgentOverrideState.loading,
    workflowAgentOverridesInvalid: workflowAgentOverrideState.invalid,
    workflowAgentOverridesError: workflowAgentOverrideState.error,
    onWorkflowAgentOverrideChange: (sourceProfileId, replacementProfileId) => {
      const next = { ...fs.workflowAgentOverrides };
      if (replacementProfileId) next[sourceProfileId] = replacementProfileId;
      else delete next[sourceProfileId];
      fs.setWorkflowAgentOverrides(next);
    },
    onResetWorkflowAgentOverrides: () => fs.setWorkflowAgentOverrides({}),
    onRetryWorkflowAgentOverrides: setup.selectedWorkflowSteps.retry,
    runnerEditable: computeRunnerEditable(setup.isEditMode, props.editingTask),
    runnerIneligibleReason: computeRunnerIneligibleReason(props.editingTask),
    mcpDefinitions: setup.mcpDefinitions,
    mcpDefinitionsLoading: setup.mcpDefinitionsLoading,
    mcpInheritedSelections: setup.mcpInheritedSelections,
    mcpSelectionRecovery: setup.mcpSelectionRecovery,
    initialWorkspaceLayoutMode: setup.initialWorkspaceLayoutMode,
  };
}

/** Name of the effective workflow, for copy that has to name it. */
export function resolveWorkflowName(
  workflows: ReadonlyArray<{ id: string; name: string }>,
  effectiveWorkflowId: string | null | undefined,
): string | null {
  if (!effectiveWorkflowId) return null;
  return workflows.find((workflow) => workflow.id === effectiveWorkflowId)?.name ?? null;
}

export function buildDialogFooterProps(
  setup: ReturnType<typeof useTaskCreateDialogSetup>,
  props: TaskCreateDialogProps,
  pendingAttachmentUploadReason?: string | null,
) {
  const { fs, computed, submitHandlers } = setup;
  const workflowAgentOverridesBlockedReason = setup.workflowAgentOverrideValidation.blockedReason;
  return {
    isSessionMode: setup.isSessionMode,
    isCreateMode: setup.isCreateMode,
    isEditMode: setup.isEditMode,
    autoTitle: setup.autoTitle,
    isTaskStarted: setup.isTaskStarted,
    isCreatingSession: fs.isCreatingSession,
    isCreatingTask: fs.isCreatingTask,
    hasTitle: fs.hasTitle,
    hasDescription: fs.hasDescription,
    hasRepositorySelection: computed.hasRepositorySelection,
    ...branchGuidance(fs),
    agentProfileId: computed.effectiveAgentProfileId,
    workspaceId: props.workspaceId,
    effectiveWorkflowId: computed.effectiveWorkflowId ?? null,
    executorHint: computed.executorHint,
    isScratchWorkspace: isScratchWorkspace(fs),
    executorSourceNotice: computed.executorSourceNotice,
    noCompatibleAgent: computed.noCompatibleAgent,
    agentCompatState: computed.agentCompatState,
    selectedAgentProfileName: computed.selectedAgentProfileName,
    executorProfileName: computed.selectedExecutorProfileName,
    onCancel: submitHandlers.handleCancel,
    onUpdateWithoutAgent: submitHandlers.handleUpdateWithoutAgent,
    onCreateWithoutAgent: submitHandlers.handleCreateWithoutAgent,
    onCreateWithPlanMode: submitHandlers.handleCreateWithPlanMode,
    submitBlockedReason:
      props.submitBlockedReason ??
      pendingAttachmentUploadReason ??
      setup.savedBaseSubmitBlockedReason ??
      workflowAgentOverridesBlockedReason ??
      setup.executorOwnershipBlockedReason ??
      (computed.executorSourcePolicy?.incompatible ? computed.sourcePolicyReason : null),
    editDependenciesReady: setup.isEditMode ? setup.editDependencies.ready : undefined,
    editCanonicalReady: setup.isEditMode ? setup.editCanonicalReady : undefined,
  };
}
