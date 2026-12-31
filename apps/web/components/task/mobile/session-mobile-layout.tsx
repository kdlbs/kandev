"use client";

/* eslint-disable max-lines -- this file intentionally owns the complete mobile session composition. */

import {
  memo,
  useCallback,
  useEffect,
  useLayoutEffect,
  useRef,
  useState,
  type ReactNode,
  type Ref,
  type RefObject,
} from "react";
import { useKanbanOff } from "@/hooks/use-workspace-apps";
import { PhoneChatSession } from "./phone-chat-session";
import { useIntegratedControl } from "@/components/integrated-control/integrated-control-provider";
import { SessionMobileTopBar } from "./session-mobile-top-bar";
import { MobileTaskContextDrawer } from "./mobile-task-context-drawer";
import { MobileTaskViewSwitcher } from "./mobile-task-view-switcher";
import { useMobileTaskViewActivation } from "@/hooks/domains/task/use-mobile-task-view-activation";
import type { CommittedTaskViewActivation } from "@/lib/routing/task-view-activation";
import { MobileFileViewerPanel } from "./mobile-file-viewer-panel";
import { TaskChatPanel, type PendingMessageScrollTarget } from "../task-chat-panel";
import { TaskPlanPanel } from "../task-plan-panel";
import { MobileChangesPanel } from "./mobile-changes-panel";
import { SessionMobileReviewDialog } from "./session-mobile-review-dialog";
import { TaskEnvironmentSetupSlot } from "../environment-setup/setup-panel";
import { useTaskEnvironmentSetup } from "../environment-setup/use-environment-setup-task";
import { TaskFilesPanel } from "../task-files-panel";
import {
  ROOT_ACTIVATE_EVENT,
  ROOT_FOCUS_EVENT,
  type RootActivationDetail,
} from "../root-context-menu";
import { PassthroughToolbar } from "../passthrough-toolbar";
import { MobileTerminalKeybar, KEYBAR_HEIGHT_PX } from "./mobile-terminal-keybar";
import { MobileTerminalPane } from "./mobile-terminal-pane";
import { BackgroundWorkMobilePanel } from "../chat/background-work/background-work-mobile-surface";
import { AgentsPanel } from "../chat/subagents/agents-panel";
import { OpenAgentProvider } from "../chat/subagents/open-agent";
import { EnvironmentMobileArea } from "../environment/environment-panel";
import { SubscriptionsMobileArea } from "../subscriptions/subscriptions-mobile-area";
import { SessionPanelContent } from "@kandev/ui/pannel-session";
import { useSessionLayoutState } from "@/hooks/use-session-layout-state";
import { useVisualViewportOffset } from "@/hooks/use-visual-viewport-offset";
import { useToast } from "@/components/toast-provider";
import { fetchAndOpenFile } from "../file-browser-hooks";
import { MobileReviewPanel } from "./mobile-review-panel";
import type { MobileSessionPanel } from "@/lib/state/slices/ui/types";
import type { OpenFileTab } from "@/lib/types/backend";
import type { HistoricalTurnDiffTarget } from "@/lib/state/diff-target-types";
import { useAppStore, useAppStoreApi } from "@/components/state-provider";
import { hasTaskRouteFocus, consumeTaskRouteFocus } from "@/lib/state/task-navigation-focus";
import { useNormalizedTaskReviewsState } from "../review-panel-provider";
import type {
  PluginOpenMessageResult,
  PluginSessionKind,
  ReviewItemSummary,
} from "@/lib/plugins/types";
import type { Canvas } from "@/lib/api/domains/canvas-api";
import { reviewItemId, useReviewItemSelection } from "../review-selection";
import { PluginTaskPanel } from "../plugin-task-panel";
import { parsePluginPanelId } from "@/lib/state/layout-manager/plugin-panels";
import { useEffectiveMobilePanel, type MobileReviewSource } from "./mobile-plugin-panel-lifecycle";
import { useTranslation } from "react-i18next";
import { takeFileViewerReturn } from "@/lib/plugins/file-viewer-return";
import { previewFileState } from "@/lib/plugins/file-viewer-selection";
import { useTaskStatusSummary } from "@/hooks/domains/task/use-task-status-summary";
import { useResponsiveBreakpoint } from "@/hooks/use-responsive-breakpoint";
import { LaunchQueueStatus } from "../launch-queue-status";
import { WipQueueStatus } from "../wip-queue-status";
import { WorkflowCompletionStatus } from "../workflow-completion-status";
import type { TaskTopbarRepository } from "../task-page-content-helpers";
import type { PendingInputFallback } from "@/hooks/use-task-pending-input";
import { SessionTaskSwitcherSheet } from "./session-task-switcher-sheet";

export { resolveMobileCorePanel, resolveMobilePluginPanel } from "./mobile-plugin-panel-lifecycle";

function useMobilePanelChangeHandler(
  handlePanelChangeAndClearSheet: (panel: MobileSessionPanel) => void,
) {
  return useCallback(
    (panel: MobileSessionPanel) => {
      handlePanelChangeAndClearSheet(panel);
    },
    [handlePanelChangeAndClearSheet],
  );
}

/**
 * Switches to the surface named by the shared root menu, then forwards the
 * reveal only after the destination panel has mounted. The Files tree listens
 * for the reveal event; dispatching it before that commit loses it.
 */
