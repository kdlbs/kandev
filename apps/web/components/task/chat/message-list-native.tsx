"use client";

/* eslint-disable max-lines -- native transcript composition owns scrolling. */

import {
  Component,
  useCallback,
  useContext,
  useEffect,
  useLayoutEffect,
  useMemo,
  useRef,
  memo,
  forwardRef,
  useImperativeHandle,
  useState,
  cloneElement,
} from "react";
import { cancelChatScrollMotion, listenForScrollIntent } from "./chat-scroll-motion";
import { useChatMotion } from "@/hooks/use-chat-motion";
import { separateActivityPermissions } from "./messages/activity-permissions";
import { completedTurns, type CompletedSpan } from "./completed-turns";
import { CompletedTurnDetails } from "./completed-turn-details";
import { ActivityDisclosures, useInspectedActivity } from "./messages/activity-disclosure";
import { ChatMotionProvider } from "./chat-motion";
import { SessionPanelContent } from "@kandev/ui/pannel-session";
import { CachedHistoryFeedback } from "./session-entry-feedback";
import type { Message, TaskSessionState } from "@/lib/types/http";
import { parseTurnTimestamp } from "@/lib/state/slices/session/turn-actions";
import { useAppStore, useAppStoreApi } from "@/components/state-provider";
import { rowMemberIds } from "./message-row-members";
import { TimelineInspection } from "./timeline-inspection";
import { useTimelineVisit } from "@/hooks/domains/session/use-session-timeline";
import { useSessionTurnChanges } from "@/hooks/domains/session/use-turn-changes";
import { TurnChangedFilesCard } from "./turn-changed-files-card";
import { isTurnChangeCardVisible } from "@/lib/turn-changes/projection";
import { usePrepareSummary } from "@/hooks/domains/session/use-prepare-summary";
import { isPreparingPhase } from "@/lib/prepare/summarize";
import { hasPrepareProgressItem, type RenderItem } from "@/hooks/use-processed-messages";
import { OLDER_PAGE_LIMIT, useLazyLoadMessages } from "@/hooks/use-lazy-load-messages";
import { useSessionTurn } from "@/hooks/domains/session/use-session-turn";
import { MessageListFooter } from "./message-list-footer";
import { MessageActionDisclosureProvider } from "./messages/message-action-disclosure";
import { ActivityDisplayContext } from "./messages/agent-status-mode";
import { useLiveStatusOwner } from "./live-status-owner";
import { wrapImageStrips } from "./image-strips";
import { AgentImageGalleryProvider } from "./agent-image-gallery";
import {
  captureVisibleReadingAnchor,
  findMessageRow,
  measureReadingAnchorCorrection,
  useNativeScrollManagement,
  type ReadingAnchorSnapshot,
} from "./message-list-native-scroll";
import {
  isPrependUpdate,
  scheduleAfterPanelRestore,
  useActivationPending,
} from "./transcript-auto-scroll";
import { useTranscriptAutoScrollEnabled } from "./use-transcript-auto-scroll-enabled";
import { useDockviewStore } from "@/lib/state/dockview-store";
import {
  type MessageListProps,
  type MessageListHandle,
  type LastPromptEdge,
  type PromptNeighbors,
  type TranscriptVisibilityUpdateSource,
  MessageListStatus,
  getConversationLoadingState,
  MessageItem,
  UnreadDivider,
  anchoredBarScrollOffsetPx,
  getItemKey,
  getEffectiveActiveTurnId,
  getLastTurnGroupId,
  getStreamingAgentMessageId,
  hasTranscriptContentBelowViewport,
  canReassertDividerScroll,
  filterLaunchErrorItems,
  filterLaunchErrorMessages,
  resolveLastPromptEdge,
  findPromptNeighbors,
  resolveUnloadedPromptEdge,
  isElementFullyVisible,
} from "./message-list-shared";

const DIVIDER_SETTLING_WINDOW_MS = 4000;

type PromptEdgeTrackingOptions = {
  lastPromptMessageId: string | null | undefined;
  onLastPromptEdgeChange: ((edge: LastPromptEdge) => void) | undefined;
  firstMessageId: string | null | undefined;
  onFirstMessageHiddenChange: ((isHidden: boolean) => void) | undefined;
  hasContent: boolean;
  onLatestVisibilityChange:
    | ((isVisible: boolean, source: TranscriptVisibilityUpdateSource) => void)
    | undefined;
  prompt?: Message | null;
  unloaded?: boolean;
  items: RenderItem[];
};

function resolveTrackedPromptEdge(
  container: HTMLElement,
  messageId: string | null | undefined,
  neighbors: PromptNeighbors | null,
  olderRow: HTMLElement | null,
  newerRow: HTMLElement | null,
): LastPromptEdge {
  const row = findMessageRow(container, messageId ?? null);
  if (row) return resolveLastPromptEdge(container, row);
  if (!neighbors || (neighbors.unordered && (!neighbors.olderKey || !neighbors.newerKey)))
    return "visible";
  return resolveUnloadedPromptEdge(container, olderRow, newerRow);
}

function observeTrackedRows(
  observer: ResizeObserver,
  last: HTMLElement | null,
  older: HTMLElement | null,
  newer: HTMLElement | null,
  first: HTMLElement | null,
) {
  if (last) observer.observe(last);
  if (older && older !== last) observer.observe(older);
  if (newer && newer !== older && newer !== last) observer.observe(newer);
  if (first && first !== last && first !== older && first !== newer) observer.observe(first);
}

/** Tracks prompt edges and scroll-position affordances within this transcript. */
export function useTranscriptEdgeTracking(
  scrollRef: React.RefObject<HTMLDivElement | null>,
  {
    lastPromptMessageId,
    onLastPromptEdgeChange,
    firstMessageId,
    onFirstMessageHiddenChange,
    hasContent,
    onLatestVisibilityChange,
    prompt,
    unloaded,
    items,
  }: PromptEdgeTrackingOptions,
) {
  useEffect(() => {
    const container = scrollRef.current;
    if (!container) {
      onLastPromptEdgeChange?.("visible");
      onFirstMessageHiddenChange?.(false);
      onLatestVisibilityChange?.(false, "initial");
      return;
    }
    const lastTarget = findMessageRow(container, lastPromptMessageId ?? null);
    const firstTarget = findMessageRow(container, firstMessageId ?? null);
    const neighbors = unloaded && prompt && !lastTarget ? findPromptNeighbors(items, prompt) : null;
    const olderRow = findMessageRow(container, neighbors?.olderKey ?? null);
    const newerRow = findMessageRow(container, neighbors?.newerKey ?? null);
    const update = (source: TranscriptVisibilityUpdateSource) => {
      onLastPromptEdgeChange?.(
        resolveTrackedPromptEdge(container, lastPromptMessageId, neighbors, olderRow, newerRow),
      );
      onFirstMessageHiddenChange?.(
        firstTarget ? !isElementFullyVisible(container, firstTarget) : false,
      );
      onLatestVisibilityChange?.(
        hasTranscriptContentBelowViewport({
          hasContent,
          scrollTop: container.scrollTop,
          scrollHeight: container.scrollHeight,
          clientHeight: container.clientHeight,
        }),
        source,
      );
    };
    const onScroll = () => update("scroll");
    const onResize = () => update("resize");
    update("initial");
    container.addEventListener("scroll", onScroll, { passive: true });
    const resizeObserver = new ResizeObserver(onResize);
    resizeObserver.observe(container);
    const content = container.querySelector<HTMLElement>("[data-chat-content]");
    if (content) resizeObserver.observe(content);
    observeTrackedRows(resizeObserver, lastTarget, olderRow, newerRow, firstTarget);
    return () => {
      container.removeEventListener("scroll", onScroll);
      resizeObserver.disconnect();
    };
  }, [
    scrollRef,
    lastPromptMessageId,
    onLastPromptEdgeChange,
    firstMessageId,
    onFirstMessageHiddenChange,
    prompt,
    unloaded,
    items,
    hasContent,
    onLatestVisibilityChange,
  ]);
}

