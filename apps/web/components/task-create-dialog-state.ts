/* eslint-disable max-lines -- task-create form state owns one complete reset and hydration contract. */

"use client";
import type { BuiltinMCPCreateDraft } from "@/lib/types/builtin-mcp";

/* eslint-disable max-lines -- the state module owns the task creation form lifecycle and projections. */

import {
  useLayoutEffect,
  useEffectEvent,
  useEffect,
  useRef,
  useState,
  useMemo,
  useCallback,
} from "react";
import type { InitialWorkspaceLayout, LocalRepository, TaskPriority } from "@/lib/types/http";
import type { TaskFormInputsHandle } from "@/components/task-create-dialog-types";
import { useFormResetEffects } from "./task-create-dialog-reset-effects";
import { useBranchesByURL } from "@/hooks/domains/github/use-branches-by-url";
import { usePRInfoByURL } from "@/hooks/domains/github/use-pr-info-by-url";
import { useAppStore } from "@/components/state-provider";
import { useRepositories } from "@/hooks/domains/workspace/use-repositories";
import { repositoryDiscoveryCoordinator } from "@/hooks/domains/workspace/use-repository-discovery";
import { useSettingsData } from "@/hooks/domains/settings/use-settings-data";
import { useEnsureUserSettings } from "@/hooks/use-ensure-user-settings";
import { setTaskCreateDraft, removeTaskCreateDraft } from "@/lib/local-storage";
import type {
  StepType,
  TaskCreateDialogInitialValues,
  DialogFormState,
  TaskWorkspaceSelection,
} from "@/components/task-create-dialog-types";
import type { TaskRemoteProviderReadinessMap } from "@/components/task-create-dialog-remote-provider-readiness";
import {
  useRemoteReposSeedEffect,
  useRepositorySelectionState,
} from "@/components/task-create-dialog-repositories-state";
import { useDialogComputed } from "@/components/task-create-dialog-computed";
import { useTaskCreateWorkflowSteps } from "@/hooks/use-task-create-workflow-steps";
import { truncateRemoteTaskTitle } from "@/lib/task-title";
import type { AgentProfileRecentUseContext } from "@/lib/types/http-agent-profile-recent-use";
import type { WorkflowSnapshotData } from "@/lib/state/slices/kanban/types";

export type {
  StepType,
  TaskCreateDialogInitialValues,
} from "@/components/task-create-dialog-types";
export { autoSelectBranch } from "@/components/task-create-dialog-helpers";
export { useLockedFieldSync } from "@/components/task-create-dialog-locked-fields";

