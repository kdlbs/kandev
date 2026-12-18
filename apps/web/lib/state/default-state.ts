import type { ThemeInventory } from "@/lib/theme/theme-types";
import { defaultPRAttentionState } from "./slices/pr-attention/pr-attention-slice";
import { mapSidebarWorkspaces } from "./slices/ui/sidebar-workspace-state";
import {
  defaultKanbanState,
  defaultWorkspaceState,
  defaultSettingsState,
  defaultSessionState,
  defaultSessionRuntimeState,
  defaultUIState,
  defaultGitHubState,
  defaultGitLabState,
  defaultJiraState,
  defaultLinearState,
  defaultOfficeState,
  defaultFeaturesState,
  defaultAuthState,
  defaultAutomationsState,
  defaultCoordinatorsState,
  defaultSystemState,
  defaultReviewState,
  defaultNeedsYouInboxState,
  defaultFailedInboxState,
  defaultPreviewFeedbackState,
  defaultInboxHistoryState,
  defaultAgentProjectsState,
} from "./slices";
import { mergeHydratedQuickChatSessions } from "@/lib/state/slices/ui/quick-chat-sync";
import type { AgentRuntimeAvailability } from "@/lib/types/agent-runtime";
import { mergeUserShellsState } from "@/lib/state/user-shell-scope";
import type { HydrationState } from "./store";
import { seedSettledSessionBoundaries } from "@/lib/state/slices/session/turn-actions";
import { migrateSidebarViewDraft, migrateView } from "./slices/ui/ui-slice";
import { mergeAgentProfileRecentUseState } from "@/lib/agent-profile-recent-use";
import { normalizeThreadViews } from "./slices/ui/thread-view-builtins";
import { normalizeAgentProfiles } from "@/lib/api/domains/agent-profile-normalize";
import { hydrateSelectorProfileOptions } from "@/lib/settings/agent-profile-selector-order";
import { mergeAgentProjectsState } from "./slices/agent-projects/hydration";

function mergeHydratedSettingsAgents(
  incoming: HydrationState["settingsAgents"],
): DefaultState["settingsAgents"] {
  if (!incoming) return defaultState.settingsAgents;
  return {
    ...defaultState.settingsAgents,
    ...incoming,
    items: incoming.items.map(normalizeAgentProfiles),
  };
}

function mergeHydratedAgentProfiles(initialState: HydrationState): DefaultState["agentProfiles"] {
  const incoming = { ...defaultState.agentProfiles, ...initialState.agentProfiles };
  const agents = initialState.settingsAgents?.items ?? [];
  return {
    ...incoming,
    items: hydrateSelectorProfileOptions(incoming.items, agents),
  };
}