function useMobileRootActivation(
  handlePanelChangeAndClearSheet: (panel: MobileSessionPanel) => void,
  activePanel: MobileSessionPanel,
) {
  const pendingRootRevealRef = useRef<RootActivationDetail | null>(null);

  useEffect(() => {
    const handler = (event: Event) => {
      const detail = (event as CustomEvent<RootActivationDetail>).detail;
      if (detail?.surface !== "files" && detail?.surface !== "changes") return;
      pendingRootRevealRef.current = detail;
      handlePanelChangeAndClearSheet(detail.surface);
    };
    window.addEventListener(ROOT_ACTIVATE_EVENT, handler);
    return () => window.removeEventListener(ROOT_ACTIVATE_EVENT, handler);
  }, [handlePanelChangeAndClearSheet]);

  useEffect(() => {
    const pending = pendingRootRevealRef.current;
    if (!pending || activePanel !== pending.surface) return;
    pendingRootRevealRef.current = null;
    window.dispatchEvent(new CustomEvent(ROOT_FOCUS_EVENT, { detail: pending }));
  }, [activePanel]);
}

export function useMobileReviewPanelFallback(
  currentMobilePanel: MobileSessionPanel,
  hasReview: boolean,
  handlePanelChangeAndClearSheet: (panel: MobileSessionPanel) => void,
  reviewLoading = false,
): MobileSessionPanel {
  const shouldReturnToChat = currentMobilePanel === "review" && !hasReview && !reviewLoading;
  useEffect(() => {
    if (shouldReturnToChat) handlePanelChangeAndClearSheet("chat");
  }, [handlePanelChangeAndClearSheet, shouldReturnToChat]);
  return shouldReturnToChat ? "chat" : currentMobilePanel;
}

export function resolveMobileReviewSource(
  hasGitHubPR: boolean,
  hasGitLabMR: boolean,
): MobileReviewSource {
  if (hasGitHubPR) return "github";
  if (hasGitLabMR) return "gitlab";
  return null;
}

const TOP_NAV_HEIGHT = "3.5rem";
const BOTTOM_SAFE_AREA = "env(safe-area-inset-bottom, 0px)";

export function mobilePanelTopNavHeight(
  hasSharedTaskError: boolean,
  hasPageLevelFeedback = false,
): string {
  return hasSharedTaskError || hasPageLevelFeedback ? "0px" : TOP_NAV_HEIGHT;
}

export function mobilePanelTopPadding(
  hasSharedTaskError: boolean,
  hasPageLevelFeedback = false,
): string {
  if (hasPageLevelFeedback) return "0px";
  return `calc(${mobilePanelTopNavHeight(hasSharedTaskError)} + env(safe-area-inset-top, 0px))`;
}

type SessionMobileLayoutProps = {
  viewActivation?: CommittedTaskViewActivation | null;
  workspaceId: string | null;
  workflowId: string | null;
  sessionId?: string | null;
  baseBranch?: string;
  worktreeBranch?: string | null;
  taskTitle?: string;
  workflowStepTitle?: string;
  primarySessionId?: string | null;
  pendingInputFallback?: PendingInputFallback;
  /** `owner/repo` (or the repository name) of the task's primary repository. */
  repositoryLabel?: string | null;
  topbarRepository?: TaskTopbarRepository | null;
  isRemoteExecutor?: boolean;
  remoteExecutorType?: string | null;
  remoteExecutorName?: string | null;
  remoteState?: string | null;
  remoteCreatedAt?: string | null;
  remoteCheckedAt?: string | null;
  remoteStatusError?: string | null;
  isArchived?: boolean;
  onTaskUnarchived?: (taskId: string) => void;
  taskCanvases?: Canvas[];
  onOpenCanvas?: (canvasId: string) => void;
  hasSharedTaskError?: boolean;
  hasPageLevelFeedback?: boolean;
};

function MobileChatPanelContent({
  activeTaskId,
  isPassthroughMode,
  effectiveSessionId,
  onOpenFile,
  onOpenHistoricalDiff,
  scrollTarget,
  onScrollTargetConsumed,
  isVisible,
}: {
  activeTaskId: string | null;
  isPassthroughMode: boolean;
  effectiveSessionId: string | null;
  onOpenFile: (path: string, repo?: string) => void;
  onOpenHistoricalDiff?: (target: HistoricalTurnDiffTarget) => void;
  scrollTarget: PendingMessageScrollTarget | null;
  onScrollTargetConsumed: (messageId: string) => void;
  isVisible: boolean;
}) {
  const { t } = useTranslation();
  const launchStatusSummary = useTaskStatusSummary(activeTaskId, undefined);
  if (!activeTaskId) {
    return (
      <div className="flex-1 flex items-center justify-center text-muted-foreground">
        {t("task:noTaskSelected")}
      </div>
    );
  }
  return (
    <div className="flex-1 min-h-0 flex flex-col">
      <WorkflowCompletionStatus
        taskId={activeTaskId}
        summary={launchStatusSummary?.workflow_completion}
      />
      <LaunchQueueStatus queue={launchStatusSummary?.launch_queue} />
      <WipQueueStatus taskId={activeTaskId} />
      {isPassthroughMode ? (
        <div className="flex-1 min-h-0">
          <PassthroughToolbar
            key={effectiveSessionId}
            sessionId={effectiveSessionId}
            taskId={activeTaskId}
            isVisible={isVisible}
            detailActive={isVisible}
          />
        </div>
      ) : (
        <TaskChatPanel
          sessionId={effectiveSessionId}
          taskId={effectiveSessionId ? activeTaskId : null}
          statusTaskId={activeTaskId}
          onOpenFile={onOpenFile}
          onOpenHistoricalDiff={onOpenHistoricalDiff}
          pendingScrollTarget={scrollTarget}
          isVisible={isVisible}
          detailActive={isVisible}
          onPendingScrollConsumed={onScrollTargetConsumed}
          hideLaunchQueueStatus
          hideWipQueueStatus
        />
      )}
    </div>
  );
}

