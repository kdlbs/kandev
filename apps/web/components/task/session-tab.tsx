"use client";
import { isSessionShutdownRefreshAvailable } from "@/lib/session/session-shutdown-state";

import { useCallback, useEffect, useMemo, useState, type RefObject } from "react";
import { DockviewDefaultTab, type IDockviewPanelHeaderProps } from "dockview-react";
import { useTranslation } from "react-i18next";
import { IconAlertCircle, IconStar } from "@tabler/icons-react";
import { AgentLogo } from "@/components/agent-logo";
import { GridSpinner } from "@/components/grid-spinner";
import { ContextMenu, ContextMenuTrigger } from "@kandev/ui/context-menu";
import { useAppStore } from "@/components/state-provider";
import { useDockviewStore } from "@/lib/state/dockview-store";
import { useSessionActions } from "@/hooks/domains/session/use-session-actions";
import { shareableSessionStateClient } from "@/components/task/share/share-button";
import type { HandoffPreset } from "@/components/task/new-session-dialog";
import { SessionContextMenuItems, SessionTabDialogs } from "./session-tab-menu";
import type { TaskSessionState } from "@/lib/types/http";
import { isSessionActive } from "./session-sort";
import { selectSessionTabTitle } from "./session-tab-title";
import { TabRenameInput } from "./tab-rename-input";
import { useTabMaximizeOnDoubleClick } from "./use-tab-maximize";
import { SessionTabCloseAction } from "./session-tab-close-action";
import { clearHiddenSessionPanel, hideSessionPanel } from "./dockview-hidden-session-panels";
import { useSessionTabDelete, useSessionTabDeleteControls } from "./use-session-tab-delete";
import { useSessionTabUserActivationIntent } from "./use-session-tab-user-activation";
import { limitSessionName, useSessionRenameCommitter } from "./use-session-rename";
import {
  countVisibleSessionPanels,
  shouldShowSessionTabCloseAction,
} from "./session-tab-visibility";
import { SessionShutdownFeedback } from "./session-shutdown-feedback";
import {
  SessionRecoveryIndicator,
  useSessionRecoveryIndicator,
} from "./session-recovery-indicator";
import { selectAgentSubscriptionWatchCount } from "@/lib/state/slices/agent-subscriptions/agent-subscriptions-slice";
import { SubscriptionBellCount } from "./subscriptions/subscription-bell-count";

function useSessionTabState(sessionId: string | undefined) {
  const isPrimary = useAppStore((state) => {
    const activeTaskId = state.tasks.activeTaskId;
    if (!activeTaskId || !sessionId) return false;
    const task = state.kanban.tasks.find((t: { id: string }) => t.id === activeTaskId);
    if (task?.primarySessionId) return task.primarySessionId === sessionId;
    return state.taskSessions.items[sessionId]?.is_primary === true;
  });
  const sessionState = useAppStore((state) => {
    if (!sessionId) return null;
    return state.taskSessions.items[sessionId]?.state ?? null;
  }) as TaskSessionState | null;
  const taskId = useAppStore((state) => state.tasks.activeTaskId);
  const sessionName = useAppStore((state) => {
    if (!sessionId) return null;
    return state.taskSessions.items[sessionId]?.name ?? null;
  });
  const tabTitle = useAppStore((state) => {
    if (!sessionId) return null;
    return selectSessionTabTitle(state, sessionId);
  });
  const agentName = useAppStore((state) => {
    if (!sessionId) return null;
    const session = state.taskSessions.items[sessionId];
    if (!session?.agent_profile_id) return null;
    return (
      state.agentProfiles.items.find((p: { id: string }) => p.id === session.agent_profile_id)
        ?.agent_name ?? null
    );
  });
  const sessionNumber = useAppStore((state) => {
    if (!sessionId) return null;
    const activeTaskId = state.tasks.activeTaskId;
    const sessions = activeTaskId ? state.taskSessionsByTask.itemsByTaskId[activeTaskId] : null;
    if (!sessions) return null;
    // Sort chronologically (oldest first) so indexes are stable regardless of
    // which session is primary or the backend's default DESC ordering.
    const sorted = [...sessions].sort(
      (a: { started_at: string }, b: { started_at: string }) =>
        new Date(a.started_at).getTime() - new Date(b.started_at).getTime(),
    );
    const idx = sorted.findIndex((s: { id: string }) => s.id === sessionId);
    return idx >= 0 ? idx + 1 : null;
  });
  const sessionCount = useAppStore((state) => {
    const activeTaskId = state.tasks.activeTaskId;
    if (!activeTaskId) return 0;
    return state.taskSessionsByTask.itemsByTaskId[activeTaskId]?.length ?? 0;
  });
  const recoverySession = useAppStore((state) =>
    sessionId ? state.taskSessions.items[sessionId] : null,
  );
  const recoveryIndicator = useSessionRecoveryIndicator(recoverySession);
  const subscriptionWatchCount = useAppStore((state) =>
    taskId && sessionId
      ? selectAgentSubscriptionWatchCount(state.agentSubscriptions.byTaskId[taskId], sessionId)
      : 0,
  );
  return {
    isPrimary,
    sessionState,
    taskId,
    tabTitle,
    sessionName,
    agentName,
    sessionNumber,
    sessionCount,
    recoveryIndicator,
    subscriptionWatchCount,
  };
}

