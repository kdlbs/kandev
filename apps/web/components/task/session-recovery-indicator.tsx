"use client";

import { IconAlertTriangle, IconLoader2 } from "@tabler/icons-react";
import { useTranslation } from "react-i18next";
import type { RecoveryIndicator } from "@/lib/session-recovery-flow";
import { useRecoveryProgressClock } from "@/hooks/domains/session/use-recovery-progress-clock";
import { summaryForSession } from "@/lib/session-recovery-summary";
import type { TaskSession } from "@/lib/types/http";
import { sessionRecoveryIndicator } from "./chat/remote-continuity-view";
import { cn } from "@/lib/utils";

export function useSessionRecoveryIndicator(session: TaskSession | null | undefined) {
  const summary = session ? summaryForSession(session) : null;
  const { now, anchorMs } = useRecoveryProgressClock(session, summary);
  return sessionRecoveryIndicator(session, { now, progressStartedAt: anchorMs });
}

export function TimedSessionRecoveryIndicator({
  session,
  ...props
}: {
  session: TaskSession;
  sessionName: string;
  testId: string;
}) {
  const indicator = useSessionRecoveryIndicator(session);
  return <SessionRecoveryIndicator indicator={indicator} {...props} />;
}

export function SessionRecoveryIndicator({
  indicator,
  sessionName,
  testId,
  showLabel = false,
  className,
}: {
  indicator: RecoveryIndicator | null;
  sessionName: string;
  testId?: string;
  showLabel?: boolean;
  className?: string;
}) {
  const { t } = useTranslation();
  if (!indicator) return null;
  const status = t(
    indicator === "progress" ? "task:recoverySessionProgress" : "task:recoverySessionAttention",
  );
  const Icon = indicator === "progress" ? IconLoader2 : IconAlertTriangle;
  return (
    <span
      role="img"
      aria-label={t("task:recoverySessionStatusLabel", { session: sessionName, status })}
      title={status}
      data-testid={testId}
      data-recovery={indicator}
      className={cn(
        "inline-flex min-w-0 shrink-0 items-center gap-1 text-[10px] font-medium",
        indicator === "progress" ? "text-muted-foreground" : "text-amber-700 dark:text-amber-500",
        className,
      )}
    >
      <Icon
        aria-hidden="true"
        className={cn("size-3.5 shrink-0", indicator === "progress" && "animate-spin")}
      />
      {showLabel && (
        <span aria-hidden="true" className="min-w-0 break-words [overflow-wrap:anywhere]">
          {status}
        </span>
      )}
    </span>
  );
}