export const defaultState = {
  themeInventory: null as ThemeInventory | null,
  kanban: defaultKanbanState.kanban,
  kanbanMulti: defaultKanbanState.kanbanMulti,
  sidebarArchivedTasks: defaultKanbanState.sidebarArchivedTasks,
  workflows: defaultKanbanState.workflows,
  workspaceContextGeneration: defaultKanbanState.workspaceContextGeneration,
  workspaceContextRead: defaultKanbanState.workspaceContextRead,
  tasks: defaultKanbanState.tasks,
  workflowSessionFocus: defaultKanbanState.workflowSessionFocus,
  taskRemoval: defaultKanbanState.taskRemoval,
  workspaces: defaultWorkspaceState.workspaces,
  workspaceRunningTaskCounts: defaultWorkspaceState.workspaceRunningTaskCounts,
  repositories: defaultWorkspaceState.repositories,
  repositorySets: defaultWorkspaceState.repositorySets,
  repositoryBranchPolicies: defaultWorkspaceState.repositoryBranchPolicies,
  repositoryBranches: defaultWorkspaceState.repositoryBranches,
  repositoryScripts: defaultWorkspaceState.repositoryScripts,
  executors: defaultSettingsState.executors,
  settingsAgents: defaultSettingsState.settingsAgents,
  agentDiscovery: defaultSettingsState.agentDiscovery,
  availableAgents: defaultSettingsState.availableAgents,
  agentProfiles: defaultSettingsState.agentProfiles,
  editors: defaultSettingsState.editors,
  prompts: defaultSettingsState.prompts,
  secrets: defaultSettingsState.secrets,
  notificationProviders: defaultSettingsState.notificationProviders,
  settingsData: defaultSettingsState.settingsData,
  sleepInhibition: defaultSettingsState.sleepInhibition,
  userSettings: defaultSettingsState.userSettings,
  agentProfileRecentUse: defaultSettingsState.agentProfileRecentUse,
  messages: defaultSessionState.messages,
  messagePrompts: defaultSessionState.messagePrompts,
  turns: defaultSessionState.turns,
  taskSessions: defaultSessionState.taskSessions,
  taskSessionsByTask: defaultSessionState.taskSessionsByTask,
  pendingActionProjectionsBySessionId: defaultSessionState.pendingActionProjectionsBySessionId,
  sessionAgentctl: defaultSessionState.sessionAgentctl,
  worktrees: defaultSessionState.worktrees,
  sessionWorktreesBySessionId: defaultSessionState.sessionWorktreesBySessionId,
  pendingModel: defaultSessionState.pendingModel,
  activeModel: defaultSessionState.activeModel,
  taskPlans: defaultSessionState.taskPlans,
  walkthroughs: defaultSessionState.walkthroughs,
  taskReview: defaultReviewState.taskReview,
  needsYouInbox: defaultNeedsYouInboxState.needsYouInbox,
  prAttention: defaultPRAttentionState.prAttention,
  failedInbox: defaultFailedInboxState.failedInbox,
  previewFeedback: defaultPreviewFeedbackState.previewFeedback,
  inboxHistory: defaultInboxHistoryState.inboxHistory,
  queue: defaultSessionState.queue,
  terminal: defaultSessionRuntimeState.terminal,
  shell: defaultSessionRuntimeState.shell,
  processes: defaultSessionRuntimeState.processes,
  gitStatus: defaultSessionRuntimeState.gitStatus,
  gitStatusDisplay: defaultSessionRuntimeState.gitStatusDisplay,
  environmentIdBySessionId: defaultSessionRuntimeState.environmentIdBySessionId,
  sessionCommits: defaultSessionRuntimeState.sessionCommits,
  gitCheckoutGeneration: defaultSessionRuntimeState.gitCheckoutGeneration,
  contextWindow: defaultSessionRuntimeState.contextWindow,
  agents: defaultSessionRuntimeState.agents,
  availableCommands: defaultSessionRuntimeState.availableCommands,
  sessionMode: defaultSessionRuntimeState.sessionMode,
  userShells: defaultSessionRuntimeState.userShells,
  prepareProgress: defaultSessionRuntimeState.prepareProgress,
  launchWarning: defaultSessionRuntimeState.launchWarning,
  sessionTodos: defaultSessionRuntimeState.sessionTodos,
  agentCapabilities: defaultSessionRuntimeState.agentCapabilities,
  sessionModels: defaultSessionRuntimeState.sessionModels,
  sessionMcpStatus: defaultSessionRuntimeState.sessionMcpStatus,
  promptUsage: defaultSessionRuntimeState.promptUsage,
  usageInvalidation: defaultSessionRuntimeState.usageInvalidation,
  sessionPollMode: defaultSessionRuntimeState.sessionPollMode,
  embeddedVscodeSupport: defaultSessionRuntimeState.embeddedVscodeSupport,
  workspaceRestoration: defaultSessionRuntimeState.workspaceRestoration,
  backgroundWork: defaultSessionRuntimeState.backgroundWork,
  githubStatus: defaultGitHubState.githubStatus,
  githubAppRegistrations: defaultGitHubState.githubAppRegistrations,
  taskPRs: defaultGitHubState.taskPRs,
  taskIssues: defaultGitHubState.taskIssues,
  pendingPrUrlByTaskId: defaultGitHubState.pendingPrUrlByTaskId,
  prWatches: defaultGitHubState.prWatches,
  reviewWatches: defaultGitHubState.reviewWatches,
  issueWatches: defaultGitHubState.issueWatches,
  actionPresets: defaultGitHubState.actionPresets,
  prFeedbackCache: defaultGitHubState.prFeedbackCache,
  taskCIAutomation: defaultGitHubState.taskCIAutomation,
  taskMRs: defaultGitLabState.taskMRs,
  gitlabReviewWatches: defaultGitLabState.gitlabReviewWatches,
  gitlabIssueWatches: defaultGitLabState.gitlabIssueWatches,
  gitlabMRWatches: defaultGitLabState.gitlabMRWatches,
  gitlabActionPresets: defaultGitLabState.gitlabActionPresets,
  gitlabStatus: defaultGitLabState.gitlabStatus,
  taskMRAutomation: defaultGitLabState.taskMRAutomation,
  jiraIssueWatches: defaultJiraState.jiraIssueWatches,
  linearIssueWatches: defaultLinearState.linearIssueWatches,
  office: defaultOfficeState.office,
  agentProjects: defaultAgentProjectsState.agentProjects,
  features: defaultFeaturesState.features,
  auth: defaultAuthState.auth,
  sessionHostnames: defaultAuthState.sessionHostnames,
  sessionHostnamesEpoch: defaultAuthState.sessionHostnamesEpoch,
  automations: defaultAutomationsState.automations,
  automationRuns: defaultAutomationsState.automationRuns,
  coordinators: defaultCoordinatorsState.coordinators,
  system: defaultSystemState.system,
  agentRuntime: null as AgentRuntimeAvailability | null,
  previewPanel: defaultUIState.previewPanel,
  rightPanel: defaultUIState.rightPanel,
  diffs: defaultUIState.diffs,
  connection: defaultUIState.connection,
  mobileKanban: defaultUIState.mobileKanban,
  mobileSession: defaultUIState.mobileSession,
  tabletSession: defaultUIState.tabletSession,
  chatInput: defaultUIState.chatInput,
  reviewPRSelection: defaultUIState.reviewPRSelection,
  documentPanel: defaultUIState.documentPanel,
  systemHealth: defaultUIState.systemHealth,
  quickChat: defaultUIState.quickChat,
  sessionFailureNotification: defaultUIState.sessionFailureNotification,
  environmentApplyPending: defaultUIState.environmentApplyPending,
  environmentFreshnessBySession: defaultUIState.environmentFreshnessBySession,
  bottomTerminal: defaultUIState.bottomTerminal,
  sidebarViews: defaultUIState.sidebarViews,
  sidebarViewsByWorkspace: defaultUIState.sidebarViewsByWorkspace,
  threadViews: defaultUIState.threadViews,
  collapsedSubtaskParents: defaultUIState.collapsedSubtaskParents,
  kanbanPreviewedTaskId: defaultUIState.kanbanPreviewedTaskId,
  sidebarTaskPrefs: defaultUIState.sidebarTaskPrefs,
};

