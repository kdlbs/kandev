import { useTranslation } from "react-i18next";
import { spriteState } from "@/hooks/domains/session/sprite-status";
import { Button } from "@kandev/ui/button";
import {
  getSessionRecoveryRetry,
  SessionRecoveryFeedback,
} from "@/components/task/ensure-session-error";
import { useStartupRecoveryBar } from "@/components/task/chat/startup-recovery-bar";
import { SessionBootstrapRecoveryCard } from "@/components/task/chat/session-bootstrap-recovery-card";
import type { useSessionResumption } from "@/hooks/domains/session/use-session-resumption";
import type { TaskStatusSummaryActiveError } from "@/lib/types/task-status-summary";
import { shouldShowTaskPageBootstrapRecoveryCard } from "@/components/task/task-page-content-helpers";

export function spriteFeedbackKind(
  resumption: ReturnType<typeof useSessionResumption>,
  sessionId: string | null,
  bootstrapRecoveryError: TaskStatusSummaryActiveError | null,
) {
  const status = resumption.sessionStatus;
  if (
    bootstrapRecoveryError ||
    status?.executor_type !== "sprites" ||
    status.session_id !== sessionId ||
    status.is_agent_running
  )
    return null;
  const state = spriteState(status);
  if (resumption.resumptionState === "resuming") {
    return state === "sleeping" || state === "standby" ? "waking" : "reconnecting";
  }
  if (resumption.noticeKind === "sprite_pending" && resumption.notice) return "pending";
  return state === "unknown" &&
    status.needs_resume &&
    !resumption.error &&
    !resumption.recoveryFailure
    ? "unknown"
    : null;
}

function SpriteFeedback({ resumption }: { resumption: ReturnType<typeof useSessionResumption> }) {
  const { t } = useTranslation();
  return (
    <div
      role="status"
      className="flex items-center justify-between gap-2 px-3 text-sm text-muted-foreground"
    >
      {t("task:remoteExecutorStatusUnavailable")}
      <Button
        size="sm"
        variant="outline"
        className="pointer-coarse:min-h-11"
        disabled={resumption.resumptionState === "checking"}
        onClick={() => void resumption.retrySessionStatus()}
      >
        {t("task:retry")}
      </Button>
    </div>
  );
}

export function TaskPageRecoveryFeedback({
  ownedByChat,
  taskId,
  sessionId,
  resumption,
  bootstrapRecoveryError,
  workspaceId,
  isPassthrough,
}: {
  taskId: string;
  sessionId: string | null;
  resumption: ReturnType<typeof useSessionResumption>;
  ownedByChat: boolean;
  bootstrapRecoveryError: TaskStatusSummaryActiveError | null;
  workspaceId: string | null;
  isPassthrough: boolean;
}) {
  const startupRecovery = useStartupRecoveryBar(sessionId);
  // The startup row has no retry for a failed status read.
  const statusUnavailable = resumption.recoveryFailure?.outcome === "status_unavailable";
  if (startupRecovery && !isPassthrough && !statusUnavailable) return null;
  const feedback = spriteFeedbackKind(resumption, sessionId, bootstrapRecoveryError);
  if (feedback && feedback !== "unknown") return null;
  if (feedback) return <SpriteFeedback resumption={resumption} />;
  if (
    bootstrapRecoveryError &&
    sessionId &&
    shouldShowTaskPageBootstrapRecoveryCard(bootstrapRecoveryError, sessionId, isPassthrough)
  ) {
    return (
      <SessionBootstrapRecoveryCard
        taskId={taskId}
        sessionId={sessionId}
        workspaceId={workspaceId}
        error={bootstrapRecoveryError}
        automaticRecovery={resumption}
      />
    );
  }
  if (bootstrapRecoveryError) {
    return null;
  }
  return (
    <SessionRecoveryFeedback
      ownedByChat={ownedByChat}
      sessionId={sessionId}
      error={resumption.error}
      notice={resumption.notice}
      recoveryFailure={resumption.recoveryFailure}
      onRetry={getSessionRecoveryRetry(resumption)}
      retryDisabled={
        resumption.resumptionState === "checking" || resumption.resumptionState === "resuming"
      }
      workspaceId={workspaceId}
    />
  );
}
