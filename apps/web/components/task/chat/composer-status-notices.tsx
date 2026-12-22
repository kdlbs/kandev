"use client";

import { t } from "@/lib/i18n";
import { Button } from "@kandev/ui/button";
import { cn } from "@/lib/utils";
import { useAppStore } from "@/components/state-provider";
import { useDockviewStore } from "@/lib/state/dockview-store";
import { isEnvironmentApplyPending } from "@/lib/state/slices/ui/environment-apply-actions";
import { currentAgentExecutionId } from "@/lib/state/task-environment-freshness";
import {
  chatFreshnessNoticeMode,
  LOADING_PENDING,
} from "@/components/task/environment/environment-pending";
import { isTerminalSessionState } from "@/lib/ws/handlers/session-selection";
import { useResponsiveBreakpoint } from "@/hooks/use-responsive-breakpoint";
import { useEnvironmentReload } from "@/hooks/domains/session/use-environment-reload";
import {
  EnvironmentReloadButton,
  EnvironmentReloadFailure,
} from "@/components/task/environment/environment-reload-action";
import {
  EnvironmentReloadFixButton,
  EnvironmentReloadUnavailableReason,
} from "@/components/task/environment/environment-reload-fix";
import { PlanCommentMigrationNotice } from "@/components/task/plan-comment-migration-notice";
import { ComposerAgentStartHint } from "./composer-agent-start-hint";
import { DynamicRouteRecovery } from "./dynamic-route-recovery";
import { SessionDeliveryStorageNotice } from "./session-delivery-storage-notice";
import { RemoteContinuitySummary } from "./remote-continuity-summary";
import { summarizeRecoveryView } from "./remote-continuity-view";
import { summaryForSession } from "@/lib/session-recovery-summary";
import { SessionMemoryPressureNotice } from "./session-memory-pressure-notice";
import type { ChatPanelState } from "./use-chat-panel-state";

function chatNoticeCopy(mode: string, offerReload: boolean): string {
  if (offerReload) return "task:envReloadChatNotice";
  return mode === "pending"
    ? "task:envPanelChatFreshnessNotice"
    : "task:envPanelChatFreshnessUnverified";
}

function TaskEnvironmentChatNotice({ sessionId }: { sessionId: string | null }) {
  const pending = useAppStore((state) =>
    sessionId
      ? (state.environmentFreshnessBySession[sessionId] ?? LOADING_PENDING)
      : LOADING_PENDING,
  );
  const saveSignal = useAppStore((state) =>
    sessionId ? state.environmentApplyPending[sessionId] : undefined,
  );
  const session = useAppStore((state) =>
    sessionId ? state.taskSessions.items[sessionId] : undefined,
  );
  const agentExecutionId = useAppStore((state) =>
    sessionId ? (currentAgentExecutionId(state, sessionId) ?? null) : null,
  );
  const setMobileSessionPanel = useAppStore((state) => state.setMobileSessionPanel);
  const addEnvironmentPanel = useDockviewStore((state) => state.addEnvironmentPanel);
  const { isMobile } = useResponsiveBreakpoint();
  const reload = useEnvironmentReload(sessionId);
  if (!sessionId) return null;

  const fallbackPending = isEnvironmentApplyPending(
    saveSignal,
    { taskEnvironmentId: session?.task_environment_id ?? null, agentExecutionId },
    !isTerminalSessionState(session?.state),
  );
  const mode = chatFreshnessNoticeMode(pending, fallbackPending);
  if (mode === "none") return null;
  const offerReload = mode === "pending" && reload.available;
  const unavailableReason = mode === "pending" ? reload.unavailableReason : undefined;

  return (
    <div
      className="mx-1 mb-1 flex flex-wrap items-center justify-between gap-x-2 gap-y-1 rounded-md border border-warning/40 bg-warning/9 px-2 py-1 text-xs"
      role="status"
      data-testid="env-chat-warning"
      data-state={mode}
    >
      {unavailableReason ? (
        <>
          <EnvironmentReloadUnavailableReason
            reason={unavailableReason}
            testId="env-chat-warning-reason"
          />
          <EnvironmentReloadFixButton
            sessionId={sessionId}
            reason={unavailableReason}
            testId="env-chat-warning-fix"
          />
        </>
      ) : (
        <span className="min-w-0 flex-1">{t(chatNoticeCopy(mode, offerReload))}</span>
      )}
      {offerReload && <EnvironmentReloadButton control={reload} testId="env-chat-warning-reload" />}
      <Button
        type="button"
        variant="link"
        size="sm"
        className={cn(
          "min-h-7 cursor-pointer px-1 max-md:min-h-11 pointer-coarse:min-h-11",
          (offerReload || unavailableReason) && "max-md:w-full",
        )}
        data-testid="env-chat-warning-open"
        onClick={() => {
          if (isMobile) setMobileSessionPanel(sessionId, "environment");
          else addEnvironmentPanel();
        }}
      >
        {t("task:envPanelViewEnvironment")}
      </Button>
      {offerReload && <EnvironmentReloadFailure failure={reload.failure} />}
    </div>
  );
}

/** Announces restart progress without showing the competing agent-start hint. */
export function ComposerStatusNotices({
  panelState,
  showAgentStartHint,
  executorUnavailable,
  isRestarting,
}: {
  panelState: ChatPanelState;
  showAgentStartHint: boolean;
  executorUnavailable: boolean;
  isRestarting: boolean;
}) {
  const session = panelState.session;
  const recoverySummary = session ? summaryForSession(session) : null;
  const recoveryView = session ? summarizeRecoveryView(session, recoverySummary, true) : null;
  const needsRecovery = panelState.needsRecovery || Boolean(recoveryView?.sendBlocked);
  return (
    <>
      {isRestarting && (
        <p
          role="status"
          data-testid="session-restart-status"
          className="px-1 pb-1 text-xs text-muted-foreground"
        >
          {t("task:sessionActionRestart")}
        </p>
      )}
      <SessionMemoryPressureNotice sessionId={panelState.session?.id ?? null} />
      <RemoteContinuitySummary session={panelState.session} />
      <SessionDeliveryStorageNotice
        taskId={panelState.taskId ?? panelState.session?.task_id}
        health={panelState.session?.runtime_storage_health}
      />
      <TaskEnvironmentChatNotice sessionId={panelState.resolvedSessionId} />
      <DynamicRouteRecovery session={panelState.session} />
      <ComposerAgentStartHint
        show={showAgentStartHint && !isRestarting}
        needsRecovery={needsRecovery}
        executorUnavailable={executorUnavailable}
        hasPendingClarification={panelState.hasPendingClarification}
      />
      <PlanCommentMigrationNotice {...panelState.planCommentMigration} />
    </>
  );
}