export type DefaultState = typeof defaultState;

/** Merge the code-host slice fields (MRs, watches, presets, stats, status) from hydration state over defaults. */
function mergeCodeHostFields(
  d: DefaultState,
  s: HydrationState,
): Pick<
  DefaultState,
  | "taskMRs"
  | "gitlabReviewWatches"
  | "gitlabIssueWatches"
  | "gitlabMRWatches"
  | "gitlabActionPresets"
  | "gitlabStatus"
> {
  return {
    taskMRs: { ...d.taskMRs, ...s.taskMRs },
    gitlabReviewWatches: { ...d.gitlabReviewWatches, ...s.gitlabReviewWatches },
    gitlabIssueWatches: { ...d.gitlabIssueWatches, ...s.gitlabIssueWatches },
    gitlabMRWatches: { ...d.gitlabMRWatches, ...s.gitlabMRWatches },
    gitlabActionPresets: { ...d.gitlabActionPresets, ...s.gitlabActionPresets },
    gitlabStatus: { ...d.gitlabStatus, ...s.gitlabStatus },
  };
}

/** Merge quick-chat state from hydration over defaults, applying locally stored chat names to the SSR-provided sessions. */
function mergeQuickChatState(initialState: HydrationState): DefaultState["quickChat"] {
  const { sessions, ...hydratedQuickChat } = initialState.quickChat ?? {};
  const quickChat: DefaultState["quickChat"] = {
    ...defaultState.quickChat,
    ...hydratedQuickChat,
    unseenIdleByWorkspace: {},
    lastSettledAtBySession: {},
    sessionOwnership: {},
    syncRevisionByWorkspace: {},
    tombstonedSessions: {},
    rememberedSelectionByWorkspace: {},
    rememberedSelectionOrder: [],
    selectionStorageIdentity: null,
    selectionReadyByWorkspace: {},
    selectionRevisionByWorkspace: {},
    pendingOpen: null,
  };
  const merged = sessions ? mergeHydratedQuickChatSessions(quickChat, sessions) : quickChat;
  for (const session of sessions ?? []) {
    merged.selectionReadyByWorkspace[session.workspaceId] = true;
  }
  if (sessions?.length === 0 && initialState.workspaces?.activeId) {
    merged.selectionReadyByWorkspace[initialState.workspaces.activeId] = true;
  }
  return merged;
}

