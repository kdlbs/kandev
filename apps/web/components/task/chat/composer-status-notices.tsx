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
  isEnvironmentKept,
  LOADING_PENDING,
} from "@/components/task/environment/environment-pending";
import { isTerminalSessionState } from "@/lib/ws/handlers/session-selection";
import { useResponsiveBreakpoint } from "@/hooks/use-responsive-breakpoint";
import { useEnvironmentReload } from "@/hooks/domains/session/use-environment-reload";
import { useKeepOldValues } from "@/hooks/domains/session/use-keep-old-values";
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
import { ProviderWaitNotice } from "./provider-wait-notice";
import { SessionDeliveryStorageNotice } from "./session-delivery-storage-notice";
import { RemoteContinuitySummary } from "./remote-continuity-summary";
import { summarizeRecoveryView } from "./remote-continuity-view";
import { summaryForSession } from "@/lib/session-recovery-summary";
import { SessionMemoryPressureNotice } from "./session-memory-pressure-notice";
import type { ChatPanelState } from "./use-chat-panel-state";

const LINK_BUTTON_CLASS = "min-h-7 cursor-pointer px-1 max-md:min-h-11 pointer-coarse:min-h-11";

/** Why the warning shows, then what reload or its fix does. */
function ChatWarningMessage({
  mode,
  offerReload,
  unavailableReason,
}: {
  mode: string;
  offerReload: boolean;
  unavailableReason?: string;
}) {
  if (mode !== "pending") {
    return <span className="min-w-0 flex-1">{t("task:envPanelChatFreshnessUnverified")}</span>;
  }
  return (
    <div className="flex min-w-0 flex-1 basis-64 flex-col gap-0.5">
      <p data-testid="env-chat-warning-why">{t("task:envChatWarningWhy")}</p>
      {unavailableReason ? (
        <EnvironmentReloadUnavailableReason
          reason={unavailableReason}
          testId="env-chat-warning-reason"
        />
      ) : (
        offerReload && <p>{t("task:envChatWarningReload")}</p>
      )}
    </div>
  );
}

function KeepOldValuesButton({ sessionId }: { sessionId: string }) {
  const { saving, keep } = useKeepOldValues(sessionId);
  return (
    <Button
      type="button"
      variant="link"
      size="sm"
      className={cn(LINK_BUTTON_CLASS, "max-md:w-full")}
      data-testid="env-chat-warning-keep"
      disabled={saving}
      onClick={() => void keep()}
    >
      {t("task:envKeepOldValues")}
    </Button>
  );
}

/** The session's freshness result and which chat warning, if any, it calls for. */
function useChatFreshnessNotice(sessionId: string | null) {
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
  const fallbackPending = isEnvironmentApplyPending(
    saveSignal,
    { taskEnvironmentId: session?.task_environment_id ?? null, agentExecutionId },
    !isTerminalSessionState(session?.state),
  );
  return { pending, mode: chatFreshnessNoticeMode(pending, fallbackPending) };
}

function TaskEnvironmentChatNotice({ sessionId }: { sessionId: string | null }) {
  const { pending, mode } = useChatFreshnessNotice(sessionId);
  const setMobileSessionPanel = useAppStore((state) => state.setMobileSessionPanel);
  const addEnvironmentPanel = useDockviewStore((state) => state.addEnvironmentPanel);
  const { isMobile } = useResponsiveBreakpoint();
  const reload = useEnvironmentReload(sessionId);
  if (!sessionId || isEnvironmentKept(pending) || mode === "none") return null;
  const offerReload = mode === "pending" && reload.available;
  const unavailableReason = mode === "pending" ? reload.unavailableReason : undefined;
  const offerKeep = mode === "pending" && Boolean(pending.revision);
  const fullWidthOnPhone = offerReload || Boolean(unavailableReason) || offerKeep;

  return (
    <div
      className="mx-1 mb-1 flex flex-wrap items-center justify-between gap-x-2 gap-y-1 rounded-md border border-warning/40 bg-warning/9 px-2 py-1 text-xs"
      role="status"
      data-testid="env-chat-warning"
      data-state={mode}
    >
      <ChatWarningMessage
        mode={mode}
        offerReload={offerReload}
        unavailableReason={unavailableReason}
      />
      {unavailableReason && (
        <EnvironmentReloadFixButton
          sessionId={sessionId}
          reason={unavailableReason}
          testId="env-chat-warning-fix"
        />
      )}
      {offerReload && <EnvironmentReloadButton control={reload} testId="env-chat-warning-reload" />}
      <Button
        type="button"
        variant="link"
        size="sm"
        className={cn(LINK_BUTTON_CLASS, fullWidthOnPhone && "max-md:w-full")}
        data-testid="env-chat-warning-open"
        onClick={() => {
          if (isMobile) setMobileSessionPanel(sessionId, "environment");
          else addEnvironmentPanel();
        }}
      >
        {t("task:envPanelViewEnvironment")}
      </Button>
      {offerKeep && <KeepOldValuesButton sessionId={sessionId} />}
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
      <ProviderWaitNotice session={panelState.session} />
    </>
  );
}
