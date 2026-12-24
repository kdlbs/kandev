/* eslint-disable max-lines -- the setup hook owns one dialog lifecycle boundary. */
"use client";

/* eslint-disable max-lines, max-lines-per-function -- the setup module owns the task dialog's complete hook and submit wiring. */

import { executorProfileAvailable } from "@/lib/auth/executor-ownership";
import {
  FormEvent,
  useCallback,
  useEffect,
  useLayoutEffect,
  useMemo,
  useRef,
  useState,
} from "react";
import type { JiraTicket } from "@/lib/types/jira";
import type { LinearIssue } from "@/lib/types/linear";
import type { InitialWorkspaceLayout, Repository } from "@/lib/types/http";
import type { RepositoryBranchesState } from "@/lib/state/slices/workspace/types";
import { branchOptionValue } from "@/components/branch-picker-options";
import { SHORTCUTS } from "@/lib/keyboard/constants";
import { useIsUtilityConfigured } from "@/hooks/use-is-utility-configured";
import { useKeyboardShortcutHandler } from "@/hooks/use-keyboard-shortcut";
import { useUtilityAgentGenerator } from "@/hooks/use-utility-agent-generator";
import { usePromptResultDelivery } from "@/hooks/use-prompt-result-delivery";
import type { TaskSubmitError } from "@/components/task-create-dialog-types";
import { useTaskSubmitHandlers } from "@/components/task-create-dialog-submit";
import {
  isRecoverySubmitBlocked,
  useTaskCreationRecovery,
} from "@/components/task-create-dialog-recovery";
import { resolveTaskCreationDraftId } from "@/lib/task-creation-receipt";
import { scheduleFrontendErrorReport } from "@/lib/api/domains/frontend-error-log-api";
import { useToast } from "@/components/toast-provider";
import { useAppStore, useAppStoreApi } from "@/components/state-provider";
import { useFeature } from "@/hooks/domains/features/use-feature";
import {
  readinessBlockedReason,
  useTaskCreateAgentReadiness,
} from "@/components/task-create-dialog-agent-readiness";
import {
  useDialogFormState,
  useTaskCreateDialogEffects,
  useDialogHandlers,
  useLockedFieldSync,
  useSessionRepoName,
  useTaskCreateDialogData,
  computeIsTaskStarted,
  type DialogFormState,
} from "@/components/task-create-dialog-state";
import type { TaskCreateDialogProps } from "@/components/task-create-dialog";
import { useResolvedTaskCreateWorkflowContext } from "@/components/task-create-dialog-workflow-context";
import { truncateRemoteTaskTitle } from "@/lib/task-title";
import { t } from "@/lib/i18n";
import { listRepositoryBranchPolicies } from "@/lib/api";
import { useTaskCreateDialogMCPSetup } from "@/components/task-create-dialog-mcp";
import { useMCPSelectionEditor } from "@/hooks/domains/workspace/use-mcp-selection-editor";
import { useTaskEditDialogDependencies } from "@/hooks/domains/task/use-task-edit-dialog-dependencies";
import { useEditTaskFullHydration } from "@/hooks/domains/task/use-edit-task-full-hydration";
import {
  buildWorkflowAgentOverrideValidation,
  type WorkflowAgentOverrideValidation,
} from "@/components/task-create-dialog-workflow-agent-override-validation";
import { resolveRepositorySelections } from "@/components/task-create-dialog-repositories-state";
import { hasLastUsedWorkspaceSnapshot } from "@/components/task-create-dialog-workspace-defaults";
import { useRepositorySetsForTaskCreateDialog } from "@/components/task-create-dialog-repository-sets-setup";
import { computeSelectedRepoCount } from "@/components/task-create-dialog-computed";
import {
  resolveInitialWorkspaceLayout,
  resolveInitialWorkspaceLayoutMode,
  resolveSelectedExecutorType,
} from "@/components/task-create-dialog-helpers";

// Catalog key: module scope, so it is resolved at the call site.
const PROMPT_INSERTED_MESSAGE_KEY = "task:enhancedPromptInserted";