/** Merge sidebar view state, preferring the server-provided views, active view, and draft from user settings when present. */
function mergeSidebarViewState(initialState: HydrationState): DefaultState["sidebarViews"] {
  const sidebarViews = { ...defaultState.sidebarViews, ...initialState.sidebarViews };
  const userSettings = initialState.userSettings;
  const serverViews = userSettings?.sidebarViews?.map(migrateView) ?? [];
  if (serverViews.length > 0) sidebarViews.views = serverViews;

  const activeViewId = userSettings?.sidebarActiveViewId;
  if (activeViewId && sidebarViews.views.some((view) => view.id === activeViewId)) {
    sidebarViews.activeViewId = activeViewId;
  } else if (!sidebarViews.views.some((view) => view.id === sidebarViews.activeViewId)) {
    sidebarViews.activeViewId = sidebarViews.views[0].id;
  }
  if (userSettings?.sidebarDraft !== undefined) {
    sidebarViews.draft = userSettings.sidebarDraft
      ? migrateSidebarViewDraft(userSettings.sidebarDraft)
      : null;
  }
  return sidebarViews;
}

/** Merge Threads saved views from user settings over the UI defaults. */
function mergeThreadViewState(initialState: HydrationState): DefaultState["threadViews"] {
  const threadViews = { ...defaultState.threadViews, ...initialState.threadViews };
  const serverViews = initialState.userSettings?.threadViews;
  if (serverViews) threadViews.views = normalizeThreadViews(serverViews);

  const activeViewId = initialState.userSettings?.threadActiveViewId;
  if (activeViewId && threadViews.views.some((view) => view.id === activeViewId)) {
    threadViews.activeViewId = activeViewId;
  } else if (!threadViews.views.some((view) => view.id === threadViews.activeViewId)) {
    threadViews.activeViewId = threadViews.views[0].id;
  }
  if (initialState.userSettings?.threadViewDraft !== undefined) {
    threadViews.draft = initialState.userSettings.threadViewDraft;
  }
  return threadViews;
}

/** Merge sidebar task prefs, copying the server-provided pinned, ordered, and subtask-order lists from user settings over defaults. */
function mergeSidebarTaskPrefsState(
  initialState: HydrationState,
): DefaultState["sidebarTaskPrefs"] {
  const sidebarTaskPrefs = {
    ...defaultState.sidebarTaskPrefs,
    ...initialState.sidebarTaskPrefs,
  };
  const serverPrefs = initialState.userSettings?.sidebarTaskPrefs;
  if (!serverPrefs) return sidebarTaskPrefs;

  return {
    ...sidebarTaskPrefs,
    pinnedTaskIds: [...serverPrefs.pinnedTaskIds],
    orderedTaskIds: [...serverPrefs.orderedTaskIds],
    subtaskOrderByParentId: Object.fromEntries(
      Object.entries(serverPrefs.subtaskOrderByParentId).map(([parentId, taskIds]) => [
        parentId,
        [...taskIds],
      ]),
    ),
  };
}

/** Merge review-PR selection state, deep-merging the per-task selected keys from hydration over defaults. */
function mergeReviewPRSelectionState(
  initialState: HydrationState,
): DefaultState["reviewPRSelection"] {
  return {
    ...defaultState.reviewPRSelection,
    ...initialState.reviewPRSelection,
    selectedKeyByTaskId: {
      ...defaultState.reviewPRSelection.selectedKeyByTaskId,
      ...initialState.reviewPRSelection?.selectedKeyByTaskId,
    },
  };
}

/** Return the hydrated session-failure notification, or the default when none is provided. */
function mergeSessionFailureNotification(initialState: HydrationState) {
  return initialState.sessionFailureNotification ?? defaultState.sessionFailureNotification;
}