type NativeMessageListScrollParams = {
  scrollRef: React.RefObject<HTMLDivElement | null>;
  ref: React.ForwardedRef<MessageListHandle>;
  items: RenderItem[];
  messages: Message[];
  pendingOpeningMessage?: MessageListProps["pendingOpeningMessage"];
  isWorking: boolean;
  sessionId: string | null;
  enabled: boolean;
  motionEnabled: boolean;
  dividerBeforeItemKey?: string | null;
  anchoredBarHeight?: number;
  /** Initial/refetch loading: the sentinel's hard block. */
  messagesLoading: boolean;
  historyRefreshPending: boolean;
  hasMore: boolean;
  isLoadingMore: boolean;
  loadMore: () => Promise<number>;
  lastPromptMessageId: string | null | undefined;
  lastPromptMessage: Message | null | undefined;
  lastPromptUnloaded: boolean | undefined;
  onLastPromptEdgeChange: ((edge: LastPromptEdge) => void) | undefined;
  firstMessageId: string | null | undefined;
  onFirstMessageHiddenChange: ((isHidden: boolean) => void) | undefined;
  onLatestVisibilityChange:
    | ((isVisible: boolean, source: TranscriptVisibilityUpdateSource) => void)
    | undefined;
  preserveLatestResponseOnResize: boolean;
  /** Changes when transcript status rows can add/remove space above messages. */
  scrollLayoutKey: string;
  isVisible: boolean;
};

type ScrollToDividerOptions = {
  onDividerScroll?: () => void;
  scrollLayoutKey?: string;
  enabled?: boolean;
  sessionId?: string | null;
  isProgrammaticScrollLocked?: () => boolean;
  isVisible?: boolean;
  historyRefreshPending?: boolean;
  onUserScrollIntent?: () => void;
  isReaderPositionClaimed?: () => boolean;
};

function hasCompetingInitialPositionOwner(
  hasPendingLayoutRestore: boolean,
  hasExplicitScrollTarget: boolean,
  hasProgrammaticOwner: boolean,
) {
  return hasPendingLayoutRestore || hasExplicitScrollTarget || hasProgrammaticOwner;
}

function applyInitialDividerPosition(params: {
  element: HTMLDivElement;
  isVisibleRef: { current: boolean };
  sessionId: string | null;
  isProgrammaticScrollLocked: () => boolean;
  didInitialScroll: { current: boolean };
  activationPendingRef: { current: boolean };
  isUserScrollingRef: { current: boolean };
  isReaderPositionClaimed?: () => boolean;
  dividerBeforeItemKey: string | null | undefined;
  didScrollToDivider: { current: boolean };
  isWithinSettlingWindow: () => boolean;
  anchoredBarOffsetPx: number;
  onDividerScroll?: () => void;
  enabled: boolean;
}) {
  const {
    element,
    isVisibleRef,
    sessionId,
    isProgrammaticScrollLocked,
    didInitialScroll,
    activationPendingRef,
    isUserScrollingRef,
    isReaderPositionClaimed,
    dividerBeforeItemKey,
    didScrollToDivider,
    isWithinSettlingWindow,
    anchoredBarOffsetPx,
    onDividerScroll,
    enabled,
  } = params;
  if (!isVisibleRef.current) return;
  const dockviewState = useDockviewStore.getState();
  const hasPendingLayoutRestore = dockviewState.pendingChatScrollTop !== null;
  const hasExplicitScrollTarget =
    sessionId !== null && dockviewState.scrollTarget?.sessionId === sessionId;
  const hasProgrammaticOwner = isProgrammaticScrollLocked();
  if (
    hasCompetingInitialPositionOwner(
      hasPendingLayoutRestore,
      hasExplicitScrollTarget,
      hasProgrammaticOwner,
    )
  ) {
    didInitialScroll.current = true;
    activationPendingRef.current = false;
    if (hasExplicitScrollTarget || hasProgrammaticOwner) {
      isUserScrollingRef.current = true;
    }
    return;
  }
  if (isReaderPositionClaimed?.()) {
    didInitialScroll.current = true;
    activationPendingRef.current = false;
    return;
  }
  const canReassertDivider = canReassertDividerScroll({
    hasDividerTarget: Boolean(dividerBeforeItemKey),
    didScrollToDivider: didScrollToDivider.current,
    isUserScrolling: isUserScrollingRef.current,
    isWithinSettlingWindow: isWithinSettlingWindow(),
  });
  if (canReassertDivider) {
    const dividerElement = element.querySelector<HTMLElement>(`[id="msg-${dividerBeforeItemKey}"]`);
    if (dividerElement) {
      // Align within the transcript container so fixed mobile headers and the
      // desktop anchored prompt bar both keep the divider visible.
      const containerRect = element.getBoundingClientRect();
      const dividerRect = dividerElement.getBoundingClientRect();
      cancelChatScrollMotion(element);
      // Fractional row geometry must round toward leaving the divider exposed.
      element.scrollTop = Math.floor(
        element.scrollTop + dividerRect.top - containerRect.top - anchoredBarOffsetPx,
      );
      onDividerScroll?.();
      didScrollToDivider.current = true;
      didInitialScroll.current = true;
      activationPendingRef.current = false;
      return;
    }
  }
  if (didInitialScroll.current) return;
  if (!enabled) {
    didInitialScroll.current = true;
    activationPendingRef.current = false;
    return;
  }
  cancelChatScrollMotion(element);
  element.scrollTop = element.scrollHeight;
  didInitialScroll.current = true;
  activationPendingRef.current = false;
}

function useCanHoldReadingPosition(params: {
  enabled: boolean;
  isVisible: boolean;
  initialPlacementPending: boolean;
  sessionId: string | null;
  isProgrammaticScrollLocked: () => boolean;
  isReadingPaused: () => boolean;
}) {
  const {
    enabled,
    isVisible,
    initialPlacementPending,
    sessionId,
    isProgrammaticScrollLocked,
    isReadingPaused,
  } = params;
  return useCallback(() => {
    if (!enabled || !isVisible || initialPlacementPending) return false;
    if (isProgrammaticScrollLocked()) return false;
    const dockviewState = useDockviewStore.getState();
    if (
      dockviewState.pendingChatScrollTop !== null ||
      (sessionId !== null && dockviewState.scrollTarget?.sessionId === sessionId)
    ) {
      return false;
    }
    return isReadingPaused();
  }, [
    enabled,
    initialPlacementPending,
    isProgrammaticScrollLocked,
    isReadingPaused,
    isVisible,
    sessionId,
  ]);
}

function useAnchoredBarOffset(
  scrollRef: React.RefObject<HTMLDivElement | null>,
  anchoredBarHeight: number | undefined,
): number {
  const anchoredBarOffsetPx = anchoredBarScrollOffsetPx(anchoredBarHeight);
  useEffect(() => {
    scrollRef.current?.style.setProperty("--anchored-bar-h", `${anchoredBarOffsetPx}px`);
  }, [anchoredBarOffsetPx, scrollRef]);
  return anchoredBarOffsetPx;
}

function useTranscriptHandle(
  ref: React.ForwardedRef<MessageListHandle>,
  scrollToMessage: MessageListHandle["scrollToMessage"],
  scrollToLatest: MessageListHandle["scrollToLatest"],
  claimReaderPosition: () => void,
) {
  useImperativeHandle(ref, () => ({ scrollToMessage, scrollToLatest, claimReaderPosition }), [
    claimReaderPosition,
    scrollToMessage,
    scrollToLatest,
  ]);
}

