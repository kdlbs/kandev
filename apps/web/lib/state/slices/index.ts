// Export slice creators
export {
  createAgentSubscriptionsSlice,
  defaultAgentSubscriptionsState,
} from "./agent-subscriptions/agent-subscriptions-slice";
export type {
  AgentSubscriptionsSlice,
  AgentSubscriptionsSliceActions,
  AgentSubscriptionsSliceState,
} from "./agent-subscriptions/agent-subscriptions-slice";
export { createKanbanSlice, defaultKanbanState } from "./kanban/kanban-slice";
export { createWorkspaceSlice, defaultWorkspaceState } from "./workspace/workspace-slice";
export { createSettingsSlice, defaultSettingsState } from "./settings/settings-slice";
export { createSessionSlice, defaultSessionState } from "./session/session-slice";
export {
  createSessionRuntimeSlice,
  defaultSessionRuntimeState,
} from "./session-runtime/session-runtime-slice";
export { createUISlice, defaultUIState } from "./ui/ui-slice";
export { createGitHubSlice, defaultGitHubState } from "./github/github-slice";
export { createGitLabSlice, defaultGitLabState } from "./gitlab/gitlab-slice";
export { createJiraSlice, defaultJiraState } from "./jira/jira-slice";
export { createLinearSlice, defaultLinearState } from "./linear/linear-slice";
export { createOfficeSlice, defaultOfficeState } from "./office/office-slice";
export {
  createAgentProjectsSlice,
  defaultAgentProjectsState,
} from "./agent-projects/agent-projects-slice";
export { createFeaturesSlice, defaultFeaturesState } from "./features/features-slice";
export {
  createEnvironmentSetupSlice,
  defaultEnvironmentSetupState,
} from "./environment-setup/environment-setup-slice";
export { createAuthSlice, defaultAuthState } from "./auth/auth-slice";
export { createAutomationsSlice, defaultAutomationsState } from "./automations/automations-slice";
export {
  createCoordinatorsSlice,
  defaultCoordinatorsState,
} from "./coordinators/coordinators-slice";
export { createSystemSlice, defaultSystemState } from "./system/system-slice";
export { createPluginsSlice, defaultPluginsState } from "./plugins/plugins-slice";
export { createReviewSlice, defaultReviewState } from "./review/review-slice";
export {
  createNeedsYouInboxSlice,
  defaultNeedsYouInboxState,
} from "./needs-you-inbox/needs-you-inbox-slice";
export { createFailedInboxSlice, defaultFailedInboxState } from "./failed-inbox/failed-inbox-slice";
export {
  createInboxHistorySlice,
  defaultInboxHistoryState,
} from "./inbox-history/inbox-history-slice";

// Export types
export type { KanbanSlice, KanbanSliceState, KanbanSliceActions } from "./kanban/types";
export type { WorkspaceSlice, WorkspaceSliceState, WorkspaceSliceActions } from "./workspace/types";
export type { SettingsSlice, SettingsSliceState, SettingsSliceActions } from "./settings/types";
export type { SessionSlice, SessionSliceState, SessionSliceActions } from "./session/types";
export type {
  SessionRuntimeSlice,
  SessionRuntimeSliceState,
  SessionRuntimeSliceActions,
} from "./session-runtime/types";
export type { UISlice, UISliceState, UISliceActions } from "./ui/types";
export type {
  GitHubSlice,
  GitHubSliceState,
  GitHubSliceActions,
  TaskCIAutomationOptionsState,
} from "./github/types";
export type {
  GitLabSlice,
  GitLabSliceState,
  GitLabSliceActions,
  TaskMRsState,
} from "./gitlab/types";
export type {
  JiraSlice,
  JiraSliceState,
  JiraSliceActions,
  JiraIssueWatchesState,
} from "./jira/types";
export type {
  LinearSlice,
  LinearSliceState,
  LinearSliceActions,
  LinearIssueWatchesState,
} from "./linear/types";
export type { OfficeSlice, OfficeSliceState, OfficeSliceActions } from "./office/types";
export type {
  AgentProjectsSlice,
  AgentProjectsSliceState,
  AgentProjectsSliceActions,
  AgentProjectCollection,
} from "./agent-projects/types";
export type {
  EnvironmentSetupSlice,
  EnvironmentSetupSliceState,
  EnvironmentSetupSliceActions,
  EnvironmentSetupProfileState,
} from "./environment-setup/types";
export type {
  FeaturesSlice,
  FeaturesSliceState,
  FeaturesSliceActions,
  FeatureFlags,
  FeatureName,
} from "./features/types";
export type { AuthSlice, AuthSliceState, AuthSliceActions, AuthUser, AuthMode } from "./auth/types";
export type {
  AutomationsSlice,
  AutomationsSliceState,
  AutomationsSliceActions,
  AutomationsState,
  AutomationRunsState,
} from "./automations/types";
export type {
  CoordinatorsSlice,
  CoordinatorsSliceState,
  CoordinatorsSliceActions,
  CoordinatorsState,
} from "./coordinators/types";
export type {
  SystemSlice,
  SystemSliceState,
  SystemSliceActions,
  SystemJobsMap,
} from "./system/types";
export type {
  PluginsSlice,
  PluginsSliceState,
  PluginsSliceActions,
  PluginsState,
} from "./plugins/types";
export type { ReviewSlice, ReviewSliceActions, ReviewSliceState } from "./review/types";
export type {
  NeedsYouInboxSlice,
  NeedsYouInboxSliceActions,
  NeedsYouInboxSliceState,
  NeedsYouInboxWorkspaceState,
  NeedsYouInboxReadStatus,
  NeedsYouInboxBootSeed,
} from "./needs-you-inbox/types";
export type {
  FailedInboxSlice,
  FailedInboxSliceActions,
  FailedInboxSliceState,
  FailedInboxWorkspaceState,
  FailedInboxReadStatus,
} from "./failed-inbox/types";
export { createPreviewFeedbackSlice, defaultPreviewFeedbackState } from "./preview-feedback";
export type {
  PreviewFeedbackSlice,
  PreviewFeedbackSliceActions,
  PreviewFeedbackSliceState,
} from "./preview-feedback";
export type {
  InboxHistorySlice,
  InboxHistorySliceActions,
  InboxHistorySliceState,
  InboxHistoryWorkspaceState,
  InboxHistoryReadStatus,
} from "./inbox-history/types";