/** Hook to manage draft persistence for task creation dialog */
function useDraftPersistence(
  open: boolean,
  workspaceId: string | null,
  initialValues: TaskCreateDialogInitialValues | undefined,
  form: ReturnType<typeof useFormStateValues>,
  sources: {
    enabled: boolean;
    repos: ReturnType<typeof useRepositorySelectionState>;
  },
) {
  const { taskName, descriptionInputRef, setNoRepository } = form;
  const { enabled, repos } = sources;
  const { repositorySelections, repositorySelectionsTouched, applyRepositorySelections } = repos;
  const draftSources = useRef<{ workspaceId: string; selections: TaskWorkspaceSelection[] } | null>(
    null,
  );
  const restoredDraftWorkspaceId = useRef<string | null>(null);
  const previousDialog = useRef({ open: false, sourceWorkspace: null as string | null });
  const skipDraftSaveRef = useRef(false);

  // A remote app switch can unmount the sidebar without a close event.
  // Read the editor before React detaches its imperative handle.
  const saveOnUnmount = useEffectEvent(() => {
    if (!open || !workspaceId || skipDraftSaveRef.current || initialValues) return;
    const description = descriptionInputRef.current?.getValue() ?? "";
    if (taskName.trim() || description.trim()) {
      setTaskCreateDraft(workspaceId, { title: taskName, description });
    }
  });
  useLayoutEffect(() => () => saveOnUnmount(), []);

  // Keep edited sources in this dialog only. Reapply them after reset as user edits
  // so late workspace defaults cannot replace the draft.
  useEffect(() => {
    const sourceWorkspace = enabled ? workspaceId : null;
    const previous = previousDialog.current;
    previousDialog.current = { open, sourceWorkspace };
    if (previous.open && open && previous.sourceWorkspace !== sourceWorkspace) {
      restoredDraftWorkspaceId.current = null;
    }
    if (previous.open === open) return;
    if (open) {
      const saved = draftSources.current;
      draftSources.current = null;
      const restored = restoreDraftSources(
        saved,
        enabled,
        workspaceId,
        applyRepositorySelections,
        setNoRepository,
      );
      restoredDraftWorkspaceId.current = restored ? workspaceId : null;
      return;
    }
    restoredDraftWorkspaceId.current = null;
    saveDraftOnClose({
      workspaceId,
      previousWorkspaceId: previous.sourceWorkspace,
      repositorySelections,
      repositorySelectionsTouched,
      initialValues,
      taskName,
      descriptionInputRef,
      draftSources,
      skipDraftSaveRef,
    });
  }, [
    open,
    workspaceId,
    initialValues,
    taskName,
    descriptionInputRef,
    enabled,
    repositorySelectionsTouched,
    repositorySelections,
    applyRepositorySelections,
    setNoRepository,
  ]);

  // Clear draft (call on successful submission before closing dialog)
  const clearDraft = useCallback(() => {
    draftSources.current = null;
    restoredDraftWorkspaceId.current = null;
    if (workspaceId) {
      removeTaskCreateDraft(workspaceId);
      skipDraftSaveRef.current = true;
    }
  }, [workspaceId]);

  const preserveRepositoryDraft = useCallback(() => {
    if (!enabled || !workspaceId || !repositorySelectionsTouched) return;
    draftSources.current = {
      workspaceId,
      selections: repositorySelections.map(withoutBranchCache),
    };
  }, [enabled, repositorySelections, repositorySelectionsTouched, workspaceId]);

  const isRepositoryDraftRestoredForWorkspace = useCallback(
    (targetWorkspaceId: string | null) =>
      enabled &&
      targetWorkspaceId !== null &&
      restoredDraftWorkspaceId.current === targetWorkspaceId,
    [enabled],
  );

  return { clearDraft, preserveRepositoryDraft, isRepositoryDraftRestoredForWorkspace };
}

function restoreDraftSources(
  saved: { workspaceId: string; selections: TaskWorkspaceSelection[] } | null,
  enabled: boolean,
  workspaceId: string | null,
  applyRepositorySelections: (selections: TaskWorkspaceSelection[]) => void,
  setNoRepository: (value: boolean) => void,
): boolean {
  if (!enabled || !saved || saved.workspaceId !== workspaceId) return false;
  applyRepositorySelections(saved.selections);
  setNoRepository(saved.selections.length === 0);
  return true;
}

function saveDraftOnClose({
  workspaceId,
  previousWorkspaceId,
  repositorySelections,
  repositorySelectionsTouched,
  initialValues,
  taskName,
  descriptionInputRef,
  draftSources,
  skipDraftSaveRef,
}: {
  workspaceId: string | null;
  previousWorkspaceId: string | null;
  repositorySelections: TaskWorkspaceSelection[];
  repositorySelectionsTouched: boolean;
  initialValues: TaskCreateDialogInitialValues | undefined;
  taskName: string;
  descriptionInputRef: ReturnType<typeof useFormStateValues>["descriptionInputRef"];
  draftSources: {
    current: { workspaceId: string; selections: TaskWorkspaceSelection[] } | null;
  };
  skipDraftSaveRef: { current: boolean };
}): void {
  if (skipDraftSaveRef.current) {
    skipDraftSaveRef.current = false;
    return;
  }
  if (!workspaceId) return;
  if (previousWorkspaceId === workspaceId && repositorySelectionsTouched) {
    draftSources.current = {
      workspaceId,
      selections: repositorySelections.map(withoutBranchCache),
    };
  }
  const hasInitialValues = Boolean(
    initialValues?.title?.trim() || initialValues?.description?.trim(),
  );
  if (hasInitialValues) return;
  const currentDescription = descriptionInputRef.current?.getValue() ?? "";
  setTaskCreateDraft(workspaceId, { title: taskName, description: currentDescription });
}