function MobileChatArea({
  activeTaskId,
  isPassthroughMode,
  effectiveSessionId,
  onOpenFile,
  onOpenHistoricalDiff,
  scrollTarget,
  onScrollTargetConsumed,
}: {
  activeTaskId: string | null;
  isPassthroughMode: boolean;
  effectiveSessionId: string | null;
  onOpenFile: (path: string, repo?: string) => void;
  onOpenHistoricalDiff?: (target: HistoricalTurnDiffTarget) => void;
  scrollTarget: PendingMessageScrollTarget | null;
  onScrollTargetConsumed: (messageId: string) => void;
}) {
  return (
    <div className="flex-1 min-h-0 flex flex-col px-2 pb-2">
      <MobileChatPanelContent
        activeTaskId={activeTaskId}
        isPassthroughMode={isPassthroughMode}
        effectiveSessionId={effectiveSessionId}
        onOpenFile={onOpenFile}
        onOpenHistoricalDiff={onOpenHistoricalDiff}
        scrollTarget={scrollTarget}
        onScrollTargetConsumed={onScrollTargetConsumed}
        isVisible
      />
    </div>
  );
}

function MobileFilesArea({
  selectedFile,
  selectedFilePreview,
  effectiveSessionId,
  onOpenFile,
  onClose,
}: {
  selectedFile: OpenFileTab | null;
  selectedFilePreview: boolean;
  effectiveSessionId: string | null;
  onOpenFile: (file: OpenFileTab) => void;
  onClose: () => void;
}) {
  return (
    <div className="flex-1 min-h-0 flex flex-col" data-testid="files-panel">
      {selectedFile ? (
        <MobileFileViewerPanel
          key={`${selectedFile.repo ?? ""}\u0000${selectedFile.path}`}
          file={selectedFile}
          sessionId={effectiveSessionId}
          initialRenderedPreview={selectedFilePreview}
          onClose={onClose}
        />
      ) : (
        <TaskFilesPanel onOpenFile={onOpenFile} />
      )}
    </div>
  );
}

type MobilePanelAreaProps = {
  currentMobilePanel: MobileSessionPanel;
  activeTaskId: string | null;
  isPassthroughMode: boolean;
  effectiveSessionId: string | null;
  selectedFile: OpenFileTab | null;
  selectedFilePreview: boolean;
  selectedDiff: { path: string; content?: string } | null;
  onOpenHistoricalDiff?: (target: HistoricalTurnDiffTarget) => void;
  onCloseHistoricalDiff?: (target: HistoricalTurnDiffTarget) => void;
  handleOpenFileFromChat: (path: string, repo?: string, preview?: boolean) => void;
  handleClearSelectedDiff: () => void;
  handleOpenFile: (file: OpenFileTab) => void;
  handleCloseFileViewer?: () => void;
  handlePanelChangeAndClearSheet: (panel: MobileSessionPanel) => void;
  handleCloseSubscriptions: () => void;
  onNavigateToPrompt: (messageId: string) => PluginOpenMessageResult;
  onScrollTargetConsumed?: (messageId: string) => void;
  mobileScrollTarget: PendingMessageScrollTarget | null;
  topPadding: string;
  contentRef?: Ref<HTMLDivElement>;
  reviews: readonly ReviewItemSummary[];
  selectedReview: ReviewItemSummary | null;
  onSelectReview: (review: ReviewItemSummary) => void;
};

export function terminalPaddingBottom(keyboardOpen: boolean, bottomOffset: number): string {
  // i18n-exempt: CSS formula for keybar clearance.
  return keyboardOpen
    ? `calc(${KEYBAR_HEIGHT_PX}px + max(0px, ${bottomOffset}px - ${BOTTOM_SAFE_AREA}))`
    : `${KEYBAR_HEIGHT_PX}px`;
}

function MobileTerminalPanel({
  sessionId,
  paddingBottom,
}: {
  sessionId: string | null;
  paddingBottom: string;
}) {
  return (
    <div
      data-testid="terminal-panel"
      className="flex-1 min-h-0 flex flex-col px-2"
      style={{ paddingBottom }}
    >
      <SessionPanelContent className="p-0 flex-1 min-h-0 flex flex-col">
        <MobileTerminalPane key={sessionId} sessionId={sessionId} />
      </SessionPanelContent>
    </div>
  );
}

