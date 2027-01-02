import type { ReactNode } from "react";
import type {
  ForegroundActivity,
  TaskOrigin,
  TaskPriority,
  TaskSessionState,
  TaskState,
} from "@/lib/types/http";
import type { GroupedSidebarList } from "@/lib/sidebar/apply-view";
import type { TaskMoveWorkflow } from "@/components/task/task-move-context-menu";
import type { WipQueueStatus } from "@/lib/kanban/wip-queue";
import type { SidebarTaskRowPresentation } from "@/lib/state/slices/ui/sidebar-task-row-presentation";
import type { TaskMarkerPresentation } from "@/lib/task-color-presentation";
import type { AutomaticTaskColorSource } from "@/lib/sidebar/task-color-rules";
import type { TaskRepositoryRuleIdentity } from "@/lib/sidebar/repository-rule-identity";
import type {
  TaskStatusSummaryLaunchQueue,
  TaskStatusSummaryQuotaWait,
} from "@/lib/types/task-status-summary";
import type { TaskWaitReason } from "@/lib/ui/waiting-reason";

export type StepDef = {
  id: string;
  title: string;
  color?: string;
  agent_profile_id?: string | null;
  events?: { on_enter?: Array<{ type: string; config?: Record<string, unknown> }> };
};

export type TaskLinkHandler = (taskId: string, taskTitle?: string) => void;

export type TaskSwitcherItem = {
  flagNote?: string;
  id: string;
  title: string;
  autopilot?: boolean;
  priority?: TaskPriority;
  state?: TaskState;
  sessionState?: TaskSessionState;
  /** Task-wide RUNNING aggregate; undefined preserves the legacy primary fallback. */
  hasRunningSession?: boolean;
  /** Task-level most-active-wins busy aggregate (ADR-0049) from the task record. */
  foregroundActivity?: ForegroundActivity | null;
  /** True when the task's session was mid-turn when the backend died. */
  interrupted?: boolean;
  /** Opaque identity for the currently visible restart warning. */
  interruptionStamp?: string;
  /** True when parked on background work (spec docs/specs/disambiguate-waiting). */
  parkedOnBackgroundWork?: boolean;
  description?: string;
  workflowId?: string;
  workflowName?: string;
  workflowStepId?: string;
  workflowStepTitle?: string;
  workspaceId?: string;
  origin?: TaskOrigin | string;
  primaryExecutorProfileId?: string;
  workflowStepColor?: string;
  repositoryPath?: string;
  repositories?: string[];
  repositoryRuleIdentities?: readonly TaskRepositoryRuleIdentity[];
  automaticColor?: TaskMarkerPresentation;
  automaticColorSource?: AutomaticTaskColorSource;
  /** Visible named marker after automatic color overrides the manual fallback. */
  effectiveColorToken?: string | null;
  /** Persisted task-to-repository links used by host-owned plugin task actions. */
  repositoryLinks?: Array<{ repository_id: string; position?: number }>;
  diffStats?: { additions: number; deletions: number };
  comparisonUnavailable?: boolean;
  isRemoteExecutor?: boolean;
  remoteExecutorId?: string;
  remoteExecutorType?: string;
  remoteExecutorName?: string;
  updatedAt?: string;
  lastActivityAt?: string;
  createdAt?: string;
  isArchived?: boolean;
  /** True while an accepted archive or delete request is still in flight. */
  isPendingRemoval?: boolean;
  isFromOffice?: boolean;
  primarySessionId?: string | null;
  hasPendingClarification?: boolean;
  hasPendingPermission?: boolean;
  parentTaskTitle?: string;
  parentTaskId?: string;
  continuationParentTitle?: string;
  /** Number of filtered descendants reported by the paged sidebar query. */
  subtaskCount?: number;
  /** Number of filtered descendants with a running session, from the same query. */
  runningSubtaskCount?: number;
  workspaceMode?: "inherit_parent" | "new_workspace" | "shared_group";
  prInfo?: { number: number; state: string; aggregateState?: string };
  /** Number of prompts currently en-queued for this task (mail badge). */
  queuedCount?: number;
  /** Automatic session launch waiting for capacity or ownership. */
  launchQueue?: TaskStatusSummaryLaunchQueue | null;
  quotaWait?: TaskStatusSummaryQuotaWait | null;
  waitReason?: TaskWaitReason | null;
  /** Current failed-turn attention. Drives the task-menu dismissal action. */
  turnError?: { stamp: string; preview: string; sessionId?: string } | null;
  /** Destination-resident WIP queue position, separate from queued prompts. */
  wipQueue?: WipQueueStatus;
  isPRReview?: boolean;
  isIssueWatch?: boolean;
  issueInfo?: { url: string; number: number };
  agentErrorMessage?: string | null;
  /** Raw backend unread sessions; the shared row applies setting and selection. */
  unreadSessionIds?: string[];
};

