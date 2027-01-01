"use client";

/**
 * The status row above the chat composer: todos, the autopilot / dependency /
 * PR / MR chips, the queue chip, archive banners, right-hand chat controls,
 * and the proceed button.
 *
 * Split out of `chat-input-area.tsx`, which was at its 600-line limit. The row
 * is a self-contained unit: it reads the task and session ids and renders
 * indicators, so nothing here participates in composing or sending a message.
 */

import type { WorkflowMovePreviewTarget } from "../workflow-move-preview-footer";
import { PhoneChatSession } from "../mobile/phone-chat-session";
import { useContext, useMemo, type ReactNode } from "react";
import { useAppStore } from "@/components/state-provider";
import { WorkflowMoveProceedButton } from "@/components/task/workflow-move-proceed-button";
import type { WorkflowMoveEntryOptions } from "@/lib/api/domains/kanban-api";
import { PRStatusChip } from "@/components/github/pr-status-chip";
import { MRStatusChip } from "@/components/gitlab/mr-status-chip";
import { TaskDependencyChip } from "@/components/task/task-dependency-chip";
import { TaskGraphButton } from "@/components/task-graph/task-graph-button";
import { RegisteredChangeRequestStatus } from "@/components/integrations/registered-change-request-status";
import { shareableSessionStateClient } from "@/components/task/share/share-button";
import { ConversationUsageDisplay } from "@/components/task/chat/conversation-usage-display";
import { TranscriptNavGroup } from "@/components/task/chat/transcript-nav-group";
import { SelectionActionSlot } from "@/components/shared/selection-action-slot";
import { OpenInThreadsButton } from "@/components/threads/open-in-threads-button";
import { useIsDeckThread } from "@/hooks/domains/threads/use-deck-thread";
import { useSessionSubscriptionUsage } from "@/hooks/domains/session/use-session-subscription-usage";
import { useResponsiveBreakpoint } from "@/hooks/use-responsive-breakpoint";
import { TodoIndicator } from "./todo-indicator";
import type { TodoDisplayItem } from "./todo-progress";
import { AutoScrollToggleButton } from "./auto-scroll-toggle-button";
import { PRMergedBanner, PRClosedBanner } from "./pr-archive-banners";
import { AutopilotChatChip, useTaskAutopilot } from "./task-autopilot-chat-chip";
import { AgentGoalChip } from "./agent-goal-chip";
import { WakeupHoldControl } from "./background-work/wakeup-hold";
import { SessionResources } from "@/components/system-metrics/session-resources";
import { SubscriptionWatchChip } from "../subscriptions/subscription-watch-chip";
import { BackgroundWorkChip } from "./background-work/background-work-chip";
import { shouldShowProceed } from "./types";
import { getAgentGoal } from "@/lib/agent-goal";
import { useComposerDisclosureContext } from "./composer-disclosure";
import { cn } from "@/lib/utils";

/**
 * The status row belongs to the TASK, not to the session.
 *
 * `panelState.taskId` is session-derived and is null on a task that has no
 * session yet, which is exactly the state a blocked dependency-chain step sits
 * in: with no id the whole row is hidden, taking the dependency chip with it on
 * the one kind of task the chip is about. Hosts that know their task pass it as
 * `statusTaskId`. The session-derived id still wins when present, so hosts that
 * pass nothing are unchanged.
 */
export function resolveStatusRowTaskId(
  sessionTaskId: string | null,
  statusTaskId: string | null,
): string | null {
  return sessionTaskId ?? statusTaskId;
}

export function shouldRenderChatStatusBar({
  hasTask,
  hasTodos,
  hasQueueChip,
  showRightControls,
  showProceed,
  hasGoal,
}: {
  hasTask: boolean;
  hasTodos: boolean;
  hasQueueChip: boolean;
  showRightControls: boolean;
  showProceed: boolean;
  hasGoal?: boolean;
}): boolean {
  return hasTask || hasTodos || hasQueueChip || showRightControls || showProceed || !!hasGoal;
}

function readACPMetadata(metadata: Record<string, unknown> | null | undefined): unknown {
  const acp = metadata?.acp;
  if (!acp || typeof acp !== "object" || Array.isArray(acp)) return undefined;
  return (acp as Record<string, unknown>).meta;
}