function useNativeScrollTracking(
  params: NativeMessageListScrollParams & {
    markNotNearBottom: () => void;
    claimReaderPosition: () => void;
    isReaderPositionClaimed: () => boolean;
    isProgrammaticScrollLocked: () => boolean;
  },
) {
  const { scrollRef, items, pendingOpeningMessage, dividerBeforeItemKey } = params;
  const anchoredBarOffsetPx = useAnchoredBarOffset(scrollRef, params.anchoredBarHeight);
  useScrollToDividerOrBottom(
    scrollRef,
    items.length + (pendingOpeningMessage ? 1 : 0),
    dividerBeforeItemKey,
    anchoredBarOffsetPx,
    {
      onDividerScroll: params.markNotNearBottom,
      onUserScrollIntent: params.claimReaderPosition,
      isReaderPositionClaimed: params.isReaderPositionClaimed,
      scrollLayoutKey: params.scrollLayoutKey,
      enabled: params.enabled,
      sessionId: params.sessionId,
      isProgrammaticScrollLocked: params.isProgrammaticScrollLocked,
      isVisible: params.isVisible,
      historyRefreshPending: params.historyRefreshPending,
    },
  );
  useTranscriptEdgeTracking(scrollRef, {
    lastPromptMessageId: params.lastPromptMessageId,
    onLastPromptEdgeChange: params.onLastPromptEdgeChange,
    firstMessageId: params.firstMessageId,
    onFirstMessageHiddenChange: params.onFirstMessageHiddenChange,
    prompt: params.lastPromptMessage,
    unloaded: params.lastPromptUnloaded,
    items,
    hasContent: items.length > 0,
    onLatestVisibilityChange: params.onLatestVisibilityChange,
  });
}

function useNativeMessageListScroll(params: NativeMessageListScrollParams) {
  const {
    scrollRef,
    ref,
    items,
    messages,
    isWorking,
    sessionId,
    enabled,
    motionEnabled,
    messagesLoading,
    dividerBeforeItemKey,
    historyRefreshPending,
    hasMore,
    isLoadingMore,
    loadMore,
    isVisible,
  } = params;
  const {
    handleScrollToMessage,
    claimReaderPosition,
    isReaderPositionClaimed,
    scrollToLatest: handleScrollToLatest,
    sentinelRef,
    markNotNearBottom,
    pauseForInspection,
    isProgrammaticScrollLocked,
    isReadingPaused,
    noteInternalTranscriptScroll,
    initialPlacementPending,
    retryLoadMore,
    showRecovery,
  } = useNativeScrollManagement({
    scrollRef,
    items,
    messages,
    isWorking,
    sessionId,
    enabled,
    motionEnabled,
    hasUnreadDivider: Boolean(dividerBeforeItemKey),
    messagesLoading,
    historyRefreshPending,
    hasMore,
    isLoadingMore,
    loadMore,
    isVisible,
  });
  useNativeScrollTracking({
    ...params,
    markNotNearBottom,
    claimReaderPosition,
    isReaderPositionClaimed,
    isProgrammaticScrollLocked,
  });
  useTranscriptHandle(ref, handleScrollToMessage, handleScrollToLatest, claimReaderPosition);
  const canHoldReadingPosition = useCanHoldReadingPosition({
    enabled,
    isVisible,
    initialPlacementPending,
    sessionId,
    isProgrammaticScrollLocked,
    isReadingPaused,
  });
  return {
    handleScrollToMessage,
    sentinelRef,
    retryLoadMore,
    showRecovery,
    canHoldReadingPosition,
    pauseForInspection,
    noteInternalTranscriptScroll,
    initialPlacementPending,
  };
}

function firstTranscriptItemKey(items: readonly RenderItem[]): string | null {
  return items.length > 0 ? getItemKey(items[0]) : null;
}

function activityLayoutChanged(before: readonly RenderItem[], after: readonly RenderItem[]) {
  if (before === after) return false;
  if (hasPrepareProgressItem(before) !== hasPrepareProgressItem(after)) return true;
  const isActivity = (item: RenderItem) =>
    item.type === "turn_group" || (item.type === "message" && item.message.type === "tool_call");
  return before.some((item, index) => {
    const next = after[index];
    return item !== next && (isActivity(item) || (next && isActivity(next)));
  });
}

type TranscriptReadingAnchorBoundaryProps = {
  scrollRef: React.RefObject<HTMLDivElement | null>;
  sessionId: string | null;
  items: RenderItem[];
  enabled: boolean;
  isVisible: boolean;
  initialPlacementPending: boolean;
  isLoadingMore: boolean;
  canHoldReadingPosition: () => boolean;
  onBeforeCorrection: (scrollTop: number) => void;
  children: React.ReactNode;
};

/** Captures a visible row before a structural activity change and restores
 * its screen offset in the same commit, before paint. Ordinary commits do no
 * layout reads. */
export class TranscriptReadingAnchorBoundary extends Component<TranscriptReadingAnchorBoundaryProps> {
  getSnapshotBeforeUpdate(prevProps: Readonly<TranscriptReadingAnchorBoundaryProps>) {
    const nextProps = this.props;
    if (prevProps.sessionId !== nextProps.sessionId) return null;
    if (!activityLayoutChanged(prevProps.items, nextProps.items)) {
      return null;
    }
    if (
      !nextProps.enabled ||
      !nextProps.isVisible ||
      nextProps.initialPlacementPending ||
      prevProps.initialPlacementPending ||
      nextProps.isLoadingMore ||
      prevProps.isLoadingMore
    ) {
      return null;
    }
    if (
      isPrependUpdate({
        prevItemCount: prevProps.items.length,
        nextItemCount: nextProps.items.length,
        prevFirstKey: firstTranscriptItemKey(prevProps.items),
        nextFirstKey: firstTranscriptItemKey(nextProps.items),
      })
    ) {
      return null;
    }
    if (!nextProps.canHoldReadingPosition()) return null;
    const root = nextProps.scrollRef.current;
    if (!root || prevProps.scrollRef.current !== root) return null;
    if (!root.isConnected || root.clientHeight <= 0) return null;
    return captureVisibleReadingAnchor(root, prevProps.items, nextProps.items);
  }

  componentDidUpdate(
    prevProps: Readonly<TranscriptReadingAnchorBoundaryProps>,
    _prevState: Readonly<object>,
    snapshot?: ReadingAnchorSnapshot | null,
  ) {
    if (!snapshot) return;
    const nextProps = this.props;
    if (prevProps.sessionId !== nextProps.sessionId) return;
    const root = nextProps.scrollRef.current;
    if (!root || prevProps.scrollRef.current !== root) return;
    if (
      !root.isConnected ||
      root.clientHeight <= 0 ||
      !nextProps.enabled ||
      !nextProps.isVisible ||
      nextProps.initialPlacementPending ||
      nextProps.isLoadingMore ||
      !nextProps.canHoldReadingPosition()
    ) {
      return;
    }
    const nextScrollTop = measureReadingAnchorCorrection(root, snapshot);
    if (nextScrollTop === null) return;
    nextProps.onBeforeCorrection(nextScrollTop);
    root.scrollTop = nextScrollTop;
  }

  render() {
    return this.props.children;
  }
}

type MessageRowProps = {
  item: RenderItem;
  sessionId: string | null;
  permissionsByToolCallId: Map<string, Message>;
  childrenByParentToolCallId: Map<string, Message[]>;
  taskId?: string;
  worktreePath?: string;
  onOpenFile?: (path: string, repo?: string) => void;
  isTranscriptTailGroup: boolean;
  ownsLiveStatus: boolean;
  activeTurnId: string | null;
  streamingMessageId: string | null;
  onScrollToMessage: (messageId: string, options?: { align?: "start" | "center" }) => void;
  dividerBeforeItemKey?: string | null;
};