function withoutBranchCache(selection: TaskWorkspaceSelection): TaskWorkspaceSelection {
  if (selection.kind !== "local") return selection;
  const { remoteBranches: _branches, ...local } = selection;
  return local;
}

function useWorkflowAgentProfileState() {
  const [workflowAgentProfileId, setWorkflowAgentProfileId] = useState("");
  return { workflowAgentProfileId, setWorkflowAgentProfileId };
}

/**
 * Predecessor task IDs selected in the dialog. Dependencies are declared at
 * creation time (or later via MCP); nothing edits them from the task view.
 */
function useTaskDependencyState() {
  const [blockedBy, setBlockedBy] = useState<string[]>([]);
  const [selectedParentTaskId, setSelectedParentTaskId] = useState<string | undefined>();
  const [relatedTaskIds, setRelatedTaskIds] = useState<string[]>([]);
  return {
    blockedBy,
    setBlockedBy,
    selectedParentTaskId,
    setSelectedParentTaskId,
    relatedTaskIds,
    setRelatedTaskIds,
  };
}

function useTaskMCPSelectionState() {
  const [builtinMCPPreferences, setBuiltinMCPPreferences] = useState<BuiltinMCPCreateDraft>();
  const [mcpServerIds, setMcpServerIds] = useState<string[]>([]);
  const [mcpServerIdsDirty, setMcpServerIdsDirty] = useState(false);
  return {
    mcpServerIds,
    setMcpServerIds,
    mcpServerIdsDirty,
    setMcpServerIdsDirty,
    builtinMCPPreferences,
    setBuiltinMCPPreferences,
  };
}

function useFreshBranchState() {
  const [freshBranchEnabled, setFreshBranchEnabled] = useState(false);
  const [currentLocalBranch, setCurrentLocalBranch] = useState("");
  const [currentLocalBranchLoading, setCurrentLocalBranchLoading] = useState(false);
  return {
    freshBranchEnabled,
    setFreshBranchEnabled,
    currentLocalBranch,
    setCurrentLocalBranch,
    currentLocalBranchLoading,
    setCurrentLocalBranchLoading,
  };
}

function useGitHubUrlState() {
  const [useRemote, setUseRemote] = useState(false);
  const [githubUrlError, setGitHubUrlError] = useState<string | null>(null);
  return {
    useRemote,
    setUseRemote,
    githubUrlError,
    setGitHubUrlError,
  };
}