// Re-export commonly used types from each domain
export type {
  KanbanState,
  KanbanMultiState,
  WorkflowSnapshotData,
  WorkflowsState,
  TaskState,
} from "./kanban/types";
export type {
  WorkspaceState,
  RepositoriesState,
  RepositoryBranchesState,
  RepositoryScriptsState,
} from "./workspace/types";
export type {
  ExecutorsState,
  SettingsAgentsState,
  AgentDiscoveryState,
  AvailableAgentsState,
  AgentProfileOption,
  AgentProfilesState,
  EditorsState,
  PromptsState,
  SecretsState,
  NotificationProvidersState,
  SettingsDataState,
  SleepInhibitionStoreState,
  UserSettingsState,
  AgentProfileRecentUseState,
  AgentProfileRecentUseRecord,
  RepositoryRecentUseState,
  RepositoryRecentUseRecord,
} from "./settings/types";
export type {
  MessagesState,
  TurnsState,
  TaskSessionsState,
  TaskSessionsByTaskState,
  SessionAgentctlStatus,
  SessionAgentctlState,
  Worktree,
  WorktreesState,
  SessionWorktreesState,
  PendingModelState,
  ActiveModelState,
  TaskPlansState,
  QueueStatus,
  QueuedMessage,
  QueueState,
} from "./session/types";
export type {
  WorkspaceRestorationAttempt,
  WorkspaceRestorationInput,
  WorkspaceRestorationState,
  WorkspaceRestorationStatus,
} from "./session-runtime/workspace-restoration";
export type {
  TerminalState,
  ShellState,
  ProcessStatusEntry,
  ProcessState,
  FileInfo,
  GitStatusEntry,
  GitStatusState,
  SessionCommit,
  CumulativeDiff,
  SessionCommitsState,
  ContextWindowEntry,
  ContextWindowState,
  AgentState,
  AvailableCommand,
  AvailableCommandsState,
  UserShellInfo,
  UserShellKind,
  UserShellState,
  UserShellPTYStatus,
  UserShellsState,
  PrepareStepInfo,
  SessionPrepareState,
  PrepareProgressState,
} from "./session-runtime/types";
export type {
  PreviewStage,
  PreviewViewMode,
  PreviewDevicePreset,
  PreviewPanelState,
  RightPanelState,
  DiffState,
  ConnectionState,
  MobileKanbanState,
  MobileSessionPanel,
  MobileSessionState,
  ActiveDocument,
  DocumentPanelState,
  SystemHealthState,
  TranscriptAutoScrollState,
} from "./ui/types";
export type {
  GitHubStatusState,
  GitHubAppRegistrationsState,
  TaskPRsState,
  PRWatchesState,
  ReviewWatchesState,
  IssueWatchesState,
} from "./github/types";
export type {
  AgentProfile,
  Skill,
  Project,
  Approval,
  ActivityEntry,
  CostSummary,
  BudgetPolicy,
  Routine,
  InboxItem,
  Run,
  DashboardData,
} from "./office/types";
export type { Repository, Branch } from "@/lib/types/http";