function getItemTurnId(item: RenderItem): string | undefined {
  if (item.type === "turn_group") return item.turnId ?? undefined;
  if (item.type === "message") return item.message.turn_id ?? undefined;
  return undefined;
}

/** One transcript row, keyed and DOM-id'd by `getItemKey` so the scroll
 * affordances (and `scrollToMessage`) can locate it directly. */
function MessageRow({
  item,
  sessionId,
  permissionsByToolCallId,
  childrenByParentToolCallId,
  taskId,
  worktreePath,
  onOpenFile,
  isTranscriptTailGroup,
  ownsLiveStatus,
  activeTurnId,
  streamingMessageId,
  onScrollToMessage,
  dividerBeforeItemKey,
}: MessageRowProps) {
  const key = getItemKey(item);
  const inspectedPath = useContext(TimelineInspection)?.path;
  const actions = useMemo(
    () => separateActivityPermissions(item, permissionsByToolCallId, childrenByParentToolCallId),
    [item, permissionsByToolCallId, childrenByParentToolCallId],
  );
  return (
    <div
      id={`msg-${key}`}
      data-turn-id={getItemTurnId(item)}
      data-activity-members={rowMemberIds(item, childrenByParentToolCallId, inspectedPath)}
      tabIndex={-1}
      className="pb-2 scroll-mt-[calc(4rem+env(safe-area-inset-top))] md:scroll-mt-[var(--anchored-bar-h,0px)]"
      style={{ overflowAnchor: "none" }}
    >
      {dividerBeforeItemKey === key && <UnreadDivider />}
      <MessageItem
        item={item}
        sessionId={sessionId}
        permissionsByToolCallId={actions?.remaining ?? permissionsByToolCallId}
        childrenByParentToolCallId={actions?.children ?? childrenByParentToolCallId}
        taskId={taskId}
        worktreePath={worktreePath}
        onOpenFile={onOpenFile}
        isTranscriptTailGroup={isTranscriptTailGroup}
        ownsLiveStatus={ownsLiveStatus}
        activeTurnId={activeTurnId}
        streamingMessageId={streamingMessageId}
        onScrollToMessage={onScrollToMessage}
      />
      {actions?.controls}
    </div>
  );
}

type NativeMessageListBodyProps = {
  canHoldReadingPosition: () => boolean;
  items: RenderItem[];
  messages: Message[];
  pendingOpeningMessage?: MessageListProps["pendingOpeningMessage"];
  footerActionMessages?: Message[];
  permissionsByToolCallId: Map<string, Message>;
  childrenByParentToolCallId: Map<string, Message[]>;
  taskId?: string;
  sessionId: string | null;
  isWorking: boolean;
  messagesLoading: boolean;
  sessionState?: TaskSessionState;
  worktreePath?: string;
  onOpenFile?: (path: string, repo?: string) => void;
  onOpenHistoricalDiff?: MessageListProps["onOpenHistoricalDiff"];
  turnChangeSummaries: NonNullable<MessageListProps["turnChangeSummaries"]>;
  messageHistoryHasMore: boolean;
  showTurnChangedFiles: boolean;
  hasMore: boolean;
  isLoadingMore: boolean;
  isInitialLoading: boolean;
  showLoadingState: boolean;
  historyStatus: MessageListProps["historyStatus"];
  historyError: MessageListProps["historyError"];
  onRetryHistory: MessageListProps["onRetryHistory"];
  retryLoadMore: () => void;
  showRecovery: boolean;
  sentinelRef: (node: HTMLDivElement | null) => void;
  lastTurnGroupId: string | null;
  activeTurnId: string | null;
  streamingMessageId: string | null;
  onScrollToMessage: (messageId: string, options?: { align?: "start" | "center" }) => void;
  autoScrollEnabled: boolean;
  dividerBeforeItemKey?: string | null;
  launchErrorOwned: boolean;
  launchErrorStamp?: string;
  launchErrorOccurredAt?: string;
};

/**
 * Scroll to bottom on initial load — or, if this visit's Slack-style "New"
 * boundary lands on a currently-loaded item, straight to the divider
 * instead (mirrors Slack drawing the line where you left off rather than
 * always jumping to the newest message).
 *
 * - dividerBeforeItemKey is derived from usePanelActive (Dockview's
 *   active-tab signal), backed by useSyncExternalStore, which only
 *   resolves true on a render *after* this component's own mount — so on
 *   the very first run here it's still null even for a session that does
 *   have an unread divider.
 * - The initial messages fetch can itself arrive in more than one wave
 *   (e.g. a WebSocket-delivered backfill continuing after this
 *   component's first commit, unrelated to user-triggered pagination),
 *   which can also retroactively shift where useScrollPositionOnPrepend
 *   lands the scroll. Rather than trying to classify every wave as
 *   "prepend" or "append" up front, the correction below keeps
 *   re-asserting the divider's position on every relevant change, bounded
 *   by BOTH of: the reader hasn't directed the transcript toward older
 *   content (a plain 'scroll' event can't distinguish reader input from our
 *   own programmatic writes), AND the visit is still within a short settling
 *   window. Once either gate trips, the reader owns the position.
 * - didScrollToDivider and didInitialScroll are separate latches so the
 *   bottom-fallback firing first (before dividerBeforeItemKey resolves)
 *   doesn't block the divider correction from still applying once it
 *   does. The caller also supplies a layout key so a loading-state transition
 *   with an unchanged item count can re-assert the target. Disabled initial
 *   placement is owned by the native initial-position hook, while previews
 *   keep their existing visible-host behavior without participating in read
 *   tracking.
 */
// eslint-disable-next-line max-lines-per-function -- divider and initial placement share one scroll lifecycle.
export function useScrollToDividerOrBottom(
  scrollRef: React.RefObject<HTMLDivElement | null>,
  itemCount: number,
  dividerBeforeItemKey: string | null | undefined,
  anchoredBarOffsetPx: number,
  options: ScrollToDividerOptions = {},
) {
  const {
    onDividerScroll,
    scrollLayoutKey = "",
    enabled = true,
    sessionId = null,
    isProgrammaticScrollLocked = () => false,
    isVisible = true,
    historyRefreshPending = false,
    onUserScrollIntent,
    isReaderPositionClaimed,
  } = options;
  const { isVisibleRef, activationPendingRef } = useActivationPending(isVisible);
  const didInitialScroll = useRef(false);
  const didScrollToDivider = useRef(false);
  const markReaderPosition = useCallback(() => {
    didInitialScroll.current = true;
    activationPendingRef.current = false;
    onUserScrollIntent?.();
  }, [activationPendingRef, onUserScrollIntent]);
  const isUserScrollingRef = useDividerUserScrolling(
    scrollRef,
    enabled ? undefined : markReaderPosition,
  );

  // Bounds how long the divider correction below can keep re-asserting
  // itself after activation, independent of user interaction: a scrollbar drag
  // (no wheel/touch/key event) or a live message arriving long after the
  // visit has settled must never be able to re-trigger it. 4s comfortably
  // covers the slowest observed multi-wave initial load (WS backfill
  // continuing after the REST fetch) without lingering into the range
  // where the user has plausibly started reading and scrolling normally.
  const previousVisibleForSettlingRef = useRef(isVisible);
  const settlingDeadlineRef = useRef<number | null>(null);
  const isWithinSettlingWindow = () =>
    settlingDeadlineRef.current !== null && Date.now() < settlingDeadlineRef.current;

  useLayoutEffect(() => {
    const becameVisible = isVisible && !previousVisibleForSettlingRef.current;
    previousVisibleForSettlingRef.current = isVisible;
    if (!isVisible) {
      settlingDeadlineRef.current = null;
      return;
    }
    if (settlingDeadlineRef.current === null || becameVisible) {
      settlingDeadlineRef.current = Date.now() + DIVIDER_SETTLING_WINDOW_MS;
    }
    const el = scrollRef.current;
    if (!el || historyRefreshPending) return;
    if (itemCount === 0) return;

    const placeInitialPosition = () =>
      applyInitialDividerPosition({
        element: el,
        isVisibleRef,
        sessionId,
        isProgrammaticScrollLocked,
        didInitialScroll,
        activationPendingRef,
        isUserScrollingRef,
        isReaderPositionClaimed,
        dividerBeforeItemKey,
        didScrollToDivider,
        isWithinSettlingWindow,
        anchoredBarOffsetPx,
        onDividerScroll,
        enabled,
      });

    if (activationPendingRef.current) {
      return scheduleAfterPanelRestore(placeInitialPosition);
    }
    placeInitialPosition();
  }, [
    itemCount,
    dividerBeforeItemKey,
    anchoredBarOffsetPx,
    onDividerScroll,
    scrollLayoutKey,
    enabled,
    sessionId,
    isProgrammaticScrollLocked,
    isReaderPositionClaimed,
    isVisible,
    historyRefreshPending,
    scrollRef,
  ]);
}

