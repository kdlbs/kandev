"use client";

import { useTranslation } from "react-i18next";
import type { Task } from "@/components/kanban-card";
import {
  resolveLatestMessageStatus,
  type LatestMessageTone,
} from "@/components/kanban-card-latest-message-status";
import { useAppStore } from "@/components/state-provider";
import { useFeature } from "@/hooks/domains/features/use-feature";
import { useNow } from "@/hooks/use-now";
import { useTaskPendingInput } from "@/hooks/use-task-pending-input";
import { parseTurnTimestamp } from "@/lib/state/slices/session/turn-actions";
import { formatDateTime, formatRelativeTime, formatSidebarElapsedTime } from "@/lib/i18n/formats";
import { statusSummaryRowErrorPreview } from "@/lib/task-status-summary";
import type { TaskStatusSummaryLatestMessage } from "@/lib/types/task-status-summary";
import { cn } from "@/lib/utils";

const AGE_REFRESH_MS = 30_000;
const MINUTE_MS = 60_000;
const NANOSECONDS_PER_MS = BigInt(1_000_000);

// The hues match the card's status icons, so icon and strip read as one state.
const TONE_CLASS: Record<LatestMessageTone, { strip: string; status: string }> = {
  attention: {
    strip: "border-amber-500/40 bg-amber-500/10",
    status: "text-amber-700 dark:text-amber-400",
  },
  working: {
    strip: "border-blue-500/40 bg-blue-500/10",
    status: "text-blue-700 dark:text-blue-400",
  },
  background: {
    strip: "border-violet-500/40 bg-violet-500/10",
    status: "text-violet-700 dark:text-violet-400",
  },
  error: {
    strip: "border-red-500/40 bg-red-500/10",
    status: "text-red-700 dark:text-red-400",
  },
  done: {
    strip: "border-green-500/40 bg-green-500/10",
    status: "text-green-700 dark:text-green-400",
  },
  neutral: { strip: "border-border bg-muted/40", status: "text-muted-foreground" },
};

/**
 * The message a card shows, or null for the card without a strip. The backend
 * sends none while the toggle is off; the check here also covers a summary that
 * was loaded before.
 */
export function useCardLatestMessage(task: Task): TaskStatusSummaryLatestMessage | null {
  const enabled = useFeature("cardLatestMessage");
  const message = task.statusSummary?.latest_message;
  return enabled && message?.preview ? message : null;
}

function useHasUnacknowledgedError(task: Task): boolean {
  return useAppStore(
    (state) =>
      statusSummaryRowErrorPreview(
        task.statusSummary,
        state.acknowledgedAgentErrors,
        state.dismissedAgentErrors,
      ) !== null,
  );
}

/** The compact age, or "now" while the refresh interval is too coarse for seconds. */
function formatMessageAge(createdAt: string, now: number): string {
  const created = parseTurnTimestamp(createdAt);
  if (created === null) return "";
  return now - Number(created / NANOSECONDS_PER_MS) < MINUTE_MS
    ? formatRelativeTime(now, now)
    : formatSidebarElapsedTime(createdAt, now);
}

function MessageAge({ createdAt }: { createdAt: string }) {
  const now = useNow(AGE_REFRESH_MS);
  const age = formatMessageAge(createdAt, now);
  if (!age) return null;
  return (
    <time dateTime={createdAt} title={formatDateTime(createdAt)} className="shrink-0 tabular-nums">
      <span aria-hidden="true">{age}</span>
      <span className="sr-only">{formatRelativeTime(createdAt, now)}</span>
    </time>
  );
}

/**
 * The colored strip at the bottom of a card: what the agent said last, and
 * whether it works or waits. It spans the whole card, so it is a sibling of the
 * card content and brings its own padding.
 */
export function KanbanCardLatestMessage({
  task,
  message,
}: {
  task: Task;
  message: TaskStatusSummaryLatestMessage;
}) {
  const { t } = useTranslation();
  const pendingInput = useTaskPendingInput(task.primarySessionId, {
    taskId: task.id,
    taskPendingAction: task.taskPendingAction,
    statusSummary: task.statusSummary,
    primarySessionState: task.primarySessionState,
    primarySessionPendingAction: task.primarySessionPendingAction,
  });
  const hasError = useHasUnacknowledgedError(task);
  const status = resolveLatestMessageStatus(task, pendingInput, hasError);
  const tone = TONE_CLASS[status.tone];

  return (
    <div
      data-testid="task-card-latest-message"
      data-tone={status.tone}
      className={cn("rounded-b-[inherit] border-t px-3 py-1.5", tone.strip)}
    >
      <div
        className={cn(
          "flex items-baseline justify-between gap-2 text-[10px] leading-tight",
          tone.status,
        )}
      >
        <span
          data-testid="task-card-latest-message-status"
          className="min-w-0 truncate font-semibold"
        >
          {t(status.labelKey)}
        </span>
        <MessageAge createdAt={message.created_at} />
      </div>
      <p
        dir="auto"
        title={message.preview}
        data-testid="task-card-latest-message-text"
        className="mt-0.5 line-clamp-2 text-xs leading-snug text-foreground [overflow-wrap:anywhere]"
      >
        {message.preview}
      </p>
    </div>
  );
}