function useEnhanceForDialog(
  fs: DialogFormState,
  taskId: string | null | undefined,
  open: boolean,
) {
  const isConfigured = useIsUtilityConfigured();
  const { toast } = useToast();
  const { enhancePrompt, isEnhancingPrompt } = useUtilityAgentGenerator({
    sessionId: null,
    taskTitle: fs.taskName,
  });
  const applyDescription = useCallback(
    (value: string) => {
      const input = fs.descriptionInputRef.current;
      if (!input) return false;
      input.setValue(value);
      const applied = input.getValue() === value;
      if (applied) fs.setHasDescription(value.trim().length > 0);
      return applied;
    },
    [fs],
  );
  const promptDelivery = usePromptResultDelivery({
    scopeKey: `task-create:${open}:${fs.openCycle}:${taskId ?? ""}`,
    getCurrent: () => fs.descriptionInputRef.current?.getValue() ?? null,
    apply: applyDescription,
  });
  const onEnhance = useCallback(() => {
    const current = fs.descriptionInputRef.current?.getValue() ?? "";
    if (!current.trim()) return;
    const generation = promptDelivery.captureScope();
    void enhancePrompt(current, (result) => {
      const inserted = promptDelivery.deliver(current, result, generation);
      if (inserted) toast({ description: t(PROMPT_INSERTED_MESSAGE_KEY), variant: "success" });
      return inserted;
    });
  }, [enhancePrompt, fs.descriptionInputRef, promptDelivery, toast]);
  return {
    onEnhance,
    isLoading: isEnhancingPrompt,
    isConfigured,
    pendingResult: promptDelivery.pendingResult,
    onApplyPending: promptDelivery.applyPending,
    onCopyPending: promptDelivery.copyPending,
  };
}

function useJiraImportHandler(fs: DialogFormState, handleTaskNameChange: (value: string) => void) {
  return useCallback(
    (ticket: JiraTicket) => {
      handleTaskNameChange(truncateRemoteTaskTitle(`[${ticket.key}] ${ticket.summary}`));
      const description = ticket.description?.trim()
        ? `${ticket.description}\n\n---\nJira: ${ticket.url}`
        : `Jira: ${ticket.url}`;
      fs.descriptionInputRef.current?.setValue(description);
      fs.setHasDescription(true);
    },
    [fs, handleTaskNameChange],
  );
}

function useLinearImportHandler(
  fs: DialogFormState,
  handleTaskNameChange: (value: string) => void,
) {
  return useCallback(
    (issue: LinearIssue) => {
      handleTaskNameChange(truncateRemoteTaskTitle(`[${issue.identifier}] ${issue.title}`));
      const description = issue.description?.trim()
        ? `${issue.description}\n\n---\nLinear: ${issue.url}`
        : `Linear: ${issue.url}`;
      fs.descriptionInputRef.current?.setValue(description);
      fs.setHasDescription(true);
    },
    [fs, handleTaskNameChange],
  );
}

function useEditDialogDependencies(props: TaskCreateDialogProps, isEditMode: boolean) {
  return useTaskEditDialogDependencies({
    open: props.open && isEditMode,
    workspaceId: props.workspaceId,
    taskId: props.taskId ?? props.editingTask?.id ?? null,
  });
}

type SubmitWiringArgs = {
  props: TaskCreateDialogProps;
  fs: ReturnType<typeof useDialogFormState>;
  computed: ReturnType<typeof useTaskCreateDialogData>["computed"];
  workspaceRepositories: ReturnType<typeof useTaskCreateDialogData>["repositories"];
  repositoryLocalPath: string;
  isSessionMode: boolean;
  isEditMode: boolean;
  isCreateMode: boolean;
  autoTitle: boolean;
  editDependencies: ReturnType<typeof useTaskEditDialogDependencies>;
  editCanonicalReady: boolean;
  canonicalInitialDescription: string;
  refreshBranchPolicies: () => Promise<void>;
  preserveQueuedLastUsedOnClose: () => void;
  workflowAgentOverridesBlockedReason?: string;
  mcpSelectionEditor: ReturnType<typeof useMCPSelectionEditor>;
  initialWorkspaceLayout: InitialWorkspaceLayout | undefined;
};

function useRecoveryForSubmit(props: TaskCreateDialogProps, isCreateMode: boolean) {
  const userId = useAppStore((state) => state.auth?.user?.id ?? null);
  return useTaskCreationRecovery({
    enabled: isCreateMode && !props.createTask,
    open: props.open,
    userId,
    workspaceId: props.workspaceId,
    draftId: resolveTaskCreationDraftId(props.parentTaskId),
  });
}

