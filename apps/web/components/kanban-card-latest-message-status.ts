import { describeTaskCardStatus } from "@/components/kanban-card-status-icon";
import type { Task } from "@/components/kanban-card";
import type { PendingInput } from "@/hooks/use-task-pending-input";
import { shouldShowTaskRunningSpinner, type TaskStatusKind } from "@/lib/ui/state-icons";
import { waitReasonLabelKey } from "@/lib/ui/waiting-reason";

export type LatestMessageTone =
  | "attention"
  | "working"
  | "background"
  | "error"
  | "done"
  | "neutral";

export type LatestMessageStatus = { labelKey: string; tone: LatestMessageTone };

const STATUS_BY_KIND: Record<TaskStatusKind, LatestMessageStatus> = {
  permission: { labelKey: "kanban:latestMessagePermission", tone: "attention" },
  clarification: { labelKey: "kanban:latestMessageQuestion", tone: "attention" },
  waiting: { labelKey: "kanban:latestMessageWaiting", tone: "attention" },
  interrupted: { labelKey: "common:interruptedByRestart", tone: "attention" },
  working: { labelKey: "kanban:latestMessageWorking", tone: "working" },
  background: { labelKey: "task:backgroundWorkIsRunning", tone: "background" },
  auto_start_failed: { labelKey: "common:autoStartFailed", tone: "error" },
  failed: { labelKey: "task:failed", tone: "error" },
  completed: { labelKey: "task:completed", tone: "done" },
  cancelled: { labelKey: "task:cancelled", tone: "neutral" },
  workspace_orphaned: { labelKey: "common:workspaceOrphaned", tone: "neutral" },
};

const NEUTRAL_STATUS: LatestMessageStatus = {
  labelKey: "kanban:latestMessageNeutral",
  tone: "neutral",
};

/** A terminal task or session keeps that meaning; the task goes first. */
const KIND_BY_TERMINAL_STATE: Record<string, TaskStatusKind | undefined> = {
  COMPLETED: "completed",
  FAILED: "failed",
  CANCELLED: "cancelled",
};

/**
 * The status of a card that shows no status icon. The icon stays away from a
 * finished turn, but the message does not say whose move it is.
 */
function resolveRestingKind(task: Task, hasError: boolean): TaskStatusKind | null {
  const terminalTask = task.state && KIND_BY_TERMINAL_STATE[task.state];
  if (terminalTask) return terminalTask;
  if (hasError) return "failed";
  if (task.primarySessionState === "WAITING_FOR_INPUT") return "waiting";
  return KIND_BY_TERMINAL_STATE[task.primarySessionState ?? ""] ?? null;
}

/**
 * The words and tone above the latest message. They follow the card's status
 * icon, so the two never disagree. An unacknowledged error replaces only the
 * plain "waiting" status: live work, a pending question and a recorded wait
 * describe the task better than an error that came before them.
 */
export function resolveLatestMessageStatus(
  task: Task,
  pendingInput: PendingInput,
  hasError: boolean,
): LatestMessageStatus {
  const shown = describeTaskCardStatus(
    task,
    shouldShowTaskRunningSpinner(task.state, task.primarySessionState),
    pendingInput.clarification,
    pendingInput.permission,
  );
  if (shown?.waitReason) {
    return { labelKey: waitReasonLabelKey(shown.waitReason), tone: "neutral" };
  }
  const kind = shown?.kind ?? resolveRestingKind(task, hasError);
  if (!kind) return NEUTRAL_STATUS;
  return STATUS_BY_KIND[kind === "waiting" && hasError ? "failed" : kind];
}