/**
 * Merges the agent-authored review artifacts (walkthroughs and code-review
 * findings). Extracted so mergeInitialState stays under the function line cap.
 */
function mergeAgentReviewArtifacts(initialState: HydrationState) {
  return {
    walkthroughs: { ...defaultState.walkthroughs, ...initialState.walkthroughs },
    taskReview: { ...defaultState.taskReview, ...initialState.taskReview },
  };
}

/** Merges the latest-prompt projection and resets its client-only authority. */
function mergePromptHistoryState(initialState: HydrationState) {
  return {
    ...defaultState.messagePrompts,
    bySession: initialState.messagePrompts?.bySession ?? defaultState.messagePrompts.bySession,
    metaBySession:
      initialState.messagePrompts?.metaBySession ?? defaultState.messagePrompts.metaBySession,
    generationBySession: {
      ...defaultState.messagePrompts.generationBySession,
      ...initialState.messagePrompts?.generationBySession,
    },
    refreshGenerationBySession: {
      ...defaultState.messagePrompts.refreshGenerationBySession,
      ...initialState.messagePrompts?.refreshGenerationBySession,
    },
    authoritativeBySession: {},
    observedBySession: {},
    deletedIdsBySession: {},
  };
}
/** Merges the GitHub slices for initial (SSR/boot) hydration. */
/** Merges the GitHub slices for initial (SSR/boot) hydration. */
function mergeGitHubState(initialState: HydrationState) {
  return {
    githubStatus: { ...defaultState.githubStatus, ...initialState.githubStatus },
    githubAppRegistrations: {
      ...defaultState.githubAppRegistrations,
      ...initialState.githubAppRegistrations,
    },
    taskPRs: mergeTaskPRState(initialState),
  };
}

function mergeTaskPRState(initialState: HydrationState) {
  const incoming = initialState.taskPRs;
  return {
    ...defaultState.taskPRs,
    ...incoming,
    byTaskId: { ...defaultState.taskPRs.byTaskId, ...incoming?.byTaskId },
    deletedAssociationIdsByTaskId: {
      ...defaultState.taskPRs.deletedAssociationIdsByTaskId,
      ...incoming?.deletedAssociationIdsByTaskId,
    },
    workspaceId: incoming?.workspaceId ?? initialState.workspaces?.activeId ?? null,
    workspaceContextGeneration:
      incoming?.workspaceContextGeneration ?? initialState.workspaceContextGeneration ?? 0,
  };
}

/**
 * Merges the turns slice for initial (SSR/boot) hydration. Full per-session
 * snapshots are marked loaded; bounded message-window snapshots keep their
 * explicit coverage and do not claim complete history. Settled sessions also
 * seed their settled boundary from `updated_at` (monotonically) so an
 * old/unknown delayed WS start arriving before any session-list refresh is
 * rejected.
 */
function mergeTurnsState(
  current: DefaultState["turns"],
  incoming: HydrationState["turns"],
  sessions: HydrationState["taskSessions"],
): DefaultState["turns"] {
  const merged = {
    ...current,
    ...incoming,
    loadedBySession: { ...current.loadedBySession, ...incoming?.loadedBySession },
    windowCoverageBySession: {
      ...current.windowCoverageBySession,
      ...incoming?.windowCoverageBySession,
    },
  };
  const settledBoundaryBySession = { ...merged.settledBoundaryBySession };
  // One shared seeding invariant (turn-actions) with the production
  // StateHydrator path, so the SSR and hydration boundary rules cannot drift.
  seedSettledSessionBoundaries(settledBoundaryBySession, Object.values(sessions?.items ?? {}));
  if (!incoming?.bySession) return { ...merged, settledBoundaryBySession };
  const loadedBySession: Record<string, boolean> = { ...merged.loadedBySession };
  for (const sessionId of Object.keys(incoming.bySession)) {
    if (!incoming.windowCoverageBySession?.[sessionId]) loadedBySession[sessionId] = true;
  }
  return { ...merged, loadedBySession, settledBoundaryBySession };
}