/** Core form state declarations */
function useFormStateValues(workflowId: string | null) {
  // openCycle increments each time dialog opens - used in key to force TaskFormInputs remount
  const [openCycle, setOpenCycle] = useState(0);
  // Start as false so a fresh mount with open=true is detected as a rising edge
  // (callers like QuickTaskLauncher conditionally mount the dialog already-open).
  const prevDialogRef = useRef({
    open: false,
    workspaceId: null as string | null,
    workflowId: null as string | null,
  });

  // currentDefaults stores the loaded draft/initial values for this open cycle
  const [currentDefaults, setCurrentDefaults] = useState<{ name: string; description: string }>({
    name: "",
    description: "",
  });

  // These states are initialized with defaults and then managed by effects/handlers
  const [taskName, setTaskName] = useState("");
  const [hasTitle, setHasTitle] = useState(false);
  const [hasDescription, setHasDescription] = useState(false);
  const [hasPendingAttachmentUploads, setHasPendingAttachmentUploads] = useState(false);
  const [draftDescription, setDraftDescription] = useState("");

  const descriptionInputRef = useRef<TaskFormInputsHandle | null>(null);
  const [agentProfileId, setAgentProfileId] = useState("");
  const [executorId, setExecutorId] = useState("");
  const [executorProfileId, setExecutorProfileId] = useState("");
  const [executorChoiceTouched, setExecutorChoiceTouched] = useState(false);
  const [automaticExecutorRestore, setAutomaticExecutorRestore] = useState<{
    executorId: string;
    executorProfileId: string;
  } | null>(null);
  const [folderOnlyExecutorNotice, setFolderOnlyExecutorNotice] = useState(false);
  const [selectedWorkflowId, setSelectedWorkflowId] = useState(workflowId);
  const [workflowAgentOverrides, setWorkflowAgentOverrides] = useState<Record<string, string>>({});
  const [fetchedSteps, setFetchedSteps] = useState<StepType[] | null>(null);
  const [isCreatingSession, setIsCreatingSession] = useState(false);
  const [isCreatingTask, setIsCreatingTask] = useState(false);
  // No-repo mode: when true, the task is created with no repositories. The
  // optional workspacePath points the agent at an existing host folder; empty
  // means kandev creates a scratch workspace.
  const [noRepository, setNoRepository] = useState(false);
  const [preferLocalExecutor, setPreferLocalExecutor] = useState(false);
  const [workspacePath, setWorkspacePath] = useState("");
  const [autopilot, setAutopilot] = useState(false);
  const [priority, setPriority] = useState<TaskPriority>("medium");
  const [remoteProviderReadiness, setRemoteProviderReadiness] =
    useState<TaskRemoteProviderReadinessMap>({});
  const [initialWorkspaceLayout, setInitialWorkspaceLayout] =
    useState<InitialWorkspaceLayout>("repository");
  return {
    taskName,
    setTaskName,
    hasTitle,
    setHasTitle,
    hasDescription,
    setHasDescription,
    hasPendingAttachmentUploads,
    setHasPendingAttachmentUploads,
    draftDescription,
    setDraftDescription,
    descriptionInputRef,
    agentProfileId,
    setAgentProfileId,
    executorId,
    setExecutorId,
    executorProfileId,
    setExecutorProfileId,
    executorChoiceTouched,
    setExecutorChoiceTouched,
    automaticExecutorRestore,
    setAutomaticExecutorRestore,
    folderOnlyExecutorNotice,
    setFolderOnlyExecutorNotice,
    selectedWorkflowId,
    setSelectedWorkflowId,
    workflowAgentOverrides,
    setWorkflowAgentOverrides,
    fetchedSteps,
    setFetchedSteps,
    isCreatingSession,
    setIsCreatingSession,
    isCreatingTask,
    setIsCreatingTask,
    openCycle,
    setOpenCycle,
    currentDefaults,
    setCurrentDefaults,
    prevDialogRef,
    noRepository,
    setNoRepository,
    preferLocalExecutor,
    setPreferLocalExecutor,
    workspacePath,
    setWorkspacePath,
    autopilot,
    setAutopilot,
    priority,
    setPriority,
    remoteProviderReadiness,
    setRemoteProviderReadiness,
    initialWorkspaceLayout,
    setInitialWorkspaceLayout,
  };
}

/** Repository discovery state — just the discovered list. The previous
 *  per-form `selectedLocalRepo` / `discoveredRepoPath` / `localBranches`
 *  primary-only fields are gone; discovered repos now live as ordinary rows
 *  in `fs.repositories` with `localPath` set. */
function useDiscoveryState() {
  const [discoveredRepositories, setDiscoveredRepositories] = useState<LocalRepository[]>([]);
  const [discoverReposLoading, setDiscoverReposLoading] = useState(false);
  const [discoverReposLoaded, setDiscoverReposLoaded] = useState(false);
  return {
    discoveredRepositories,
    setDiscoveredRepositories,
    discoverReposLoading,
    setDiscoverReposLoading,
    discoverReposLoaded,
    setDiscoverReposLoaded,
  };
}