// eslint-disable-next-line max-lines-per-function -- mobile panel area renders every task view surface.
export function MobilePanelArea({
  currentMobilePanel,
  activeTaskId,
  isPassthroughMode,
  effectiveSessionId,
  selectedFile,
  selectedFilePreview,
  selectedDiff,
  onOpenHistoricalDiff,
  onCloseHistoricalDiff,
  handleOpenFileFromChat,
  handleClearSelectedDiff,
  handleOpenFile,
  handleCloseFileViewer,
  handlePanelChangeAndClearSheet,
  handleCloseSubscriptions,
  onNavigateToPrompt,
  onScrollTargetConsumed = () => {},
  mobileScrollTarget,
  topPadding,
  contentRef,
  reviews,
  selectedReview,
  onSelectReview,
}: MobilePanelAreaProps) {
  const { keyboardOpen, bottomOffset } = useVisualViewportOffset();
  const needsChatClearance = currentMobilePanel === "chat" && (keyboardOpen || isPassthroughMode);
  return (
    <div
      ref={contentRef}
      tabIndex={-1}
      data-testid="mobile-task-view-content"
      className={`flex flex-col outline-none ${currentMobilePanel === "chat" ? "bg-card" : ""}`}
      style={{
        paddingTop: topPadding,
        paddingBottom: needsChatClearance
          ? `max(${BOTTOM_SAFE_AREA}, ${bottomOffset}px)`
          : BOTTOM_SAFE_AREA,
        height: "100%",
      }}
    >
      {currentMobilePanel === "chat" && (
        <MobileChatArea
          activeTaskId={activeTaskId}
          isPassthroughMode={isPassthroughMode}
          effectiveSessionId={effectiveSessionId}
          onOpenFile={handleOpenFileFromChat}
          onOpenHistoricalDiff={onOpenHistoricalDiff}
          scrollTarget={mobileScrollTarget}
          onScrollTargetConsumed={onScrollTargetConsumed}
        />
      )}
      {currentMobilePanel === "plan" && <MobilePlanPanel taskId={activeTaskId} />}
      {currentMobilePanel === "changes" && (
        <div className="flex-1 min-h-0 flex flex-col">
          <MobileChangesPanel
            selectedDiff={selectedDiff}
            onClearSelected={handleClearSelectedDiff}
            onOpenFile={handleOpenFileFromChat}
            onCloseHistoricalDiff={onCloseHistoricalDiff}
          />
        </div>
      )}
      {currentMobilePanel === "files" && (
        <MobileFilesArea
          selectedFile={selectedFile}
          selectedFilePreview={selectedFilePreview}
          effectiveSessionId={effectiveSessionId}
          onOpenFile={handleOpenFile}
          onClose={handleCloseFileViewer ?? (() => handlePanelChangeAndClearSheet("files"))}
        />
      )}
      {currentMobilePanel === "terminal" && (
        <MobileTerminalPanel
          sessionId={effectiveSessionId}
          paddingBottom={terminalPaddingBottom(keyboardOpen, bottomOffset)}
        />
      )}
      {currentMobilePanel === "environment" && <EnvironmentMobileArea />}
      {currentMobilePanel === "environment-setup" && (
        <div className="min-h-0 flex-1 overflow-y-auto">
          <TaskEnvironmentSetupSlot taskId={activeTaskId} embedded />
        </div>
      )}
      {renderMobileSubscriptionsPanel(currentMobilePanel, activeTaskId, handleCloseSubscriptions)}
      {currentMobilePanel === "background-work" && (
        <MobileBackgroundWorkArea
          sessionId={effectiveSessionId}
          onClose={() => handlePanelChangeAndClearSheet("chat")}
        />
      )}
      {renderMobileAgentsPanel(currentMobilePanel, onNavigateToPrompt, handleOpenFileFromChat)}
      <MobileReviewPanel
        currentMobilePanel={currentMobilePanel}
        reviews={reviews}
        selectedReview={selectedReview}
        onSelectReview={onSelectReview}
      />
      <MobilePluginPanel
        currentMobilePanel={currentMobilePanel}
        onOpenMessage={onNavigateToPrompt}
      />
    </div>
  );
}

function renderMobileAgentsPanel(
  currentMobilePanel: MobileSessionPanel,
  onNavigateToPrompt: (messageId: string) => PluginOpenMessageResult,
  handleOpenFileFromChat: MobilePanelAreaProps["handleOpenFileFromChat"],
) {
  if (currentMobilePanel !== "agents") return null;
  return (
    <OpenAgentProvider
      dockviewHosted={false}
      onShowInChat={onNavigateToPrompt}
      onOpenFile={handleOpenFileFromChat}
    >
      <div className="flex min-h-0 min-w-0 flex-1 flex-col p-2" data-testid="agents-mobile-panel">
        <AgentsPanel touchTargets />
      </div>
    </OpenAgentProvider>
  );
}

function renderMobileSubscriptionsPanel(
  currentMobilePanel: MobileSessionPanel,
  taskId: string | null,
  onClose: () => void,
) {
  if (currentMobilePanel !== "subscriptions") return null;
  return <SubscriptionsMobileArea taskId={taskId} onClose={onClose} />;
}

function MobilePlanPanel({ taskId }: { taskId: string | null }) {
  const updatedAt = useAppStore((state) =>
    taskId ? state.taskPlans.byTaskId[taskId]?.updated_at : null,
  );
  const markTaskPlanSeen = useAppStore((state) => state.markTaskPlanSeen);
  useEffect(() => {
    if (taskId && updatedAt) markTaskPlanSeen(taskId);
  }, [taskId, updatedAt, markTaskPlanSeen]);
  return (
    <div className="flex-1 min-h-0 flex flex-col p-2">
      <TaskPlanPanel taskId={taskId} visible />
    </div>
  );
}

function MobileBackgroundWorkArea({
  sessionId,
  onClose,
}: {
  sessionId: string | null;
  onClose: () => void;
}) {
  const closeAndFocusTrigger = () => {
    onClose();
    requestAnimationFrame(() => {
      document.querySelector<HTMLElement>('[data-testid="mobile-task-views-trigger"]')?.focus();
    });
  };
  return (
    <div
      className="flex min-h-0 min-w-0 flex-1 flex-col p-2"
      data-testid="background-work-mobile-panel"
    >
      <BackgroundWorkMobilePanel
        key={sessionId ?? "no-session"}
        sessionId={sessionId}
        onClose={closeAndFocusTrigger}
      />
    </div>
  );
}

/**
 * Renders a mobile-enabled plugin task panel (AC7) — `currentMobilePanel` is
 * a `plugin:<pluginId>:<panelKey>` id from the task view
 * plugin-contributed nav entries. A non-plugin id (the common case) is a
 * no-op, so this stays a single trailing branch instead of one per plugin.
 */
function MobilePluginPanel({
  currentMobilePanel,
  onOpenMessage,
}: {
  currentMobilePanel: MobileSessionPanel;
  onOpenMessage: (messageId: string) => PluginOpenMessageResult;
}) {
  const parsed = parsePluginPanelId(currentMobilePanel);
  if (!parsed) return null;
  return (
    <div className="flex-1 min-h-0 flex flex-col p-2">
      <PluginTaskPanel
        pluginId={parsed.pluginId}
        panelKey={parsed.panelKey}
        panelId={currentMobilePanel}
        presentation="mobile"
        onOpenMessage={onOpenMessage}
      />
    </div>
  );
}