function mergeTaskSessionState(initialState: HydrationState) {
  return {
    taskSessions: { ...defaultState.taskSessions, ...initialState.taskSessions },
    taskSessionsByTask: {
      ...defaultState.taskSessionsByTask,
      ...initialState.taskSessionsByTask,
      itemsByTaskId: {
        ...defaultState.taskSessionsByTask.itemsByTaskId,
        ...initialState.taskSessionsByTask?.itemsByTaskId,
      },
      loadingByTaskId: {
        ...defaultState.taskSessionsByTask.loadingByTaskId,
        ...initialState.taskSessionsByTask?.loadingByTaskId,
      },
      loadedByTaskId: {
        ...defaultState.taskSessionsByTask.loadedByTaskId,
        ...initialState.taskSessionsByTask?.loadedByTaskId,
      },
      errorByTaskId: {
        ...defaultState.taskSessionsByTask.errorByTaskId,
        ...initialState.taskSessionsByTask?.errorByTaskId,
      },
    },
    pendingActionProjectionsBySessionId: {
      ...defaultState.pendingActionProjectionsBySessionId,
      ...initialState.pendingActionProjectionsBySessionId,
    },
  };
}

/**
 * Builds the full default state from the SSR/boot hydration payload, merging
 * per-slice (kanban, turns, settings, ...) so partial payloads never clobber
 * the client's live defaults.
 */
