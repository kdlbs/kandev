import type { AgentCompatState } from "@/components/task-create-dialog-types";

export type TaskCreateDialogFooterProps = {
  isSessionMode: boolean;
  isCreateMode: boolean;
  isEditMode: boolean;
  autoTitle?: boolean;
  isTaskStarted: boolean;
  isCreatingSession: boolean;
  isCreatingTask: boolean;
  hasTitle: boolean;
  hasDescription: boolean;
  hasRepositorySelection: boolean;
  branchBlockedReason: BranchBlockedReason | null;
  blockedRemote?: { key: string; name: string | null };
  agentProfileId: string;
  workspaceId: string | null;
  effectiveWorkflowId: string | null;
  executorHint: string | null;
  isScratchWorkspace: boolean;
  executorSourceNotice?: string | null;
  compactPhone?: boolean;
  isMobileViewport?: boolean;
  noCompatibleAgent: boolean;
  agentCompatState: AgentCompatState;
  selectedAgentProfileName: string | null;
  executorProfileName: string | null;
  onFocusPrompt?: () => void;
  onCancel: () => void;
  onUpdateWithoutAgent: () => void;
  onCreateWithoutAgent: () => void;
  onCreateWithPlanMode?: () => void;
  /**
   * Externally-supplied reason that the submit buttons are disabled (e.g. an
   * async bootstrap step from a feature wrapper hasn't finished yet). When set,
   * every submit variant is disabled and the footer shows this string instead
   * of the usual missing-field reason.
   */
  submitBlockedReason?: string | null;
  /** Edit-mode dependency projection and candidate list have loaded. */
  editDependenciesReady?: boolean;
  /** Edit-mode canonical task record is accepted and current. */
  editCanonicalReady?: boolean;
};

function isMissingWorkflowCtx(
  isCreateMode: boolean,
  workspaceId: string | null,
  effectiveWorkflowId: string | null,
) {
  return isCreateMode && (!workspaceId || !effectiveWorkflowId);
}

function computeBaseDisabled(props: TaskCreateDialogFooterProps) {
  const missingCtx = isMissingWorkflowCtx(
    props.isCreateMode,
    props.workspaceId,
    props.effectiveWorkflowId,
  );
  return (
    props.isCreatingTask ||
    (!props.autoTitle && !props.hasTitle) ||
    (props.autoTitle && !props.hasDescription) ||
    !props.hasRepositorySelection ||
    Boolean(props.branchBlockedReason) ||
    missingCtx ||
    props.noCompatibleAgent ||
    (props.isEditMode && props.editDependenciesReady === false) ||
    (props.isEditMode && props.editCanonicalReady === false)
  );
}

export type ButtonKind = "update" | "start-task" | "default";

// Catalog keys, not copy. `computeDisabledReason` is a pure helper with no
// access to `t`, so it returns the key and the component resolves it at render
// (the repo-wide pattern for module-scope tables). Keeping these as keys also
// preserves the identity comparisons in the unit tests.
export const REASON_TITLE = "task:reasonAddTaskTitle";
export const REASON_PROMPT = "task:reasonAddTaskPrompt";
export const REASON_REPO = "task:reasonSelectRepository";
export const REASON_BRANCH = "task:reasonSelectBranch";
export const REASON_PROVIDER = "task:repositorySelectionUnavailable";
export const REASON_LOADING_PROVIDER = "task:loadingRepositories";
export const REASON_LOADING_BRANCHES = "task:loadingBranches";
export const REASON_EMPTY_BRANCHES = "task:reasonNoRemoteBranches";
export const REASON_BRANCH_ERROR = "task:reasonRemoteBranchesFailed";
export type BranchBlockedReason =
  | typeof REASON_LOADING_BRANCHES
  | typeof REASON_EMPTY_BRANCHES
  | typeof REASON_BRANCH_ERROR
  | typeof REASON_BRANCH
  | typeof REASON_PROVIDER
  | typeof REASON_LOADING_PROVIDER;
export const REASON_WORKSPACE = "task:reasonSelectWorkspace";
export const REASON_WORKFLOW = "task:reasonSelectWorkflow";
export const REASON_AGENT = "task:reasonSelectAgent";
export const REASON_DESCRIPTION = "task:reasonAddSessionDescription";
export const REASON_NO_COMPATIBLE_AGENT = "task:noCompatibleAgentProfileFor";
export const REASON_SELECTED_AGENT_INCOMPATIBLE = "task:selectedAgentNotConfiguredFor";
export const REASON_SELECTED_AGENT_UNAVAILABLE = "task:selectedAgentProfileUnavailable";
export const REASON_LOADING_DEPENDENCIES = "task:loadingDependencies";
export const REASON_LOADING_FULL_TASK = "task:loadingFullTaskDetails";

/**
 * Resolve what `computeDisabledReason` returned. Reasons this component owns are
 * catalog keys; `submitBlockedReason` is human text supplied by the caller and
 * passes through untouched.
 */