/** Binds captured session actions to the tab's panel lifecycle and visible sibling count. */
function useSessionTabActions(
  sessionId: string | undefined,
  taskId: string | null,
  api: IDockviewPanelHeaderProps["api"],
  containerApi: IDockviewPanelHeaderProps["containerApi"],
) {
  const dockviewApi = useDockviewStore((state) => state.api);
  const taskSessions = useAppStore((state) =>
    taskId ? state.taskSessionsByTask.itemsByTaskId[taskId] : undefined,
  );
  const taskSessionIds = useMemo(
    () => new Set(taskSessions?.map((session) => session.id) ?? []),
    [taskSessions],
  );
  const [visibleSessionCount, setVisibleSessionCount] = useState(0);
  useEffect(() => {
    const update = () =>
      setVisibleSessionCount(countVisibleSessionPanels(containerApi.panels, taskSessionIds));
    update();
    const added = containerApi.onDidAddPanel(update);
    const removed = containerApi.onDidRemovePanel(update);
    return () => {
      added.dispose();
      removed.dispose();
    };
  }, [containerApi, taskSessionIds]);
  const onDeleted = useCallback(() => {
    if (sessionId) clearHiddenSessionPanel(containerApi, sessionId);
    const panel = containerApi.getPanel(api.id);
    if (panel) containerApi.removePanel(panel);
  }, [api.id, containerApi, sessionId]);
  const {
    setPrimary: handleSetPrimary,
    stop: handleStop,
    resume: handleResume,
    restart: handleRestart,
    isRestarting,
    isPending,
    isBlocked,
    shutdownFeedback,
    retryShutdown: handleRetryShutdown,
    refreshShutdown: handleRefreshShutdown,
    remove: handleDelete,
  } = useSessionActions({ sessionId, taskId, onDeleted });
  const handleCloseOthers = useCallback(() => {
    const toClose = api.group.panels.filter((p) => p.id !== api.id);
    for (const panel of toClose) containerApi.removePanel(panel);
  }, [api, containerApi]);
  const handleHide = useCallback(() => {
    if (sessionId) hideSessionPanel(dockviewApi ?? containerApi, sessionId, taskId ?? undefined);
  }, [containerApi, dockviewApi, sessionId, taskId]);
  return {
    handleSetPrimary,
    handleStop,
    handleResume,
    handleRestart,
    isRestarting,
    isPending,
    isBlocked,
    canRefreshShutdown: isSessionShutdownRefreshAvailable(shutdownFeedback),
    shutdownFeedback,
    handleRetryShutdown,
    handleRefreshShutdown,
    handleDelete,
    handleCloseOthers,
    handleHide,
    visibleSessionCount,
  };
}