function getRightControlVisibility({
  taskId,
  sessionId,
  sessionState,
  showAutoScrollControl,
  showScrollToLastPrompt,
  showScrollToStart,
  showJumpToLatest,
  showThreadsLink,
}: {
  taskId: string | null;
  sessionId: string | null;
  sessionState: string | null;
  showAutoScrollControl: boolean;
  showScrollToLastPrompt: boolean | undefined;
  showScrollToStart: boolean | undefined;
  showJumpToLatest: boolean | undefined;
  showThreadsLink: boolean;
}) {
  const canShare = !!taskId && !!sessionId && shareableSessionStateClient(sessionState);
  const showConversationUsage = !!taskId && !!sessionId;
  // A qualifying task keeps the graph action before its first session exists.
  const showRightControls =
    !!taskId ||
    (showAutoScrollControl && !!sessionId) ||
    showConversationUsage ||
    canShare ||
    showThreadsLink ||
    !!showScrollToLastPrompt ||
    !!showScrollToStart ||
    !!showJumpToLatest;
  return { canShare, showConversationUsage, showRightControls };
}

/**
 * Row above the composer showing todo progress, PR/CI status chips,
 * merged/closed PR banners, the right-aligned chat controls, and a "move to
 * next step" action when the workflow allows it.
 */
export type ChatStatusBarProps = {
  todoItems: TodoDisplayItem[];
  taskId: string | null;
  sessionId: string | null;
  detailActive?: boolean;
  sessionState: string | null;
  previewTarget?: WorkflowMovePreviewTarget;
  nextStepName: string | null;
  onProceed: (
    options?: WorkflowMoveEntryOptions,
    stepAgentProfileId?: string,
  ) => boolean | void | Promise<boolean | void>;
  isAgentBusy: boolean;
  hasPendingClarification: boolean;
  isMoving: boolean;
  queueChip?: ReactNode;
  showScrollToLastPrompt?: boolean;
  onScrollToLastPrompt?: () => void;
  lastPromptScrollDirection?: "up" | "down";
  showJumpToLatest?: boolean;
  onJumpToLatest?: () => void;
  showScrollToStart?: boolean;
  onScrollToStart?: () => void;
  /** Stable composer focus target when a dismissed chip no longer exists. */
  onFocusComposer?: () => void;
  compactKeyboardDocked?: boolean;
};

export function ComposerCIStatus({
  taskId,
  sessionId,
  standalone = false,
}: {
  taskId: string | null;
  sessionId: string | null;
  standalone?: boolean;
}) {
  return (
    <div
      className={cn(
        "flex min-w-0 max-w-full flex-wrap items-center gap-1.5 empty:hidden",
        !standalone &&
          "max-md:[&_[data-slot=change-request-status-chip]]:min-h-11 max-md:[&_[data-slot=change-request-status-chip]]:min-w-11 [@media(pointer:coarse)]:[&_[data-slot=change-request-status-chip]]:min-h-11 [@media(pointer:coarse)]:[&_[data-slot=change-request-status-chip]]:min-w-11",
        standalone && "px-2 py-1",
      )}
    >
      <PRStatusChip taskId={taskId} />
      <MRStatusChip taskId={taskId} />
      <RegisteredChangeRequestStatus taskId={taskId} sessionId={sessionId} surface="composer" />
    </div>
  );
}

function ChatStatusBarArchiveBanners({ taskId }: { taskId: string | null }) {
  if (!taskId) return null;
  return (
    <>
      {/* Distinct keys remount each banner on task switch and avoid a duplicate-sibling-key collision. */}
      <PRMergedBanner key={`${taskId}-merged`} taskId={taskId} />
      <PRClosedBanner key={`${taskId}-closed`} taskId={taskId} />
    </>
  );
}

type ChatStatusBarRightControlsProps = Pick<
  ChatStatusBarProps,
  | "taskId"
  | "sessionId"
  | "detailActive"
  | "showJumpToLatest"
  | "onJumpToLatest"
  | "showScrollToLastPrompt"
  | "onScrollToLastPrompt"
  | "lastPromptScrollDirection"
  | "showScrollToStart"
  | "onScrollToStart"
> & {
  canShare: boolean;
  showAutoScrollControl: boolean;
  showConversationUsage: boolean;
  showThreadsLink: boolean;
};

function ChatStatusBarRightControls({
  canShare,
  showAutoScrollControl,
  showConversationUsage,
  showThreadsLink,
  taskId,
  sessionId,
  detailActive,
  showJumpToLatest,
  onJumpToLatest,
  showScrollToLastPrompt,
  onScrollToLastPrompt,
  lastPromptScrollDirection,
  showScrollToStart,
  onScrollToStart,
}: ChatStatusBarRightControlsProps) {
  const headerOwnsActions = useContext(PhoneChatSession) === sessionId && !!sessionId;
  const subscriptionUsage = useSessionSubscriptionUsage(headerOwnsActions ? null : sessionId);
  return (
    <div
      data-testid="chat-status-bar-right-controls"
      className="ml-auto flex min-w-0 max-w-full flex-wrap items-center justify-end gap-1.5 empty:hidden"
    >
      {showThreadsLink && <OpenInThreadsButton taskId={taskId} sessionId={sessionId} />}
      {showAutoScrollControl && sessionId && <AutoScrollToggleButton sessionId={sessionId} />}
      <TranscriptNavGroup
        canShare={canShare && !headerOwnsActions}
        taskId={taskId}
        sessionId={sessionId}
        showJumpToLatest={showJumpToLatest}
        onJumpToLatest={onJumpToLatest}
        showScrollToLastPrompt={showScrollToLastPrompt}
        onScrollToLastPrompt={onScrollToLastPrompt}
        lastPromptScrollDirection={lastPromptScrollDirection}
        showScrollToStart={showScrollToStart}
        onScrollToStart={onScrollToStart}
        usageControl={
          !headerOwnsActions && showConversationUsage && taskId && sessionId ? (
            <ConversationUsageDisplay
              taskId={taskId}
              sessionId={sessionId}
              detailActive={detailActive}
              subscriptionBilling={subscriptionUsage}
            />
          ) : null
        }
      />
      <TaskGraphButton taskId={taskId} />
      <SelectionActionSlot />
    </div>
  );
}