export function resolveDisabledReason(
  t: (key: string, options?: Record<string, unknown>) => string,
  reason: string | null | undefined,
  executorProfileName: string | null,
  agentProfileName: string | null = null,
  repository?: string | null,
): string | undefined {
  if (!reason) return undefined;
  if (!reason.startsWith("task:")) return reason;
  if (reason === REASON_EMPTY_BRANCHES || reason === REASON_BRANCH_ERROR) {
    return t(reason, { repository: repository || t("task:remoteRepository") });
  }
  return t(reason, {
    target: executorProfileName ? `“${executorProfileName}”` : t("task:thisExecutor"),
    agent: agentProfileName ?? t("task:selectedAgentProfileFallback"),
  });
}

/** The compatibility reason must name what the agent column shows. */
function compatReason(props: TaskCreateDialogFooterProps): string | null {
  if (props.agentCompatState === "selected-incompatible") {
    return REASON_SELECTED_AGENT_INCOMPATIBLE;
  }
  if (props.agentCompatState === "selected-unavailable") {
    return REASON_SELECTED_AGENT_UNAVAILABLE;
  }
  if (props.noCompatibleAgent) return REASON_NO_COMPATIBLE_AGENT;
  return null;
}

// eslint-disable-next-line complexity -- the dialog reports the first blocking field in one ordered contract.
function baseReason(props: TaskCreateDialogFooterProps): string | null {
  if (props.autoTitle && !props.hasDescription) return REASON_PROMPT;
  if (!props.autoTitle && !props.hasTitle) return REASON_TITLE;
  if (!props.hasRepositorySelection) return REASON_REPO;
  if (props.branchBlockedReason)
    return props.isCreateMode ? props.branchBlockedReason : REASON_BRANCH;
  if (props.isCreateMode && !props.workspaceId) return REASON_WORKSPACE;
  if (props.isCreateMode && !props.effectiveWorkflowId) return REASON_WORKFLOW;
  const compat = compatReason(props);
  if (compat) return compat;
  if (props.isEditMode && props.editCanonicalReady === false) {
    return REASON_LOADING_FULL_TASK;
  }
  if (props.isEditMode && props.editDependenciesReady === false) {
    return REASON_LOADING_DEPENDENCIES;
  }
  return null;
}

function sessionDefaultReason(props: TaskCreateDialogFooterProps): string | null {
  const compat = compatReason(props);
  if (compat) return compat;
  if (!props.agentProfileId) return REASON_AGENT;
  if (!props.hasDescription) return REASON_DESCRIPTION;
  return null;
}

export function computeDisabledReason(
  props: TaskCreateDialogFooterProps,
  kind: ButtonKind,
): string | null {
  if (props.isCreatingTask) return null;
  if (props.submitBlockedReason) return props.submitBlockedReason;
  if (kind === "update") {
    if (props.isEditMode && props.editCanonicalReady === false) {
      return REASON_LOADING_FULL_TASK;
    }
    if (props.isEditMode && props.editDependenciesReady === false) {
      return REASON_LOADING_DEPENDENCIES;
    }
    return props.hasTitle ? null : REASON_TITLE;
  }
  if (kind === "default" && props.isSessionMode) return sessionDefaultReason(props);
  const base = baseReason(props);
  if (base) return base;
  if (kind === "start-task" && !props.agentProfileId) return REASON_AGENT;
  return null;
}

function resolveButtonKind(props: TaskCreateDialogFooterProps, showStartTask: boolean): ButtonKind {
  if (props.isTaskStarted) return "update";
  if (showStartTask) return "start-task";
  return "default";
}

export function computeFooterState(props: TaskCreateDialogFooterProps) {
  const showStartTask =
    (props.isCreateMode && props.hasDescription) ||
    Boolean(props.isEditMode && props.agentProfileId);
  const blocked = Boolean(props.submitBlockedReason);
  const altDisabled = computeBaseDisabled(props) || blocked;
  const splitDisabled = altDisabled || !props.agentProfileId;
  const sessionDisabled = !props.agentProfileId || props.noCompatibleAgent;
  const defaultDisabled = (props.isSessionMode ? sessionDisabled : altDisabled) || blocked;

  const disabledReason = computeDisabledReason(props, resolveButtonKind(props, showStartTask));

  return { showStartTask, splitDisabled, altDisabled, defaultDisabled, disabledReason };
}

export function isNativeSubmitDisabled(props: TaskCreateDialogFooterProps): boolean {
  const { showStartTask, splitDisabled, defaultDisabled } = computeFooterState(props);
  if (props.isTaskStarted) {
    return (
      props.isCreatingTask ||
      !props.hasTitle ||
      (props.isEditMode && props.editDependenciesReady === false) ||
      (props.isEditMode && props.editCanonicalReady === false)
    );
  }
  return showStartTask ? splitDisabled : defaultDisabled;
}