export function useDialogFormState(
  open: boolean,
  workspaceId: string | null,
  workflowId: string | null,
  initialValues?: TaskCreateDialogInitialValues,
  {
    lockedWorkflow = false,
    resumeSources = true,
  }: { lockedWorkflow?: boolean; resumeSources?: boolean } = {},
) {
  const form = useFormStateValues(workflowId);
  const discovery = useDiscoveryState();
  const ghUrl = useGitHubUrlState();
  const wfAgent = useWorkflowAgentProfileState();
  const repos = useRepositorySelectionState();
  useRemoteReposSeedEffect(ghUrl.useRemote, repos.remoteRepos, repos.setRemoteRepos);
  const freshBranch = useFreshBranchState();
  const dependencies = useTaskDependencyState();
  const mcpSelections = useTaskMCPSelectionState();
  const branchesByUrl = useBranchesByURL(workspaceId);
  const prInfoByUrl = usePRInfoByURL(workspaceId);

  useFormResetEffects({
    open,
    workspaceId,
    workflowId,
    initialValues,
    setDraftDescription: form.setDraftDescription,
    setCurrentDefaults: form.setCurrentDefaults,
    setOpenCycle: form.setOpenCycle,
    prevDialogRef: form.prevDialogRef,
    lockedWorkflow,
    resetters: {
      ...dependencies,
      ...mcpSelections,
      ...form,
      ...repos,
      ...discovery,
      ...ghUrl,
      ...freshBranch,
    },
  });

  // Title autofill follows the first populated remote-repo row. Empty
  // placeholders do not prevent a later pasted PR or issue from suggesting
  // its title.
  const primaryRemoteUrl = repos.remoteRepos.find((row) => row.url.trim())?.url ?? "";
  useTitleAutofillFromPrimaryGitHubInfo({
    open: open && primaryRemoteUrl.length > 0,
    primaryRemoteUrl,
    prInfoByUrl,
    taskName: form.taskName,
    setTaskName: form.setTaskName,
    setHasTitle: form.setHasTitle,
  });

  const { clearDraft, preserveRepositoryDraft, isRepositoryDraftRestoredForWorkspace } =
    useDraftPersistence(open, workspaceId, initialValues, form, {
      enabled: resumeSources && !initialValues,
      repos,
    });

  const { seededExecutorProfileId, setExecutorProfileIdFromSeed } = useSeededExecutorProfileId(
    open,
    form.setExecutorProfileId,
  );

  return {
    ...form,
    ...discovery,
    ...ghUrl,
    ...wfAgent,
    ...repos,
    ...freshBranch,
    ...dependencies,
    ...mcpSelections,
    branchesByUrl,
    prInfoByUrl,
    clearDraft,
    preserveRepositoryDraft,
    isRepositoryDraftRestoredForWorkspace,
    seededExecutorProfileId,
    setExecutorProfileIdFromSeed,
  };
}

/**
 * Tracks the executorProfileId value written through
 * setExecutorProfileIdFromSeed each open cycle, whether it arrives via the
 * create-mode autopick or the edit-mode stored-profile seed effect. Resets
 * on each open rising edge. This is "what the dialog put there", independent
 * of any later or earlier user selection: only a write through the
 * returned setExecutorProfileIdFromSeed counts, never the plain
 * setExecutorProfileId a user's own picker uses.
 *
 * The reset is keyed on `open`'s own rising edge via an effect, not on
 * comparing openCycle during render: openCycle bumps via its own effect on
 * the same rising edge, and a seed write triggered by that same edge can
 * land in the same subsequent render as the bump. A render-phase comparison
 * can't distinguish "openCycle just changed because the dialog opened" from
 * "openCycle changed and this cycle's seed already arrived", so it would
 * wipe a same-transition seed the instant it was written.
 */
function useSeededExecutorProfileId(open: boolean, setExecutorProfileId: (v: string) => void) {
  const seededRef = useRef<string | null>(null);
  const prevOpenRef = useRef(false);
  useEffect(() => {
    const wasOpen = prevOpenRef.current;
    prevOpenRef.current = open;
    if (open && !wasOpen) {
      seededRef.current = null;
    }
  }, [open]);
  const setExecutorProfileIdFromSeed = useCallback(
    (value: string) => {
      seededRef.current = value;
      setExecutorProfileId(value);
    },
    [setExecutorProfileId],
  );
  return { seededExecutorProfileId: seededRef.current, setExecutorProfileIdFromSeed };
}

/**
 * Seeds the task title from the first populated Remote row's GitHub URL info
 * the first time it arrives, and only when the user hasn't typed a title.
 * Subsequent info changes for the same URL don't overwrite — the
 * lastAutoFilledRef tracks our own writes so re-pasting a different GitHub
 * URL still works while a user-edited title is preserved.
 */
/** Sentinel stored in `lastAutoFilledRef` once the user clears an
 * auto-filled title. Distinguishable from any real suggested title (which
 * comes from the GitHub info loader) so the effect can refuse to re-apply
 * autofill for the current URL until the URL itself changes. */
