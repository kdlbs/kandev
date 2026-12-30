"use client";
import { isSessionShutdownRefreshAvailable } from "@/lib/session/session-shutdown-state";

import { memo, useCallback, useEffect, useMemo, useRef, useState } from "react";
import { IconPlus, IconStar } from "@tabler/icons-react";
import { Button } from "@kandev/ui/button";
import { AgentLogo } from "@/components/agent-logo";
import { useResponsiveBreakpoint } from "@/hooks/use-responsive-breakpoint";
import { useAppStore } from "@/components/state-provider";
import { useTaskSessions } from "@/hooks/use-task-sessions";
import { useSessionActions } from "@/hooks/domains/session/use-session-actions";
import { NewSessionDialog, type HandoffPreset } from "../new-session-dialog";
import { persistedSessionModels } from "../session-tab-title";
import { useSessionTitles } from "../use-session-titles";
import { formatTaskSessionStateLabel } from "@/lib/ui/state-labels";
import { getSessionStateIcon } from "@/lib/ui/state-icons";
import { repositorySlug } from "@/lib/repository-slug";
import { useSessionPendingInput, type PendingInput } from "@/hooks/use-task-pending-input";
import type { ForegroundActivity, TaskSession, TaskSessionState } from "@/lib/types/http";
import type { AgentProfileOption } from "@/lib/state/slices";
import { resolveSessionModelSummary } from "@/components/task/model-selector";
import { useTranslation } from "react-i18next";
import { t } from "@/lib/i18n";
import { MobileSessionDeleteConfirmation } from "./mobile-session-delete-confirmation";
import { SessionShutdownFeedback } from "../session-shutdown-feedback";
import { SessionActionsMenu } from "./session-actions-menu";
import { parseTurnTimestamp } from "@/lib/state/slices/session/turn-actions";
import {
  SessionRecoveryIndicator,
  useSessionRecoveryIndicator,
} from "../session-recovery-indicator";

import { selectAgentSubscriptionWatchCount } from "@/lib/state/slices/agent-subscriptions/agent-subscriptions-slice";
import type { TaskAgentSubscriptions } from "@/lib/api/domains/agent-subscriptions-api";
import { SubscriptionBellCount } from "../subscriptions/subscription-bell-count";

export type SessionRow = {
  id: string;
  agentName: string | null;
  agentLabel: string;
  modelLabel: string | null;
  repositoryLabel: string | null;
  state: TaskSessionState | null;
  foregroundActivity: ForegroundActivity | null;
  /** True when the session is waiting on the operator to notice, not to act —
   *  a settled session with a positively-sampled background process still
   *  live (spec: docs/specs/disambiguate-waiting/spec.md). */
  parkedOnBackgroundWork: boolean;
  isPrimary: boolean;
  index: number;
  startedAt: string;
  session: TaskSession;
  subscriptionWatchCount: number;
};

type SessionRowContext = {
  titles: Record<string, string>;
  agentProfiles: AgentProfileOption[];
  modelLabelsBySessionId: ReadonlyMap<string, string>;
  primarySessionId: string | null | undefined;
  repositoryLabelsById: ReadonlyMap<string, string>;
  subscriptionSnapshot: TaskAgentSubscriptions | undefined;
};

function buildSessionRows(sessions: TaskSession[], context: SessionRowContext): SessionRow[] {
  const sorted = [...sessions].sort(
    (a, b) => new Date(a.started_at).getTime() - new Date(b.started_at).getTime(),
  );
  return sorted.map((session, index) => buildSessionRow(session, index, context));
}

function resolveSessionAgentLabel(
  name: string | null | undefined,
  profile: AgentProfileOption | undefined,
  modelLabel: string | null,
) {
  const labelParts = profile?.label.split(" • ") ?? [];
  return name || modelLabel || labelParts[1] || labelParts[0] || profile?.label || t("task:agent");
}