/** Keep workflow progression at the trailing edge of the wrapping action group. */
function ChatStatusBarActions({
  children,
  taskId,
  rightControlProps,
  showRightControls,
  showProceed,
  nextStepName,
  previewTarget,
  onProceed,
  isMoving,
}: {
  children: ReactNode;
  taskId: string | null;
  rightControlProps: ChatStatusBarRightControlsProps;
  showRightControls: boolean;
  showProceed: boolean;
  nextStepName: string | null;
  previewTarget?: WorkflowMovePreviewTarget;
  onProceed: ChatStatusBarProps["onProceed"];
  isMoving: boolean;
}) {
  const { isMobile } = useResponsiveBreakpoint();
  const status = (
    <div
      key="status"
      className="mr-auto flex min-w-0 max-w-full flex-wrap items-center gap-1.5 max-md:contents [&:not(:has(>_:not(:empty)))]:hidden"
    >
      {children}
      <ChatStatusBarArchiveBanners taskId={taskId} />
    </div>
  );
  const controls = showRightControls ? (
    <ChatStatusBarRightControls key="controls" {...rightControlProps} />
  ) : null;
  const proceed =
    showProceed && nextStepName ? (
      <div key="proceed" className="contents">
        <WorkflowMoveProceedButton
          previewTarget={previewTarget}
          nextStepName={nextStepName}
          onProceed={onProceed}
          isMoving={isMoving}
          className="h-6 max-w-full max-md:h-auto max-md:min-h-11 max-md:min-w-11 max-md:whitespace-normal max-md:break-words [@media(pointer:coarse)]:h-auto [@media(pointer:coarse)]:min-h-11 [@media(pointer:coarse)]:whitespace-normal [@media(pointer:coarse)]:break-words"
          testId="proceed-next-step"
        />
      </div>
    ) : null;
  return (
    <div
      data-testid="chat-status-bar-actions"
      className="ml-auto flex w-full min-w-0 flex-wrap items-center gap-1.5 md:justify-end"
    >
      {status}
      <div
        className={cn(
          isMobile
            ? "ml-auto flex min-w-0 max-w-full flex-wrap items-center justify-end gap-1.5 empty:hidden [*:has([data-terminal-notice])~&]:basis-full"
            : "contents",
        )}
      >
        {controls}
        {proceed}
      </div>
    </div>
  );
}

function useActiveAgentGoal(sessionId: string | null) {
  const metadata = useAppStore((state) =>
    sessionId ? readACPMetadata(state.taskSessions.items[sessionId]?.metadata) : undefined,
  );
  return useMemo(() => {
    const goal = getAgentGoal(metadata);
    return goal?.status === "active" ? goal : null;
  }, [metadata]);
}

function chatStatusBarClassName(compactKeyboardDocked: boolean) {
  return cn(
    "flex min-w-0 shrink-0 flex-wrap items-center gap-1.5 text-xs text-muted-foreground",
    compactKeyboardDocked ? "py-0" : "py-1",
  );
}

function useBackgroundStatus(sessionId: string | null, hasQuestion: boolean) {
  const commandWait = useAppStore((state) => {
    const row = sessionId ? state.taskSessions.items[sessionId] : undefined;
    return row?.state === "WAITING_FOR_INPUT" && !hasQuestion ? row.command_wait : null;
  });
  const processDetected = useAppStore((state) => {
    const row = sessionId ? state.taskSessions.items[sessionId] : undefined;
    return (
      row?.state === "WAITING_FOR_INPUT" &&
      row.parked_on_process === true &&
      row.parked_on_background_work === true
    );
  });
  return { commandWait, processDetected };
}

// A Todos panel is removed while the setting is off, and it lists the
// workbench's active session.
function useCanOpenTodosPanel(sessionId: string | null) {
  return useAppStore(
    (state) => !!state.userSettings.showTodoListPanel && state.tasks?.activeSessionId === sessionId,
  );
}

