import type { PRAttentionBootSeed } from "@/lib/types/pr-attention";
import type { PRAttentionSliceState } from "./slices/pr-attention/types";
/* eslint-disable max-lines -- AppState keeps the explicit cross-slice store contract in one type. */
import type { ActiveTurnWindowObservation } from "./slices/session/types";
import type { HydrationOptions } from "./hydration/hydrator";
import type {
  Repository,
  Branch,
  RepositoryScript,
  RepositorySet,
  RepositoryBranchPolicy,
  Message,
  TaskPendingAction,
  TaskPendingActionRevision,
  Turn,
  TaskSession,
  WorkspaceRecoveryProjection,
  TaskPlan,
  TaskPlanCommentSnapshot,
  TaskPlanRevision,
  TaskWalkthrough,
} from "@/lib/types/http";
import type { SystemHealthResponse } from "@/lib/types/health";
import type { AgentRuntimeAvailability } from "@/lib/types/agent-runtime";
import type { AgentProfileRecentUseContext } from "@/lib/types/http-agent-profile-recent-use";
import type { SSHReachabilityRecord } from "@/lib/types/http-ssh";
import type {
  TurnProcessGroupListResponse,
  WorkloadOutputChunk,
  WorkloadRunObservation,
} from "@/lib/types/background-work";
import type { SubagentRun } from "@/lib/types/subagent-run";
import type { UISliceActions as UIA } from "./slices/ui/types";
import type * as SettingsSliceTypes from "./slices/settings/types";
import type * as UISliceTypes from "./slices/ui/types";
import type { AgentUpdateJob } from "@/lib/api";
import type { InstallJob, NotificationProvidersUpdate } from "./slices/settings/types";
import type { UserShellScope } from "./user-shell-scope";
import {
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
  defaultEnvironmentSetupState,
  defaultAuthState,
  defaultAutomationsState,
  defaultCoordinatorsState,
  defaultSystemState,
  defaultPluginsState,
  defaultReviewState,
  defaultNeedsYouInboxState,
  defaultFailedInboxState,
  defaultPreviewFeedbackState,
  defaultInboxHistoryState,
} from "./slices";
import type {
  WorkspaceState,
  ExecutorsState,
  SettingsAgentsState,
  AgentDiscoveryState,
  AvailableAgentsState,
  AgentProfilesState,
  EditorsState,
  PromptsState,
  SecretsState,
  SettingsDataState,
  SleepInhibitionStoreState,
  UserSettingsState,
  AgentProfileRecentUseState,
  AgentProfileRecentUseRecord,
  ProcessStatusEntry,
  Worktree,
  GitStatusEntry,
  SessionCommit,
  ContextWindowEntry,
  SessionAgentctlStatus,
  PreviewStage,
  PreviewViewMode,
  PreviewDevicePreset,
  ConnectionState,
  KanbanSlice,
  NeedsYouInboxBootSeed,
} from "./slices";
import type { TaskOverviewSlice } from "./slices/task-overview-types";
import type { AgentSubscriptionsSlice } from "./slices/agent-subscriptions/agent-subscriptions-slice";
import type { AppStateExtraActions } from "./app-state-extra-actions";
import type { TurnChangeSetSummary } from "@/lib/types/turn-changes";
import type { AgentProjectsSlice } from "./slices/agent-projects/types";
import type { EnvironmentSetupSlice } from "./slices/environment-setup/types";
import type { GitStatusRefreshState } from "./slices/session-runtime/types";
import type {
  ConfigurationFeedbackActions,
  ConfigurationFeedbackState,
} from "./slices/session-runtime/session-configuration-feedback";
import type {
  AvailableCommand,
  SessionModeEntry,
  AgentCapabilitiesEntry,
  SessionModelEntry,
  ConfigOptionEntry,
  PromptUsageEntry,
  SessionPollMode,
  TodoEntry,
  UserShellInfo,
} from "./slices/session-runtime/types";
import type {
  QueueMeta,
  QueueMetaUpdateOptions,
  QueueOperationToken,
  QueuedMessage,
  TaskSessionHydrationEpoch,
} from "./slices/session/types";
// Combined AppState type
export type AppState = KanbanSlice & {
  // Workspace slice
  workspaces: (typeof defaultWorkspaceState)["workspaces"];
  workspaceRunningTaskCounts: (typeof defaultWorkspaceState)["workspaceRunningTaskCounts"];
  repositories: (typeof defaultWorkspaceState)["repositories"];
  repositorySets: (typeof defaultWorkspaceState)["repositorySets"];
  repositoryBranchPolicies: (typeof defaultWorkspaceState)["repositoryBranchPolicies"];
  repositoryBranches: (typeof defaultWorkspaceState)["repositoryBranches"];
  repositoryScripts: (typeof defaultWorkspaceState)["repositoryScripts"];

  // Settings slice
  executors: (typeof defaultSettingsState)["executors"];
  settingsAgents: (typeof defaultSettingsState)["settingsAgents"];
  agentDiscovery: (typeof defaultSettingsState)["agentDiscovery"];
  availableAgents: (typeof defaultSettingsState)["availableAgents"];
  agentProfiles: (typeof defaultSettingsState)["agentProfiles"];
  installJobs: (typeof defaultSettingsState)["installJobs"];
  updateJobs: (typeof defaultSettingsState)["updateJobs"];
  runtimeUpdateBatch: (typeof defaultSettingsState)["runtimeUpdateBatch"];
  agentRuntimeUpdates: (typeof defaultSettingsState)["agentRuntimeUpdates"];
  editors: (typeof defaultSettingsState)["editors"];
  prompts: (typeof defaultSettingsState)["prompts"];
  secrets: (typeof defaultSettingsState)["secrets"];
  sprites: (typeof defaultSettingsState)["sprites"];
  notificationProviders: (typeof defaultSettingsState)["notificationProviders"];
  settingsData: (typeof defaultSettingsState)["settingsData"];
  sleepInhibition: (typeof defaultSettingsState)["sleepInhibition"];
  userSettings: (typeof defaultSettingsState)["userSettings"];
  agentProfileRecentUse: (typeof defaultSettingsState)["agentProfileRecentUse"];
  repositoryRecentUse: (typeof defaultSettingsState)["repositoryRecentUse"];
  sshReachability: (typeof defaultSettingsState)["sshReachability"];

  // Session slice
  messages: (typeof defaultSessionState)["messages"];
  messagePrompts: (typeof defaultSessionState)["messagePrompts"];
  turns: (typeof defaultSessionState)["turns"];
  turnChanges: (typeof defaultSessionState)["turnChanges"];
  taskSessions: (typeof defaultSessionState)["taskSessions"];
  taskSessionsByTask: (typeof defaultSessionState)["taskSessionsByTask"];
  pendingActionProjectionsBySessionId: (typeof defaultSessionState)["pendingActionProjectionsBySessionId"];
  sessionAgentctl: (typeof defaultSessionState)["sessionAgentctl"];
  worktrees: (typeof defaultSessionState)["worktrees"];
  sessionWorktreesBySessionId: (typeof defaultSessionState)["sessionWorktreesBySessionId"];
  pendingModel: (typeof defaultSessionState)["pendingModel"];
  activeModel: (typeof defaultSessionState)["activeModel"];
  taskPlans: (typeof defaultSessionState)["taskPlans"];
  walkthroughs: (typeof defaultSessionState)["walkthroughs"];
  queue: (typeof defaultSessionState)["queue"];

  // Session Runtime slice
  terminal: (typeof defaultSessionRuntimeState)["terminal"];
  shell: (typeof defaultSessionRuntimeState)["shell"];
  processes: (typeof defaultSessionRuntimeState)["processes"];
  gitStatus: (typeof defaultSessionRuntimeState)["gitStatus"];
  gitStatusDisplay: (typeof defaultSessionRuntimeState)["gitStatusDisplay"];
  environmentIdBySessionId: (typeof defaultSessionRuntimeState)["environmentIdBySessionId"];
  sessionCommits: (typeof defaultSessionRuntimeState)["sessionCommits"];
  gitCheckoutGeneration: (typeof defaultSessionRuntimeState)["gitCheckoutGeneration"];
  contextWindow: (typeof defaultSessionRuntimeState)["contextWindow"];
  agents: (typeof defaultSessionRuntimeState)["agents"];
  availableCommands: (typeof defaultSessionRuntimeState)["availableCommands"];
  sessionMode: (typeof defaultSessionRuntimeState)["sessionMode"];
  userShells: (typeof defaultSessionRuntimeState)["userShells"];
  prepareProgress: (typeof defaultSessionRuntimeState)["prepareProgress"];
  launchWarning: (typeof defaultSessionRuntimeState)["launchWarning"];
  sessionTodos: (typeof defaultSessionRuntimeState)["sessionTodos"];
  agentCapabilities: (typeof defaultSessionRuntimeState)["agentCapabilities"];
  sessionModels: (typeof defaultSessionRuntimeState)["sessionModels"];
  sessionMcpStatus: (typeof defaultSessionRuntimeState)["sessionMcpStatus"];
  promptUsage: (typeof defaultSessionRuntimeState)["promptUsage"];
  usageInvalidation: (typeof defaultSessionRuntimeState)["usageInvalidation"];
  sessionPollMode: (typeof defaultSessionRuntimeState)["sessionPollMode"];
  embeddedVscodeSupport: (typeof defaultSessionRuntimeState)["embeddedVscodeSupport"];
  workspaceRootFiles: (typeof defaultSessionRuntimeState)["workspaceRootFiles"];
  workspaceIgnoredFiles: (typeof defaultSessionRuntimeState)["workspaceIgnoredFiles"];
  backgroundWork: (typeof defaultSessionRuntimeState)["backgroundWork"];
  subagents: (typeof defaultSessionRuntimeState)["subagents"];

  // GitHub slice
  githubStatus: (typeof defaultGitHubState)["githubStatus"];
  githubAppRegistrations: (typeof defaultGitHubState)["githubAppRegistrations"];
  taskPRs: (typeof defaultGitHubState)["taskPRs"];
  taskIssues: (typeof defaultGitHubState)["taskIssues"];
  pendingPrUrlByTaskId: (typeof defaultGitHubState)["pendingPrUrlByTaskId"];
  prWatches: (typeof defaultGitHubState)["prWatches"];
  reviewWatches: (typeof defaultGitHubState)["reviewWatches"];
  issueWatches: (typeof defaultGitHubState)["issueWatches"];
  actionPresets: (typeof defaultGitHubState)["actionPresets"];
  prFeedbackCache: (typeof defaultGitHubState)["prFeedbackCache"];
  taskCIAutomation: (typeof defaultGitHubState)["taskCIAutomation"];

  // GitLab slice
  taskMRs: (typeof defaultGitLabState)["taskMRs"];
  gitlabReviewWatches: (typeof defaultGitLabState)["gitlabReviewWatches"];
  gitlabIssueWatches: (typeof defaultGitLabState)["gitlabIssueWatches"];
  gitlabMRWatches: (typeof defaultGitLabState)["gitlabMRWatches"];
  gitlabActionPresets: (typeof defaultGitLabState)["gitlabActionPresets"];
  gitlabStatus: (typeof defaultGitLabState)["gitlabStatus"];
  taskMRAutomation: (typeof defaultGitLabState)["taskMRAutomation"];

  // JIRA slice
  jiraIssueWatches: (typeof defaultJiraState)["jiraIssueWatches"];

  // Linear slice
  linearIssueWatches: (typeof defaultLinearState)["linearIssueWatches"];

  // Office slice
  office: (typeof defaultOfficeState)["office"];

  // Environment setup slice
  environmentSetup: (typeof defaultEnvironmentSetupState)["environmentSetup"];

  // Feature flags slice
  features: (typeof defaultFeaturesState)["features"];

  // Auth slice (actions merged via AuthSliceActions intersection on AppState)
  auth: (typeof defaultAuthState)["auth"];
  sessionHostnames: (typeof defaultAuthState)["sessionHostnames"];
  sessionHostnamesEpoch: (typeof defaultAuthState)["sessionHostnamesEpoch"];

  // Automations slice
  automations: (typeof defaultAutomationsState)["automations"];
  automationRuns: (typeof defaultAutomationsState)["automationRuns"];

  // Coordinators slice
  coordinators: (typeof defaultCoordinatorsState)["coordinators"];

  // System slice (actions merged via SystemSliceActions intersection on AppState)
  system: (typeof defaultSystemState)["system"];
  agentRuntime: AgentRuntimeAvailability | null;

  // Plugins slice (actions merged via PluginsSliceActions intersection on AppState)
  plugins: (typeof defaultPluginsState)["plugins"];
  themeInventory: (typeof defaultPluginsState)["themeInventory"];
  themeInventoryStatus: (typeof defaultPluginsState)["themeInventoryStatus"];
  themeDefinitions: (typeof defaultPluginsState)["themeDefinitions"];
  themeError: string | null;

  // Review slice (actions merged via ReviewSliceActions intersection on AppState)
  taskReview: (typeof defaultReviewState)["taskReview"];

  // Needs-you Inbox slice (actions merged via NeedsYouInboxSliceActions
  // intersection on AppState)
  needsYouInbox: (typeof defaultNeedsYouInboxState)["needsYouInbox"];
  prAttention: PRAttentionSliceState["prAttention"];

  // Failed Inbox slice (actions merged via FailedInboxSliceActions
  // intersection on AppState)
  failedInbox: (typeof defaultFailedInboxState)["failedInbox"];

  // Task-owned pending feedback captured from rendered previews.
  previewFeedback: (typeof defaultPreviewFeedbackState)["previewFeedback"];

  // Inbox History slice (actions merged via InboxHistorySliceActions
  // intersection on AppState)
  inboxHistory: (typeof defaultInboxHistoryState)["inboxHistory"];

  // UI slice
  previewPanel: (typeof defaultUIState)["previewPanel"];
  rightPanel: (typeof defaultUIState)["rightPanel"];
  diffs: (typeof defaultUIState)["diffs"];
  connection: (typeof defaultUIState)["connection"];
  mobileKanban: (typeof defaultUIState)["mobileKanban"];
  mobileSession: (typeof defaultUIState)["mobileSession"];
  tabletSession: (typeof defaultUIState)["tabletSession"];
  chatInput: (typeof defaultUIState)["chatInput"];
  transcriptAutoScroll: (typeof defaultUIState)["transcriptAutoScroll"];
  reviewPRSelection: (typeof defaultUIState)["reviewPRSelection"];
  documentPanel: (typeof defaultUIState)["documentPanel"];
  systemHealth: (typeof defaultUIState)["systemHealth"];
  quickChat: (typeof defaultUIState)["quickChat"];
  sessionFailureNotification: (typeof defaultUIState)["sessionFailureNotification"];
  taskDeletedNotification: (typeof defaultUIState)["taskDeletedNotification"];
  updateAvailableNotification: (typeof defaultUIState)["updateAvailableNotification"];
  updateAvailableNotificationQueue: (typeof defaultUIState)["updateAvailableNotificationQueue"];
  bottomTerminal: (typeof defaultUIState)["bottomTerminal"];
  directoryBrowserShowHidden: (typeof defaultUIState)["directoryBrowserShowHidden"];
  sidebarViews: (typeof defaultUIState)["sidebarViews"];
  sidebarViewsByWorkspace: (typeof defaultUIState)["sidebarViewsByWorkspace"];
  threadViews: (typeof defaultUIState)["threadViews"];
  collapsedSubtaskParents: (typeof defaultUIState)["collapsedSubtaskParents"];
  kanbanPreviewedTaskId: (typeof defaultUIState)["kanbanPreviewedTaskId"];
  sidebarTaskPrefs: (typeof defaultUIState)["sidebarTaskPrefs"];
  appSidebar: (typeof defaultUIState)["appSidebar"];
  settingsMenu: (typeof defaultUIState)["settingsMenu"];
  imagePreviewsExpandedByDefault: (typeof defaultUIState)["imagePreviewsExpandedByDefault"];
  richOutputMotion: (typeof defaultUIState)["richOutputMotion"];
  chatMotion: (typeof defaultUIState)["chatMotion"];
  acknowledgedAgentErrors: (typeof defaultUIState)["acknowledgedAgentErrors"];
  dismissedAgentErrors: (typeof defaultUIState)["dismissedAgentErrors"];
  environmentApplyPending: (typeof defaultUIState)["environmentApplyPending"];
  environmentFreshnessBySession: (typeof defaultUIState)["environmentFreshnessBySession"];

  // Actions from all slices
  hydrate: (state: HydrationState, options?: HydrationOptions) => void;
  setActiveWorkspace: (workspaceId: string | null) => void;
  setWorkspaces: (workspaces: WorkspaceState["items"]) => void;
  applyWorkspaceRunningTaskCounts: (
    rows: import("@/lib/types/workspace-running-counts").WorkspaceRunningTaskCountRow[],
    expected: import("@/lib/state/slices/workspace/workspace-running-counts").WorkspaceRunningTaskCountsRequest,
  ) => boolean;
  invalidateWorkspaceRunningTaskCounts: (workspaceId?: string) => void;
  markWorkspaceRunningTaskCountsUnavailable: (
    expected: import("@/lib/state/slices/workspace/workspace-running-counts").WorkspaceRunningTaskCountsRequest,
  ) => boolean;
  resetWorkspaceRunningTaskCounts: () => void;
  adjustWorkspacePickerSurfaceCount: (delta: 1 | -1) => void;
  adjustWorkspaceOverviewSurfaceCount: (delta: 1 | -1) => void;
  setExecutors: (executors: ExecutorsState["items"]) => void;
  setSettingsAgents: (agents: SettingsAgentsState["items"]) => void;
  setAgentDiscovery: (agents: AgentDiscoveryState["items"]) => void;
  setAgentDiscoveryLoading: (loading: boolean) => void;
  setAvailableAgents: (
    agents: AvailableAgentsState["items"],
    tools?: AvailableAgentsState["tools"],
  ) => void;
  setAvailableAgentsLoading: (loading: boolean) => void;
  applyAgentListSnapshot: SettingsSliceTypes.SettingsSliceActions["applyAgentListSnapshot"];
  acceptAgentProfileOrder: SettingsSliceTypes.SettingsSliceActions["acceptAgentProfileOrder"];
  setAgentProfileOrder: SettingsSliceTypes.SettingsSliceActions["setAgentProfileOrder"];
  setAgentProfileOrderIntent: SettingsSliceTypes.SettingsSliceActions["setAgentProfileOrderIntent"];
  setAgentProfiles: (profiles: AgentProfilesState["items"]) => void;
  setInstallJobs: SettingsSliceTypes.SettingsSliceActions["setInstallJobs"];
  upsertInstallJob: (job: InstallJob) => void;
  appendInstallOutput: (agentName: string, chunk: string) => void;
  clearInstallJob: (agentName: string) => void;
  setAgentUpdateJobs: (jobs: AgentUpdateJob[]) => void;
  setAgentRuntimeUpdateStatuses: SettingsSliceTypes.SettingsSliceActions["setAgentRuntimeUpdateStatuses"];
  setAgentRuntimeUpdateLoading: SettingsSliceTypes.SettingsSliceActions["setAgentRuntimeUpdateLoading"];
  upsertAgentUpdateJob: (job: AgentUpdateJob) => void;
  appendAgentUpdateOutput: (agentName: string, jobId: string, chunk: string) => void;
  clearAgentUpdateJob: (agentName: string) => void;
  setRuntimeUpdateBatch: SettingsSliceTypes.SettingsSliceActions["setRuntimeUpdateBatch"];
  setSSHReachability: (record: SSHReachabilityRecord) => void;
  setRepositories: (workspaceId: string, repositories: Repository[]) => void;
  upsertRepository: (workspaceId: string, repository: Repository) => void;
  setRepositoriesLoading: (workspaceId: string, loading: boolean) => void;
  setRepositoryBranches: (
    repositoryId: string,
    branches: Branch[],
    meta?: { fetchedAt?: string; fetchError?: string },
  ) => void;
  setRepositoryBranchesLoading: (repositoryId: string, loading: boolean) => void;
  setRepositoryBranchesFetchError: (repositoryId: string, error: string | undefined) => void;
  setRepositoryScripts: (repositoryId: string, scripts: RepositoryScript[]) => void;
  setRepositoryScriptsLoading: (repositoryId: string, loading: boolean) => void;
  clearRepositoryScripts: (repositoryId: string) => void;
  invalidateRepositories: (workspaceId: string) => void;
  setRepositorySets: (
    workspaceId: string,
    sets: RepositorySet[],
    expectedRevision?: number,
  ) => void;
  setRepositorySetsLoading: (workspaceId: string, loading: boolean) => void;
  upsertRepositorySet: (workspaceId: string, set: RepositorySet) => void;
  removeRepositorySet: (workspaceId: string, setId: string) => void;
  invalidateRepositorySets: (workspaceId: string) => void;
  setRepositoryBranchPolicies: (
    repositoryId: string,
    policies: RepositoryBranchPolicy[],
    expectedRevision?: number,
  ) => void;
  setRepositoryBranchPoliciesLoading: (repositoryId: string, loading: boolean) => void;
  upsertRepositoryBranchPolicy: (policy: RepositoryBranchPolicy) => void;
  removeRepositoryBranchPolicy: (repositoryId: string, policyId: string) => void;
  setSettingsData: (next: Partial<SettingsDataState>) => void;
  setEditors: (editors: EditorsState["items"], folderOpeningAvailable?: boolean) => void;
  setEditorsLoading: (loading: boolean) => void;
  setPrompts: (prompts: PromptsState["items"]) => void;
  setPromptsLoading: (loading: boolean) => void;
  setSecrets: (items: SecretsState["items"]) => void;
  setSecretsLoading: (loading: boolean) => void;
  addSecret: (item: import("@/lib/types/http-secrets").SecretListItem) => void;
  updateSecret: (item: import("@/lib/types/http-secrets").SecretListItem) => void;
  removeSecret: (id: string) => void;
  setSpritesStatus: SettingsSliceTypes.SettingsSliceActions["setSpritesStatus"];
  setSpritesInstances: SettingsSliceTypes.SettingsSliceActions["setSpritesInstances"];
  setSpritesLoading: SettingsSliceTypes.SettingsSliceActions["setSpritesLoading"];
  setSpritesSecretId: SettingsSliceTypes.SettingsSliceActions["setSpritesSecretId"];
  beginSpritesLoad: SettingsSliceTypes.SettingsSliceActions["beginSpritesLoad"];
  setSpritesSnapshot: SettingsSliceTypes.SettingsSliceActions["setSpritesSnapshot"];
  setSpritesLoadFailed: SettingsSliceTypes.SettingsSliceActions["setSpritesLoadFailed"];
  removeSpritesInstance: SettingsSliceTypes.SettingsSliceActions["removeSpritesInstance"];
  setNotificationProviders: (state: NotificationProvidersUpdate) => void;
  setAppriseAvailable: (available: boolean) => void;
  setNotificationProvidersLoading: (loading: boolean) => void;
  setSleepInhibition: (response: NonNullable<SleepInhibitionStoreState["response"]>) => void;
  setSleepInhibitionLoading: (loading: boolean) => void;
  setSleepInhibitionError: (error: boolean) => void;
  setUserSettings: (settings: UserSettingsState) => void;
  setAgentProfileRecentUse: (state: AgentProfileRecentUseState) => void;
  applyAgentProfileRecentUse: (
    context: AgentProfileRecentUseContext,
    record: AgentProfileRecentUseRecord,
  ) => void;
  setRepositoryRecentUse: SettingsSliceTypes.SettingsSliceActions["setRepositoryRecentUse"];
  applyRepositoryRecentUse: SettingsSliceTypes.SettingsSliceActions["applyRepositoryRecentUse"];
  setTerminalOutput: (terminalId: string, data: string) => void;
  appendShellOutput: (sessionId: string, data: string) => void;
  setShellStatus: (
    sessionId: string,
    status: { available: boolean; running?: boolean; shell?: string; cwd?: string },
  ) => void;
  clearShellOutput: (sessionId: string) => void;
  appendProcessOutput: (processId: string, data: string) => void;
  setWorkspaceRootFiles: import("./slices/session-runtime/types").SessionRuntimeSliceActions["setWorkspaceRootFiles"];
  setWorkspaceIgnoredFiles: (
    environmentId: string,
    listing: import("@/lib/types/workspace-files").WorkspaceIgnoredListing,
  ) => void;
  upsertProcessStatus: (status: ProcessStatusEntry) => void;
  clearProcessOutput: (processId: string) => void;
  setActiveProcess: (sessionId: string, processId: string) => void;
  setSessionMCPStatus: (
    sessionId: string,
    history: import("./slices/session-runtime/types").MCPAttachmentHistory,
  ) => void;
  setPreviewOpen: (sessionId: string, open: boolean) => void;
  togglePreviewOpen: (sessionId: string) => void;
  setPreviewView: (sessionId: string, view: PreviewViewMode) => void;
  setPreviewDevice: (sessionId: string, device: PreviewDevicePreset) => void;
  setPreviewStage: (sessionId: string, stage: PreviewStage) => void;
  setPreviewUrl: (sessionId: string, url: string) => void;
  setPreviewUrlDraft: (sessionId: string, url: string) => void;
  setRightPanelActiveTab: (sessionId: string, tab: string) => void;
  setConnectionStatus: (status: ConnectionState["status"], error?: string | null) => void;
  setConnectionIssueSeverity: (
    severity: import("@/lib/types/connection").ConnectionIssueSeverity,
  ) => void;
  setMobileKanbanActiveStep: (workflowId: string, stepId: string) => void;
  setMobileKanbanMenuOpen: (open: boolean) => void;
  setMobileKanbanSearchOpen: (open: boolean) => void;
  setMobileKanbanFocusedWorkflow: (workflowId: string | null) => void;
  setMobileKanbanFollowedTask: (
    followedTask: import("./slices/ui/types").MobileKanbanFollowedTask | null,
  ) => void;
  setMobileSessionPanel: (sessionId: string, panel: UISliceTypes.MobileSessionPanel) => void;
  setTabletSessionTab: UIA["setTabletSessionTab"];
  setMobileSessionReview: (sessionId: string, mrKey: string | null) => void;
  setMobileSessionTaskSwitcherOpen: (open: boolean) => void;
  setPlanMode: (sessionId: string, enabled: boolean) => void;
  setCancelTurnPending: UIA["setCancelTurnPending"];
  setTranscriptAutoScrollEnabled: UIA["setTranscriptAutoScrollEnabled"];
  setDirectoryBrowserShowHidden: UIA["setDirectoryBrowserShowHidden"];
  setTranscriptScrollTop: UIA["setTranscriptScrollTop"];
  setReviewPRSelection: UIA["setReviewPRSelection"];
  setActiveDocument: (sessionId: string, doc: UISliceTypes.ActiveDocument | null) => void;
  setSystemHealth: (response: SystemHealthResponse) => void;
  setSystemHealthLoading: (loading: boolean) => void;
  invalidateSystemHealth: () => void;
  setAgentRuntime: (snapshot: AgentRuntimeAvailability | null) => void;
  openQuickChat: UIA["openQuickChat"];
  addQuickChatSession: UIA["addQuickChatSession"];
  reuseOrCreateQuickTerminal: UIA["reuseOrCreateQuickTerminal"];
  createQuickTerminal: UIA["createQuickTerminal"];
  updateQuickTerminal: UIA["updateQuickTerminal"];
  activateQuickTerminal: UIA["activateQuickTerminal"];
  removeQuickTerminal: UIA["removeQuickTerminal"];
  syncQuickChatSessions: UIA["syncQuickChatSessions"];
  syncQuickTerminalTabs: UIA["syncQuickTerminalTabs"];
  upsertQuickChatSessionFromEvent: UIA["upsertQuickChatSessionFromEvent"];
  removeQuickChatSessionsForTask: UIA["removeQuickChatSessionsForTask"];
  markQuickChatUnseenIdle: UIA["markQuickChatUnseenIdle"];
  clearQuickChatUnseenIdle: UIA["clearQuickChatUnseenIdle"];
  recordQuickChatSettled: UIA["recordQuickChatSettled"];
  removeQuickChatSession: UIA["removeQuickChatSession"];
  setQuickChatTabOrder: UIA["setQuickChatTabOrder"];
  clearQuickChatTabOrder: UIA["clearQuickChatTabOrder"];
  setQuickChatTabOrderSyncState: UIA["setQuickChatTabOrderSyncState"];
  closeQuickChat: () => void;
  closeQuickChatSession: (sessionId: string) => void;
  setActiveQuickChatSession: (sessionId: string, workspaceId: string) => void;
  renameQuickChatSession: (sessionId: string, name: string) => void;
  setSessionFailureNotification: (n: UISliceTypes.SessionFailureNotification | null) => void;
  setTaskDeletedNotification: (n: UISliceTypes.TaskDeletedNotification | null) => void;
  setUpdateAvailableNotification: (n: UISliceTypes.UpdateAvailableNotification | null) => void;
  toggleBottomTerminal: () => void;
  openBottomTerminalWithCommand: (command: string) => void;
  clearBottomTerminalCommand: () => void;
  setMessages: (
    sessionId: string,
    messages: Message[],
    meta?: {
      historyInitialized?: boolean;
      hasMore?: boolean;
      oldestCursor?: string | null;
    },
  ) => void;
  /** Adds a message to a session, merging fields when the message already exists. */
  addMessage: (message: Message) => void;
  mergeMessages: (
    sessionId: string,
    messages: Message[],
    meta?: {
      historyInitialized?: boolean;
      hasMore?: boolean;
      oldestCursor?: string | null;
    },
  ) => void;
  /** Upserts a turn row, rejecting stale updates (see shouldApplyTurnUpdate). */
  addTurn: (turn: Turn) => void;
  claimEmptyTurnNotice: import("./slices/session/types").SessionSliceActions["claimEmptyTurnNotice"];
  mergeTurnChangePage: (
    sessionId: string,
    summaries: TurnChangeSetSummary[],
    page: { offset: number; nextOffset?: number },
  ) => void;
  mergeTurnChangeSummary: (sessionId: string, summary: TurnChangeSetSummary) => void;
  markTurnChangesLoaded: (sessionId: string, nextOffset: number | undefined) => void;
  /** Merges a complete REST snapshot and reconciles its marker atomically. */
  mergeTurnsSnapshot: (
    sessionId: string,
    turns: Turn[],
    hydrationEpoch: number,
    options?: { replace?: boolean },
  ) => void;
  /** Merges turn rows covered by one retained message window. */
  mergeTurnsWindow: (
    sessionId: string,
    turns: Turn[],
    coverage: { message_ids: string[]; active_turn_id: string | null },
    hydrationEpoch: number,
    observationAtRequestStart?: ActiveTurnWindowObservation,
  ) => void;
  completeTurn: import("./slices/session/types").SessionSliceActions["completeTurn"];
  /** Marks a turn as the session's active turn (or null to clear it). */
  setActiveTurn: (sessionId: string, turnId: string | null) => void;
  /** Reconciles the active-turn marker after REST hydration, epoch-guarded. */
  reconcileActiveTurnAfterHydration: (sessionId: string, hydrationEpoch: number) => void;
  /** Records that the session's full persisted turn history is in the store. */
  markTurnsLoaded: (sessionId: string) => void;
  updateMessage: (message: Message) => void;
  updateMessages: (messages: Message[]) => void;
  removeMessage: (sessionId: string, messageId: string) => void;
  prependMessages: (
    sessionId: string,
    messages: Message[],
    meta?: {
      historyInitialized?: boolean;
      hasMore?: boolean;
      oldestCursor?: string | null;
    },
  ) => void;
  setMessagesMetadata: (
    sessionId: string,
    meta: {
      historyInitialized?: boolean;
      hasMore?: boolean;
      isLoading?: boolean;
      isLoadingMore?: boolean;
      oldestCursor?: string | null;
    },
  ) => void;
  setMessagesLoading: (sessionId: string, loading: boolean) => void;
  replacePromptMessages: (
    sessionId: string,
    messages: Message[],
    meta?: { hasMore?: boolean; oldestCursor?: string | null },
  ) => void;
  prependPromptMessages: (
    sessionId: string,
    messages: Message[],
    meta?: { hasMore?: boolean; oldestCursor?: string | null },
  ) => void;
  installAuthoritativePromptMessages: (
    sessionId: string,
    messages: Message[],
    meta: { hasMore: boolean; oldestCursor: string | null },
  ) => void;
  setPromptMessagesLoading: (sessionId: string, loading: boolean) => void;
  setPromptMessagesLoadingMore: (sessionId: string, loading: boolean) => void;
  setTaskSession: (
    session: TaskSession,
    hydrationEpochAtRequestStart?: TaskSessionHydrationEpoch,
  ) => void;
  updateSessionReadCursor: (sessionId: string, lastReadMessageId: string) => void;
  setTaskSessionPendingAction: (
    sessionId: string,
    pendingAction: TaskPendingAction | null,
    revision?: TaskPendingActionRevision,
    taskId?: string,
  ) => void;
  setWorkspaceRecoveryProjection: (
    sessionIds: string[],
    projection: WorkspaceRecoveryProjection,
  ) => void;
  removeTaskSession: (taskId: string, sessionId: string, options?: { confirmed?: boolean }) => void;
  setTaskSessionsForTask: (
    taskId: string,
    sessions: TaskSession[],
    hydrationEpochsAtRequestStart: Readonly<Record<string, TaskSessionHydrationEpoch>>,
    fetchedSessionIds?: ReadonlySet<string>,
  ) => void;
  upsertTaskSessionFromEvent: (taskId: string, session: TaskSession) => void;
  setTaskSessionsLoading: (taskId: string, loading: boolean) => void;
  setTaskSessionsError: (taskId: string, error: string | null) => void;
  setSessionAgentctlStatus: (sessionId: string, status: SessionAgentctlStatus) => void;
  setWorktree: (worktree: Worktree) => void;
  setSessionWorktrees: (sessionId: string, worktreeIds: string[]) => void;
  setGitStatus: (sessionId: string, gitStatus: GitStatusEntry) => boolean;
  setGitStatusRefresh: (
    taskEnvironmentId: string,
    repositoryName: string | undefined,
    refresh: GitStatusRefreshState | null,
  ) => void;
  clearGitStatus: (sessionId: string) => void;
  clearGitRepositoryStatus: (
    sessionId: string,
    environmentId: string,
    repositoryName: string,
  ) => void;
  clearLegacyGitStatusEntry: (sessionId: string) => void;
  invalidateGitStatusInventory: (sessionId: string) => void;
  reconcileGitStatusInventory: (
    environmentId: string,
    generation: number,
    scopes: readonly string[],
  ) => boolean;
  registerSessionEnvironment: (sessionId: string, environmentId: string) => void;
  setSessionCommits: (
    sessionId: string,
    commits: SessionCommit[],
    opts?: { allowEmpty?: boolean },
  ) => void;
  setSessionCommitsLoading: (sessionId: string, loading: boolean) => void;
  addSessionCommit: (sessionId: string, commit: SessionCommit) => void;
  clearSessionCommits: (sessionId: string) => void;
  bumpSessionCommitsRefetch: (sessionId: string) => void;
  bumpEnvironmentCommitsRefetch: (environmentId: string) => void;
  bumpSessionGitCheckoutGeneration: (sessionId: string, repositoryName?: string) => void;
  setContextWindow: (sessionId: string, contextWindow: ContextWindowEntry) => void;
  clearContextWindow: (sessionId: string) => void;
  bumpAgentProfilesVersion: () => void;
  setPendingModel: (sessionId: string, modelId: string) => void;
  clearPendingModel: (sessionId: string) => void;
  setActiveModel: (sessionId: string, modelId: string) => void;
  clearActiveModel: (sessionId: string) => void;
  // Task plan actions
  beginTaskPlanRead: (taskId: string) => symbol;
  finishTaskPlanRead: (
    taskId: string,
    token: symbol,
    plan?: TaskPlan | null,
    markSeen?: boolean,
  ) => boolean;
  setTaskPlan: (taskId: string, plan: TaskPlan | null) => void;
  setTaskPlanLoading: (taskId: string, loading: boolean) => void;
  setTaskPlanSaving: (taskId: string, saving: boolean) => void;
  setTaskPlanComments: (taskId: string, snapshot: TaskPlanCommentSnapshot) => void;
  setTaskPlanCommentsLoading: (taskId: string, loading: boolean) => void;
  setTaskPlanCommentsError: (taskId: string, error?: string) => void;
  setTaskPlanCommentMigrationState: (
    taskId: string,
    state: import("./slices/session/types").PlanCommentMigrationState,
  ) => void;
  clearTaskPlan: (taskId: string) => void;
  markTaskPlanSeen: (taskId: string) => void;
  // Plan revision actions
  setPlanRevisions: (taskId: string, revisions: TaskPlanRevision[]) => void;
  upsertPlanRevision: (taskId: string, revision: TaskPlanRevision) => void;
  setPlanRevisionsLoading: (taskId: string, loading: boolean) => void;
  cachePlanRevisionContent: (revisionId: string, content: string) => void;
  // Plan revision preview + compare actions
  setPreviewRevision: (taskId: string, revisionId: string | null) => void;
  toggleComparePair: (taskId: string, revisionId: string) => void;
  clearComparePair: (taskId: string) => void;
  // Walkthrough actions
  setWalkthrough: (taskId: string, walkthrough: TaskWalkthrough | null) => void;
  setWalkthroughActiveStep: (taskId: string, stepIndex: number) => void;
  markWalkthroughSeen: (taskId: string) => void;
  // Queue actions
  setQueueEntries: (
    sessionId: string,
    entries: QueuedMessage[],
    meta: QueueMeta,
    options?: QueueMetaUpdateOptions,
  ) => void;
  removeQueueEntry: (sessionId: string, entryId: string) => void;
  beginQueueOperation: (
    sessionId: string,
    sessionIncarnationId: string,
  ) => QueueOperationToken | null;
  finishQueueOperation: (sessionId: string, token: QueueOperationToken) => void;
  clearQueueStatus: (sessionId: string) => void;
  // Available commands actions
  setAvailableCommands: (sessionId: string, commands: AvailableCommand[]) => void;
  clearAvailableCommands: (sessionId: string) => void;
  // Session mode actions
  setSessionMode: (
    sessionId: string,
    modeId: string,
    availableModes?: SessionModeEntry[],
    requestedModeId?: string,
    settingsPolicy?: "provider_restored" | "strict",
  ) => void;
  clearSessionMode: (sessionId: string) => void;
  // Agent capabilities actions
  setAgentCapabilities: (sessionId: string, caps: AgentCapabilitiesEntry) => void;
  // Session models actions
  setSessionModels: (
    sessionId: string,
    data: {
      currentModelId: string;
      models: SessionModelEntry[];
      configOptions: ConfigOptionEntry[];
      configOptionsSettled?: boolean;
      /** Provider-reported config values from the last settled snapshot. */
      confirmedConfigOptions?: Record<string, string>;
      confirmedConfigOptionsExecutionId?: string;
      pendingConfirmedConfigOptions?: {
        executionId: string;
        values: Record<string, string>;
      };
      configBaseline?: Record<string, string>;
      settingsPolicy?: "provider_restored";
      /** Set when the session started on the profile's fallback model. */
      fallbackModel?: string;
    },
  ) => void;
  invalidateConfirmedConfigOptions: (sessionId: string, executionId?: string) => void;
  // Prompt usage actions
  setPromptUsage: (sessionId: string, usage: PromptUsageEntry) => void;
  bumpSessionUsageInvalidation: (sessionId: string) => void;
  // Session todos actions
  setSessionTodos: (sessionId: string, entries: TodoEntry[]) => void;
  // User shells actions
  setUserShells: (
    scope: UserShellScope,
    shells: UserShellInfo[],
    sharedGeneration?: number,
  ) => void;
  setUserShellsLoading: (scope: UserShellScope, loading: boolean) => void;
  setUserShellsFailed: (scope: UserShellScope) => void;
  addUserShell: (scope: UserShellScope, shell: UserShellInfo) => void;
  removeUserShell: (scope: UserShellScope, terminalId: string) => void;
  updateUserShell: (
    scope: UserShellScope,
    terminalId: string,
    patch: Partial<Omit<UserShellInfo, "terminalId">>,
  ) => void;
  setSessionPollMode: (sessionId: string, mode: SessionPollMode) => void;
  setEmbeddedVscodeSupport: (sessionId: string, supported: boolean) => void;
  setLaunchWarning: (
    sessionId: string,
    entry: import("./slices/session-runtime/types").LaunchWarningEntry,
  ) => void;
  clearLaunchWarning: (sessionId: string) => void;
  beginBackgroundWorkRead: (sessionId: string) => number;
  setBackgroundWorkloads: (sessionId: string, workloads: WorkloadRunObservation[]) => void;
  setTurnProcessGroups: (sessionId: string, snapshot: TurnProcessGroupListResponse) => void;
  updateBackgroundWorkload: (sessionId: string, workload: WorkloadRunObservation) => void;
  appendBackgroundWorkloadOutput: (sessionId: string, chunk: WorkloadOutputChunk) => void;
  setActiveBackgroundWorkload: (sessionId: string, workId: string) => void;
  clearBackgroundWork: (sessionId: string) => void;
  setBackgroundWorkLoading: (sessionId: string, loading: boolean) => void;
  setSubagentRuns: (sessionId: string, runs: SubagentRun[]) => void;
  upsertSubagentRun: (sessionId: string, run: SubagentRun) => void;
  clearSubagentRuns: (sessionId: string) => void;
  /* prettier-ignore */ setSidebarActiveView: UIA["setSidebarActiveView"];
  createSidebarView: UIA["createSidebarView"];
  selectSidebarPluginGrouping: UIA["selectSidebarPluginGrouping"];
  updateSidebarDraft: UIA["updateSidebarDraft"];
  saveSidebarDraftAs: UIA["saveSidebarDraftAs"];
  saveSidebarDraftOverwrite: UIA["saveSidebarDraftOverwrite"];
  discardSidebarDraft: UIA["discardSidebarDraft"];
  deleteSidebarView: UIA["deleteSidebarView"];
  renameSidebarView: UIA["renameSidebarView"];
  duplicateSidebarView: UIA["duplicateSidebarView"];
  reorderSidebarViews: UIA["reorderSidebarViews"];
  toggleSidebarGroupCollapsed: UIA["toggleSidebarGroupCollapsed"];
  toggleSubtaskCollapsed: UIA["toggleSubtaskCollapsed"];
  clearSidebarSyncError: UIA["clearSidebarSyncError"];
  updateThreadViewDraft: UIA["updateThreadViewDraft"];
  saveThreadViewDraftAs: UIA["saveThreadViewDraftAs"];
  saveThreadViewDraftOverwrite: UIA["saveThreadViewDraftOverwrite"];
  discardThreadViewDraft: UIA["discardThreadViewDraft"];
  deleteThreadView: UIA["deleteThreadView"];
  renameThreadView: UIA["renameThreadView"];
  duplicateThreadView: UIA["duplicateThreadView"];
  reapplyThreadViewSort: UIA["reapplyThreadViewSort"];
  retryThreadViewSync: UIA["retryThreadViewSync"];
  clearThreadViewSyncError: UIA["clearThreadViewSyncError"];
  clearSidebarTaskPrefsSyncError: UIA["clearSidebarTaskPrefsSyncError"];
  setKanbanPreviewedTaskId: UIA["setKanbanPreviewedTaskId"];
  togglePinnedTask: UIA["togglePinnedTask"];
  pinTasks: UIA["pinTasks"];
  unpinTasks: UIA["unpinTasks"];
  setSidebarTaskOrder: UIA["setSidebarTaskOrder"];
  setSubtaskOrder: UIA["setSubtaskOrder"];
  removeTaskFromSidebarPrefs: UIA["removeTaskFromSidebarPrefs"];
  toggleAppSidebar: UIA["toggleAppSidebar"];
  setAppSidebarCollapsed: UIA["setAppSidebarCollapsed"];
  toggleAppSidebarSection: UIA["toggleAppSidebarSection"];
  setAppSidebarWidth: UIA["setAppSidebarWidth"];
  setAppSidebarSettingsMode: UIA["setAppSidebarSettingsMode"];
  toggleAppSidebarSettingsMode: UIA["toggleAppSidebarSettingsMode"];
  setImproveDialogOpen: UIA["setImproveDialogOpen"];
  setWorkspacePickerOpen: UIA["setWorkspacePickerOpen"];
  previewSettingsMenuMode: UIA["previewSettingsMenuMode"];
  commitSettingsMenuMode: UIA["commitSettingsMenuMode"];
  restoreSettingsMenuMode: UIA["restoreSettingsMenuMode"];
  setSettingsMenuExpandedKeys: UIA["setSettingsMenuExpandedKeys"];
  commitImagePreviewsExpandedByDefault: UIA["commitImagePreviewsExpandedByDefault"];
  previewRichOutputAnimations: UIA["previewRichOutputAnimations"];
  commitRichOutputAnimations: UIA["commitRichOutputAnimations"];
  restoreRichOutputAnimations: UIA["restoreRichOutputAnimations"];
  previewChatAnimations: UIA["previewChatAnimations"];
  commitChatAnimations: UIA["commitChatAnimations"];
  restoreChatAnimations: UIA["restoreChatAnimations"];
  acknowledgeAgentErrors: UIA["acknowledgeAgentErrors"];
  dismissAgentError: UIA["dismissAgentError"];
  markEnvironmentApplyPending: UIA["markEnvironmentApplyPending"];
  clearEnvironmentApplyPending: UIA["clearEnvironmentApplyPending"];
  clearTaskEnvironmentApplyPending: UIA["clearTaskEnvironmentApplyPending"];
  setEnvironmentFreshness: UIA["setEnvironmentFreshness"];
} & EnvironmentSetupSlice &
  AgentProjectsSlice &
  TaskOverviewSlice &
  AgentSubscriptionsSlice &
  AppStateExtraActions &
  ConfigurationFeedbackState &
  ConfigurationFeedbackActions &
  Pick<
    UIA,
    | "setQuickChatInitialPrompt"
    | "requestQuickChatOpen"
    | "setQuickChatSelectionIdentity"
    | "setConfigChatRestart"
    | "syncConfigChatRestart"
    | "replaceConfigChatSession"
  >;

// Most callers hydrate a fully-shaped slice per top-level key (see
// mergeInitialState / hydrateState), but `system` is a grab-bag of many
// independently-fetched fields (info, updates, ...). Callers that
// only have one piece of it (e.g. update notification settings from the
// settings boot payload) must be able to pass a partial `system` object
// without fabricating placeholder values for the rest.
export type HydrationState = Omit<
  Partial<AppState>,
  | "system"
  | "quickChat"
  | "gitStatusDisplay"
  | keyof ConfigurationFeedbackState
  | keyof ConfigurationFeedbackActions
> & {
  quickChat?: Partial<AppState["quickChat"]>;
  system?: Partial<AppState["system"]>;
  // The Needs-you Inbox boot-hydration producer's raw wire shape, carried
  // alongside (not inside) the `needsYouInbox` slice's own hydration key. See
  // useNeedsYouInboxController's boot-seed effect, the only consumer.
  needsYouInboxBoot?: NeedsYouInboxBootSeed;
  prAttentionBoot?: PRAttentionBootSeed;
  timelineBoot?: {
    sessionId: string;
    window: Omit<import("@/lib/types/session-timeline").TimelineWindow, "turns">;
  };
};