function buildSessionRow(
  session: TaskSession,
  index: number,
  context: SessionRowContext,
): SessionRow {
  const { titles, agentProfiles, modelLabelsBySessionId, primarySessionId, repositoryLabelsById } =
    context;
  const profile = agentProfiles.find((item) => item.id === session.agent_profile_id);
  const modelLabel = modelLabelsBySessionId.get(session.id) ?? null;
  const title = session.name
    ? (titles[session.id] ?? session.name)
    : (modelLabel ?? titles[session.id]);
  const repositoryLabel = session.repository_id
    ? (repositoryLabelsById.get(session.repository_id) ?? null)
    : null;
  return {
    id: session.id,
    agentName: profile?.agent_name ?? null,
    agentLabel: resolveSessionAgentLabel(title, profile, modelLabel),
    modelLabel,
    repositoryLabel,
    state: (session.state as TaskSessionState | undefined) ?? null,
    foregroundActivity: session.foreground_activity ?? null,
    parkedOnBackgroundWork: !!session.parked_on_background_work,
    isPrimary: primarySessionId ? session.id === primarySessionId : !!session.is_primary,
    index: index + 1,
    startedAt: session.started_at,
    session,
    subscriptionWatchCount: selectAgentSubscriptionWatchCount(
      context.subscriptionSnapshot,
      session.id,
    ),
  };
}

function latestSessionProjection(
  taskId: string,
  membership: TaskSession,
  live: TaskSession | undefined,
): TaskSession {
  if (!live || membership.task_id !== taskId || live.task_id !== taskId) return membership;
  const membershipUpdatedAt = parseTurnTimestamp(membership.updated_at);
  const liveUpdatedAt = parseTurnTimestamp(live.updated_at);
  if (liveUpdatedAt === null) return membership;
  if (membershipUpdatedAt === null || liveUpdatedAt > membershipUpdatedAt) return live;
  return membership;
}

// The mobile sessions section reads the per-session substate through the same
// shared vocabulary as the desktop session switcher and the reopen menu
// `getSessionStateIcon` carries background-running
// as a spinner distinct — by SHAPE and MOTION, not hue alone — from generating
// (a static dot) and from done (a check), so the three read apart even in a
// grayscale scan. The label reinforces the distinction in words: while spawned
// background work runs, the row reads "Working in background" rather than the
// bare "Running", so background is never confused with generating.
// A catalog key, not copy: `t()` at module scope would freeze at the boot locale.
const BACKGROUND_RUNNING_LABEL_KEY = "task:workingInBackground";

function sessionStateLabel(
  state: TaskSessionState,
  foregroundActivity: ForegroundActivity | null,
  pending: PendingInput,
  parkedOnBackgroundWork: boolean,
): string {
  const canRequestInput = state === "RUNNING" || state === "WAITING_FOR_INPUT";
  if (canRequestInput && pending.permission) return t("task:approval");
  if (canRequestInput && pending.clarification) {
    return t("task:question");
  }
  if (canRequestInput && foregroundActivity === "generating") {
    return formatTaskSessionStateLabel("RUNNING");
  }
  if (canRequestInput && foregroundActivity === "background") {
    return t(BACKGROUND_RUNNING_LABEL_KEY);
  }
  if (canRequestInput && parkedOnBackgroundWork) {
    return t(BACKGROUND_RUNNING_LABEL_KEY);
  }
  return state === "WAITING_FOR_INPUT" ? "" : formatTaskSessionStateLabel(state);
}

function StateBadge({
  sessionId,
  state,
  foregroundActivity,
  parkedOnBackgroundWork,
  testId,
  recovering,
}: {
  sessionId: string;
  state: TaskSessionState | null;
  foregroundActivity: ForegroundActivity | null;
  parkedOnBackgroundWork: boolean;
  testId?: string;
  recovering: boolean;
}) {
  const pending = useSessionPendingInput(sessionId);
  if (!state || (recovering && !pending.permission && !pending.clarification)) return null;
  const label = sessionStateLabel(state, foregroundActivity, pending, parkedOnBackgroundWork);
  if (!label) return null;
  return (
    <span
      data-testid={testId}
      title={label}
      className="flex items-center gap-1 whitespace-nowrap text-[10px] font-medium leading-none text-muted-foreground shrink-0"
    >
      {getSessionStateIcon(state, "h-3 w-3 shrink-0", {
        foregroundActivity,
        hasPendingClarification: pending.clarification,
        hasPendingPermission: pending.permission,
        parkedOnBackgroundWork,
      })}
      {label}
    </span>
  );
}

export function MobileSessionRowStatus({ row }: { row: SessionRow }) {
  const indicator = useSessionRecoveryIndicator(row.session);
  return (
    <>
      <SessionRecoveryIndicator
        indicator={indicator}
        sessionName={row.agentLabel}
        testId={`mobile-session-recovery-${row.id}`}
        showLabel
        className="max-w-[45%]"
      />
      <StateBadge
        recovering={indicator !== null}
        sessionId={row.id}
        state={row.state}
        foregroundActivity={row.foregroundActivity}
        parkedOnBackgroundWork={row.parkedOnBackgroundWork}
        testId={`mobile-session-state-${row.id}`}
      />
    </>
  );
}