function repositorySubmitWiring(fs: DialogFormState, workspaceRepositories: Repository[]) {
  return {
    repositories: fs.repositories,
    repositorySelections: fs.repositorySelections,
    repositoriesDirty: fs.repositoriesDirty,
    remoteProviderReadiness: fs.remoteProviderReadiness,
    discoveredRepositories: fs.discoveredRepositories,
    workspaceRepositories,
    useRemote: fs.useRemote,
    remoteRepos: fs.remoteRepos,
    prInfoByUrl: fs.prInfoByUrl,
  };
}

function useSubmitFeedback(open: boolean, workspaceId: string | null, taskId: string | null) {
  const owner = useMemo(() => ({ open, workspaceId, taskId }), [open, workspaceId, taskId]);
  const { toast } = useToast();
  const activeOwner = useRef<typeof owner | null>(null);
  useLayoutEffect(() => {
    activeOwner.current = owner;
    return () => {
      activeOwner.current = null;
    };
  }, [owner]);
  const [feedback, setFeedback] = useState<{ owner: typeof owner; error: TaskSubmitError } | null>(
    null,
  );
  const onSubmitError = useCallback(
    (error: TaskSubmitError | null) => {
      if (activeOwner.current !== owner || !owner.open) {
        if (error) toast({ ...error, variant: "error" });
        return;
      }
      if (error) scheduleFrontendErrorReport({ source: "toast-provider", ...error });
      setFeedback(error ? { owner, error } : null);
    },
    [owner, toast],
  );
  return { submitError: feedback?.owner === owner ? feedback.error : null, onSubmitError };
}

function useSubmitHandlersWiring({
  props,
  fs,
  computed,
  workspaceRepositories,
  repositoryLocalPath,
  isSessionMode,
  isEditMode,
  isCreateMode,
  autoTitle,
  editDependencies,
  editCanonicalReady,
  canonicalInitialDescription,
  refreshBranchPolicies,
  preserveQueuedLastUsedOnClose,
  workflowAgentOverridesBlockedReason,
  mcpSelectionEditor,
  initialWorkspaceLayout,
}: SubmitWiringArgs) {
  const {
    workspaceId,
    workflowId,
    editingTask,
    onSuccess,
    onCreateSession,
    onOpenChange,
    createTask,
  } = props;
  const { parentTaskId } = props;
  const taskId = props.taskId ?? editingTask?.id ?? null;
  const recovery = useRecoveryForSubmit(props, isCreateMode);
  const { submitError, onSubmitError } = useSubmitFeedback(props.open, workspaceId, taskId);
  const submitHandlers = useTaskSubmitHandlers({
    onSubmitError,
    isSessionMode,
    isEditMode,
    autoTitle,
    autopilot: fs.autopilot,
    isPassthroughProfile: computed.isPassthroughProfile,
    taskName: fs.taskName,
    workspaceId,
    workflowId,
    effectiveWorkflowId: computed.effectiveWorkflowId,
    ...repositorySubmitWiring(fs, workspaceRepositories),
    agentProfileId: computed.effectiveAgentProfileId,
    executorId: fs.executorId,
    executorProfileId: fs.executorProfileId,
    seededExecutorProfileId: fs.seededExecutorProfileId,
    editingTask,
    onSuccess,
    onCreateSession,
    onOpenChange,
    createTask,
    refreshBranchPolicies,
    preserveTaskCreateLastUsedOnClose: preserveQueuedLastUsedOnClose,
    taskId,
    parentTaskId: parentTaskId ?? fs.selectedParentTaskId,
    descriptionInputRef: fs.descriptionInputRef,
    setIsCreatingSession: fs.setIsCreatingSession,
    setIsCreatingTask: fs.setIsCreatingTask,
    setHasTitle: fs.setHasTitle,
    setHasDescription: fs.setHasDescription,
    setTaskName: fs.setTaskName,
    setRepositories: fs.setRepositories,
    setRemoteRepos: fs.setRemoteRepos,
    resetRepositorySelections: fs.resetRepositorySelections,
    setAgentProfileId: fs.setAgentProfileId,
    setExecutorId: fs.setExecutorId,
    setMcpServerIds: fs.setMcpServerIds,
    setMcpServerIdsDirty: fs.setMcpServerIdsDirty,
    setSelectedWorkflowId: fs.setSelectedWorkflowId,
    setFetchedSteps: fs.setFetchedSteps,
    setInitialWorkspaceLayout: fs.setInitialWorkspaceLayout ?? (() => undefined),
    clearDraft: fs.clearDraft,
    preserveRepositoryDraft: fs.preserveRepositoryDraft,
    freshBranchEnabled: fs.freshBranchEnabled,
    isLocalExecutor: computed.isLocalExecutor,
    remoteOriginMode: computed.executorSourcePolicy.capabilities.requiresCloneableLocalRepository,
    sourcePolicyInvalid: computed.executorSourcePolicy?.incompatible ?? false,
    repositoryLocalPath,
    noRepository: fs.noRepository,
    workspacePath: fs.workspacePath,
    priority: fs.priority,
    workflowAgentOverrides: fs.workflowAgentOverrides,
    workflowAgentOverridesBlockedReason,
    initialWorkspaceLayout,
    blockedBy: fs.blockedBy,
    relatedTaskIds: fs.relatedTaskIds,
    editDependencies,
    editCanonicalReady,
    canonicalInitialDescription,
    mcpServerIds: fs.mcpServerIds,
    builtinMCPPreferences: fs.builtinMCPPreferences,
    mcpServerIdsDirty: fs.mcpServerIdsDirty,
    saveTaskMCPSelections:
      !isSessionMode && taskId && workspaceId
        ? (definitionIds: string[]) => mcpSelectionEditor.save(definitionIds)
        : undefined,
    recovery,
  });
  return { submitHandlers, submitError, recovery };
}

