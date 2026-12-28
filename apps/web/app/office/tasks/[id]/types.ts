import type { TaskPriority } from "@/lib/types/http";
import type { TaskRepository } from "@/lib/types/http";
import type { TaskLaunchRecoveryAction } from "@/lib/types/task-launch-error";
import type { TaskStatusSummary } from "@/lib/types/task-status-summary";
export type { TaskPriority } from "@/lib/types/http";

/**
 * Local task types for office task detail.
 * These will be replaced by backend-generated types once Wave 3A lands.
 */

export type TaskStatus =
  | "backlog"
  | "todo"
  | "in_progress"
  | "in_review"
  | "done"
  | "cancelled"
  | "blocked";

export type TaskRunStatus = "queued" | "claimed" | "finished" | "failed" | "cancelled";

export type TaskComment = {
  id: string;
  taskId: string;
  authorType: "user" | "agent";
  authorId: string;
  authorName: string;
  content: string;
  toolCalls?: ToolCallEntry[];
  status?: string;
  durationMs?: number;
  source?: string;
  createdAt: string;
  /**
   * Run lifecycle for the wakeup queued by this user comment's
   * comment_created subscriber. Absent for agent comments and for
   * user comments that didn't trigger a run (assignee paused, etc.).
   */
  runId?: string;
  runAgentId?: string;
  runStatus?: TaskRunStatus;
  runError?: string;
};

export type TimelineEvent = {
  type: string;
  from?: string;
  to?: string;
  at: string;
};

export type ToolCallEntry = {
  id: string;
  name: string;
  input?: string;
  output?: string;
};

export type TaskActivityEntry = {
  id: string;
  actorType: "user" | "agent" | "system";
  actorId: string;
  actionVerb: string;
  targetName?: string;
  createdAt: string;
};

export type TaskSessionState =
  | "CREATED"
  | "STARTING"
  | "RUNNING"
  | "IDLE"
  | "WAITING_FOR_INPUT"
  | "COMPLETED"
  | "FAILED"
  | "CANCELLED";

export type TaskSession = {
  id: string;
  agentProfileId?: string;
  agentName: string;
  agentRole: string;
  state: TaskSessionState;
  isPrimary: boolean;
  startedAt?: string;
  completedAt?: string;
  updatedAt?: string;
  /** Verbatim error payload populated when state === "FAILED". */
  errorMessage?: string;
  /** Server metadata (incl. last_agent_error); refreshed by session.state_changed. */
  metadata?: Record<string, unknown> | null;
  /** Server-resolved tool_call count; powers the "ran N commands" segment
   *  of the timeline entry header without a per-session message fetch. */
  commandCount?: number;
};

/**
 * RunError is a chat-timeline view of one retained Office session failure.
 * Sourced from TaskSession (no separate API call) and derived in task-chat.tsx
 * for entries.kind === "error".
 */
export type RunError = {
  id: string;
  sessionId: string;
  agentProfileId?: string;
  rawPayload: string;
  failedAt: string;
  /** Adapter-validated provider remediation URL from last_agent_error metadata. */
  remediationUrl?: string;
  failureCode?: string;
  failureDetails?: string;
  startupReason?: string;
  startupAttempts?: number;
  startupNpmCode?: string;
  message?: string;
  recoveryActions?: TaskLaunchRecoveryAction[];
  taskRepositoryId?: string;
  errorStamp?: string;
  /** False when the session error is retained as history after recovery. */
  isActive?: boolean;
};

export type TaskLabelLocal = {
  name: string;
  color: string;
};

export type TaskDecisionRole = "reviewer" | "approver";
export type TaskDecisionVerdict = "approved" | "changes_requested";

export type TaskDecision = {
  id: string;
  taskId: string;
  deciderType: "user" | "agent";
  deciderId: string;
  deciderName: string;
  role: TaskDecisionRole;
  decision: TaskDecisionVerdict;
  comment: string;
  createdAt: string;
};

export type Task = {
  id: string;
  workspaceId: string;
  identifier: string;
  title: string;
  description?: string;
  status: TaskStatus;
  // Backend workflow sub-state before normalization. See OfficeTask.rawStatus.
  rawStatus?: string;
  priority: TaskPriority;
  labels: TaskLabelLocal[];
  assigneeAgentProfileId?: string;
  assigneeName?: string;
  assigneeUserId?: string;
  projectId?: string;
  projectName?: string;
  projectColor?: string;
  parentId?: string;
  workspaceMode?: "inherit_parent" | "new_workspace" | "shared_group";
  parentTitle?: string;
  parentIdentifier?: string;
  blockedBy: string[];
  blocking: string[];
  children: Array<{
    id: string;
    identifier: string;
    title: string;
    status: TaskStatus;
    blockedBy?: string[];
    createdAt?: string;
  }>;
  reviewers: string[];
  approvers: string[];
  /** Create-time snapshot: completion needs the singleton human's approval. */
  requiresHumanApproval?: boolean;
  decisions: TaskDecision[];
  createdBy: string;
  startedAt?: string;
  completedAt?: string;
  createdAt: string;
  updatedAt: string;
  executionPolicy?: string;
  executionState?: string;
  statusSummary?: TaskStatusSummary | null;
  repositories?: TaskRepository[];
};

export type OfficeTaskDetailProps = {
  id: string;
  surface?: "page" | "peek";
  onClose?: () => void;
};
