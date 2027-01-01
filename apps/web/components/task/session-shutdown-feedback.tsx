"use client";

import { useTranslation } from "react-i18next";
import {
  sessionShutdownCopyKey,
  type SessionShutdownEntry,
} from "@/lib/session/session-shutdown-state";
import { cn } from "@/lib/utils";

function actionButtonClass(compact: boolean): string {
  return cn(
    "cursor-pointer rounded border border-border/70 bg-background px-2 text-xs font-medium text-foreground hover:bg-muted focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring",
    compact ? "h-6 self-start" : "h-7 self-start",
    "max-md:h-11 max-md:min-h-11 max-md:w-full max-md:self-stretch",
    "[@media(pointer:coarse)]:min-h-11",
  );
}

function ShutdownActionButton({
  testId,
  label,
  onClick,
  compact,
}: {
  testId: string;
  label: string;
  onClick: () => void;
  compact: boolean;
}) {
  return (
    <button
      type="button"
      onClick={onClick}
      data-testid={testId}
      className={actionButtonClass(compact)}
    >
      {label}
    </button>
  );
}

/** Inline polite status for a targeted session's slow shutdown, checking or failure state. */
export function SessionShutdownFeedback({
  entry,
  onRetry,
  onRefresh,
  compact = false,
  className,
}: {
  entry: SessionShutdownEntry | null | undefined;
  onRetry?: () => void | Promise<unknown>;
  onRefresh?: () => void | Promise<unknown>;
  compact?: boolean;
  className?: string;
}) {
  const { t } = useTranslation();
  if (!entry) return null;
  const busy = entry.phase === "pending" || entry.phase === "checking";
  const showRetry = entry.phase === "failed" && entry.retryable && !!onRetry;
  const showRefresh = entry.canRefresh && !!onRefresh;
  return (
    <div
      role="status"
      aria-live="polite"
      aria-busy={busy}
      data-testid={`session-shutdown-feedback-${entry.sessionId}`}
      data-phase={entry.phase}
      data-reason={entry.reason ?? ""}
      className={cn(
        "flex min-w-0 flex-col gap-1 text-xs leading-tight",
        entry.phase === "failed" ? "text-destructive" : "text-muted-foreground",
        compact ? "max-w-[220px]" : "w-full",
        className,
      )}
    >
      <span
        className={cn("flex min-w-0 items-center gap-1.5", compact ? "truncate" : "flex-wrap")}
        data-testid={`session-shutdown-message-${entry.sessionId}`}
      >
        {busy && (
          <span
            className="h-3 w-3 shrink-0 animate-spin rounded-full border-2 border-muted-foreground/30 border-t-muted-foreground motion-reduce:animate-none"
            aria-hidden="true"
          />
        )}
        <span className={compact ? "truncate" : undefined}>{t(sessionShutdownCopyKey(entry))}</span>
      </span>
      {showRetry && (
        <ShutdownActionButton
          testId={`session-shutdown-retry-${entry.sessionId}`}
          label={t("task:sessionShutdownRetry")}
          onClick={() => void onRetry?.()}
          compact={compact}
        />
      )}
      {showRefresh && (
        <ShutdownActionButton
          testId={`session-shutdown-refresh-${entry.sessionId}`}
          label={t("task:sessionShutdownRefresh")}
          onClick={() => void onRefresh?.()}
          compact={compact}
        />
      )}
    </div>
  );
}