function resolveSingleRowLocalPath(fs: DialogFormState, repositories: Repository[]): string {
  const selections = resolveRepositorySelections(fs);
  if (selections.length !== 1 || selections[0]?.kind !== "local") return "";
  const row = selections[0];
  if (row.localPath) return row.localPath;
  if (row.repositoryId)
    return repositories.find((r) => r.id === row.repositoryId)?.local_path ?? "";
  return "";
}

function resolveDialogMode(
  mode: TaskCreateDialogProps["mode"],
  editingTask: TaskCreateDialogProps["editingTask"],
) {
  const isSessionMode = mode === "session";
  const isEditMode = mode === "edit";
  return {
    isSessionMode,
    isEditMode,
    isTaskStarted: computeIsTaskStarted(isEditMode, editingTask),
  };
}

function resolveDialogInitialValues(
  initialValues: TaskCreateDialogProps["initialValues"],
  editingTask: TaskCreateDialogProps["editingTask"],
  isEditMode: boolean,
): TaskCreateDialogProps["initialValues"] {
  if (!isEditMode || editingTask?.priority === undefined) return initialValues;
  return {
    ...initialValues,
    title: initialValues?.title ?? editingTask.title,
    description: initialValues?.description ?? editingTask.description,
    priority: initialValues?.priority ?? editingTask.priority,
  };
}

function canUseFreshBranch(fs: DialogFormState, isLocalExecutor: boolean): boolean {
  const selections = resolveRepositorySelections(fs);
  return isLocalExecutor && selections.length === 1 && selections[0]?.kind === "local";
}

export function hasUnavailableSavedBase(
  rows: DialogFormState["repositories"],
  repositoryBranches: RepositoryBranchesState,
): boolean {
  return rows.some((row) => {
    if (!row.repositoryId || !row.baseBranch) return false;
    if (!repositoryBranches.loadedByRepositoryId[row.repositoryId]) return false;
    const branches = repositoryBranches.itemsByRepositoryId[row.repositoryId] ?? [];
    return !branches.some((branch) => branchOptionValue(branch) === row.baseBranch);
  });
}

function hasPendingSavedBaseValidation(
  rows: DialogFormState["repositories"],
  repositoryBranches: RepositoryBranchesState,
): boolean {
  return rows.some(
    (row) =>
      Boolean(row.repositoryId && row.baseBranch) &&
      !repositoryBranches.loadedByRepositoryId[row.repositoryId as string],
  );
}