function useMobileReviewPanelState({
  activeTaskId,
  effectiveSessionId,
  currentMobilePanel,
  handlePanelChangeAndClearSheet,
  backgroundWorkAvailable,
  agentsAvailable,
}: {
  activeTaskId: string | null;
  effectiveSessionId: string | null;
  currentMobilePanel: MobileSessionPanel;
  handlePanelChangeAndClearSheet: (panel: MobileSessionPanel) => void;
  backgroundWorkAvailable: boolean;
  agentsAvailable: boolean;
}) {
  const preferredReviewId = useAppStore((state) =>
    effectiveSessionId
      ? (state.mobileSession.reviewItemIdBySessionId?.[effectiveSessionId] ?? null)
      : null,
  );
  const setMobileSessionReview = useAppStore((state) => state.setMobileSessionReview);
  const { reviews, loading: reviewsLoading } = useNormalizedTaskReviewsState(activeTaskId);
  const { selectedReview, selectReview: selectReviewItem } = useReviewItemSelection(
    activeTaskId,
    reviews,
    preferredReviewId,
  );
  const selectReview = useCallback(
    (review: ReviewItemSummary) => {
      selectReviewItem(review);
      if (effectiveSessionId) {
        setMobileSessionReview(effectiveSessionId, reviewItemId(review));
      }
    },
    [effectiveSessionId, selectReviewItem, setMobileSessionReview],
  );
  const effectiveMobilePanel = useMobileReviewPanelFallback(
    currentMobilePanel,
    reviews.length > 0,
    handlePanelChangeAndClearSheet,
    reviewsLoading,
  );
  const effectivePanel = useEffectiveMobilePanel(
    effectiveMobilePanel,
    reviews.length > 0 || reviewsLoading ? "reviews" : null,
    handlePanelChangeAndClearSheet,
    backgroundWorkAvailable,
    agentsAvailable,
  );
  return {
    reviews,
    selectedReview,
    selectReview,
    effectiveMobilePanel: effectivePanel,
    handleMobilePanelChange: useMobilePanelChangeHandler(handlePanelChangeAndClearSheet),
  };
}

type MobileTopBarStickyProps = {
  views: ReactNode;
  activeTaskId: string | null;
  workspaceId: string | null;
  taskTitle?: string;
  workflowStepTitle?: string;
  primarySessionId?: string | null;
  pendingInputFallback?: PendingInputFallback;
  /** `owner/repo` (or the repository name) of the task's primary repository. */
  repositoryLabel?: string | null;
  topbarRepository?: TaskTopbarRepository | null;
  effectiveSessionId: string | null;
  baseBranch?: string;
  worktreeBranch?: string | null;
  onTaskPickerClick: () => void;
  taskPickerOpen: boolean;
  contextTriggerRef: RefObject<HTMLButtonElement | null>;
  onContextClick: () => void;
  contextDrawerOpen: boolean;
  appMenuOpen: boolean;
  onAppMenuOpenChange: (open: boolean) => void;
  focusTaskActionsOnOpen: boolean;
  showApproveButton: boolean;
  onApprove: () => void;
  isRemoteExecutor?: boolean;
  remoteExecutorType?: string | null;
  remoteExecutorName?: string | null;
  remoteState?: string | null;
  remoteCreatedAt?: string | null;
  remoteCheckedAt?: string | null;
  remoteStatusError?: string | null;
  isArchived?: boolean;
  onTaskUnarchived?: (taskId: string) => void;
};

function MobileTopBarSticky(props: MobileTopBarStickyProps) {
  return (
    <div
      className="fixed top-[var(--app-notice-height)] left-0 right-0 z-40 bg-background border-b border-border"
      style={{ paddingTop: "env(safe-area-inset-top, 0px)" }}
    >
      <SessionMobileTopBar
        views={props.views}
        taskId={props.activeTaskId}
        workspaceId={props.workspaceId}
        taskTitle={props.taskTitle}
        workflowStepTitle={props.workflowStepTitle}
        primarySessionId={props.primarySessionId}
        pendingInputFallback={props.pendingInputFallback}
        repositoryLabel={props.repositoryLabel}
        topbarRepository={props.topbarRepository}
        sessionId={props.effectiveSessionId}
        baseBranch={props.baseBranch}
        worktreeBranch={props.worktreeBranch}
        onTaskPickerClick={props.onTaskPickerClick}
        taskPickerOpen={props.taskPickerOpen}
        contextTriggerRef={props.contextTriggerRef}
        onContextClick={props.onContextClick}
        contextDrawerOpen={props.contextDrawerOpen}
        appMenuOpen={props.appMenuOpen}
        onAppMenuOpenChange={props.onAppMenuOpenChange}
        focusTaskActionsOnOpen={props.focusTaskActionsOnOpen}
        showApproveButton={props.showApproveButton}
        onApprove={props.onApprove}
        isRemoteExecutor={props.isRemoteExecutor}
        remoteExecutorType={props.remoteExecutorType}
        remoteExecutorName={props.remoteExecutorName}
        remoteState={props.remoteState}
        remoteCreatedAt={props.remoteCreatedAt}
        remoteCheckedAt={props.remoteCheckedAt}
        remoteStatusError={props.remoteStatusError}
        isArchived={props.isArchived}
        onTaskUnarchived={props.onTaskUnarchived}
      />
    </div>
  );
}