function useDockviewTabActiveState(api: IDockviewPanelHeaderProps["api"]) {
  const [isActive, setIsActive] = useState(api.isActive);
  useEffect(() => {
    const disposable = api.onDidActiveChange((e) => setIsActive(e.isActive));
    return () => disposable.dispose();
  }, [api]);
  return isActive;
}

function McpTabWarning({ sessionId }: { sessionId: string }) {
  const { t } = useTranslation();
  const failed = useAppStore((state) => state.mcpApplicationWarnings[sessionId]);
  if (!failed) return null;
  return (
    <IconAlertCircle
      role="img"
      aria-label={t("settings:builtinMcp.progress.failed")}
      className="ml-1.5 size-3.5 shrink-0 text-destructive"
    />
  );
}

function SessionTabAgentIcon({
  agentName,
  sessionState,
  isActive,
}: {
  agentName: string | null;
  sessionState: TaskSessionState | null;
  isActive: boolean;
}) {
  if (!agentName) return null;
  const opacity = isActive ? "" : " opacity-50";
  if (isSessionActive(sessionState)) {
    return (
      <GridSpinner className={`ml-1.5 shrink-0 text-[14px] text-muted-foreground${opacity}`} />
    );
  }
  return <AgentLogo agentName={agentName} size={14} className={`ml-1.5 shrink-0${opacity}`} />;
}

function SessionTabPrimaryBadge({
  isPrimary,
  showMultiSessionBadges,
  sessionNumber,
}: {
  isPrimary: boolean;
  showMultiSessionBadges: boolean;
  sessionNumber: number | null;
}) {
  return (
    <>
      {isPrimary && showMultiSessionBadges && (
        <IconStar className="h-3 w-3 fill-foreground/50 stroke-0 shrink-0 ml-2" />
      )}
      {sessionNumber != null && showMultiSessionBadges && (
        <span className="ml-1.5 text-[11px] font-medium leading-none text-muted-foreground bg-foreground/10 rounded px-1.5 py-0.5">
          {sessionNumber}
        </span>
      )}
    </>
  );
}

function SessionTabTriggerContent({
  props,
  sessionId,
  isPrimary,
  showMultiSessionBadges,
  sessionNumber,
  agentName,
  sessionState,
  isActive,
  showDeleteOnClose,
  isDeleting,
  closeBehavior,
  onCloseTab,
  shutdownFeedback,
  onRetryShutdown,
  onRefreshShutdown,
  recoveryIndicator,
  sessionName,
  subscriptionWatchCount,
}: {
  props: IDockviewPanelHeaderProps;
  sessionName: string | null;
  sessionId: string | undefined;
  isPrimary: boolean;
  showMultiSessionBadges: boolean;
  sessionNumber: number | null;
  agentName: string | null;
  sessionState: TaskSessionState | null;
  isActive: boolean;
  showDeleteOnClose: boolean;
  isDeleting: boolean;
  closeBehavior: "delete_session" | "hide_panel";
  onCloseTab: () => void;
  shutdownFeedback?: ReturnType<typeof useSessionActions>["shutdownFeedback"];
  onRetryShutdown?: () => void | Promise<unknown>;
  onRefreshShutdown?: () => void | Promise<unknown>;
  recoveryIndicator?: ReturnType<typeof useSessionRecoveryIndicator>;
  subscriptionWatchCount: number;
}) {
  const { t } = useTranslation();
  const sessionLabel = sessionName || t("task:sessionFallbackLabel");
  return (
    <div className="flex items-center">
      <SessionTabPrimaryBadge
        isPrimary={isPrimary}
        showMultiSessionBadges={showMultiSessionBadges}
        sessionNumber={sessionNumber}
      />
      <SessionTabAgentIcon agentName={agentName} sessionState={sessionState} isActive={isActive} />
      <SubscriptionBellCount
        count={subscriptionWatchCount}
        className="ml-1"
        testId={sessionId ? `session-tab-subscription-count-${sessionId}` : undefined}
      />
      <SessionRecoveryIndicator
        indicator={recoveryIndicator ?? null}
        sessionName={sessionLabel}
        testId={sessionId ? `session-tab-recovery-${sessionId}` : undefined}
        className="ml-1.5"
      />
      {!isActive && sessionId && <McpTabWarning sessionId={sessionId} />}
      <DockviewDefaultTab {...props} hideClose />
      {shutdownFeedback?.feedback === "inline" && (
        <SessionShutdownFeedback
          entry={shutdownFeedback}
          onRetry={onRetryShutdown}
          onRefresh={onRefreshShutdown}
          compact
          className="ml-2"
        />
      )}
      {showDeleteOnClose && (
        <SessionTabCloseAction
          sessionId={sessionId}
          isDeleting={isDeleting}
          closeBehavior={closeBehavior}
          onClose={onCloseTab}
        />
      )}
    </div>
  );
}