function savedBaseSubmitBlockedReason(
  hasPendingValidation: boolean,
  hasUnavailableBase: boolean,
): string | null {
  if (hasPendingValidation) return t("task:loadingBranches2");
  if (hasUnavailableBase) return t("task:repositorySetBaseUnavailable");
  return null;
}

function savedBaseSubmitBlockedReasonForRows(
  rows: DialogFormState["repositories"],
  repositoryBranches: RepositoryBranchesState,
): string | null {
  return savedBaseSubmitBlockedReason(
    hasPendingSavedBaseValidation(rows, repositoryBranches),
    hasUnavailableSavedBase(rows, repositoryBranches),
  );
}

function useRefreshBranchPolicies(fs: DialogFormState) {
  const storeApi = useAppStoreApi();
  const setRepositoryBranchPolicies = useAppStore((state) => state.setRepositoryBranchPolicies);
  const setRepositoryBranchPoliciesLoading = useAppStore(
    (state) => state.setRepositoryBranchPoliciesLoading,
  );
  return useCallback(async () => {
    const repositoryIds = [
      ...new Set(
        fs.repositories
          .map((row) => row.repositoryId)
          .filter((repositoryId): repositoryId is string => Boolean(repositoryId)),
      ),
    ];
    await Promise.all(
      repositoryIds.map(async (repositoryId) => {
        const requestRevision =
          storeApi.getState().repositoryBranchPolicies.revisionByRepositoryId[repositoryId] ?? 0;
        setRepositoryBranchPoliciesLoading(repositoryId, true);
        try {
          const response = await listRepositoryBranchPolicies(repositoryId, { cache: "no-store" });
          setRepositoryBranchPolicies(
            repositoryId,
            response.repository_branch_policies,
            requestRevision,
          );
        } catch {
          // Keep the original task error visible when recovery cannot refresh.
        } finally {
          setRepositoryBranchPoliciesLoading(repositoryId, false);
        }
      }),
    );
  }, [fs.repositories, setRepositoryBranchPolicies, setRepositoryBranchPoliciesLoading, storeApi]);
}

function useDialogSetupData(
  props: TaskCreateDialogProps,
  fs: ReturnType<typeof useDialogFormState>,
) {
  const { open, workspaceId, workflowId, defaultStepId, initialValues } = props;
  const { toast } = useToast();
  const upsertWorkspaceRepository = useAppStore((state) => state.upsertRepository);
  const repositoryBranches = useAppStore((state) => state.repositoryBranches);
  const data = useTaskCreateDialogData({
    open,
    enabled: (props.mode ?? "create") === "create",
    workspaceId,
    workflowId,
    defaultStepId,
    fs,
    lockedWorkflow: props.lockedFields?.workflow === true,
    agentProfileRecentUseContext:
      props.mode === "session" || props.mode === "edit" ? "task_session" : "task_create",
  });
  const {
    workflows,
    agentProfiles,
    executors,
    repositories,
    repositoriesLoading,
    repositoriesLoaded,
    taskCreateLastUsed,
    userSettingsLoaded,
    computed,
  } = data;
  useTaskCreateDialogEffects(fs, {
    open,
    workspaceId,
    effectiveWorkflowId: computed.effectiveWorkflowId,
    repositories,
    repositoriesLoading,
    repositoriesLoaded,
    agentProfiles,
    compatibleAgentProfiles: computed.compatibleAgentProfiles,
    authLoaded: computed.authLoaded,
    executors,
    workspaceDefaults: computed.workspaceDefaults,
    toast,
    workflows,
    isLocalExecutor: computed.isLocalExecutor,
    lastUsedRepositoryId: taskCreateLastUsed.repositoryId,
    workspaceSourcesByWorkspace: taskCreateLastUsed.workspaceSourcesByWorkspace,
    hasWorkspaceSourcesSnapshot:
      userSettingsLoaded &&
      hasLastUsedWorkspaceSnapshot(
        taskCreateLastUsed.workspaceSourcesByWorkspace ?? {},
        workspaceId,
      ),
    restoreWorkspaceContents: props.mode !== "edit" && props.mode !== "session",
    initialValues,
    userSettingsLoaded,
    lastUsedAgentProfileId: taskCreateLastUsed.agentProfileId,
    lastUsedExecutorProfileId: taskCreateLastUsed.executorProfileId,
    lastUsedBranch: taskCreateLastUsed.branch,
    preserveBranch: initialValues?.checkoutBranch || initialValues?.branch,
    editingTaskExecutorProfileId: props.editingTask?.primaryExecutorProfileId,
    selectedWorkflowSteps: data.selectedWorkflowSteps,
  });
  useLockedFieldSync(open, workflowId, initialValues, fs, props.lockedFields?.workflow === true);
  const handlers = useDialogHandlers(fs, repositories, {
    workspaceId,
    executors,
    upsertWorkspaceRepository,
  });
  const savedBaseSubmitBlockedReasonValue = savedBaseSubmitBlockedReasonForRows(
    fs.repositories,
    repositoryBranches,
  );
  const executorOwnershipBlockedReason =
    fs.executorProfileId && !executorProfileAvailable(fs.executorProfileId, data.executors)
      ? t("executors:ownershipUnavailable")
      : undefined;
  const refreshBranchPolicies = useRefreshBranchPolicies(fs);
  return {
    ...data,
    handlers,
    refreshBranchPolicies,
    repositoryLocalPath: resolveSingleRowLocalPath(fs, repositories),
    savedBaseSubmitBlockedReason: savedBaseSubmitBlockedReasonValue,
    executorOwnershipBlockedReason,
  };
}

