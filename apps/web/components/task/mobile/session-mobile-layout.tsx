"use client";

/* eslint-disable max-lines -- this file intentionally owns the complete mobile session composition. */

import { memo, useCallback, useEffect, useLayoutEffect, useRef, useState } from "react";
import { SessionMobileTopBar } from "./session-mobile-top-bar";
import { SessionMobileBottomNav } from "./session-mobile-bottom-nav";
import { MobileFileViewerPanel } from "./mobile-file-viewer-panel";
import { TaskChatPanel, type PendingMessageScrollTarget } from "../task-chat-panel";
import { TaskPlanPanel } from "../task-plan-panel";
import { MobileChangesPanel } from "./mobile-changes-panel";
import { SessionMobileReviewDialog } from "./session-mobile-review-dialog";
import { TaskFilesPanel } from "../task-files-panel";
import {
  ROOT_ACTIVATE_EVENT,
  ROOT_FOCUS_EVENT,
  type RootActivationDetail,
} from "../root-context-menu";
import { PassthroughToolbar } from "../passthrough-toolbar";
import { MobileTerminalKeybar, KEYBAR_HEIGHT_PX } from "./mobile-terminal-keybar";
import { MobileTerminalPane } from "./mobile-terminal-pane";
import { MobileSessionsPicker } from "./mobile-sessions-section";
import { BackgroundWorkMobilePanel } from "../chat/background-work/background-work-mobile-surface";
import { SessionPanelContent } from "@kandev/ui/pannel-session";
import { useSessionLayoutState } from "@/hooks/use-session-layout-state";
import { useVisualViewportOffset } from "@/hooks/use-visual-viewport-offset";
import { useToast } from "@/components/toast-provider";
import { useAppStatusDrawer } from "@/components/app-status-bar/app-status-surface-provider";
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
import { useFeature } from "@/hooks/domains/features/use-feature";
import { LaunchQueueStatus } from "../launch-queue-status";
import { WipQueueStatus } from "../wip-queue-status";
import type { TaskTopbarRepository } from "../task-page-content-helpers";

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
const BOTTOM_NAV_HEIGHT = "3.25rem";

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
  workspaceId: string | null;
  workflowId: string | null;
  sessionId?: string | null;
  baseBranch?: string;
  worktreeBranch?: string | null;
  taskTitle?: string;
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
      <LaunchQueueStatus queue={launchStatusSummary?.launch_queue} />
      <WipQueueStatus taskId={activeTaskId} />
      <div className="flex items-center px-1 py-2">
        <MobileSessionsPicker taskId={activeTaskId} sessionId={effectiveSessionId} fullWidth />
      </div>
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
  onNavigateToPrompt: (messageId: string) => PluginOpenMessageResult;
  onScrollTargetConsumed?: (messageId: string) => void;
  mobileScrollTarget: PendingMessageScrollTarget | null;
  topPadding: string;
  bottomNavHeight: string;
  reviews: readonly ReviewItemSummary[];
  selectedReview: ReviewItemSummary | null;
  onSelectReview: (review: ReviewItemSummary) => void;
};

/** Keeps terminal content's visible bottom glued to the keybar top. When the
 *  keyboard is up, the content area already pads for the bottom nav (which
 *  is now under the keyboard), so we subtract it back out and add the
 *  keyboard height instead. */