function useDividerUserScrolling(
  scrollRef: React.RefObject<HTMLDivElement | null>,
  onUserScrollIntent?: () => void,
) {
  const isUserScrollingRef = useRef(false);
  useEffect(() => {
    const el = scrollRef.current;
    if (!el) return;
    const markUserScrolling = () => {
      isUserScrollingRef.current = true;
      onUserScrollIntent?.();
    };
    return listenForScrollIntent(el, markUserScrolling);
  }, [onUserScrollIntent, scrollRef]);
  return isUserScrollingRef;
}

function useCompletedSpans({
  items,
  sessionId,
  activeTurnId,
  turnChangeSummaries,
  permissionsByToolCallId,
  childrenByParentToolCallId,
}: NativeMessageListBodyProps) {
  const turns = useAppStore((state) => (sessionId ? state.turns.bySession[sessionId] : undefined));
  return useMemo(
    () =>
      completedTurns(
        items,
        turns ?? [],
        activeTurnId,
        turnChangeSummaries,
        new Set([...permissionsByToolCallId.keys(), ...childrenByParentToolCallId.keys()]),
      ),
    [
      items,
      turns,
      activeTurnId,
      turnChangeSummaries,
      permissionsByToolCallId,
      childrenByParentToolCallId,
    ],
  );
}

function NativeMessageListBody(props: NativeMessageListBodyProps) {
  const spans = useCompletedSpans(props);
  const {
    items,
    messages,
    pendingOpeningMessage,
    permissionsByToolCallId,
    childrenByParentToolCallId,
    taskId,
    sessionId,
    isWorking,
    messagesLoading,
    sessionState,
    worktreePath,
    onOpenFile,
    onOpenHistoricalDiff,
    turnChangeSummaries,
    showTurnChangedFiles,
    hasMore,
    isLoadingMore,
    isInitialLoading,
    showLoadingState,
    historyStatus,
    historyError,
    onRetryHistory,
    retryLoadMore,
    showRecovery,
    sentinelRef,
    lastTurnGroupId,
    activeTurnId,
    streamingMessageId,
    onScrollToMessage,
    autoScrollEnabled,
    dividerBeforeItemKey,
    canHoldReadingPosition,
  } = props;
  const liveStatusOwnerId = useLiveStatusOwner(props);
  const preparePhase = usePrepareSummary(sessionId).phase;
  const preparationShown = isPreparingPhase(preparePhase) || preparePhase === "failed";

  return (
    <div className="p-4" data-chat-content>
      {/* Sentinel for lazy loading older messages */}
      {hasMore && <div ref={sentinelRef} className="h-px" />}

      <MessageListStatus
        isLoadingMore={isLoadingMore}
        hasMore={hasMore}
        showLoadingState={showLoadingState}
        messagesLoading={messagesLoading}
        isInitialLoading={isInitialLoading}
        messagesCount={
          messages.length +
          (pendingOpeningMessage || items.some((item) => item.type === "turn_group") ? 1 : 0)
        }
        preparationShown={preparationShown}
        sessionId={sessionId}
        sessionState={sessionState}
        historyStatus={historyStatus}
        historyError={historyError}
        onRetryHistory={onRetryHistory}
        onLoadMore={retryLoadMore}
        showRecovery={showRecovery}
      />

      <TranscriptMessageItems
        spans={spans}
        canHoldReadingPosition={canHoldReadingPosition}
        items={items}
        permissionsByToolCallId={permissionsByToolCallId}
        childrenByParentToolCallId={childrenByParentToolCallId}
        taskId={taskId}
        sessionId={sessionId}
        worktreePath={worktreePath}
        onOpenFile={onOpenFile}
        onOpenHistoricalDiff={onOpenHistoricalDiff}
        turnChangeSummaries={turnChangeSummaries}
        messageHistoryHasMore={hasMore}
        showTurnChangedFiles={showTurnChangedFiles}
        lastTurnGroupId={lastTurnGroupId}
        liveStatusOwnerId={liveStatusOwnerId}
        activeTurnId={activeTurnId}
        streamingMessageId={streamingMessageId}
        onScrollToMessage={onScrollToMessage}
        dividerBeforeItemKey={dividerBeforeItemKey}
      />

      {pendingOpeningMessage}

      <NativeMessageListFooter
        hideDuration={hasTimedCompletedTail(spans.values(), items.length)}
        sessionState={sessionState}
        sessionId={sessionId}
        messages={messages}
        isWorking={isWorking}
        suppressRunningStatus={liveStatusOwnerId !== null}
        footerActionMessages={props.footerActionMessages}
        launchErrorOwned={props.launchErrorOwned}
        launchErrorStamp={props.launchErrorStamp}
        launchErrorOccurredAt={props.launchErrorOccurredAt}
      />

      <TranscriptAutoScrollAnchor enabled={autoScrollEnabled} />
    </div>
  );
}

export function hasTimedCompletedTail(spans: Iterable<CompletedSpan>, itemCount: number): boolean {
  for (const span of spans) {
    if (span.end === itemCount - 1 && span.seconds !== null) return true;
  }
  return false;
}

// The anchor owns the transcript position only while auto-scroll is enabled.
function TranscriptAutoScrollAnchor({ enabled }: { enabled: boolean }) {
  return <div style={{ overflowAnchor: enabled ? "auto" : "none", height: 1 }} />;
}

type TranscriptMessageItemsProps = Pick<
  NativeMessageListBodyProps,
  | "items"
  | "permissionsByToolCallId"
  | "childrenByParentToolCallId"
  | "taskId"
  | "sessionId"
  | "worktreePath"
  | "onOpenFile"
  | "onOpenHistoricalDiff"
  | "turnChangeSummaries"
  | "messageHistoryHasMore"
  | "showTurnChangedFiles"
  | "lastTurnGroupId"
  | "activeTurnId"
  | "streamingMessageId"
  | "onScrollToMessage"
  | "dividerBeforeItemKey"
  | "canHoldReadingPosition"
> & { spans: Map<number, CompletedSpan>; liveStatusOwnerId: string | null };

type CompletedTurnRowElement = React.ReactElement<
  React.HTMLAttributes<HTMLDivElement> & { "data-completed-turn-row"?: string }
>;

function useCompletedTurnDisclosureState() {
  const [openByKey, setOpenByKey] = useState<Map<string, boolean>>(() => new Map());
  const onOpenChange = useCallback((key: string, open: boolean) => {
    setOpenByKey((current) => {
      if (current.get(key) === open) return current;
      const next = new Map(current);
      next.set(key, open);
      return next;
    });
  }, []);
  return { openByKey, onOpenChange };
}