export type TaskSwitcherProps = {
  grouped: GroupedSidebarList;
  /** Complete unfiltered task set used only to validate hierarchy constraints. */
  nestHierarchyTasks?: TaskSwitcherItem[];
  workflows?: TaskMoveWorkflow[];
  stepsByWorkflowId?: Record<string, StepDef[]>;
  activeTaskId: string | null;
  selectedTaskId: string | null;
  collapsedGroupKeys?: string[];
  onToggleGroup?: (groupKey: string) => void;
  collapsedSubtaskParentIds?: string[];
  onToggleSubtasks?: (parentTaskId: string) => void;
  onSelectTask: (taskId: string) => void;
  onEditTask?: (task: TaskSwitcherItem) => void;
  onRenameTask?: (taskId: string, currentTitle: string) => void;
  onArchiveTask?: (taskId: string, opts?: { cascade?: boolean }) => void;
  onUnarchiveTask?: (taskId: string) => void;
  onCreateSubtask?: (taskId: string, taskTitle: string) => void;
  onDeleteTask?: (taskId: string) => void;
  onDetachTask?: (taskId: string) => void;
  onLinkPullRequest?: TaskLinkHandler;
  onLinkIssue?: TaskLinkHandler;
  onLinkMergeRequest?: TaskLinkHandler;
  onLinkJiraTicket?: TaskLinkHandler;
  onLinkLinearIssue?: TaskLinkHandler;
  onLinkSentryIssue?: TaskLinkHandler;
  onMoveToStep?: (taskId: string, workflowId: string, targetStepId: string) => void;
  onRequestMoveOptions?: (taskId: string, workflowId: string, targetStepId: string) => void;
  onBeforeMoveOptionsOpen?: () => void;
  onTogglePin?: (taskId: string) => void;
  onReorderGroup?: (groupTaskIds: string[]) => void;
  onReorderSubtasks?: (parentTaskId: string, orderedSubtaskIds: string[]) => void;
  /** Re-parent a task under another task (drag onto a nest drop zone). */
  onNestTask?: (taskId: string, parentTaskId: string) => void;
  pinnedTaskIds?: string[];
  deletingTaskId?: string | null;
  unarchivingTaskIds?: ReadonlySet<string>;
  isLoading?: boolean;
  loadError?: string | null;
  onRetryLoad?: () => void;
  retryLabel?: string;
  totalTaskCount?: number;
  emptyState?: ReactNode;
  showActivityTime?: boolean;
  /** Defaults on for callers which predate the saved-view preference. */
  groupIndent?: boolean;
  taskRowPresentation?: SidebarTaskRowPresentation;
  // Multi-select (cmd/shift click). When the selection is non-empty, plain
  // clicks toggle instead of navigating; the context menu acts on the selection.
  selectedTaskIds?: Set<string>;
  onToggleSelectTask?: (taskId: string, occurrenceKey?: string) => void;
  onSelectTaskRange?: (taskId: string, occurrenceKey?: string) => void;
  onBulkArchive?: (taskIds: string[]) => void;
  onBulkDelete?: (taskIds: string[]) => void;
  onBulkPin?: (taskIds: string[]) => void;
  onBulkMove?: (taskIds: string[], targetWorkflowId: string, targetStepId: string) => void;
  onClearSelection?: () => void;
  isMixedWorkflowSelection?: boolean;
  /** The unread task dot setting; the shared row hides unread dots when false. */
  unreadMessagesEnabled: boolean;
  /** How long the open task keeps its unread dot after it is selected; 0 hides it at once. */
  unreadDotHideDelayMs: number;
  /** The open task's displayed session, which never keeps that task's dot. */
  displayedSessionId: string | null;
};