/** Bundles the open/close state for the tab's dialogs and inline rename. */
function useSessionTabDialogState(
  sessionId: string | undefined,
  taskId: string | null,
  sessionName: string | null,
) {
  const [confirmDelete, setConfirmDelete] = useState(false);
  const [isRenaming, setIsRenaming] = useState(false);
  const [shareOpen, setShareOpen] = useState(false);
  const [handoffOpen, setHandoffOpen] = useState(false);
  const [handoffPreset, setHandoffPreset] = useState<HandoffPreset | null>(null);
  const handleHandoffProfile = useCallback(
    (profileId: string) => {
      if (!sessionId) return;
      setHandoffPreset({ sourceSessionId: sessionId, targetProfileId: profileId });
      setHandoffOpen(true);
    },
    [sessionId],
  );
  const handleCommitRename = useSessionRenameCommitter(sessionId, taskId, sessionName, () =>
    setIsRenaming(false),
  );
  return {
    confirmDelete,
    setConfirmDelete,
    isRenaming,
    setIsRenaming,
    shareOpen,
    setShareOpen,
    handoffOpen,
    setHandoffOpen,
    handoffPreset,
    setHandoffPreset,
    handleHandoffProfile,
    handleCommitRename,
  };
}

/** Tab body: inline rename input while renaming, normal trigger content otherwise. */
function SessionTabBody({
  props,
  isRenaming,
  renameInitial,
  renameSeqBadge,
  onCommitRename,
  onCancelRename,
  ...contentProps
}: {
  props: IDockviewPanelHeaderProps;
  isRenaming: boolean;
  renameInitial: string;
  renameSeqBadge: number | null;
  onCommitRename: (next: string) => void;
  onCancelRename: () => void;
  sessionName: string | null;
  sessionId: string | undefined;
  isPrimary: boolean;
  showMultiSessionBadges: boolean;
  sessionNumber: number | null;
  agentName: string | null;
  sessionState: TaskSessionState | null;
  isActive: boolean;
  showDeleteOnClose: boolean;
  isDeleting: boolean;
  closeBehavior: "delete_session" | "hide_panel";
  onCloseTab: () => void;
  shutdownFeedback?: ReturnType<typeof useSessionActions>["shutdownFeedback"];
  onRetryShutdown?: () => void | Promise<unknown>;
  onRefreshShutdown?: () => void | Promise<unknown>;
  recoveryIndicator?: ReturnType<typeof useSessionRecoveryIndicator>;
  subscriptionWatchCount: number;
}) {
  if (isRenaming) {
    return (
      <TabRenameInput
        initial={renameInitial}
        seqBadge={renameSeqBadge}
        onCommit={onCommitRename}
        onCancel={onCancelRename}
        testId="session-tab-rename-input"
        limitValue={limitSessionName}
      />
    );
  }
  return <SessionTabTriggerContent props={props} {...contentProps} />;
}