function resolveWorkflowAgentOverrideValidation(
  mode: TaskCreateDialogProps["mode"],
  fs: ReturnType<typeof useDialogFormState>,
  data: ReturnType<typeof useDialogSetupData>,
): WorkflowAgentOverrideValidation {
  return buildWorkflowAgentOverrideValidation({
    selectedWorkflowSteps: data.selectedWorkflowSteps,
    profiles: data.agentProfiles,
    replacementOptions: data.computed.agentProfileOptions,
    overrides: fs.workflowAgentOverrides,
    isCreateMode: mode === "create",
  });
}

function useMCPSetupForDialog(
  props: TaskCreateDialogProps,
  fs: DialogFormState,
  isSessionMode: boolean,
  effectiveAgentProfileId: string,
) {
  return useTaskCreateDialogMCPSetup({
    open: props.open,
    workspaceId: props.workspaceId,
    openCycle: fs.openCycle,
    isSessionMode,
    taskId: props.taskId ?? props.editingTask?.id ?? null,
    effectiveAgentProfileId,
    repositories: fs.repositories,
    mcpServerIdsDirty: fs.mcpServerIdsDirty,
    setMcpServerIds: fs.setMcpServerIds,
    setMcpServerIdsDirty: fs.setMcpServerIdsDirty,
  });
}

function resolveInitialWorkspaceLayoutForDialog(
  fs: DialogFormState,
  data: ReturnType<typeof useTaskCreateDialogData>,
  isCreateMode: boolean,
  isTaskStarted: boolean,
) {
  const mode = resolveInitialWorkspaceLayoutMode({
    isCreateMode,
    isTaskStarted,
    noRepository: fs.noRepository,
    repositoryCount: computeSelectedRepoCount(fs),
    executorType: resolveSelectedExecutorType(data.executors, fs.executorProfileId),
  });
  return {
    mode,
    layout: resolveInitialWorkspaceLayout({
      requested: fs.initialWorkspaceLayout ?? "repository",
      mode,
    }),
  };
}