export function useMobilePanelHandlers({
  effectiveSessionId,
  handlePanelChange,
  activePanel,
}: {
  effectiveSessionId: string | null;
  handlePanelChange: (panel: MobileSessionPanel) => void;
  activePanel: MobileSessionPanel;
}) {
  const { toast } = useToast();
  const [selectedFile, setSelectedFile] = useState<OpenFileTab | null>(null);
  const [selectedFilePreview, setSelectedFilePreview] = useState(false);
  const fileViewerReturnPanelRef = useRef<MobileSessionPanel>(activePanel);
  const [trackedSessionId, setTrackedSessionId] = useState<string | null>(effectiveSessionId);
  const latestRequestIdRef = useRef(0);
  const openFileAbortRef = useRef<AbortController | null>(null);

  // Reset viewer when switching sessions — adjust state during render per
  // https://react.dev/learn/you-might-not-need-an-effect#adjusting-some-state-when-a-prop-changes
  if (trackedSessionId !== effectiveSessionId) {
    setTrackedSessionId(effectiveSessionId);
    setSelectedFile(null);
    setSelectedFilePreview(false);
  }

  useLayoutEffect(() => {
    latestRequestIdRef.current += 1;
    openFileAbortRef.current?.abort();
    openFileAbortRef.current = null;
  }, [effectiveSessionId]);

  useEffect(
    () => () => {
      openFileAbortRef.current?.abort();
      openFileAbortRef.current = null;
    },
    [],
  );

  const handleOpenFileFromChat = useCallback(
    (path: string, repo?: string, preview = false) => {
      if (!effectiveSessionId) return;
      fileViewerReturnPanelRef.current = activePanel;
      const requestId = (latestRequestIdRef.current += 1);
      openFileAbortRef.current?.abort();
      const controller = new AbortController();
      openFileAbortRef.current = controller;
      void Promise.resolve(
        fetchAndOpenFile(
          effectiveSessionId,
          path,
          (file) => {
            if (requestId !== latestRequestIdRef.current || controller.signal.aborted) return;
            setSelectedFile(file);
            setSelectedFilePreview(preview);
            handlePanelChange("files");
          },
          toast,
          { repo, signal: controller.signal },
        ),
      ).finally(() => {
        if (openFileAbortRef.current === controller) {
          openFileAbortRef.current = null;
        }
      });
    },
    [activePanel, effectiveSessionId, handlePanelChange, toast],
  );

  const handleOpenFile = useCallback(
    (file: OpenFileTab) => {
      latestRequestIdRef.current += 1;
      openFileAbortRef.current?.abort();
      openFileAbortRef.current = null;
      fileViewerReturnPanelRef.current = activePanel;
      setSelectedFile(file);
      setSelectedFilePreview(false);
      handlePanelChange("files");
    },
    [activePanel, handlePanelChange],
  );

  useEffect(() => {
    if (!effectiveSessionId) return;
    const selection = takeFileViewerReturn(effectiveSessionId);
    if (selection) handleOpenFile(previewFileState(selection.path, selection.repo));
  }, [effectiveSessionId, handleOpenFile]);

  const handlePanelChangeAndClearSheet = useCallback(
    (panel: MobileSessionPanel) => {
      latestRequestIdRef.current += 1;
      openFileAbortRef.current?.abort();
      openFileAbortRef.current = null;
      setSelectedFile(null);
      setSelectedFilePreview(false);
      handlePanelChange(panel);
    },
    [handlePanelChange],
  );

  useMobileRootActivation(handlePanelChangeAndClearSheet, activePanel);

  return {
    selectedFile,
    selectedFilePreview,
    handleOpenFileFromChat,
    handleOpenFile,
    handleCloseFileViewer: () => handlePanelChangeAndClearSheet(fileViewerReturnPanelRef.current),
    handlePanelChangeAndClearSheet,
  };
}

function useUnstartedMobilePanel(
  activeTaskId: string | null,
  effectiveSessionId: string | null,
  sessionPanel: MobileSessionPanel,
  selectSessionPanel: (panel: MobileSessionPanel) => void,
) {
  const [unstartedView, setUnstartedView] = useState<{
    taskId: string | null;
    panel: MobileSessionPanel;
  }>();
  const currentMobilePanel =
    !effectiveSessionId && unstartedView?.taskId === activeTaskId
      ? (unstartedView?.panel ?? "chat")
      : sessionPanel;
  const handlePanelChange = useCallback(
    (panel: MobileSessionPanel) => {
      if (effectiveSessionId) selectSessionPanel(panel);
      else setUnstartedView({ taskId: activeTaskId, panel });
    },
    [activeTaskId, effectiveSessionId, selectSessionPanel],
  );
  return { currentMobilePanel, handlePanelChange };
}

function useMobileTaskRouteFocus({
  activeTaskId,
  effectiveSessionId,
  viewActivation,
  handlePanelChangeAndClearSheet,
}: {
  activeTaskId: string | null;
  effectiveSessionId: string | null;
  viewActivation: CommittedTaskViewActivation | null | undefined;
  handlePanelChangeAndClearSheet: (panel: MobileSessionPanel) => void;
}) {
  const workflowFocusRequest = useAppStore((state) => {
    const request = state.workflowSessionFocus.request;
    return request && request.taskId === activeTaskId && request.sessionId === effectiveSessionId
      ? request
      : null;
  });
  const acknowledgeWorkflowSessionFocus = useAppStore(
    (state) => state.acknowledgeWorkflowSessionFocus,
  );
  useEffect(() => {
    if (!workflowFocusRequest) return;
    handlePanelChangeAndClearSheet("chat");
    acknowledgeWorkflowSessionFocus(workflowFocusRequest.requestId);
  }, [acknowledgeWorkflowSessionFocus, handlePanelChangeAndClearSheet, workflowFocusRequest]);

  const appStore = useAppStoreApi();
  const navigationRevision = useAppStore((state) => state.taskRemoval.navigationRevision);
  useEffect(() => {
    if (!effectiveSessionId || !hasTaskRouteFocus(appStore, activeTaskId, effectiveSessionId))
      return;
    if (!viewActivation) handlePanelChangeAndClearSheet("chat");
    const state = appStore.getState();
    consumeTaskRouteFocus(
      appStore,
      activeTaskId,
      effectiveSessionId,
      state.environmentIdBySessionId[effectiveSessionId] ??
        state.taskSessions.items[effectiveSessionId]?.task_environment_id ??
        null,
    );
  }, [
    appStore,
    activeTaskId,
    effectiveSessionId,
    navigationRevision,
    viewActivation,
    handlePanelChangeAndClearSheet,
  ]);
}