export function terminalPaddingBottom(
  keyboardOpen: boolean,
  bottomOffset: number,
  bottomNavHeight: string,
): string {
  return keyboardOpen
    ? `calc(${bottomOffset + KEYBAR_HEIGHT_PX}px - ${bottomNavHeight} - env(safe-area-inset-bottom, 0px))`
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

function mobileAreaPaddingBottom(
  currentMobilePanel: MobileSessionPanel,
  isPassthroughMode: boolean,
  bottomNavHeight: string,
  bottomOffset: number,
): string {
  if (currentMobilePanel === "chat" && isPassthroughMode) {
    return `max(calc(${bottomNavHeight} + env(safe-area-inset-bottom, 0px)), ${bottomOffset}px)`;
  }
  return `calc(${bottomNavHeight} + env(safe-area-inset-bottom, 0px))`;
}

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
  onNavigateToPrompt,
  onScrollTargetConsumed = () => {},
  mobileScrollTarget,
  topPadding,
  bottomNavHeight,
  reviews,
  selectedReview,
  onSelectReview,
}: MobilePanelAreaProps) {
  const { keyboardOpen, bottomOffset } = useVisualViewportOffset();
  return (
    <div
      className="flex flex-col"
      style={{
        paddingTop: topPadding,
        paddingBottom: mobileAreaPaddingBottom(
          currentMobilePanel,
          isPassthroughMode,
          bottomNavHeight,
          bottomOffset,
        ),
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
      {currentMobilePanel === "plan" && (
        <MobilePlanPanel taskId={activeTaskId} bottomNavHeight={bottomNavHeight} />
      )}
      {currentMobilePanel === "changes" && (
        <div className="flex-1 min-h-0 flex flex-col p-2">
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
          paddingBottom={terminalPaddingBottom(keyboardOpen, bottomOffset, bottomNavHeight)}
        />
      )}
      {currentMobilePanel === "background-work" && (
        <MobileBackgroundWorkArea
          sessionId={effectiveSessionId}
          onClose={() => handlePanelChangeAndClearSheet("chat")}
        />
      )}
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

function MobilePlanPanel({
  taskId,
  bottomNavHeight,
}: {
  taskId: string | null;
  bottomNavHeight: string;
}) {
  return (
    <div className="flex-1 min-h-0 flex flex-col p-2">
      <TaskPlanPanel taskId={taskId} visible={true} mobileBottomOffset={bottomNavHeight} />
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
      document.querySelector<HTMLElement>('[data-testid="mobile-session-nav-panels"]')?.focus();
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
 * a `plugin:<pluginId>:<panelKey>` id from `SessionMobileBottomNav`'s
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
}: {
  activeTaskId: string | null;
  effectiveSessionId: string | null;
  currentMobilePanel: MobileSessionPanel;
  handlePanelChangeAndClearSheet: (panel: MobileSessionPanel) => void;
  backgroundWorkAvailable: boolean;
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
  activeTaskId: string | null;
  workspaceId: string | null;
  taskTitle?: string;
  /** `owner/repo` (or the repository name) of the task's primary repository. */
  repositoryLabel?: string | null;
  topbarRepository?: TaskTopbarRepository | null;
  effectiveSessionId: string | null;
  baseBranch?: string;
  worktreeBranch?: string | null;
  onTaskPickerClick: () => void;
  taskPickerOpen: boolean;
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
      className="fixed top-0 left-0 right-0 z-40 bg-background border-b border-border"
      style={{ paddingTop: "env(safe-area-inset-top, 0px)" }}
    >
      <SessionMobileTopBar
        taskId={props.activeTaskId}
        workspaceId={props.workspaceId}
        taskTitle={props.taskTitle}
        repositoryLabel={props.repositoryLabel}
        topbarRepository={props.topbarRepository}
        sessionId={props.effectiveSessionId}
        baseBranch={props.baseBranch}
        worktreeBranch={props.worktreeBranch}
        onTaskPickerClick={props.onTaskPickerClick}
        taskPickerOpen={props.taskPickerOpen}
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

type SessionMobileFooterProps = {
  sessionId: string | null;
  taskId: string | null;
  sessionKind: "managed" | "passthrough" | null;
  activePanel: MobileSessionPanel;
  onPanelChange: (panel: MobileSessionPanel) => void;
  planBadge: boolean;
  changesBadge: number;
  hasReview: boolean;
  showStatus: boolean;
  onOpenStatus: () => void;
  connectionIssueSeverity: import("@/lib/types/connection").ConnectionIssueSeverity;
  taskCanvases?: Canvas[];
  onOpenCanvas?: (canvasId: string) => void;
};

function SessionMobileFooter({
  sessionId,
  taskId,
  sessionKind,
  activePanel,
  onPanelChange,
  planBadge,
  changesBadge,
  hasReview,
  showStatus,
  onOpenStatus,
  connectionIssueSeverity,
  taskCanvases,
  onOpenCanvas,
}: SessionMobileFooterProps) {
  return (
    <>
      <MobileTerminalKeybar
        sessionId={sessionId}
        visible={activePanel === "terminal"}
        baseBottomOffset={BOTTOM_NAV_HEIGHT}
      />
      <SessionMobileBottomNav
        activePanel={activePanel}
        onPanelChange={onPanelChange}
        planBadge={planBadge}
        changesBadge={changesBadge}
        hasReview={hasReview}
        showStatus={showStatus}
        onOpenStatus={onOpenStatus}
        connectionIssueSeverity={connectionIssueSeverity}
        taskCanvases={taskCanvases}
        onOpenCanvas={onOpenCanvas}
        taskId={taskId}
        sessionId={sessionId}
        sessionKind={sessionKind}
      />
    </>
  );
}

function StatusAwareSessionMobileFooter(
  props: Omit<SessionMobileFooterProps, "showStatus" | "onOpenStatus" | "connectionIssueSeverity">,
) {
  const { enabled, issueSeverity, openStatusDrawer } = useAppStatusDrawer();
  return (
    <SessionMobileFooter
      {...props}
      showStatus={enabled}
      onOpenStatus={openStatusDrawer}
      connectionIssueSeverity={issueSeverity}
    />
  );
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
    currentMobilePanel,
    handlePanelChange,
    isTaskSwitcherOpen,
    handleMenuClick,
  } = useSessionLayoutState({ sessionId: props.sessionId });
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
    handlePanelChangeAndClearSheet("chat");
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
    handlePanelChangeAndClearSheet,
  ]);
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
  const backgroundWorkEnabled = useFeature("agentBackgroundWork");
  const backgroundWorkAvailable = Boolean(
    effectiveSessionId && sessionKind === "managed" && backgroundWorkEnabled,
  );
  const { reviews, selectedReview, selectReview, effectiveMobilePanel, handleMobilePanelChange } =
    useMobileReviewPanelState({
      activeTaskId,
      effectiveSessionId,
      currentMobilePanel,
      handlePanelChangeAndClearSheet: handlePanelChangeAndClearTarget,
      backgroundWorkAvailable,
    });
  useLayoutEffect(() => {
    if (currentMobilePanel !== "chat" || effectiveMobilePanel !== "chat") {
      mobileScrollTokenRef.current += 1;
      setMobileScrollTarget(null);
    }
  }, [currentMobilePanel, effectiveMobilePanel]);
  return (
    <div className="relative h-full min-h-0 bg-background" data-testid="mobile-task-layout">
      <MobileTopBarSticky
        {...props}
        activeTaskId={activeTaskId}
        effectiveSessionId={effectiveSessionId}
        onTaskPickerClick={handleMenuClick}
        taskPickerOpen={isTaskSwitcherOpen}
        showApproveButton={showApproveButton}
        onApprove={handleApprove}
      />
      <MobilePanelArea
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
        onNavigateToPrompt={handleNavigateToPrompt}
        onScrollTargetConsumed={handleMobileScrollTargetConsumed}
        mobileScrollTarget={mobileScrollTarget}
        topPadding={mobilePanelTopPadding(
          Boolean(props.hasSharedTaskError),
          Boolean(props.hasPageLevelFeedback),
        )}
        bottomNavHeight={BOTTOM_NAV_HEIGHT}
        reviews={reviews}
        selectedReview={selectedReview}
        onSelectReview={selectReview}
      />
      <StatusAwareSessionMobileFooter
        sessionId={effectiveSessionId ?? null}
        taskId={activeTaskId ?? null}
        sessionKind={sessionKind}
        activePanel={effectiveMobilePanel}
        onPanelChange={handleMobilePanelChange}
        planBadge={hasUnseenPlanUpdate}
        changesBadge={totalChangesCount}
        hasReview={reviews.length > 0}
        taskCanvases={props.taskCanvases}
        onOpenCanvas={props.onOpenCanvas}
      />
      <SessionMobileReviewDialog
        sessionId={effectiveSessionId}
        taskId={activeTaskId}
        onOpenFile={handleOpenFileFromChat}
      />
    </div>
  );
});