// eslint-disable-next-line complexity, max-lines-per-function -- the setup hook preserves one ordered wiring boundary for the dialog.
export function useTaskCreateDialogSetup(
  props: TaskCreateDialogProps,
  options: { preserveQueuedLastUsedOnClose?: () => void } = {},
) {
  const resolvedProps = useResolvedTaskCreateWorkflowContext(props);
  const {
    open,
    mode = "create",
    workspaceId,
    workflowId,
    editingTask,
    initialValues,
  } = resolvedProps;
  const { isSessionMode, isEditMode, isTaskStarted } = resolveDialogMode(mode, editingTask);
  const formInitialValues = resolveDialogInitialValues(initialValues, editingTask, isEditMode);
  const agentGeneratedTaskTitles = useAppStore(
    (state) => state.userSettings.agentGeneratedTaskTitles,
  );
  const autoTitle = mode === "create" && agentGeneratedTaskTitles;
  const isCreateMode = mode === "create";
  const fs = useDialogFormState(open, workspaceId, workflowId, formInitialValues, {
    lockedWorkflow: resolvedProps.lockedFields?.workflow === true,
    resumeSources: isCreateMode && !resolvedProps.parentTaskId,
  });
  const editDependencies = useEditDialogDependencies(resolvedProps, isEditMode);
  const hydratedTitleRef = useRef<string | null>(null);
  const hydratedDescriptionRef = useRef<string | null>(null);
  useEffect(() => {
    hydratedTitleRef.current = null;
    hydratedDescriptionRef.current = null;
  }, [editingTask?.id, open, workspaceId]);
  const editHydration = useEditTaskFullHydration({
    open,
    mode,
    taskId: editingTask?.id ?? null,
    projection: editingTask?.projection,
    workspaceId,
    // eslint-disable-next-line complexity -- baseline tracking separates accepted reads from user edits.
    onHydrated: (task) => {
      const titleBaseline = hydratedTitleRef.current ?? editingTask?.title ?? "";
      if (fs.taskName === titleBaseline) {
        fs.setTaskName(task.title);
        fs.setHasTitle(task.title.trim().length > 0);
        hydratedTitleRef.current = task.title;
      }
      const currentDescription = fs.descriptionInputRef.current?.getValue() ?? "";
      const descriptionBaseline = hydratedDescriptionRef.current ?? editingTask?.description ?? "";
      if (currentDescription === descriptionBaseline) {
        const description = task.description ?? "";
        fs.descriptionInputRef.current?.setValue(description);
        fs.setHasDescription(description.trim().length > 0);
        hydratedDescriptionRef.current = description;
      }
      if (!fs.repositoriesDirty && task.repositories && task.repositories.length > 0) {
        fs.setRepositories(
          task.repositories.map((repository, index) => ({
            key: fs.repositories[index]?.key ?? `row-${index}`,
            repositoryId: repository.repository_id,
            branch:
              repository.branch_policy_base_branch ??
              repository.base_branch ??
              repository.checkout_branch ??
              "",
            baseBranch: repository.base_branch,
            branchPolicyId: repository.branch_policy_id,
          })),
        );
      }
    },
  });
  const canonicalInitialDescription =
    editHydration.task?.description ?? editingTask?.description ?? "";
  const sessionRepoName = useSessionRepoName(isSessionMode);
  const data = useDialogSetupData(resolvedProps, fs);
  const {
    repositories,
    userSettingsLoaded,
    computed,
    repositoryLocalPath,
    refreshBranchPolicies,
    savedBaseSubmitBlockedReason,
  } = data;
  const workflowAgentOverrideValidation = resolveWorkflowAgentOverrideValidation(mode, fs, data);
  const workflowAgentOverridesBlockedReason =
    mode === "create" ? workflowAgentOverrideValidation.blockedReason : undefined;
  const environmentSetupEnabled = useFeature("environmentSetup") && isCreateMode;
  const agentReadiness = useTaskCreateAgentReadiness({
    enabled: environmentSetupEnabled,
    executorProfileId: fs.executorProfileId,
    workspaceId,
    workflowId: computed.effectiveWorkflowId,
    agentProfileId: computed.effectiveAgentProfileId,
    overrides: fs.workflowAgentOverrides,
  });
  const readinessBlockedReasonValue = readinessBlockedReason(
    agentReadiness.current,
    computed.selectedExecutorProfileName,
    t,
  );
  const readinessErrorBlockedReason =
    environmentSetupEnabled && agentReadiness.status === "error"
      ? t("task:environmentSetupReadinessError")
      : null;
  const environmentSetupReadiness = environmentSetupEnabled
    ? {
        profileId: fs.executorProfileId,
        profileName: computed.selectedExecutorProfileName,
        startingAgentProfileId: computed.effectiveAgentProfileId,
        loading: agentReadiness.loading,
        error: agentReadiness.status === "error",
        response: agentReadiness.current,
        onTestAgent: (agentProfileId: string) => agentReadiness.testAgent(agentProfileId),
        onRetry: agentReadiness.retry,
      }
    : undefined;
  const mcp = useMCPSetupForDialog(
    resolvedProps,
    fs,
    isSessionMode,
    computed.effectiveAgentProfileId,
  );
  const { mode: initialWorkspaceLayoutMode, layout: initialWorkspaceLayout } =
    resolveInitialWorkspaceLayoutForDialog(fs, data, isCreateMode, isTaskStarted);
  const { submitHandlers, submitError } = useSubmitHandlersWiring({
    props: resolvedProps,
    fs,
    computed,
    workspaceRepositories: data.repositories,
    repositoryLocalPath,
    isSessionMode,
    isEditMode,
    isCreateMode,
    autoTitle,
    editDependencies,
    editCanonicalReady: editHydration.editCanonicalReady,
    canonicalInitialDescription,
    refreshBranchPolicies,
    preserveQueuedLastUsedOnClose: options.preserveQueuedLastUsedOnClose ?? (() => undefined),
    workflowAgentOverridesBlockedReason,
    mcpSelectionEditor: mcp.editor,
    initialWorkspaceLayout,
  });
  const recoveryBlocksSubmit = isRecoverySubmitBlocked(submitHandlers.recovery?.receipt);
  const { guardedHandleSubmit, handleKeyDown } = useDialogSubmitShortcut(
    submitHandlers.handleSubmit,
    (!editHydration.editCanonicalReady && isEditMode
      ? t("task:loadingFullTaskDetails")
      : undefined) ??
      resolvedProps.submitBlockedReason ??
      savedBaseSubmitBlockedReason ??
      workflowAgentOverridesBlockedReason ??
      readinessErrorBlockedReason ??
      readinessBlockedReasonValue ??
      data.executorOwnershipBlockedReason ??
      (computed.executorSourcePolicy.incompatible ? computed.sourcePolicyReason : null),
    recoveryBlocksSubmit || (!isTaskStarted && computed.noCompatibleAgent),
  );
  const enhance = useEnhanceForDialog(fs, resolvedProps.taskId, resolvedProps.open);
  const handleJiraImport = useJiraImportHandler(fs, data.handlers.handleTaskNameChange);
  const handleLinearImport = useLinearImportHandler(fs, data.handlers.handleTaskNameChange);
  const freshBranchAvailable = canUseFreshBranch(fs, computed.isLocalExecutor);
  const repositorySets = useRepositorySetsForTaskCreateDialog(
    resolvedProps,
    fs,
    repositories,
    computed,
    userSettingsLoaded,
  );
  return {
    ...data,
    fs,
    isSessionMode,
    isEditMode,
    isCreateMode,
    autoTitle,
    isTaskStarted,
    sessionRepoName,
    computed,
    submitHandlers,
    submitError,
    recovery: submitHandlers.recovery,
    handleKeyDown,
    freshBranchAvailable,
    repositorySets,
    guardedHandleSubmit,
    enhance,
    handleJiraImport,
    handleLinearImport,
    editDependencies,
    editHydration,
    editCanonicalReady: editHydration.editCanonicalReady,
    canonicalInitialDescription,
    savedBaseSubmitBlockedReason,
    workflowAgentOverrideValidation,
    readinessBlockedReason: readinessBlockedReasonValue,
    environmentSetupReadiness,
    mcpDefinitions: mcp.definitions,
    mcpDefinitionsLoading: mcp.definitionsLoading,
    mcpInheritedSelections: mcp.inheritedSelections,
    mcpSelectionRecovery: { error: mcp.editor.saveError, reload: mcp.editor.reload },
    initialWorkspaceLayoutMode,
  };
}

function useGuardedSubmit(
  handleSubmit: (e: FormEvent) => void,
  blockedReason: string | null | undefined,
  compatibilityBlocked: boolean,
) {
  const blocked = Boolean(blockedReason) || compatibilityBlocked;
  return useCallback(
    (e: FormEvent) => {
      if (blocked) e.preventDefault();
      else handleSubmit(e);
    },
    [blocked, handleSubmit],
  );
}

function useDialogSubmitShortcut(
  handleSubmit: ReturnType<typeof useTaskSubmitHandlers>["handleSubmit"],
  blockedReason: string | null | undefined,
  compatibilityBlocked: boolean,
) {
  const guardedHandleSubmit = useGuardedSubmit(handleSubmit, blockedReason, compatibilityBlocked);
  const handleKeyDown = useKeyboardShortcutHandler(SHORTCUTS.SUBMIT, (event) => {
    guardedHandleSubmit(event as unknown as FormEvent);
  });
  return { guardedHandleSubmit, handleKeyDown };
}