function SessionIdentity({ row }: { row: SessionRow }) {
  return (
    <div className="flex min-w-0 flex-1 flex-col">
      <span className="truncate text-sm">{row.agentLabel}</span>
      {row.session.name && row.modelLabel && row.agentLabel.trim() !== row.modelLabel.trim() && (
        <span
          className="truncate text-[11px] text-muted-foreground"
          data-testid={`mobile-session-model-${row.id}`}
        >
          {row.modelLabel}
        </span>
      )}
      {row.repositoryLabel && (
        <span
          className="truncate text-[11px] text-muted-foreground"
          data-testid={`mobile-session-repository-${row.id}`}
        >
          {row.repositoryLabel}
        </span>
      )}
    </div>
  );
}

function SessionRowDetails({ row }: { row: SessionRow }) {
  return (
    <div className="flex min-w-0 flex-1 flex-col gap-1">
      <SessionIdentity row={row} />
      <div className="flex min-w-0 flex-wrap items-center gap-x-2 gap-y-1">
        <SubscriptionBellCount
          count={row.subscriptionWatchCount}
          testId={`mobile-session-subscription-count-${row.id}`}
        />
        <MobileSessionRowStatus row={row} />
      </div>
    </div>
  );
}

/** Connects one session's menu and delete confirmation to its shared lifecycle actions. */
function SessionRowTrailingActions({
  row,
  taskId,
  totalSessions,
  isConfirming,
  onAskDelete,
  onCancelDelete,
  onHandoffProfile,
  actions,
}: {
  row: SessionRow;
  taskId: string;
  totalSessions: number;
  isConfirming: boolean;
  onAskDelete: () => void;
  onCancelDelete: () => void;
  onHandoffProfile: (profileId: string) => void;
  actions: ReturnType<typeof useSessionActions>;
}) {
  const { isMobile } = useResponsiveBreakpoint();
  const triggerRef = useRef<HTMLButtonElement>(null);
  return (
    <>
      <MobileSessionDeleteConfirmation
        focusReturnRef={triggerRef}
        open={isConfirming}
        targetKey={`${taskId}:${row.id}`}
        sessionState={row.state}
        isPrimary={row.isPrimary}
        isOnlySession={totalSessions === 1}
        targetName={row.agentLabel}
        onCancel={onCancelDelete}
        onClose={onCancelDelete}
        onConfirm={() => void actions.remove({ feedback: "inline" })}
      />
      {(!isConfirming || isMobile) && (
        <SessionActionsMenu
          triggerRef={triggerRef}
          taskId={taskId}
          state={row.state}
          isPrimary={row.isPrimary}
          onSetPrimary={() => void actions.setPrimary()}
          onStop={() => void actions.stop({ feedback: "inline" })}
          onResume={() => void actions.resume()}
          onRestart={() => void actions.restart()}
          isRestarting={actions.isRestarting}
          isPending={actions.isPending}
          canRefreshShutdown={isSessionShutdownRefreshAvailable(actions.shutdownFeedback)}
          onRefreshShutdown={() => void actions.refreshShutdown()}
          onAskDelete={onAskDelete}
          onHandoffProfile={onHandoffProfile}
        />
      )}
    </>
  );
}