function imageStripExcludedItemKeys({
  items,
  dividerBeforeItemKey,
  fallbackByItem,
  sessionId,
  showTurnChangedFiles,
  turnChangeSummaries,
}: {
  items: RenderItem[];
  dividerBeforeItemKey?: string | null;
  fallbackByItem: Map<number, NonNullable<MessageListProps["turnChangeSummaries"]>>;
  sessionId: string | null;
  showTurnChangedFiles: boolean;
  turnChangeSummaries: NonNullable<MessageListProps["turnChangeSummaries"]>;
}) {
  const excluded = new Set<string>();
  if (dividerBeforeItemKey) excluded.add(dividerBeforeItemKey);
  fallbackByItem.forEach((summaries, index) => {
    const item = items[index];
    if (summaries.length > 0 && item) excluded.add(getItemKey(item));
  });
  for (const item of items) {
    if (item.type !== "message") continue;
    if (
      turnChangedFilesForMessage(item.message, sessionId, showTurnChangedFiles, turnChangeSummaries)
        .length > 0
    ) {
      excluded.add(getItemKey(item));
    }
  }
  return excluded;
}

function buildTurnChangeFallbacks(
  items: RenderItem[],
  summaries: NonNullable<MessageListProps["turnChangeSummaries"]>,
  sessionId: string | null,
  messageHistoryHasMore: boolean,
  showTurnChangedFiles: boolean,
) {
  const fallbackByItem = new Map<number, NonNullable<MessageListProps["turnChangeSummaries"]>>();
  if (!sessionId) return fallbackByItem;
  summaries.forEach((summary) => {
    if (!isTurnChangeCardVisible(summary)) return;
    if (
      !shouldRenderTurnChangeFallback(
        summary.final_assistant_message_id,
        items,
        messageHistoryHasMore,
        showTurnChangedFiles,
      )
    )
      return;
    const index = turnChangeFallbackIndex(items, summary.turn_id, summary.terminal_at);
    if (index < 0) return;
    const bucket = fallbackByItem.get(index) ?? [];
    bucket.push(summary);
    fallbackByItem.set(index, bucket);
  });
  return fallbackByItem;
}

function TranscriptMessageItems({
  spans,
  canHoldReadingPosition,
  items,
  permissionsByToolCallId,
  childrenByParentToolCallId,
  taskId,
  sessionId,
  worktreePath,
  onOpenFile,
  onOpenHistoricalDiff,
  turnChangeSummaries,
  messageHistoryHasMore,
  showTurnChangedFiles,
  lastTurnGroupId,
  liveStatusOwnerId,
  activeTurnId,
  streamingMessageId,
  onScrollToMessage,
  dividerBeforeItemKey,
}: TranscriptMessageItemsProps) {
  const completedTurnDisclosure = useCompletedTurnDisclosureState();
  const fallbackByItem = buildTurnChangeFallbacks(
    items,
    turnChangeSummaries,
    sessionId,
    messageHistoryHasMore,
    showTurnChangedFiles,
  );
  const inspected = useInspectedActivity();
  const rows = items.map((item, itemIndex) => (
    <div key={getItemKey(item)}>
      <MessageRow
        item={item}
        sessionId={sessionId}
        permissionsByToolCallId={permissionsByToolCallId}
        childrenByParentToolCallId={childrenByParentToolCallId}
        taskId={taskId}
        worktreePath={worktreePath}
        onOpenFile={onOpenFile}
        isTranscriptTailGroup={
          item.type === "turn_group" &&
          item.id === lastTurnGroupId &&
          itemIndex === items.length - 1
        }
        ownsLiveStatus={item.type === "turn_group" && item.id === liveStatusOwnerId}
        activeTurnId={activeTurnId}
        streamingMessageId={streamingMessageId}
        onScrollToMessage={onScrollToMessage}
        dividerBeforeItemKey={dividerBeforeItemKey}
      />
      <TurnChangedFilesAfterMessage
        item={item}
        sessionId={sessionId}
        summaries={turnChangeSummaries}
        enabled={showTurnChangedFiles}
        onOpenDiff={onOpenHistoricalDiff}
      />
      {(fallbackByItem.get(itemIndex) ?? []).map((summary) => (
        <div
          key={`turn-change-fallback-${summary.id}`}
          data-transcript-fallback-anchor={summary.fallback_anchor}
        >
          <TurnChangedFilesCard
            sessionId={sessionId!}
            summary={summary}
            onOpenDiff={onOpenHistoricalDiff ?? NOOP_HISTORICAL_DIFF}
          />
        </div>
      ))}
    </div>
  ));
  const completedRows = wrapCompletedRows(rows, items, spans, {
    sessionId,
    dividerBeforeItemKey,
    inspected,
    canHoldReadingPosition,
    openByKey: completedTurnDisclosure.openByKey,
    onOpenChange: completedTurnDisclosure.onOpenChange,
  });
  const excludedItemKeys = imageStripExcludedItemKeys({
    items,
    dividerBeforeItemKey,
    fallbackByItem,
    sessionId,
    showTurnChangedFiles,
    turnChangeSummaries,
  });
  return wrapImageStrips(completedRows, items, { excludedItemKeys });
}

export function wrapCompletedRows(
  rows: CompletedTurnRowElement[],
  items: RenderItem[],
  spans: Map<number, CompletedSpan>,
  {
    sessionId,
    dividerBeforeItemKey,
    inspected,
    canHoldReadingPosition,
    openByKey,
    onOpenChange,
  }: Pick<
    TranscriptMessageItemsProps,
    "sessionId" | "dividerBeforeItemKey" | "canHoldReadingPosition"
  > & {
    inspected: (id: string) => boolean;
    openByKey: Map<string, boolean>;
    onOpenChange: (key: string, open: boolean) => void;
  },
) {
  if (!spans.size) return rows;
  const result: React.ReactElement[] = [];
  for (let i = 0; i < items.length; i++) {
    const span = spans.get(i);
    if (!span) {
      result.push(rows[i]);
      continue;
    }
    const work = items.slice(i, span.end);
    const keepOpen = work.some(
      (item) =>
        getItemKey(item) === dividerBeforeItemKey ||
        (item.type === "turn_group"
          ? item.messages.some((m) => inspected(m.id))
          : inspected(getItemKey(item))),
    );
    const disclosureKey = `${sessionId ?? "session"}:${span.id}`;
    const open = openByKey.get(disclosureKey) ?? (keepOpen || canHoldReadingPosition());
    const turnRowIds = rows.slice(i, span.end).map((_, rowIndex) => {
      const itemKey = getItemKey(items[i + rowIndex]);
      return `completed-turn-${encodeURIComponent(disclosureKey)}-${encodeURIComponent(itemKey)}`;
    });
    result.push(
      <CompletedTurnDetails
        key={`completed-turn:${disclosureKey}`}
        span={span}
        disclosureKey={disclosureKey}
        open={open}
        rowIds={turnRowIds}
        onOpenChange={onOpenChange}
      />,
    );
    rows.slice(i, span.end).forEach((row, rowIndex) => {
      result.push(
        cloneElement(row, {
          id: turnRowIds[rowIndex],
          hidden: !open,
          "data-completed-turn-row": disclosureKey,
        }),
      );
    });
    i = span.end - 1;
  }
  return result;
}

export function shouldRenderTurnChangeFallback(
  finalAssistantMessageID: string | undefined,
  items: RenderItem[],
  messageHistoryHasMore: boolean,
  showTurnChangedFiles = true,
): boolean {
  if (!showTurnChangedFiles) return false;
  if (
    finalAssistantMessageID &&
    items.some((item) => item.type === "message" && item.message.id === finalAssistantMessageID)
  )
    return false;
  // The anchor may be in an older message page. Wait until history is complete
  // before treating its absence as a genuinely reply-less terminal turn.
  return !messageHistoryHasMore;
}