const USER_CLEARED_SENTINEL = "\0cleared";

function useTitleAutofillFromPrimaryGitHubInfo(args: {
  open: boolean;
  primaryRemoteUrl: string;
  prInfoByUrl: ReturnType<typeof usePRInfoByURL>;
  taskName: string;
  setTaskName: (v: string) => void;
  setHasTitle: (v: boolean) => void;
}) {
  const { open, primaryRemoteUrl, prInfoByUrl, taskName, setTaskName, setHasTitle } = args;
  const lastAutoFilledRef = useRef("");
  const lastUrlRef = useRef("");
  // Re-read latest info on every render; cheap because the cache is memoized
  // by URL inside the hook.
  const suggested = primaryRemoteUrl
    ? prInfoByUrl.info(primaryRemoteUrl)?.suggestedTitle
    : undefined;
  const boundedSuggested = suggested ? truncateRemoteTaskTitle(suggested) : undefined;

  // Reset ownership-tracking when the URL changes — switching to a different
  // PR URL grants a fresh autofill opportunity even if the user previously
  // cleared an autofill on the prior URL.
  useEffect(() => {
    if (primaryRemoteUrl !== lastUrlRef.current) {
      lastUrlRef.current = primaryRemoteUrl;
      lastAutoFilledRef.current = "";
    }
  }, [primaryRemoteUrl]);

  useEffect(() => {
    // Detect the "user cleared an auto-filled title" transition. Once we see
    // it, lock further autofill for the current URL (until the URL changes,
    // which is handled by the effect above). Without this, the effect below
    // would see `trimmed === ""` again and dutifully re-apply the suggested
    // title that the user just removed.
    if (
      !taskName.trim() &&
      lastAutoFilledRef.current &&
      lastAutoFilledRef.current !== USER_CLEARED_SENTINEL
    ) {
      lastAutoFilledRef.current = USER_CLEARED_SENTINEL;
    }
  }, [taskName]);

  useEffect(() => {
    if (!open) return;
    if (!boundedSuggested) return;
    if (lastAutoFilledRef.current === USER_CLEARED_SENTINEL) return;
    const trimmed = taskName.trim();
    // Two writeable states: title is empty AND we haven't auto-filled yet, or
    // title equals our last auto-fill (so a fresh PR URL replaces a previous
    // PR's auto-filled title).
    if (trimmed && taskName !== lastAutoFilledRef.current) return;
    if (taskName === boundedSuggested) return;
    lastAutoFilledRef.current = boundedSuggested;
    setTaskName(boundedSuggested);
    setHasTitle(true);
  }, [open, boundedSuggested, taskName, setTaskName, setHasTitle]);
}

export type { DialogFormState } from "@/components/task-create-dialog-types";
export {
  computePassthroughProfile,
  computeEffectiveStepId,
  computeIsTaskStarted,
} from "@/components/task-create-dialog-helpers";
export { useTaskCreateDialogEffects } from "@/components/task-create-dialog-effects";

// useDialogHandlers lives in ./task-create-dialog-handlers.ts
export { useDialogHandlers } from "@/components/task-create-dialog-handlers";

export { useDialogComputed } from "@/components/task-create-dialog-computed";

export function useSessionRepoName(isSessionMode: boolean) {
  const activeTaskId = useAppStore((state) => state.tasks.activeTaskId);
  const kanbanTasks = useAppStore((state) => state.kanban.tasks);
  const reposByWorkspace = useAppStore((state) => state.repositories.itemsByWorkspaceId);
  return useMemo(() => {
    if (!isSessionMode) return undefined;
    const activeTask = activeTaskId ? kanbanTasks.find((t) => t.id === activeTaskId) : null;
    const repoId = activeTask?.repositoryId;
    if (!repoId) return undefined;
    for (const repos of Object.values(reposByWorkspace)) {
      const repo = repos.find((r) => r.id === repoId);
      if (repo) return repo.name;
    }
    return undefined;
  }, [isSessionMode, activeTaskId, kanbanTasks, reposByWorkspace]);
}