function SessionRowItem({
  row,
  taskId,
  isActive,
  totalSessions,
  isConfirming,
  onAskDelete,
  onCancelDelete,
  onSelect,
  onLaunched,
}: {
  row: SessionRow;
  taskId: string;
  isActive: boolean;
  totalSessions: number;
  isConfirming: boolean;
  onAskDelete: () => void;
  onCancelDelete: () => void;
  onSelect: (sessionId: string) => void;
  onLaunched: () => void;
}) {
  const [handoffOpen, setHandoffOpen] = useState(false);
  const [handoffPreset, setHandoffPreset] = useState<HandoffPreset | null>(null);
  const actions = useSessionActions({ sessionId: row.id, taskId });
  const showBadges = totalSessions > 1;
  const handleHandoffProfile = useCallback(
    (profileId: string) => {
      setHandoffPreset({ sourceSessionId: row.id, targetProfileId: profileId });
      setHandoffOpen(true);
    },
    [row.id],
  );

  return (
    <>
      <div
        role="button"
        tabIndex={0}
        aria-current={isActive ? "true" : undefined}
        onClick={() => onSelect(row.id)}
        onKeyDown={(e) => {
          if (e.key === "Enter" || e.key === " ") {
            e.preventDefault();
            onSelect(row.id);
          }
        }}
        data-testid={`mobile-session-row-${row.id}`}
        className={`flex items-start gap-2 border px-2 py-2 rounded-md cursor-pointer select-none ${
          isActive ? "border-primary/50 bg-card" : "border-transparent hover:bg-muted"
        }`}
      >
        {row.isPrimary && showBadges && (
          <IconStar className="h-3.5 w-3.5 fill-foreground/60 stroke-0 shrink-0" />
        )}
        {showBadges && (
          <span className="text-[11px] font-medium leading-none text-muted-foreground bg-foreground/10 rounded px-1.5 py-0.5 shrink-0">
            {row.index}
          </span>
        )}
        {row.agentName && <AgentLogo agentName={row.agentName} size={16} className="shrink-0" />}
        <SessionRowDetails row={row} />
        <SessionRowTrailingActions
          row={row}
          taskId={taskId}
          totalSessions={totalSessions}
          isConfirming={isConfirming}
          onAskDelete={onAskDelete}
          onCancelDelete={onCancelDelete}
          onHandoffProfile={handleHandoffProfile}
          actions={actions}
        />
      </div>
      {actions.shutdownFeedback && (
        <div className="px-2 pb-2" data-testid={`mobile-session-feedback-wrap-${row.id}`}>
          <SessionShutdownFeedback
            entry={actions.shutdownFeedback}
            onRetry={() => actions.retryShutdown({ feedback: "inline" })}
            onRefresh={actions.refreshShutdown}
          />
        </div>
      )}
      {handoffPreset && (
        <NewSessionDialog
          open={handoffOpen}
          onOpenChange={(open) => {
            setHandoffOpen(open);
            if (!open) setHandoffPreset(null);
          }}
          onLaunched={onLaunched}
          taskId={taskId}
          handoff={handoffPreset}
        />
      )}
    </>
  );
}

export function useSessionRows(taskId: string | null) {
  // `buildSessionRows` resolves its agent-name fallback through the module-level
  // `t`, so the language has to reach the memo below for that label to follow a
  // runtime locale switch.
  const { i18n } = useTranslation();
  const agentProfiles = useAppStore((s) => s.agentProfiles.items);
  const liveSessionsById = useAppStore((s) => s.taskSessions.items);
  const activeModelsBySessionId = useAppStore((s) => s.activeModel.bySessionId);
  const sessionModelsById = useAppStore((s) => s.sessionModels.bySessionId);
  const repositoriesByWorkspace = useAppStore((s) => s.repositories.itemsByWorkspaceId);
  const subscriptionSnapshot = useAppStore((state) =>
    taskId ? state.agentSubscriptions.byTaskId[taskId] : undefined,
  );
  const primarySessionId = useAppStore((s) => {
    if (!taskId) return null;
    const task = s.kanban.tasks.find((t: { id: string }) => t.id === taskId);
    return task?.primarySessionId ?? null;
  });
  const { sessions, isLoading, error, loadSessions } = useTaskSessions(taskId);
  const currentSessions = useMemo(
    () =>
      sessions.map((session) =>
        latestSessionProjection(taskId ?? "", session, liveSessionsById[session.id]),
      ),
    [liveSessionsById, sessions, taskId],
  );
  const modelLabelsBySessionId = useMemo(() => {
    const labels = new Map<string, string>();
    for (const session of currentSessions) {
      const label = resolveSessionModelSummary(
        session,
        activeModelsBySessionId[session.id],
        sessionModelsById[session.id] ?? persistedSessionModels(session),
        agentProfiles,
      );
      if (label) labels.set(session.id, label);
    }
    return labels;
  }, [activeModelsBySessionId, agentProfiles, currentSessions, sessionModelsById]);
  const repositoryLabelsById = useMemo(() => {
    const sessionRepositoryIds = new Set(
      sessions.flatMap((session) => (session.repository_id ? [session.repository_id] : [])),
    );
    if (sessionRepositoryIds.size <= 1) return new Map<string, string>();
    const labels = new Map<string, string>();
    for (const repository of Object.values(repositoriesByWorkspace).flat()) {
      if (sessionRepositoryIds.has(repository.id)) {
        labels.set(repository.id, repositorySlug(repository));
      }
    }
    return labels;
  }, [repositoriesByWorkspace, sessions]);
  const titles = useSessionTitles(currentSessions, false);
  const rows = useMemo(
    () =>
      buildSessionRows(currentSessions, {
        titles,
        agentProfiles,
        modelLabelsBySessionId,
        primarySessionId,
        repositoryLabelsById,
        subscriptionSnapshot,
      }),
    // eslint-disable-next-line react-hooks/exhaustive-deps -- i18n.language is the locale trigger
    [
      currentSessions,
      titles,
      agentProfiles,
      modelLabelsBySessionId,
      primarySessionId,
      repositoryLabelsById,
      subscriptionSnapshot,
      i18n.language,
    ],
  );
  return { rows, isLoading, error, loadSessions, primarySessionId };
}