// eslint-disable-next-line max-lines-per-function -- merges every hydrated state slice in one place.
export function mergeInitialState(initialState?: HydrationState): DefaultState {
  if (!initialState) return defaultState;
  const hydration = { ...initialState };
  delete hydration.workflowSessionFocus;
  delete hydration.taskRemoval;
  return {
    ...defaultState,
    ...hydration,
    kanban: { ...defaultState.kanban, ...initialState.kanban },
    kanbanMulti: { ...defaultState.kanbanMulti, ...initialState.kanbanMulti },
    workflows: { ...defaultState.workflows, ...initialState.workflows },
    workspaceContextRead: {
      ...defaultState.workspaceContextRead,
      workspaceId: initialState.workspaces?.activeId ?? null,
      generation: mergeWorkspaceContextGeneration(initialState),
      ...initialState.workspaceContextRead,
      pending: {
        ...defaultState.workspaceContextRead.pending,
        ...initialState.workspaceContextRead?.pending,
      },
      errors: {
        ...defaultState.workspaceContextRead.errors,
        ...initialState.workspaceContextRead?.errors,
      },
      retryAfterMs: {
        ...defaultState.workspaceContextRead.retryAfterMs,
        ...initialState.workspaceContextRead?.retryAfterMs,
      },
      requestIds: {
        ...defaultState.workspaceContextRead.requestIds,
        ...initialState.workspaceContextRead?.requestIds,
      },
    },
    workspaceContextGeneration: mergeWorkspaceContextGeneration(initialState),
    tasks: { ...defaultState.tasks, ...initialState.tasks },
    workspaces: { ...defaultState.workspaces, ...initialState.workspaces },
    workspaceRunningTaskCounts: {
      ...defaultState.workspaceRunningTaskCounts,
      ...initialState.workspaceRunningTaskCounts,
    },
    repositories: { ...defaultState.repositories, ...initialState.repositories },
    repositorySets: { ...defaultState.repositorySets, ...initialState.repositorySets },
    repositoryBranchPolicies: {
      ...defaultState.repositoryBranchPolicies,
      ...initialState.repositoryBranchPolicies,
    },
    repositoryBranches: { ...defaultState.repositoryBranches, ...initialState.repositoryBranches },
    repositoryScripts: { ...defaultState.repositoryScripts, ...initialState.repositoryScripts },
    executors: { ...defaultState.executors, ...initialState.executors },
    settingsAgents: mergeHydratedSettingsAgents(initialState.settingsAgents),
    agentDiscovery: { ...defaultState.agentDiscovery, ...initialState.agentDiscovery },
    availableAgents: { ...defaultState.availableAgents, ...initialState.availableAgents },
    agentProfiles: mergeHydratedAgentProfiles(initialState),
    editors: { ...defaultState.editors, ...initialState.editors },
    prompts: { ...defaultState.prompts, ...initialState.prompts },
    secrets: { ...defaultState.secrets, ...initialState.secrets },
    notificationProviders: {
      ...defaultState.notificationProviders,
      ...initialState.notificationProviders,
    },
    settingsData: { ...defaultState.settingsData, ...initialState.settingsData },
    sleepInhibition: { ...defaultState.sleepInhibition, ...initialState.sleepInhibition },
    userSettings: { ...defaultState.userSettings, ...initialState.userSettings },
    agentProfileRecentUse: mergeAgentProfileRecentUseState(
      defaultState.agentProfileRecentUse,
      initialState.agentProfileRecentUse ?? {},
    ),
    messages: { ...defaultState.messages, ...initialState.messages },
    messagePrompts: mergePromptHistoryState(initialState),
    turns: mergeTurnsState(defaultState.turns, initialState.turns, initialState.taskSessions),
    ...mergeTaskSessionState(initialState),
    sessionAgentctl: { ...defaultState.sessionAgentctl, ...initialState.sessionAgentctl },
    ...mergeWorktreeState(initialState),
    pendingModel: { ...defaultState.pendingModel, ...initialState.pendingModel },
    activeModel: { ...defaultState.activeModel, ...initialState.activeModel },
    taskPlans: { ...defaultState.taskPlans, ...initialState.taskPlans },
    ...mergeAgentReviewArtifacts(initialState),
    queue: { ...defaultState.queue, ...initialState.queue },
    terminal: { ...defaultState.terminal, ...initialState.terminal },
    shell: { ...defaultState.shell, ...initialState.shell },
    processes: { ...defaultState.processes, ...initialState.processes },
    gitStatus: { ...defaultState.gitStatus, ...initialState.gitStatus },
    sessionCommits: { ...defaultState.sessionCommits, ...initialState.sessionCommits },
    gitCheckoutGeneration: {
      ...defaultState.gitCheckoutGeneration,
      ...initialState.gitCheckoutGeneration,
    },
    contextWindow: { ...defaultState.contextWindow, ...initialState.contextWindow },
    agents: { ...defaultState.agents, ...initialState.agents },
    sessionMode: { ...defaultState.sessionMode, ...initialState.sessionMode },
    userShells: mergeUserShellsState(defaultState.userShells, initialState.userShells),
    prepareProgress: { ...defaultState.prepareProgress, ...initialState.prepareProgress },
    launchWarning: { ...defaultState.launchWarning, ...initialState.launchWarning },
    sessionTodos: { ...defaultState.sessionTodos, ...initialState.sessionTodos },
    agentCapabilities: { ...defaultState.agentCapabilities, ...initialState.agentCapabilities },
    sessionModels: { ...defaultState.sessionModels, ...initialState.sessionModels },
    sessionMcpStatus: { ...defaultState.sessionMcpStatus, ...initialState.sessionMcpStatus },
    promptUsage: { ...defaultState.promptUsage, ...initialState.promptUsage },
    usageInvalidation: { ...defaultState.usageInvalidation, ...initialState.usageInvalidation },
    sessionPollMode: { ...defaultState.sessionPollMode, ...initialState.sessionPollMode },
    embeddedVscodeSupport: {
      ...defaultState.embeddedVscodeSupport,
      ...initialState.embeddedVscodeSupport,
    },
    backgroundWork: {
      ...defaultState.backgroundWork,
      ...initialState.backgroundWork,
    },
    ...mergeGitHubState(initialState),
    taskIssues: { ...defaultState.taskIssues, ...initialState.taskIssues },
    pendingPrUrlByTaskId: {
      ...defaultState.pendingPrUrlByTaskId,
      ...initialState.pendingPrUrlByTaskId,
    },
    prWatches: { ...defaultState.prWatches, ...initialState.prWatches },
    reviewWatches: { ...defaultState.reviewWatches, ...initialState.reviewWatches },
    issueWatches: { ...defaultState.issueWatches, ...initialState.issueWatches },
    actionPresets: { ...defaultState.actionPresets, ...initialState.actionPresets },
    prFeedbackCache: { ...defaultState.prFeedbackCache, ...initialState.prFeedbackCache },
    taskCIAutomation: { ...defaultState.taskCIAutomation, ...initialState.taskCIAutomation },
    taskMRAutomation: { ...defaultState.taskMRAutomation, ...initialState.taskMRAutomation },
    ...mergeCodeHostFields(defaultState, initialState),
    jiraIssueWatches: { ...defaultState.jiraIssueWatches, ...initialState.jiraIssueWatches },
    linearIssueWatches: {
      ...defaultState.linearIssueWatches,
      ...initialState.linearIssueWatches,
    },
    office: { ...defaultState.office, ...initialState.office },
    agentProjects: mergeAgentProjectsState(initialState.agentProjects, defaultState.agentProjects),
    needsYouInbox: { ...defaultState.needsYouInbox, ...initialState.needsYouInbox },
    prAttention: { ...defaultState.prAttention, ...initialState.prAttention },
    failedInbox: {
      ...defaultState.failedInbox,
      ...initialState.failedInbox,
      readRevisionByWorkspaceId: {
        ...defaultState.failedInbox.readRevisionByWorkspaceId,
        ...initialState.failedInbox?.readRevisionByWorkspaceId,
      },
    },
    inboxHistory: { ...defaultState.inboxHistory, ...initialState.inboxHistory },
    features: { ...defaultState.features, ...initialState.features },
    auth: { ...defaultState.auth, ...initialState.auth },
    ...mergeSessionHostnamesState(initialState),
    automations: { ...defaultState.automations, ...initialState.automations },
    automationRuns: { ...defaultState.automationRuns, ...initialState.automationRuns },
    system: { ...defaultState.system, ...initialState.system },
    ...mergeUIPanelState(initialState),
  };
}