// eslint-disable-next-line max-lines-per-function -- coordinates the mobile session panel composition.
export const SessionMobileLayout = memo(function SessionMobileLayout(
  props: SessionMobileLayoutProps,
) {
  const {
    activeTaskId,
    effectiveSessionId,
    isPassthroughMode,
    selectedDiff,
    handleSelectHistoricalDiff,
    handleClearSelectedDiff,
    totalChangesCount,
    hasUnseenPlanUpdate,
    showApproveButton,
    handleApprove,
    currentMobilePanel: sessionPanel,
    handlePanelChange: selectSessionPanel,
    isTaskSwitcherOpen,
    handleMenuClick,
  } = useSessionLayoutState({ sessionId: props.sessionId });
  const { available: environmentSetupAvailable } = useTaskEnvironmentSetup(activeTaskId);
  const { isWidePhone } = useResponsiveBreakpoint();
  const kanbanOff = useKanbanOff(props.workspaceId);
  const contextTriggerRef = useRef<HTMLButtonElement>(null);
  const [contextDrawerOpen, setContextDrawerOpen] = useState(false);
  const [appMenuOpen, setAppMenuOpen] = useState(false);
  const [focusTaskActionsOnOpen, setFocusTaskActionsOnOpen] = useState(false);
  const { currentMobilePanel, handlePanelChange } = useUnstartedMobilePanel(
    activeTaskId,
    effectiveSessionId,
    sessionPanel,
    selectSessionPanel,
  );
  const handleOpenHistoricalDiff = useCallback(
    (target: HistoricalTurnDiffTarget) => {
      handleSelectHistoricalDiff(target);
      handlePanelChange("changes");
    },
    [handlePanelChange, handleSelectHistoricalDiff],
  );
  const {
    selectedFile,
    selectedFilePreview,
    handleOpenFileFromChat,
    handleOpenFile,
    handleCloseFileViewer,
    handlePanelChangeAndClearSheet,
  } = useMobilePanelHandlers({
    effectiveSessionId,
    handlePanelChange,
    activePanel: currentMobilePanel,
  });
  const handleCloseHistoricalDiff = useCallback(
    (target: HistoricalTurnDiffTarget) => {
      handlePanelChangeAndClearSheet("chat");
      requestAnimationFrame(() => {
        requestAnimationFrame(() => {
          const card = [...document.querySelectorAll<HTMLElement>("[data-change-set-id]")].find(
            (element) => element.dataset.changeSetId === target.changeSetId,
          );
          const trigger = target.fileChangeId
            ? card?.querySelector<HTMLElement>(
                `[data-turn-file-change-id="${target.fileChangeId}"]`,
              )
            : card?.querySelector<HTMLElement>("[data-turn-change-open-diff]");
          trigger?.focus();
        });
      });
    },
    [handlePanelChangeAndClearSheet],
  );
  useMobileTaskRouteFocus({
    activeTaskId,
    effectiveSessionId,
    viewActivation: props.viewActivation,
    handlePanelChangeAndClearSheet,
  });
  const [mobileScrollTarget, setMobileScrollTarget] = useState<PendingMessageScrollTarget | null>(
    null,
  );
  const mobileScrollTokenRef = useRef(0);
  useEffect(() => {
    mobileScrollTokenRef.current += 1;
    setMobileScrollTarget(null);
  }, [effectiveSessionId]);
  const handlePanelChangeAndClearTarget = useCallback(
    (panel: MobileSessionPanel) => {
      setMobileScrollTarget(null);
      handlePanelChangeAndClearSheet(panel);
    },
    [handlePanelChangeAndClearSheet],
  );
  const handleNavigateToPrompt = useCallback(
    (messageId: string): PluginOpenMessageResult => {
      const normalizedMessageId = messageId.trim();
      if (isPassthroughMode || !effectiveSessionId || normalizedMessageId === "") {
        return { status: "unavailable" };
      }
      const token = ++mobileScrollTokenRef.current;
      setMobileScrollTarget({
        sessionId: effectiveSessionId,
        messageId: normalizedMessageId,
        token,
        hostPanelId: "mobile-chat",
      });
      handlePanelChangeAndClearSheet("chat");
      return { status: "accepted" };
    },
    [effectiveSessionId, handlePanelChangeAndClearSheet, isPassthroughMode],
  );
  const handleMobileScrollTargetConsumed = useCallback(() => {
    setMobileScrollTarget(null);
  }, []);
  let sessionKind: PluginSessionKind = null;
  if (effectiveSessionId) {
    sessionKind = isPassthroughMode ? "passthrough" : "managed";
  }
  const sessionViewsAvailable = Boolean(effectiveSessionId && sessionKind === "managed");
  const backgroundWorkAvailable = sessionViewsAvailable;
  const agentsAvailable = sessionViewsAvailable;
  const { reviews, selectedReview, selectReview, effectiveMobilePanel, handleMobilePanelChange } =
    useMobileReviewPanelState({
      activeTaskId,
      effectiveSessionId,
      currentMobilePanel,
      handlePanelChangeAndClearSheet: handlePanelChangeAndClearTarget,
      backgroundWorkAvailable,
      agentsAvailable,
    });
  useLayoutEffect(() => {
    if (currentMobilePanel !== "chat" || effectiveMobilePanel !== "chat") {
      mobileScrollTokenRef.current += 1;
      setMobileScrollTarget(null);
    }
  }, [currentMobilePanel, effectiveMobilePanel]);
  const contentRef = useRef<HTMLDivElement>(null);
  const focusContent = useCallback(() => contentRef.current?.focus({ preventScroll: true }), []);
  useMobileTaskViewActivation({
    activation: props.viewActivation,
    taskId: activeTaskId,
    sessionId: effectiveSessionId,
    onSelect: handleMobilePanelChange,
    focusContent,
  });
  const integrated = useIntegratedControl();
  const headerOwnsActions =
    effectiveMobilePanel === "chat" &&
    sessionKind === "managed" &&
    activeTaskId &&
    !props.isArchived &&
    !integrated?.active;
  return (
    <PhoneChatSession value={headerOwnsActions ? effectiveSessionId : null}>
      <div className="relative h-full min-h-0 bg-background" data-testid="mobile-task-layout">
        <MobileTopBarSticky
          {...props}
          activeTaskId={activeTaskId}
          effectiveSessionId={effectiveSessionId}
          onTaskPickerClick={handleMenuClick}
          taskPickerOpen={isTaskSwitcherOpen}
          contextTriggerRef={contextTriggerRef}
          onContextClick={() => setContextDrawerOpen(true)}
          contextDrawerOpen={contextDrawerOpen}
          appMenuOpen={appMenuOpen}
          onAppMenuOpenChange={(open) => {
            setAppMenuOpen(open);
            if (!open) setFocusTaskActionsOnOpen(false);
          }}
          focusTaskActionsOnOpen={focusTaskActionsOnOpen}
          showApproveButton={showApproveButton}
          onApprove={handleApprove}
          views={
            <MobileTaskViewSwitcher
              sessionId={effectiveSessionId}
              taskId={activeTaskId}
              sessionKind={sessionKind}
              activePanel={effectiveMobilePanel}
              onPanelChange={handleMobilePanelChange}
              onPanelSelected={focusContent}
              planBadge={hasUnseenPlanUpdate}
              changesBadge={totalChangesCount}
              hasReview={reviews.length > 0}
              taskCanvases={props.taskCanvases}
              onOpenCanvas={props.onOpenCanvas}
              environmentSetupAvailable={environmentSetupAvailable}
            />
          }
        />
        <MobileTaskContextDrawer
          open={contextDrawerOpen}
          onOpenChange={setContextDrawerOpen}
          triggerRef={contextTriggerRef}
          taskId={activeTaskId}
          taskTitle={props.taskTitle}
          workflowStepTitle={props.workflowStepTitle}
          sessionId={effectiveSessionId}
          activePanel={effectiveMobilePanel}
          changesCount={totalChangesCount}
          hasReview={reviews.length > 0}
          hasSession={Boolean(effectiveSessionId)}
          onSelectPanel={handleMobilePanelChange}
          onSwitchTask={kanbanOff ? undefined : handleMenuClick}
          onOpenTaskActions={() => {
            setFocusTaskActionsOnOpen(true);
            setAppMenuOpen(true);
          }}
          onOpenAppMenu={() => {
            setFocusTaskActionsOnOpen(false);
            setAppMenuOpen(true);
          }}
        />
        <div
          className={`flex h-full min-h-0 min-w-0 ${isWidePhone ? "" : "block"}`}
          data-testid={isWidePhone ? "phone-wide-split" : "phone-single-pane"}
        >
          <aside
            className={`h-full min-h-0 shrink-0 overflow-hidden border-r border-border ${
              isWidePhone ? "flex w-[clamp(15rem,31vw,19rem)] flex-col" : "hidden"
            }`}
            style={{
              paddingTop: mobilePanelTopPadding(
                Boolean(props.hasSharedTaskError),
                Boolean(props.hasPageLevelFeedback),
              ),
              paddingBottom: BOTTOM_SAFE_AREA,
            }}
            data-testid="phone-wide-task-list"
            aria-hidden={!isWidePhone}
          >
            <SessionTaskSwitcherSheet
              open
              onOpenChange={() => {}}
              workspaceId={props.workspaceId}
              workflowId={props.workflowId}
              presentation="drawer"
              renderInline={(body) => (
                <div className="flex h-full min-h-0 flex-col overflow-hidden">{body}</div>
              )}
              showInlineNewTask={isWidePhone}
              showInlineHeader={isWidePhone}
              showInlineSearch
              readTasks={isWidePhone}
              fillInline
              showViewManagementActions={false}
              initiallyExpanded
            />
          </aside>
          <div className={isWidePhone ? "min-h-0 min-w-0 flex-1" : "h-full min-w-0 flex-1"}>
            <MobilePanelArea
              contentRef={contentRef}
              currentMobilePanel={effectiveMobilePanel}
              activeTaskId={activeTaskId}
              isPassthroughMode={isPassthroughMode}
              effectiveSessionId={effectiveSessionId}
              selectedFile={selectedFile}
              selectedFilePreview={selectedFilePreview}
              selectedDiff={selectedDiff}
              onOpenHistoricalDiff={handleOpenHistoricalDiff}
              onCloseHistoricalDiff={handleCloseHistoricalDiff}
              handleOpenFileFromChat={handleOpenFileFromChat}
              handleClearSelectedDiff={handleClearSelectedDiff}
              handleOpenFile={handleOpenFile}
              handleCloseFileViewer={handleCloseFileViewer}
              handlePanelChangeAndClearSheet={handlePanelChangeAndClearTarget}
              handleCloseSubscriptions={() => handlePanelChangeAndClearTarget("chat")}
              onNavigateToPrompt={handleNavigateToPrompt}
              onScrollTargetConsumed={handleMobileScrollTargetConsumed}
              mobileScrollTarget={mobileScrollTarget}
              topPadding={mobilePanelTopPadding(
                Boolean(props.hasSharedTaskError),
                Boolean(props.hasPageLevelFeedback),
              )}
              reviews={reviews}
              selectedReview={selectedReview}
              onSelectReview={selectReview}
            />
          </div>
        </div>
        <MobileTerminalKeybar
          sessionId={effectiveSessionId}
          visible={effectiveMobilePanel === "terminal"}
        />
        <SessionMobileReviewDialog
          sessionId={effectiveSessionId}
          taskId={activeTaskId}
          onOpenFile={handleOpenFileFromChat}
        />
      </div>
    </PhoneChatSession>
  );
});
