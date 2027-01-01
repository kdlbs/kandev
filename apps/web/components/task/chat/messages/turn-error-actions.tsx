"use client";

import { Button } from "@kandev/ui/button";
import { controlSizingClassName } from "@kandev/ui/control-sizing";
import { useTranslation } from "react-i18next";
import { useContinueTurnError } from "@/hooks/use-continue-turn-error";
import { useTaskTurnError } from "@/hooks/use-task-turn-error";
import { TaskTurnErrorDismissButton } from "./turn-error-dismiss-button";

/**
 * Current failed-turn actions. Continuation submits one normal manual
 * `continue` message for the displayed error; dismissal acknowledges only the
 * rendered stamp. Both controls share readiness and pending state.
 */
export function TurnErrorActions({
  taskId,
  sessionId,
  stamp,
  showDismiss = true,
  className = "mt-2 flex min-w-0 flex-wrap items-center gap-2",
}: {
  taskId: string;
  sessionId: string;
  stamp: string;
  showDismiss?: boolean;
  className?: string;
}) {
  const { t } = useTranslation();
  const { available, pending, outcome, continueTurn } = useContinueTurnError({
    taskId,
    sessionId,
    stamp,
  });
  const { dismiss, pendingStamp } = useTaskTurnError();
  const dismissing = pendingStamp === stamp;
  const busy = pending || (showDismiss && dismissing);
  return (
    <div data-testid="turn-error-actions" className={className}>
      {available && (
        <Button
          variant="outline"
          size="default"
          className={controlSizingClassName(
            "standard",
            "cursor-pointer whitespace-normal break-words text-xs",
          )}
          disabled={busy}
          onClick={() => void continueTurn()}
          data-testid="turn-error-continue-button"
        >
          {t("common:continue")}
        </Button>
      )}
      {showDismiss && (
        <TaskTurnErrorDismissButton disabled={busy} onClick={() => void dismiss(taskId, stamp)} />
      )}
      {outcome === "pending" && (
        <span role="status" aria-live="polite" className="basis-full text-xs text-muted-foreground">
          {t("task:continuingTurnError")}
        </span>
      )}
      {outcome === "failed" && (
        <span role="status" aria-live="polite" className="basis-full text-xs text-muted-foreground">
          {t("task:failedToContinueTurnError")}
        </span>
      )}
    </div>
  );
}