export const MobileSessionsList = memo(function MobileSessionsList({
  taskId,
  activeSessionId,
  open,
  onClose,
}: {
  taskId: string | null;
  activeSessionId: string | null;
  open: boolean;
  onClose: () => void;
}) {
  const { t } = useTranslation();
  const setActiveSession = useAppStore((s) => s.setActiveSession);
  const { rows, isLoading, error, loadSessions } = useSessionRows(taskId);
  const [launchOpen, setLaunchOpen] = useState(false);
  const [confirmDeleteSessionId, setConfirmDeleteSessionId] = useState<string | null>(null);

  useEffect(() => {
    if (!open) setConfirmDeleteSessionId(null);
  }, [open]);

  const handleSelect = useCallback(
    (sessionId: string) => {
      if (!taskId) return;
      setConfirmDeleteSessionId(null);
      setActiveSession(taskId, sessionId);
      onClose();
    },
    [taskId, setActiveSession, onClose],
  );

  if (!taskId) {
    return (
      <div className="text-xs text-muted-foreground px-2 py-6 text-center">
        {t("task:noActiveTask")}
      </div>
    );
  }

  return (
    <div className="flex flex-col gap-2 px-1">
      <div className="flex items-center justify-between px-1">
        <span className="text-xs font-medium text-muted-foreground">
          {t("task:sessionCount", { count: rows.length })}
        </span>
        <Button
          size="sm"
          variant="outline"
          className="h-11 gap-1 cursor-pointer"
          onClick={() => setLaunchOpen(true)}
          data-testid="mobile-launch-session"
        >
          <IconPlus className="h-4 w-4" />
          {t("task:newSession")}
        </Button>
      </div>
      <div className="flex flex-col gap-0.5">
        <MobileSessionListStatus
          isLoading={isLoading}
          error={error}
          rowCount={rows.length}
          onRetry={() => void loadSessions(true)}
        />
        {rows.map((row) => (
          <SessionRowItem
            key={row.id}
            row={row}
            taskId={taskId}
            isActive={row.id === activeSessionId}
            totalSessions={rows.length}
            isConfirming={row.id === confirmDeleteSessionId}
            onAskDelete={() => setConfirmDeleteSessionId(row.id)}
            onCancelDelete={() => setConfirmDeleteSessionId(null)}
            onSelect={handleSelect}
            onLaunched={onClose}
          />
        ))}
      </div>
      {launchOpen && (
        <NewSessionDialog
          open={launchOpen}
          onOpenChange={setLaunchOpen}
          onLaunched={onClose}
          taskId={taskId}
        />
      )}
    </div>
  );
});

function MobileSessionListStatus({
  isLoading,
  error,
  rowCount,
  onRetry,
}: {
  isLoading: boolean;
  error: string | null;
  rowCount: number;
  onRetry: () => void;
}) {
  const { t } = useTranslation();
  if (isLoading && rowCount === 0) {
    return (
      <div className="text-xs text-muted-foreground px-2 py-4 text-center">
        {t("task:loadingSessions")}
      </div>
    );
  }
  if (error) {
    return (
      <div
        role="alert"
        className="flex items-center justify-between gap-3 rounded-md border border-destructive/30 px-3 py-2 text-xs text-muted-foreground"
        data-testid="mobile-sessions-load-error"
      >
        <span>{t("account:failedToLoadSessions")}</span>
        <Button
          type="button"
          variant="outline"
          className="min-h-11 shrink-0 cursor-pointer"
          onClick={onRetry}
          disabled={isLoading}
          data-testid="mobile-sessions-retry"
        >
          {t("task:retry")}
        </Button>
      </div>
    );
  }
  if (!isLoading && rowCount === 0) {
    return (
      <div className="text-xs text-muted-foreground px-2 py-4 text-center">
        {t("task:noSessionsYetLaunchOneTo")}
      </div>
    );
  }
  return null;
}
