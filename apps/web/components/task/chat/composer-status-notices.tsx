"use client";

import { t } from "@/lib/i18n";
import { useSessionRecoveryActions } from "@/hooks/domains/session/use-session-recovery-actions";
import { Button } from "@kandev/ui/button";
import { useAppStore } from "@/components/state-provider";
import { useDockviewStore } from "@/lib/state/dockview-store";
import { isEnvironmentApplyPending } from "@/lib/state/slices/ui/environment-apply-actions";
import {
  chatFreshnessNoticeMode,
  LOADING_PENDING,
} from "@/components/task/environment/environment-pending";
import { isTerminalSessionState } from "@/lib/ws/handlers/session-selection";
import { useResponsiveBreakpoint } from "@/hooks/use-responsive-breakpoint";
import { useTaskEnvironmentSetup } from "@/components/task/environment-setup/use-environment-setup-task";
import { failedEnvironmentScripts, PrepareFailureNotice } from "./prepare-failure-notice";
import { PlanCommentMigrationNotice } from "@/components/task/plan-comment-migration-notice";
import { ComposerAgentStartHint } from "./composer-agent-start-hint";
import { DynamicRouteRecovery } from "./dynamic-route-recovery";
import { useSessionComposerRecovery } from "./session-recovery-context";
import { RouteEventHistory } from "./route-event-history";
import { ProviderWaitNotice } from "./provider-wait-notice";
import { SessionDeliveryStorageNotice } from "./session-delivery-storage-notice";
import { RemoteContinuitySummary } from "./remote-continuity-summary";
import { summarizeRecoveryView } from "./remote-continuity-view";
import { summaryForSession } from "@/lib/session-recovery-summary";
import { SessionMemoryPressureNotice } from "./session-memory-pressure-notice";
import type { ChatPanelState } from "./use-chat-panel-state";

const CHAT_NOTICE_COPY = {
  pending: "task:envPanelChatFreshnessNotice",
  unverified: "task:envPanelChatFreshnessUnverified",
  saved: "task:envPanelChatSavedNotice",
} as const;

const NOTICE_ACTION_CLASS =
  "min-h-7 cursor-pointer px-1 max-md:min-h-11 max-md:min-w-11 pointer-coarse:min-h-11 pointer-coarse:min-w-11";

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
  const setMobileSessionPanel = useAppStore((state) => state.setMobileSessionPanel);
  const clearEnvironmentApplyPending = useAppStore((state) => state.clearEnvironmentApplyPending);
  const addEnvironmentPanel = useDockviewStore((state) => state.addEnvironmentPanel);
  const { isMobile } = useResponsiveBreakpoint();
  if (!sessionId) return null;

  const fallbackPending = isEnvironmentApplyPending(
    saveSignal,
    session?.task_environment_id ?? null,
    !isTerminalSessionState(session?.state),
  );
  const mode = chatFreshnessNoticeMode(pending, fallbackPending);
  if (mode === "none") return null;

  return (
    <div
      className="mx-1 mb-1 flex flex-wrap items-center justify-between gap-x-2 gap-y-1 rounded-md border border-warning/40 bg-warning/9 px-2 py-1 text-xs"
      role="status"
      data-testid="env-chat-warning"
      data-state={mode}
    >
      <span className="min-w-0 flex-1 max-md:basis-full">{t(CHAT_NOTICE_COPY[mode])}</span>
      <span className="ml-auto flex items-center gap-1">
        <Button
          type="button"
          variant="link"
          size="sm"
          className={NOTICE_ACTION_CLASS}
          data-testid="env-chat-warning-open"
          onClick={() => {
            if (isMobile) setMobileSessionPanel(sessionId, "environment");
            else addEnvironmentPanel();
          }}
        >
          {t("task:envPanelViewEnvironment")}
        </Button>
        {mode === "saved" && (
          <Button
            type="button"
            variant="ghost"
            size="sm"
            className={NOTICE_ACTION_CLASS}
            data-testid="env-chat-warning-dismiss"
            onClick={() => clearEnvironmentApplyPending(sessionId)}
          >
            {t("task:dismiss")}
          </Button>
        )}
      </span>
    </div>
  );
}

function TaskPrepareFailureNotice({
  panelState,
  onSubmit,
}: {
  panelState: ChatPanelState;
  onSubmit?: (payload: { message: string }) => unknown;
}) {
  const sessionId = panelState.resolvedSessionId;
  const session = panelState.session;
  const prepareState = useAppStore((state) =>
    sessionId ? state.prepareProgress.bySessionId[sessionId] : undefined,
  );
  const setup = useTaskEnvironmentSetup(panelState.taskId ?? null);
  const recovery = useSessionRecoveryActions({
    taskId: panelState.taskId ?? "",
    sessionId: sessionId ?? "",
  });
  const scripts = failedEnvironmentScripts(prepareState?.steps ?? []);
  const stopped = session?.state === "FAILED" || session?.state === "CANCELLED";
  const canAskAgent = Boolean(
    setup.snapshot?.eligible && session?.task_environment_id && !session.is_passthrough,
  );
  if (scripts.length === 0) return null;
  return (
    <PrepareFailureNotice
      scripts={scripts}
      profileId={setup.profileId ?? undefined}
      stopped={stopped}
      canAskAgent={canAskAgent}
      onSubmit={onSubmit}
      onRetry={() => recovery.handleRecover("resume")}
      onStartFresh={() => recovery.handleRecover("fresh_start")}
      retryBusy={Boolean(recovery.busyAction)}
    />
  );
}

/** Announces restart progress without showing the competing agent-start hint. */
export function ComposerStatusNotices({
  panelState,
  showAgentStartHint,
  executorUnavailable,
  isRestarting,
  onSubmit,
}: {
  panelState: ChatPanelState;
  showAgentStartHint: boolean;
  executorUnavailable: boolean;
  isRestarting: boolean;
  onSubmit?: (payload: { message: string }) => unknown;
}) {
  const session = panelState.session;
  const composerRecovery = useSessionComposerRecovery(session?.id);
  const needsRecovery = composerNeedsRecovery(panelState);
  const hasPrepareFailure = useHasPrepareFailure(panelState.resolvedSessionId ?? undefined);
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
      <RouteEventHistory sessionId={panelState.session?.id} />
      {hasPrepareFailure && (
        <TaskPrepareFailureNotice panelState={panelState} onSubmit={onSubmit} />
      )}
      <DynamicRouteRecovery
        session={panelState.session}
        ownedByCard={Boolean(composerRecovery?.model)}
      />
      <ComposerAgentStartHint
        show={showAgentStartHint && !isRestarting && !hasPrepareFailure}
        needsRecovery={needsRecovery}
        executorUnavailable={executorUnavailable}
        hasPendingClarification={panelState.hasPendingClarification}
      />
      <PlanCommentMigrationNotice {...panelState.planCommentMigration} />
      <ProviderWaitNotice session={panelState.session} />
    </>
  );
}

function composerNeedsRecovery(panelState: ChatPanelState): boolean {
  const session = panelState.session;
  if (!session) return panelState.needsRecovery;
  const recoveryView = summarizeRecoveryView(session, summaryForSession(session), true);
  return panelState.needsRecovery || Boolean(recoveryView?.sendBlocked);
}

function useHasPrepareFailure(sessionId?: string): boolean {
  const prepareState = useAppStore((state) => state.prepareProgress.bySessionId[sessionId ?? ""]);
  return failedEnvironmentScripts(prepareState?.steps ?? []).length > 0;
}