/** Keeps the Dockview panel title synchronized when Dockview restores a stale title. */
function useSessionTabTitleSync(api: IDockviewPanelHeaderProps["api"], tabTitle: string | null) {
  useEffect(() => {
    const syncTitle = () => {
      if (tabTitle && api.title !== tabTitle) api.setTitle(tabTitle);
    };
    syncTitle();
    const disposable = api.onDidTitleChange(syncTitle);
    return () => disposable.dispose();
  }, [tabTitle, api]);
}

type SessionTabDialogHostProps = {
  dialogs: ReturnType<typeof useSessionTabDialogState>;
  deleteState: ReturnType<typeof useSessionTabDelete>;
  menuDeleteAnchorRef: RefObject<HTMLElement | null>;
  menuDeleteFocusBoundaryRef: RefObject<HTMLElement | null>;
  isPrimary: boolean;
  sessionCount: number;
  targetName: string | null;
  taskId: string | null;
  sessionId: string | undefined;
  groupId: string | undefined;
};

function SessionTabDialogHost({
  dialogs,
  deleteState,
  menuDeleteAnchorRef,
  menuDeleteFocusBoundaryRef,
  isPrimary,
  sessionCount,
  targetName,
  taskId,
  sessionId,
  groupId,
}: SessionTabDialogHostProps) {
  return (
    <SessionTabDialogs
      confirmDelete={dialogs.confirmDelete && deleteState.deleteOrigin === "tab"}
      menuDeleteOpen={dialogs.confirmDelete && deleteState.deleteOrigin === "menu"}
      menuDeleteAnchorRef={menuDeleteAnchorRef}
      menuDeleteFocusBoundaryRef={menuDeleteFocusBoundaryRef}
      setConfirmDelete={deleteState.handleDeleteDialogOpenChange}
      isPrimary={isPrimary}
      sessionCount={sessionCount}
      onConfirmDelete={deleteState.handleConfirmDelete}
      targetName={targetName}
      taskId={taskId}
      sessionId={sessionId}
      shareOpen={dialogs.shareOpen}
      setShareOpen={dialogs.setShareOpen}
      handoffOpen={dialogs.handoffOpen}
      setHandoffOpen={dialogs.setHandoffOpen}
      handoffPreset={dialogs.handoffPreset}
      setHandoffPreset={dialogs.setHandoffPreset}
      groupId={groupId}
    />
  );
}

/**
 * Custom dockview tab for session panels.
 * Shows agent logo, index badge, and star for primary; right-click for lifecycle actions.
 */
function useSessionTabCloseControls(
  closeBehavior: Parameters<typeof shouldShowSessionTabCloseAction>[0],
  sessionState: Parameters<typeof shouldShowSessionTabCloseAction>[1],
  sessionCount: number,
  actions: ReturnType<typeof useSessionTabActions>,
  dialogs: ReturnType<typeof useSessionTabDialogState>,
) {
  const showDeleteOnClose = shouldShowSessionTabCloseAction(closeBehavior, sessionState, {
    sessionCount,
    visibleSessionCount: actions.visibleSessionCount,
    isRestarting: actions.isRestarting,
    isBlocked: actions.isBlocked,
  });
  const deleteControls = useSessionTabDeleteControls(
    dialogs.setConfirmDelete,
    actions.handleDelete,
  );
  return {
    showDeleteOnClose,
    ...deleteControls,
    handleCloseTab: deleteControls.deleteState.handleCloseTab,
    isDeletingFromTab: deleteControls.deleteState.isDeletingFromTab,
  };
}