export function shouldShowTurnChangedFiles(userSettingsLoaded: boolean, enabled: boolean): boolean {
  return userSettingsLoaded && enabled;
}

export function turnChangeFallbackIndex(
  items: RenderItem[],
  turnId: string,
  terminalAt?: string,
): number {
  let matchingTurnIndex = -1;
  items.forEach((item, index) => {
    if (item.type === "turn_group" && item.turnId === turnId) matchingTurnIndex = index;
    else if (item.type === "message" && item.message.turn_id === turnId) matchingTurnIndex = index;
  });
  if (matchingTurnIndex >= 0) return matchingTurnIndex;
  const terminalTime = parseTurnTimestamp(terminalAt);
  if (terminalTime === null) return items.length - 1;
  let lastBeforeTerminal = -1;
  items.forEach((item, index) => {
    const latestTime = messagesInRenderItem(item).reduce<bigint | null>((latest, message) => {
      const timestamp = parseTurnTimestamp(message.created_at);
      if (timestamp === null) return latest;
      return latest === null || timestamp > latest ? timestamp : latest;
    }, null);
    if (latestTime !== null && latestTime <= terminalTime) lastBeforeTerminal = index;
  });
  return lastBeforeTerminal;
}

function messagesInRenderItem(item: RenderItem): Message[] {
  if (item.type === "message") return [item.message];
  if (item.type === "turn_group") return item.messages;
  return [];
}

function NativeMessageListFooter(props: {
  hideDuration: boolean;
  sessionState?: TaskSessionState;
  sessionId: string | null;
  messages: Message[];
  isWorking: boolean;
  suppressRunningStatus: boolean;
  footerActionMessages?: Message[];
  launchErrorOwned: boolean;
  launchErrorStamp?: string;
  launchErrorOccurredAt?: string;
}) {
  return (
    <ActivityDisplayContext.Provider value>
      <MessageListFooter {...props} />
    </ActivityDisplayContext.Provider>
  );
}

type TurnChangedFilesTranscriptProps = {
  sessionId: string | null;
  summaries: NonNullable<MessageListProps["turnChangeSummaries"]>;
  enabled: boolean;
  onOpenDiff: MessageListProps["onOpenHistoricalDiff"];
};

const NOOP_HISTORICAL_DIFF = () => {};

function turnChangedFilesForMessage(
  message: Message,
  sessionId: string | null,
  enabled: boolean,
  summaries: NonNullable<MessageListProps["turnChangeSummaries"]>,
) {
  if (!enabled || !sessionId || message.author_type !== "agent") return [];
  return summaries.filter(
    (summary) =>
      summary.final_assistant_message_id === message.id && isTurnChangeCardVisible(summary),
  );
}

function TurnChangedFilesAfterMessage({
  item,
  sessionId,
  summaries,
  enabled,
  onOpenDiff,
}: TurnChangedFilesTranscriptProps & { item: RenderItem }) {
  if (item.type !== "message") return null;
  return turnChangedFilesForMessage(item.message, sessionId, enabled, summaries).map((summary) => (
    <TurnChangedFilesCard
      key={summary.id}
      sessionId={sessionId!}
      summary={summary}
      onOpenDiff={onOpenDiff ?? NOOP_HISTORICAL_DIFF}
    />
  ));
}

function getTranscriptHistoryPresentation(
  params: Pick<
    MessageListProps,
    | "cachedHistoryRefreshPending"
    | "detailActive"
    | "historyError"
    | "isWorking"
    | "messagesLoading"
    | "onRetryHistory"
    | "sessionId"
    | "sessionState"
  > & {
    historyStatus: NonNullable<MessageListProps["historyStatus"]>;
    isVisible: boolean;
    messagesCount: number;
  },
) {
  const { cachedHistoryRefreshPending, historyStatus, sessionId, sessionState } = params;
  const unavailable = historyStatus === "unavailable";
  const loading = getConversationLoadingState(params);
  if (
    !sessionId ||
    params.messagesCount === 0 ||
    sessionState === "CREATED" ||
    cachedHistoryRefreshPending === undefined ||
    (!cachedHistoryRefreshPending && !params.messagesLoading && historyStatus === "ready")
  ) {
    return { ...loading, historyStatus, overlay: null };
  }

  return {
    ...loading,
    showLoadingState: false,
    historyStatus: "ready" as const,
    overlay:
      params.detailActive && params.isVisible ? (
        <CachedHistoryFeedback
          key={sessionId}
          unavailable={unavailable}
          error={params.historyError}
          onRetry={params.onRetryHistory}
        />
      ) : null,
  };
}

function transcriptScrollAnchorClass({
  autoScrollEnabled,
  motionEnabled,
  messagesLoading,
  historyRefreshPending,
  isLoadingMore,
}: {
  autoScrollEnabled: boolean;
  motionEnabled: boolean;
  messagesLoading: boolean;
  historyRefreshPending: boolean;
  isLoadingMore: boolean;
}) {
  const canAnchorScroll =
    autoScrollEnabled &&
    (!motionEnabled || messagesLoading || historyRefreshPending || isLoadingMore);
  return `relative chat-message-list p-0 ${canAnchorScroll ? "[overflow-anchor:auto]" : "[overflow-anchor:none]"}`;
}

function useTranscriptPages(sessionId: string | null, detailActive = true) {
  const store = useAppStoreApi();
  const timeline = useAppStore((state) =>
    sessionId ? state.messages.timelineBySession?.[sessionId] : undefined,
  );
  const view = useTimelineVisit(store, timeline && detailActive ? sessionId : null);
  const inspection = useMemo(
    () => (view && timeline ? { view, rows: timeline.rows, path: timeline.path } : null),
    [view, timeline],
  );
  const legacy = useLazyLoadMessages(timeline ? null : sessionId, {
    minTextPartsPerLoad: OLDER_PAGE_LIMIT,
  });
  const loadMore = useCallback(
    () => (view ? view.older() : legacy.loadMore()),
    [view, legacy.loadMore],
  );
  return {
    loadMore,
    inspection,
    hasMore: timeline ? timeline.has_more : legacy.hasMore,
    isLoadingMore: timeline ? timeline.loadingOlder : legacy.isLoadingMore,
  };
}

/**
 * Renders the transcript as plain DOM nodes with `overflow-anchor` for
 * scroll pinning. Wires together lazy-loading of older messages, the
 * scroll-position-on-prepend fix-up, last-prompt/first-message edge
 * tracking, and the session's auto-scroll toggle (freeze/resume/catch-up)
 * via {@link useNativeScrollManagement}.
 */