type TaskCreateDialogDataArgs = {
  open: boolean;
  enabled?: boolean;
  workspaceId: string | null;
  workflowId: string | null;
  defaultStepId: string | null;
  fs: DialogFormState;
  lockedWorkflow?: boolean;
  agentProfileRecentUseContext?: AgentProfileRecentUseContext;
};

function resolveLoadedWorkflowSnapshot(args: {
  effectiveWorkflowId: string | null;
  workspaceId: string | null;
  workflows: Array<{ id: string; workspaceId?: string }>;
  snapshots: Record<string, WorkflowSnapshotData>;
}): WorkflowSnapshotData | null {
  const { effectiveWorkflowId, workspaceId, workflows, snapshots } = args;
  if (!effectiveWorkflowId || !workspaceId) return null;
  const workflow = workflows.find((item) => item.id === effectiveWorkflowId);
  if (!workflow || workflow.workspaceId !== workspaceId) return null;
  const snapshot = snapshots[effectiveWorkflowId];
  if (!snapshot || snapshot.isPlaceholder || snapshot.fetchFailed) return null;
  return snapshot;
}

export function useTaskCreateDialogData({
  open,
  enabled = true,
  workspaceId,
  workflowId,
  defaultStepId,
  fs,
  lockedWorkflow = false,
  agentProfileRecentUseContext = "task_create",
}: TaskCreateDialogDataArgs) {
  const workflows = useAppStore((state) => state.workflows.items);
  const workspaces = useAppStore((state) => state.workspaces.items);
  const agentProfiles = useAppStore((state) => state.agentProfiles.items);
  const executors = useAppStore((state) => state.executors.items);
  const settingsData = useAppStore((state) => state.settingsData);
  const availableAgentsLoaded = useAppStore((state) => state.availableAgents.loaded);
  const snapshots = useAppStore((state) => state.kanbanMulti.snapshots);
  const taskCreateUserSettings = useEnsureUserSettings(open);

  useSettingsData(open);
  const {
    repositories,
    isLoading: repositoriesLoading,
    isLoaded: repositoriesLoaded,
    refresh: refreshWorkspaceRepositories,
  } = useRepositories(workspaceId, open);
  // Refresh also rescans the disk so repositories created while the dialog is open appear.
  const refreshRepositories = useCallback(() => {
    if (workspaceId) void repositoryDiscoveryCoordinator.refresh(workspaceId, "manual_refresh");
    return refreshWorkspaceRepositories();
  }, [workspaceId, refreshWorkspaceRepositories]);
  // Per-repo branch loading lives in each chip now (RepoChipsRow). No
  // global branch query is needed here — the chip uses useRepositoryBranches
  // for its own row, and the store dedupes by repositoryId.
  const branchesLoading = false;
  const computed = useDialogComputed({
    fs,
    open,
    workspaceId,
    workflowId,
    defaultStepId,
    settingsData: {
      agentsLoaded: settingsData.agentsLoaded,
      executorsLoaded: settingsData.executorsLoaded,
      capabilitiesLoaded: availableAgentsLoaded,
    },
    agentProfiles,
    workspaces,
    executors,
    repositories,
    workflows,
    snapshots,
    lockedWorkflow,
    lastUsedWorkflowIdsByWorkspace:
      taskCreateUserSettings.userSettings.taskCreateLastUsed.workflowIdsByWorkspace ?? {},
    userSettingsLoaded: taskCreateUserSettings.loaded,
    agentProfileRecentUseContext,
  });
  const selectedWorkflowSteps = useTaskCreateWorkflowSteps({
    open,
    enabled,
    workspaceId,
    workflowId: computed.effectiveWorkflowId,
    openCycle: fs.openCycle,
    loadedSnapshot: resolveLoadedWorkflowSnapshot({
      effectiveWorkflowId: computed.effectiveWorkflowId,
      workspaceId,
      workflows,
      snapshots,
    }),
  });
  return {
    workflows,
    workspaces,
    agentProfiles,
    executors,
    snapshots,
    repositories,
    repositoriesLoading,
    repositoriesLoaded,
    refreshRepositories,
    branchesLoading,
    taskCreateLastUsed: taskCreateUserSettings.userSettings.taskCreateLastUsed,
    userSettingsLoaded: taskCreateUserSettings.loaded,
    computed,
    selectedWorkflowSteps,
  };
}