/** Merge the worktree state fields (worktrees, session worktrees) from hydration state over defaults. */
function mergeWorktreeState(initialState: HydrationState) {
  return {
    worktrees: { ...defaultState.worktrees, ...initialState.worktrees },
    sessionWorktreesBySessionId: {
      ...defaultState.sessionWorktreesBySessionId,
      ...initialState.sessionWorktreesBySessionId,
    },
  };
}

/** Merge the session-hostname resolution fields from hydration state over defaults. */
function mergeSessionHostnamesState(initialState: HydrationState) {
  return {
    sessionHostnames: { ...defaultState.sessionHostnames, ...initialState.sessionHostnames },
    sessionHostnamesEpoch: initialState.sessionHostnamesEpoch ?? defaultState.sessionHostnamesEpoch,
  };
}
function mergeWorkspaceContextGeneration(initialState: HydrationState) {
  return initialState.workspaceContextGeneration ?? defaultState.workspaceContextGeneration;
}

// Split out of mergeInitialState to stay under the per-function line limit —
// these fields are the UI/panel slice of the merge and have no cross-field
// dependencies on the rest of DefaultState.
/** Merge the UI/panel slice fields (panels, quick chat, sidebar views/task prefs, review selection, notification) from hydration state over defaults. */
function mergeUIPanelState(initialState: HydrationState) {
  return {
    previewPanel: { ...defaultState.previewPanel, ...initialState.previewPanel },
    rightPanel: { ...defaultState.rightPanel, ...initialState.rightPanel },
    diffs: { ...defaultState.diffs, ...initialState.diffs },
    connection: { ...defaultState.connection, ...initialState.connection },
    mobileKanban: { ...defaultState.mobileKanban, ...initialState.mobileKanban },
    mobileSession: { ...defaultState.mobileSession, ...initialState.mobileSession },
    tabletSession: { ...defaultState.tabletSession, ...initialState.tabletSession },
    chatInput: { ...defaultState.chatInput, ...initialState.chatInput },
    reviewPRSelection: mergeReviewPRSelectionState(initialState),
    documentPanel: { ...defaultState.documentPanel, ...initialState.documentPanel },
    systemHealth: { ...defaultState.systemHealth, ...initialState.systemHealth },
    quickChat: mergeQuickChatState(initialState),
    sessionFailureNotification: mergeSessionFailureNotification(initialState),
    bottomTerminal: { ...defaultState.bottomTerminal, ...initialState.bottomTerminal },
    sidebarViews: mergeSidebarViewState(initialState),
    sidebarViewsByWorkspace: mapSidebarWorkspaces(
      initialState.userSettings?.sidebarViewsByWorkspace,
      initialState.sidebarViewsByWorkspace,
      initialState.userSettings?.revision,
    ),
    threadViews: mergeThreadViewState(initialState),
    sidebarTaskPrefs: mergeSidebarTaskPrefsState(initialState),
    collapsedSubtaskParents:
      initialState.collapsedSubtaskParents ?? defaultState.collapsedSubtaskParents,
  };
}