export const NativeMessageList = memo(
  // eslint-disable-next-line max-lines-per-function -- native transcript composition owns scrolling.
  forwardRef<MessageListHandle, MessageListProps>(function NativeMessageList(
    {
      items,
      messages,
      pendingOpeningMessage,
      footerActionMessages,
      permissionsByToolCallId,
      childrenByParentToolCallId,
      taskId,
      sessionId,
      detailActive,
      messagesLoading,
      historyRefreshPending = false,
      cachedHistoryRefreshPending,
      historyStatus = "ready",
      historyError = null,
      onRetryHistory,
      isWorking,
      sessionState,
      worktreePath,
      onOpenFile,
      onOpenHistoricalDiff,
      lastPromptMessageId,
      lastPromptMessage,
      lastPromptUnloaded,
      onLastPromptEdgeChange,
      firstMessageId,
      onFirstMessageHiddenChange,
      onLatestVisibilityChange,
      preserveLatestResponseOnResize = false,
      stickyPromptBar,
      dividerBeforeItemKey,
      anchoredBarHeight,
      isVisible = true,
      dockviewHosted = false,
      launchErrorOwned = false,
      launchErrorStamp,
      launchErrorOccurredAt,
    }: MessageListProps,
    ref,
  ) {
    const scrollRef = useRef<HTMLDivElement>(null);
    const showTurnChangedFiles = useAppStore((state) =>
      shouldShowTurnChangedFiles(
        state.userSettings.loaded,
        state.userSettings.showTurnChangedFiles,
      ),
    );
    const turnChanges = useSessionTurnChanges(sessionId, { detailActive });

    const visibleItems = useMemo(
      () =>
        filterLaunchErrorItems(items, launchErrorOwned, launchErrorStamp, launchErrorOccurredAt),
      [items, launchErrorOwned, launchErrorStamp, launchErrorOccurredAt],
    );
    const visibleMessages = useMemo(
      () =>
        filterLaunchErrorMessages(
          messages,
          launchErrorOwned,
          launchErrorStamp,
          launchErrorOccurredAt,
        ),
      [messages, launchErrorOwned, launchErrorStamp, launchErrorOccurredAt],
    );
    useEffect(() => {
      const visibleTurnIds = visibleItems.flatMap((item) => {
        if (item.type === "turn_group") return item.turnId ? [item.turnId] : [];
        if (item.type === "message") return item.message.turn_id ? [item.message.turn_id] : [];
        return [];
      });
      void turnChanges.ensureTurnsLoaded(visibleTurnIds);
    }, [visibleItems, turnChanges.ensureTurnsLoaded, turnChanges.summaries]);
    const visibleFooterActionMessages = useMemo(
      () =>
        filterLaunchErrorMessages(
          footerActionMessages ?? [],
          launchErrorOwned,
          launchErrorStamp,
          launchErrorOccurredAt,
        ),
      [footerActionMessages, launchErrorOwned, launchErrorStamp, launchErrorOccurredAt],
    );

    const historyPresentation = getTranscriptHistoryPresentation({
      cachedHistoryRefreshPending,
      detailActive,
      historyError,
      historyStatus,
      isVisible,
      isWorking,
      messagesCount: visibleMessages.length,
      messagesLoading,
      onRetryHistory,
      sessionId,
      sessionState,
    });
    const { isInitialLoading, showLoadingState } = historyPresentation;
    const { loadMore, hasMore, isLoadingMore, inspection } = useTranscriptPages(
      sessionId,
      detailActive,
    );
    const { activeTurnId } = useSessionTurn(sessionId);
    const effectiveActiveTurnId = getEffectiveActiveTurnId(activeTurnId, isWorking);
    const streamingMessageId = getStreamingAgentMessageId(visibleMessages);
    const lastTurnGroupId = useMemo(() => getLastTurnGroupId(visibleItems), [visibleItems]);
    const autoScrollEnabled = useTranscriptAutoScrollEnabled(sessionId);
    const motionEnabled = useChatMotion();
    const {
      handleScrollToMessage,
      sentinelRef,
      retryLoadMore,
      showRecovery,
      canHoldReadingPosition,
      pauseForInspection,
      noteInternalTranscriptScroll,
      initialPlacementPending,
    } = useNativeMessageListScroll({
      scrollRef,
      ref,
      items: visibleItems,
      messages: visibleMessages,
      pendingOpeningMessage,
      isWorking,
      sessionId,
      enabled: autoScrollEnabled,
      motionEnabled,
      dividerBeforeItemKey,
      anchoredBarHeight,
      messagesLoading,
      historyRefreshPending,
      hasMore,
      isLoadingMore,
      loadMore,
      lastPromptMessageId,
      lastPromptMessage,
      lastPromptUnloaded,
      onLastPromptEdgeChange,
      firstMessageId,
      onFirstMessageHiddenChange,
      onLatestVisibilityChange,
      preserveLatestResponseOnResize,
      scrollLayoutKey: [
        messagesLoading,
        isInitialLoading,
        showLoadingState,
        isLoadingMore,
        hasMore,
        isWorking,
        Boolean(pendingOpeningMessage),
      ].join(":"),
      isVisible,
    });

    return (
      <SessionPanelContent
        restoreScroll={!dockviewHosted}
        ref={scrollRef}
        sessionId={sessionId ?? undefined}
        tabIndex={-1}
        selectionDockHost
        wrapperClassName="relative"
        overlay={historyPresentation.overlay}
        className={transcriptScrollAnchorClass({
          autoScrollEnabled,
          motionEnabled,
          messagesLoading,
          historyRefreshPending,
          isLoadingMore,
        })}
      >
        {stickyPromptBar}
        <AgentImageGalleryProvider messages={visibleMessages}>
          <ChatMotionProvider
            pauseForInspection={pauseForInspection}
            sessionId={sessionId}
            messages={visibleMessages}
            live={isVisible && !messagesLoading && !historyRefreshPending && !isLoadingMore}
          >
            <TimelineInspection.Provider value={inspection}>
              <ActivityDisclosures
                sessionId={sessionId}
                messages={visibleMessages}
                nested={childrenByParentToolCallId}
              >
                <MessageActionDisclosureProvider sessionId={sessionId}>
                  <TranscriptReadingAnchorBoundary
                    scrollRef={scrollRef}
                    sessionId={sessionId}
                    items={visibleItems}
                    enabled={autoScrollEnabled}
                    isVisible={isVisible}
                    initialPlacementPending={initialPlacementPending}
                    isLoadingMore={isLoadingMore}
                    canHoldReadingPosition={canHoldReadingPosition}
                    onBeforeCorrection={noteInternalTranscriptScroll}
                  >
                    <NativeMessageListBody
                      canHoldReadingPosition={canHoldReadingPosition}
                      items={visibleItems}
                      messages={visibleMessages}
                      pendingOpeningMessage={pendingOpeningMessage}
                      footerActionMessages={visibleFooterActionMessages}
                      permissionsByToolCallId={permissionsByToolCallId}
                      childrenByParentToolCallId={childrenByParentToolCallId}
                      taskId={taskId}
                      sessionId={sessionId}
                      isWorking={isWorking}
                      messagesLoading={messagesLoading}
                      sessionState={sessionState}
                      worktreePath={worktreePath}
                      onOpenFile={onOpenFile}
                      onOpenHistoricalDiff={onOpenHistoricalDiff}
                      turnChangeSummaries={turnChanges.summaries}
                      messageHistoryHasMore={hasMore}
                      showTurnChangedFiles={showTurnChangedFiles}
                      hasMore={hasMore}
                      isLoadingMore={isLoadingMore}
                      isInitialLoading={isInitialLoading}
                      showLoadingState={showLoadingState}
                      historyStatus={historyPresentation.historyStatus}
                      historyError={historyError}
                      onRetryHistory={onRetryHistory}
                      retryLoadMore={retryLoadMore}
                      showRecovery={showRecovery}
                      sentinelRef={sentinelRef}
                      lastTurnGroupId={lastTurnGroupId}
                      activeTurnId={effectiveActiveTurnId}
                      streamingMessageId={streamingMessageId}
                      onScrollToMessage={handleScrollToMessage}
                      autoScrollEnabled={autoScrollEnabled}
                      dividerBeforeItemKey={dividerBeforeItemKey}
                      launchErrorOwned={launchErrorOwned}
                      launchErrorStamp={launchErrorStamp}
                      launchErrorOccurredAt={launchErrorOccurredAt}
                    />
                  </TranscriptReadingAnchorBoundary>
                </MessageActionDisclosureProvider>
              </ActivityDisclosures>
            </TimelineInspection.Provider>
          </ChatMotionProvider>
        </AgentImageGalleryProvider>
      </SessionPanelContent>
    );
  }),
);