export function ChatStatusBar({
  todoItems,
  taskId,
  sessionId,
  detailActive = true,
  sessionState,
  previewTarget,
  nextStepName,
  onProceed,
  isAgentBusy,
  hasPendingClarification,
  isMoving,
  queueChip,
  showScrollToLastPrompt,
  onScrollToLastPrompt,
  lastPromptScrollDirection,
  showJumpToLatest,
  onJumpToLatest,
  showScrollToStart,
  onScrollToStart,
  onFocusComposer,
  compactKeyboardDocked = false,
}: ChatStatusBarProps) {
  const separateCI = useComposerDisclosureContext()?.enabled;
  const showTodos = todoItems.length > 0;
  const showProceed = shouldShowProceed(nextStepName, isAgentBusy, hasPendingClarification);
  const autopilot = useTaskAutopilot(taskId);
  const showAutoScrollControl = useAppStore(
    (state) => state.userSettings.showTranscriptAutoScrollControl,
  );
  const showThreadsLink = useIsDeckThread(taskId, sessionId);
  const canOpenTodosPanel = useCanOpenTodosPanel(sessionId);
  const activeGoal = useActiveAgentGoal(sessionId);
  const backgroundStatus = useBackgroundStatus(sessionId, hasPendingClarification);
  const { canShare, showConversationUsage, showRightControls } = getRightControlVisibility({
    taskId,
    sessionId,
    sessionState,
    showAutoScrollControl,
    showScrollToLastPrompt,
    showScrollToStart,
    showJumpToLatest,
    showThreadsLink,
  });
  const rightControlProps = {
    canShare,
    showAutoScrollControl,
    showConversationUsage,
    showThreadsLink,
    taskId,
    sessionId,
    detailActive,
    showJumpToLatest,
    onJumpToLatest,
    showScrollToLastPrompt,
    onScrollToLastPrompt,
    lastPromptScrollDirection,
    showScrollToStart,
    onScrollToStart,
  };
  const renderStatusBar = shouldRenderChatStatusBar({
    hasTask: !!taskId,
    hasTodos: showTodos,
    hasQueueChip: !!queueChip,
    showRightControls,
    showProceed,
    hasGoal: !!activeGoal,
  });
  if (!renderStatusBar) return null;
  return (
    <div data-testid="chat-status-bar" className={chatStatusBarClassName(compactKeyboardDocked)}>
      <BlockedSessionNotice sessionId={sessionId} active={detailActive} focus={onFocusComposer} />
      <ChatStatusBarActions
        taskId={taskId}
        rightControlProps={rightControlProps}
        showRightControls={showRightControls}
        showProceed={showProceed}
        nextStepName={nextStepName}
        previewTarget={previewTarget}
        onProceed={onProceed}
        isMoving={isMoving}
      >
        {showTodos && <TodoIndicator todos={todoItems} canOpenPanel={canOpenTodosPanel} />}
        {autopilot && <AutopilotChatChip />}
        <TaskDependencyChip taskId={taskId} />
        {!separateCI && <ComposerCIStatus taskId={taskId} sessionId={sessionId} />}
        {activeGoal && <AgentGoalChip key={sessionId ?? "none"} goal={activeGoal} />}
        <ComposerWorkChips
          taskId={taskId}
          sessionId={sessionId}
          detailActive={detailActive}
          backgroundStatus={backgroundStatus}
          onFocusComposer={onFocusComposer}
        />
        {sessionId && <SessionResources sessionId={sessionId} detailActive={detailActive} />}
        {queueChip}
      </ChatStatusBarActions>
    </div>
  );
}

function BlockedSessionNotice({
  sessionId,
  active,
  focus,
}: {
  sessionId: string | null;
  active: boolean;
  focus?: () => void;
}) {
  if (!sessionId || !active) return null;
  return (
    <WakeupHoldControl
      key={sessionId}
      sessionId={sessionId}
      hasRunningJobs={false}
      surface="blocked"
      onRequestComposerFocus={focus}
    />
  );
}

function ComposerWorkChips({
  taskId,
  sessionId,
  detailActive,
  backgroundStatus,
  onFocusComposer,
}: {
  taskId: string | null;
  sessionId: string | null;
  detailActive: boolean;
  backgroundStatus: ReturnType<typeof useBackgroundStatus>;
  onFocusComposer?: () => void;
}) {
  return (
    <>
      <BackgroundWorkChip
        {...backgroundStatus}
        sessionId={sessionId}
        detailActive={detailActive}
        onRequestComposerFocus={onFocusComposer}
      />
      <SubscriptionWatchChip
        taskId={taskId}
        sessionId={sessionId}
        onRequestComposerFocus={onFocusComposer}
      />
    </>
  );
}