export function SessionTab(props: IDockviewPanelHeaderProps) {
  const { api, containerApi } = props;
  const sessionId = api.id.startsWith("session:") ? api.id.slice("session:".length) : undefined;
  const {
    isPrimary,
    sessionState,
    taskId,
    tabTitle,
    sessionName,
    agentName,
    sessionNumber,
    sessionCount,
    recoveryIndicator,
    subscriptionWatchCount,
  } = useSessionTabState(sessionId);
  const actions = useSessionTabActions(sessionId, taskId, api, containerApi);
  const onDoubleClick = useTabMaximizeOnDoubleClick(api);
  const dialogs = useSessionTabDialogState(sessionId, taskId, sessionName);
  const isActive = useDockviewTabActiveState(api);
  const canShare = !!taskId && !!sessionId && shareableSessionStateClient(sessionState);
  useSessionTabTitleSync(api, tabTitle);
  const agentTabCloseBehavior = useAppStore((state) => state.userSettings.agentTabCloseBehavior);
  const closeControls = useSessionTabCloseControls(
    agentTabCloseBehavior,
    sessionState,
    sessionCount,
    actions,
    dialogs,
  );
  const userActivationIntent = useSessionTabUserActivationIntent(sessionId, api);

  return (
    <>
      <ContextMenu>
        <ContextMenuTrigger
          className="flex h-full items-center cursor-pointer select-none"
          data-testid={sessionId ? `session-tab-${sessionId}` : undefined}
          onPointerDownCapture={userActivationIntent.handlePointerDownCapture}
          onKeyDownCapture={userActivationIntent.handleKeyDownCapture}
          onDoubleClick={onDoubleClick}
        >
          <SessionTabBody
            props={props}
            isRenaming={dialogs.isRenaming}
            renameInitial={sessionName || tabTitle || ""}
            renameSeqBadge={sessionCount > 1 ? sessionNumber : null}
            onCommitRename={dialogs.handleCommitRename}
            onCancelRename={() => dialogs.setIsRenaming(false)}
            sessionName={sessionName}
            sessionId={sessionId}
            isPrimary={isPrimary}
            showMultiSessionBadges={sessionCount > 1}
            sessionNumber={sessionNumber}
            agentName={agentName}
            sessionState={sessionState}
            isActive={isActive}
            showDeleteOnClose={closeControls.showDeleteOnClose}
            isDeleting={closeControls.isDeletingFromTab}
            closeBehavior={agentTabCloseBehavior}
            onCloseTab={
              agentTabCloseBehavior === "hide_panel"
                ? actions.handleHide
                : closeControls.handleCloseTab
            }
            shutdownFeedback={actions.shutdownFeedback}
            onRetryShutdown={actions.handleRetryShutdown}
            onRefreshShutdown={actions.handleRefreshShutdown}
            recoveryIndicator={recoveryIndicator}
            subscriptionWatchCount={subscriptionWatchCount}
          />
        </ContextMenuTrigger>
        <SessionContextMenuItems
          sessionState={sessionState}
          isPrimary={isPrimary}
          canShare={canShare}
          taskId={taskId}
          sessionId={sessionId}
          actions={actions}
          onDelete={closeControls.handleMenuDelete}
          onShare={() => dialogs.setShareOpen(true)}
          onHandoffProfile={dialogs.handleHandoffProfile}
          onStartRename={() => dialogs.setIsRenaming(true)}
        />
      </ContextMenu>
      <SessionTabDialogHost
        dialogs={dialogs}
        deleteState={closeControls.deleteState}
        menuDeleteAnchorRef={closeControls.menuDeleteAnchorRef}
        menuDeleteFocusBoundaryRef={closeControls.menuDeleteFocusBoundaryRef}
        isPrimary={isPrimary}
        sessionCount={sessionCount}
        targetName={tabTitle}
        taskId={taskId}
        sessionId={sessionId}
        groupId={api.group?.id}
      />
    </>
  );
}
