/* eslint-disable max-lines -- pagination, scroll anchoring, and retry state share one boundary. */

import {
  cancelChatScrollMotion,
  isNestedVerticalScrollInput,
  type VerticalScrollDirection,
} from "./chat-scroll-motion";
import { useChatScrollMotion } from "./use-chat-scroll-motion";
import { useCallback, useEffect, useLayoutEffect, useRef, useState } from "react";
import { useDockviewStore, type PendingChatScrollRestore } from "@/lib/state/dockview-store";
import { releasePortalScrollRestoration } from "@/lib/layout/panel-portal-host";
import { useAppStoreApi } from "@/components/state-provider";
import { getStoredAutoScrollTop } from "@/lib/local-storage";
import { useResponsiveBreakpoint } from "@/hooks/use-responsive-breakpoint";
import {
  useLazyLoadSentinel as useSharedLazyLoadSentinel,
  type LazyLoadSentinelSettleResult,
} from "@/hooks/use-lazy-load-sentinel";
import type { Message } from "@/lib/types/http";
import { TASK_DESCRIPTION_SYNTHETIC_ID, type RenderItem } from "@/hooks/use-processed-messages";
import { getItemKey, shouldAutoScrollToBottom } from "./message-list-shared";
import { getOldestVisibleBoundaryKey } from "./message-list-native-boundary";
import {
  isPrependUpdate,
  hasTranscriptProgressedPastView,
  hasTranscriptAppendedSinceBaseline,
  shouldCatchUpOnAutoScrollEnable,
  resolveNativeInitialScrollTop,
  createFrameCoalescer,
  scheduleAfterPanelRestore,
  useActivationPending,
} from "./transcript-auto-scroll";
import { scheduleClampedScrollRestore } from "./clamped-scroll-restore";
import { useTranscriptViewportResize } from "./transcript-viewport-resize";
import { createDebugLogger, isDebug } from "@/lib/debug/log";
import type { ScrollToMessageOptions } from "./message-list-types";
import type { TranscriptInspectionRequest } from "./chat-motion";

const paginationDebug = createDebugLogger("messages:pagination");
const placementDebug = createDebugLogger("messages:scroll-placement");
// i18n-exempt: IntersectionObserver root-margin configuration, not user-facing copy.
export const TRANSCRIPT_SENTINEL_ROOT_MARGIN = "200px 0px 0px 0px";

// INT32_MAX: WebKit resolves Number.MAX_SAFE_INTEGER to 0 (not bottom).
const NATIVE_BOTTOM_SCROLL_TOP = 2_147_483_647;
const USER_SCROLL_INTENT_WINDOW_MS = 250;
const PENDING_REFLOW_GEOMETRY_LIMIT = 4;
const LATER_SCROLL_KEYS = new Set(["End", "PageDown", "ArrowDown"]);
const SCROLL_KEYS = new Set([
  "ArrowDown",
  "ArrowLeft",
  "ArrowRight",
  "ArrowUp",
  "End",
  "Home",
  "PageDown",
  "PageUp",
  " ",
]);

function scrollDirectionForKey(key: string, shiftKey: boolean): VerticalScrollDirection | null {
  if (key === "ArrowUp" || key === "PageUp" || key === "Home") return "up";
  if (key === "ArrowDown" || key === "PageDown" || key === "End") return "down";
  if (key === " ") return shiftKey ? "up" : "down";
  return null;
}

function isNestedWheelEvent(event: WheelEvent, transcript: HTMLElement): boolean {
  if (event.ctrlKey || event.deltaY === 0) return false;
  return isNestedVerticalScrollInput(event.target, transcript, event.deltaY < 0 ? "up" : "down");
}

function interruptsPanelRestore(event: Event | undefined, el: HTMLElement) {
  if (event instanceof WheelEvent) return !event.ctrlKey && event.deltaY !== 0;
  if (event?.type === "pointerdown") return event.target === el;
  if (event?.type === "touchstart" || event?.type === "touchmove") return false;
  return true;
}

function handleTranscriptScrollKey(
  event: KeyboardEvent,
  element: HTMLElement,
  onIntent: () => void,
  clearPendingUpward: () => void,
): void {
  const target = event.target;
  if (
    event.defaultPrevented ||
    (target instanceof Element &&
      target !== element &&
      target.closest(
        'button, input, select, textarea, a[href], [role="button"], [contenteditable]:not([contenteditable="false"])',
      ))
  )
    return;
  const direction = scrollDirectionForKey(event.key, event.shiftKey);
  if (direction && isNestedVerticalScrollInput(target, element, direction)) return;
  if (LATER_SCROLL_KEYS.has(event.key) || (event.key === " " && !event.shiftKey)) {
    clearPendingUpward();
  }
  if (SCROLL_KEYS.has(event.key)) onIntent();
}

/** Writes a clamped maximum so the browser resolves the native bottom without
 * forcing a synchronous scrollHeight layout read. */
export function scrollNativeToBottom(element: HTMLElement): void {
  cancelChatScrollMotion(element);
  element.scrollTop = NATIVE_BOTTOM_SCROLL_TOP;
}

export function resolveActivityInspectionScrollTop(params: {
  scrollTop: number;
  maxScrollTop: number;
  anchorTopBefore: number;
  anchorTopAfter: number;
  revealOverflow: number;
}): number {
  const delta =
    params.revealOverflow > 0
      ? params.revealOverflow
      : params.anchorTopAfter - params.anchorTopBefore;
  return Math.max(0, Math.min(params.maxScrollTop, params.scrollTop + delta));
}

type PendingActivityInspection = {
  frame: number;
  cleanup: () => void;
};

function cancelActivityInspectionOnReaderInput(root: HTMLElement, cancel: () => void) {
  const onReaderInput = () => cancel();
  root.addEventListener("wheel", onReaderInput, { capture: true, passive: true });
  root.addEventListener("touchstart", onReaderInput, { capture: true, passive: true });
  root.addEventListener("pointerdown", onReaderInput, { capture: true, passive: true });
  root.addEventListener("keydown", onReaderInput, true);
  return () => {
    root.removeEventListener("wheel", onReaderInput, true);
    root.removeEventListener("touchstart", onReaderInput, true);
    root.removeEventListener("pointerdown", onReaderInput, true);
    root.removeEventListener("keydown", onReaderInput, true);
  };
}

function useActivityInspectionScroll(params: {
  scrollRef: React.RefObject<HTMLDivElement | null>;
  sessionId: string | null;
  isVisible: boolean;
  initialPlacementPending: boolean;
  isProgrammaticScrollLocked: () => boolean;
  pauseMotion: () => void;
  resyncIsNearBottom: () => void;
  noteInternalTranscriptScroll: (scrollTop: number) => void;
  syncOwnedScrollTop: (scrollTop: number) => void;
}) {
  const pendingRef = useRef<PendingActivityInspection | null>(null);
  const sessionRef = useRef(params.sessionId);
  const paramsRef = useRef(params);
  sessionRef.current = params.sessionId;
  paramsRef.current = params;

  const cancel = useCallback(() => {
    const pending = pendingRef.current;
    if (!pending) return;
    cancelAnimationFrame(pending.frame);
    pending.cleanup();
    pendingRef.current = null;
  }, []);

  useEffect(() => cancel, [cancel, params.scrollRef, params.sessionId]);

  const inspect = useCallback(
    (request: TranscriptInspectionRequest) => {
      cancel();
      const root = params.scrollRef.current;
      if (!root || !root.isConnected || !root.contains(request.anchor)) return;
      params.pauseMotion();
      const anchorTopBefore = request.anchor.getBoundingClientRect().top;
      const sessionId = params.sessionId;
      const cleanup = cancelActivityInspectionOnReaderInput(root, cancel);
      const pending: PendingActivityInspection = {
        frame: 0,
        cleanup,
      };
      pendingRef.current = pending;
      pending.frame = requestAnimationFrame(() => {
        if (pendingRef.current !== pending) return;
        pendingRef.current = null;
        pending.cleanup();
        const latest = paramsRef.current;
        if (
          latest.scrollRef.current !== root ||
          !root.isConnected ||
          sessionRef.current !== sessionId ||
          !latest.isVisible ||
          latest.initialPlacementPending ||
          latest.isProgrammaticScrollLocked() ||
          !request.anchor.isConnected ||
          !root.contains(request.anchor)
        ) {
          return;
        }
        const anchorTopAfter = request.anchor.getBoundingClientRect().top;
        let revealOverflow = 0;
        if (request.revealGroup) {
          const row = request.anchor.closest<HTMLElement>('[id^="msg-"]');
          if (!row || !root.contains(row)) return;
          revealOverflow = Math.max(
            0,
            row.getBoundingClientRect().bottom - root.getBoundingClientRect().bottom,
          );
        }
        const nextScrollTop = resolveActivityInspectionScrollTop({
          scrollTop: root.scrollTop,
          maxScrollTop: Math.max(0, root.scrollHeight - root.clientHeight),
          anchorTopBefore,
          anchorTopAfter,
          revealOverflow,
        });
        if (Math.abs(nextScrollTop - root.scrollTop) > 0.1) {
          latest.noteInternalTranscriptScroll(nextScrollTop);
          root.scrollTop = nextScrollTop;
          latest.syncOwnedScrollTop(nextScrollTop);
        }
        latest.resyncIsNearBottom();
      });
    },
    [
      cancel,
      params.scrollRef,
      params.pauseMotion,
      params.sessionId,
      params.isVisible,
      params.initialPlacementPending,
      params.isProgrammaticScrollLocked,
      params.noteInternalTranscriptScroll,
      params.syncOwnedScrollTop,
      params.resyncIsNearBottom,
    ],
  );
  return { inspect, cancel };
}

type PaginationRequest = {
  boundaryBefore: string | null;
  sessionEpoch: number;
  debug?: {
    generation: number;
    scrollTopBefore: number | null;
    scrollHeightBefore: number | null;
  };
};

type PaginationStopReason =
  | "visible-boundary-unchanged"
  | "visible-boundary-added"
  | "exhausted"
  | "no-progress"
  | "sentinel-left-preload"
  | "disarmed"
  | "blocked"
  | "stale"
  | "not-rearmed";

export function resolvePaginationStopReason(
  boundaryUnchanged: boolean,
  hasMore: boolean,
): PaginationStopReason {
  if (!hasMore) return "exhausted";
  return boundaryUnchanged ? "visible-boundary-unchanged" : "visible-boundary-added";
}

type TranscriptScrollGeometry = {
  scrollTop: number;
  scrollHeight: number;
};

function readTranscriptScrollGeometry(element: HTMLElement): TranscriptScrollGeometry {
  return { scrollTop: element.scrollTop, scrollHeight: element.scrollHeight };
}

export function shouldPreserveFollowOnScroll(
  previous: TranscriptScrollGeometry,
  current: TranscriptScrollGeometry,
): boolean {
  const scrollTopDelta = current.scrollTop - previous.scrollTop;
  if (Math.abs(scrollTopDelta) <= 2) return true;
  const contentDelta = current.scrollHeight - previous.scrollHeight;
  return (
    (contentDelta > 0 || (contentDelta < 0 && scrollTopDelta < 0)) &&
    Math.abs(scrollTopDelta) <= Math.abs(contentDelta) + 2
  );
}

function shouldPreserveFollowOnReconciliation(params: {
  enabled: boolean;
  isNearBottom: boolean;
  userReading: boolean;
  candidates: Array<TranscriptScrollGeometry | null>;
  current: TranscriptScrollGeometry;
}): boolean {
  if (!params.enabled || !params.isNearBottom || params.userReading) return false;
  return params.candidates.some(
    (candidate) => candidate !== null && shouldPreserveFollowOnScroll(candidate, params.current),
  );
}

function resolvePaginationSettleReason(
  result: LazyLoadSentinelSettleResult,
  boundaryUnchanged: boolean,
  hasMore: boolean,
  sentinelInPreload: boolean,
): PaginationStopReason | null {
  switch (result.continuation) {
    case "continued":
      return null;
    case "rejected":
    case "no-progress":
      return "no-progress";
    case "caller-stopped":
    case "no-more":
      if (result.continuation === "caller-stopped" && !sentinelInPreload) {
        return "sentinel-left-preload";
      }
      return resolvePaginationStopReason(boundaryUnchanged, hasMore);
    default:
      return result.continuation;
  }
}

type RootMarginPixels = {
  top: number;
  right: number;
  bottom: number;
  left: number;
};

function parseRootMarginPixels(rootMargin: string): RootMarginPixels {
  const values = rootMargin
    .trim()
    .split(/\s+/)
    .map((value) => Number.parseFloat(value))
    .map((value) => (Number.isFinite(value) ? value : 0));
  const [top = 0, right = top, bottom = top, left = right] = values;
  return { top, right, bottom, left };
}

/** Returns whether the current sentinel geometry is inside the observer's
 * preload rectangle. This is intentionally measured after a page commit,
 * rather than inferred from the last IntersectionObserver entry. */
export function isElementInPreloadRegion(
  scrollRoot: HTMLElement,
  sentinel: HTMLElement,
  rootMargin = TRANSCRIPT_SENTINEL_ROOT_MARGIN,
): boolean {
  const rootRect = scrollRoot.getBoundingClientRect();
  const sentinelRect = sentinel.getBoundingClientRect();
  const margin = parseRootMarginPixels(rootMargin);
  return (
    sentinelRect.bottom >= rootRect.top - margin.top &&
    sentinelRect.top <= rootRect.bottom + margin.bottom &&
    sentinelRect.right >= rootRect.left - margin.left &&
    sentinelRect.left <= rootRect.right + margin.right
  );
}

function resolveRecoveryVisibility(
  result: LazyLoadSentinelSettleResult,
  hasMore: boolean,
): boolean | null {
  if (result.continuation === "stale") return null;
  if (hasMore && (result.continuation === "rejected" || result.continuation === "no-progress")) {
    return true;
  }
  if (result.count > 0 || !hasMore) return false;
  return null;
}

function usePaginationRecovery(sessionId: string | null, hasMore: boolean) {
  const [showRecovery, setShowRecovery] = useState(false);
  const recoverySessionRef = useRef(sessionId);

  useEffect(() => {
    if (recoverySessionRef.current !== sessionId || !sessionId || !hasMore) {
      setShowRecovery(false);
    }
    recoverySessionRef.current = sessionId;
  }, [hasMore, sessionId]);

  const reportRecovery = useCallback(
    (result: LazyLoadSentinelSettleResult) => {
      const nextVisibility = resolveRecoveryVisibility(result, hasMore);
      if (nextVisibility !== null) setShowRecovery(nextVisibility);
    },
    [hasMore],
  );

  return { showRecovery, reportRecovery };
}

function useSessionEpoch(sessionId: string | null) {
  const epochRef = useRef(0);
  const previousSessionIdRef = useRef(sessionId);
  if (previousSessionIdRef.current !== sessionId) {
    previousSessionIdRef.current = sessionId;
    epochRef.current += 1;
  }
  return epochRef;
}

function reportPaginationSettleDebug(params: {
  result: LazyLoadSentinelSettleResult;
  sessionId: string | null;
  request: PaginationRequest | null;
  items: RenderItem[];
  scrollRoot: HTMLElement | null;
  sentinel: HTMLElement | null;
  hasMore: boolean;
}) {
  const request = params.request;
  if (!isDebug() || !request?.debug) return;
  const { result, scrollRoot, sentinel } = params;
  const requestDebug = request.debug;
  const boundaryAfter = getOldestVisibleBoundaryKey(params.items);
  const boundaryUnchanged = request.boundaryBefore === boundaryAfter;
  const sentinelInPreload = Boolean(
    scrollRoot &&
    sentinel &&
    isElementInPreloadRegion(scrollRoot, sentinel, TRANSCRIPT_SENTINEL_ROOT_MARGIN),
  );
  paginationDebug("older page settled", {
    sessionId: params.sessionId,
    trigger: "top-intersection",
    generation: requestDebug.generation,
    loadedCount: result.count,
    boundaryBefore: request.boundaryBefore,
    boundaryAfter,
    scrollTopBefore: requestDebug.scrollTopBefore,
    scrollTopAfter: scrollRoot?.scrollTop ?? null,
    scrollHeightBefore: requestDebug.scrollHeightBefore,
    scrollHeightAfter: scrollRoot?.scrollHeight ?? null,
    continued: result.continuation === "continued",
    stopReason: resolvePaginationSettleReason(
      result,
      boundaryUnchanged,
      params.hasMore,
      sentinelInPreload,
    ),
    continuation: result.continuation,
  });
}

type PrependScrollState = {
  scrollHeight: number;
  scrollTop: number;
  anchorKey: string | null;
  anchorTop: number | null;
};

/** Captures the reader's current position between older-history requests. */
function usePrependScrollStateCapture({
  scrollRef,
  isLoadingMoreRef,
  olderLoadPendingRef,
  newestItemKeyRef,
  scrollState,
}: {
  scrollRef: React.RefObject<HTMLDivElement | null>;
  isLoadingMoreRef: React.MutableRefObject<boolean>;
  olderLoadPendingRef: React.MutableRefObject<boolean>;
  newestItemKeyRef: React.MutableRefObject<string | null>;
  scrollState: React.MutableRefObject<PrependScrollState>;
}) {
  useEffect(() => {
    const element = scrollRef.current;
    if (!element) return;
    const capture = () => {
      if (olderLoadPendingRef.current || isLoadingMoreRef.current) return;
      scrollState.current = capturePrependScrollState(element, newestItemKeyRef.current);
    };
    capture();
    element.addEventListener("scroll", capture, { passive: true });
    return () => element.removeEventListener("scroll", capture);
  }, [isLoadingMoreRef, newestItemKeyRef, olderLoadPendingRef, scrollRef, scrollState]);
}

/**
 * Continuously captures scroll state via scroll listener.
 * On a genuine prepend (older messages loaded above the current view, so the
 * oldest non-synthetic item's identity changes), restores scroll position so
 * the user stays at the same visual spot. A plain append (new item count grows
 * but the oldest real item is unchanged) is left alone — that's the
 * auto-scroll hook's concern. While a start-aligned programmatic jump is in
 * flight, re-land its target when older rows appear above it; other guarded
 * jumps defer anchor correction until their motion finishes.
 */
function useScrollPositionOnPrepend(
  scrollRef: React.RefObject<HTMLDivElement | null>,
  items: RenderItem[],
  isLoadingMore: boolean,
  isProgrammaticScrollLocked: () => boolean,
  startAlignedTargetRef: React.MutableRefObject<string | null>,
): () => void {
  const scrollState = useRef<PrependScrollState>({
    scrollHeight: 0,
    scrollTop: 0,
    anchorKey: null,
    anchorTop: null,
  });
  const isLoadingMoreRef = useRef(isLoadingMore);
  const olderLoadPendingRef = useRef(false);
  const newestItemKeyRef = useRef<string | null>(getNewestNonSyntheticItemKey(items));
  isLoadingMoreRef.current = isLoadingMore;
  if (isLoadingMore) olderLoadPendingRef.current = true;
  newestItemKeyRef.current = getNewestNonSyntheticItemKey(items);
  usePrependScrollStateCapture({
    scrollRef,
    isLoadingMoreRef,
    olderLoadPendingRef,
    newestItemKeyRef,
    scrollState,
  });
  const prevItemCountRef = useRef(items.length);
  const prevFirstKeyRef = useRef<string | null>(getOldestNonSyntheticItemKey(items));
  const beginOlderLoad = useCallback(() => {
    if (olderLoadPendingRef.current) return;
    const el = scrollRef.current;
    if (el) {
      cancelChatScrollMotion(el);
      scrollState.current = capturePrependScrollState(el, newestItemKeyRef.current);
    }
    olderLoadPendingRef.current = true;
  }, [scrollRef]);

  useLayoutEffect(() => {
    const el = scrollRef.current;
    const nextFirstKey = getOldestNonSyntheticItemKey(items);
    const identityPrepend =
      !!el &&
      isPrependUpdate({
        prevItemCount: prevItemCountRef.current,
        nextItemCount: items.length,
        prevFirstKey: prevFirstKeyRef.current,
        nextFirstKey,
      });
    const olderLoadSettled = olderLoadPendingRef.current && !isLoadingMore;
    const prepend = olderLoadSettled || identityPrepend;
    prevItemCountRef.current = items.length;
    prevFirstKeyRef.current = nextFirstKey;
    if (olderLoadSettled) olderLoadPendingRef.current = false;
    if (!el || !prepend) return;
    const targetId = startAlignedTargetRef.current;
    const target = findMessageRow(el, targetId);
    if (target) {
      const margin = parseFloat(getComputedStyle(target).scrollMarginTop) || 0;
      el.scrollTop += target.getBoundingClientRect().top - el.getBoundingClientRect().top - margin;
    } else {
      if (isProgrammaticScrollLocked()) return;
      const prev = scrollState.current;
      const anchor = findMessageRow(el, prev.anchorKey);
      if (anchor && prev.anchorTop !== null) {
        el.scrollTop += anchor.getBoundingClientRect().top - prev.anchorTop;
      } else {
        const delta = el.scrollHeight - prev.scrollHeight;
        if (delta > 0) el.scrollTop = prev.scrollTop + delta;
      }
    }
    scrollState.current = capturePrependScrollState(el, newestItemKeyRef.current);
  }, [items, scrollRef, isLoadingMore, isProgrammaticScrollLocked, startAlignedTargetRef]);

  return beginOlderLoad;
}

function getOldestNonSyntheticItemKey(items: RenderItem[]): string | null {
  const oldestRealItem = items.find((item) => {
    if (item.type === "prepare_progress" || item.type === "agent_error_notice") return false;
    return item.type !== "message" || item.message.id !== TASK_DESCRIPTION_SYNTHETIC_ID;
  });
  return oldestRealItem ? getItemKey(oldestRealItem) : null;
}

function getNewestNonSyntheticItemKey(items: RenderItem[]): string | null {
  for (let index = items.length - 1; index >= 0; index -= 1) {
    const item = items[index];
    if (item.type === "prepare_progress" || item.type === "agent_error_notice") continue;
    if (item.type === "message" && item.message.id === TASK_DESCRIPTION_SYNTHETIC_ID) continue;
    return getItemKey(item);
  }
  return null;
}

export function findMessageRow(
  scrollRoot: HTMLElement,
  itemKey: string | null,
): HTMLElement | null {
  if (!itemKey) return null;
  const exact = scrollRoot.querySelector<HTMLElement>(`[id="msg-${CSS.escape(itemKey)}"]`);
  if (exact) return exact;
  const inspected = scrollRoot.querySelector<HTMLElement>(
    `[data-activity-entry="${CSS.escape(itemKey)}"]`,
  );
  if (inspected) return inspected;
  const member = (id: string) =>
    scrollRoot.querySelector<HTMLElement>(`[data-activity-members~="${CSS.escape(id)}"]`);
  return (
    member(itemKey) ??
    (itemKey.startsWith("turn-group-") ? member(itemKey.slice("turn-group-".length)) : null)
  );
}

export type ReadingAnchorSnapshot = {
  childId?: string;
  key: string;
  offset: number;
};

function isStableMessageAnchor(item: RenderItem): boolean {
  return item.type === "message" || item.type === "turn_group";
}

function visibleActivityChild(row: HTMLElement, root: DOMRect, key: string) {
  for (const child of row.querySelectorAll<HTMLElement>("[data-activity-entry]")) {
    const rect = child.getBoundingClientRect();
    if (rect.height > 0 && rect.bottom > root.top && rect.top < root.bottom) {
      return { key, childId: child.dataset.activityEntry, offset: rect.top - root.top };
    }
  }
  return null;
}

export function captureVisibleReadingAnchor(
  scrollRoot: HTMLElement,
  previousItems: readonly RenderItem[],
  nextItems: readonly RenderItem[],
): ReadingAnchorSnapshot | null {
  const rootRect = scrollRoot.getBoundingClientRect();
  if (rootRect.height <= 0) return null;
  const nextKeys = new Set<string>();
  for (const item of nextItems) {
    if (isStableMessageAnchor(item)) nextKeys.add(getItemKey(item));
  }
  const rowsById = new Map<string, HTMLElement>();
  for (const row of scrollRoot.querySelectorAll<HTMLElement>("[id^='msg-']")) {
    rowsById.set(row.id, row);
  }
  for (const item of previousItems) {
    if (!isStableMessageAnchor(item)) continue;
    const key = getItemKey(item);
    if (!nextKeys.has(key)) continue;
    const row = rowsById.get(`msg-${key}`);
    if (!row) continue;
    const rect = row.getBoundingClientRect();
    if (rect.height <= 0) continue;
    const offset = rect.top - rootRect.top;
    if (rect.bottom - rootRect.top <= 0 || offset >= rootRect.height) continue;
    const child = offset < 0 ? visibleActivityChild(row, rootRect, key) : null;
    return child ?? { key, offset };
  }
  return null;
}

export function measureReadingAnchorCorrection(
  scrollRoot: HTMLElement,
  snapshot: ReadingAnchorSnapshot,
): number | null {
  const row = findMessageRow(scrollRoot, snapshot.key);
  const anchor = snapshot.childId
    ? Array.from(row?.querySelectorAll<HTMLElement>("[data-activity-entry]") ?? []).find(
        (child) => child.dataset.activityEntry === snapshot.childId,
      )
    : row;
  if (!anchor) return null;
  const rootRect = scrollRoot.getBoundingClientRect();
  const nextOffset = anchor.getBoundingClientRect().top - rootRect.top;
  const delta = nextOffset - snapshot.offset;
  if (!Number.isFinite(delta) || Math.abs(delta) < 0.01) return null;
  const maxScrollTop = Math.max(0, scrollRoot.scrollHeight - scrollRoot.clientHeight);
  const nextScrollTop = Math.min(maxScrollTop, Math.max(0, scrollRoot.scrollTop + delta));
  if (Math.abs(nextScrollTop - scrollRoot.scrollTop) < 0.01) return null;
  return nextScrollTop;
}

type SilentTranscriptScroll = { target: number; token: number; expiresAt: number };

function isSilentTranscriptScroll(
  silent: React.MutableRefObject<SilentTranscriptScroll | null>,
  scrollTop: number,
): boolean {
  const marker = silent.current;
  if (!marker) return false;
  if (Date.now() > marker.expiresAt) {
    silent.current = null;
    return false;
  }
  return Math.abs(scrollTop - marker.target) <= 1;
}

function capturePrependScrollState(scrollRoot: HTMLElement, anchorKey: string | null) {
  const anchor = findMessageRow(scrollRoot, anchorKey);
  return {
    scrollHeight: scrollRoot.scrollHeight,
    scrollTop: scrollRoot.scrollTop,
    anchorKey,
    anchorTop: anchor?.getBoundingClientRect().top ?? null,
  };
}

/**
 * Observes a sentinel element at the top of the list to trigger lazy loading.
 * Re-arms only while the committed sentinel remains inside the preload
 * region, which crosses both collapsed activity and standalone messages. The
 * transcript does not join an in-flight request. The explicit button is
 * rendered only as the recovery path for errors and no-op pages.
 */
// eslint-disable-next-line max-lines-per-function -- request epoch, geometry, and recovery must stay synchronized here.
function useLazyLoadSentinel(params: {
  scrollRef: React.RefObject<HTMLDivElement | null>;
  items: RenderItem[];
  sessionId: string | null;
  hasMore: boolean;
  blocked: boolean;
  isLoadingMore: boolean;
  loadMore: () => Promise<number>;
}) {
  const { scrollRef, items, sessionId, hasMore, blocked, isLoadingMore, loadMore } = params;
  const { isMobile } = useResponsiveBreakpoint();
  const itemsRef = useRef(items);
  itemsRef.current = items;
  const hasMoreRef = useRef(hasMore);
  hasMoreRef.current = hasMore;
  const sentinelNodeRef = useRef<HTMLDivElement | null>(null);
  const requestGenerationRef = useRef(0);
  const requestRef = useRef<PaginationRequest | null>(null);
  const sessionEpochRef = useSessionEpoch(sessionId);
  const { showRecovery, reportRecovery } = usePaginationRecovery(sessionId, hasMore);
  const showRecoveryRef = useRef(showRecovery);
  showRecoveryRef.current = showRecovery;

  const reportSettle = useCallback(
    (result: LazyLoadSentinelSettleResult) => {
      const request = requestRef.current;
      const staleSession = request !== null && request.sessionEpoch !== sessionEpochRef.current;
      if (!staleSession) reportRecovery(result);
      reportPaginationSettleDebug({
        result,
        sessionId,
        request,
        items: itemsRef.current,
        scrollRoot: scrollRef.current,
        sentinel: sentinelNodeRef.current,
        hasMore: hasMoreRef.current,
      });
    },
    [reportRecovery, scrollRef, sessionId],
  );

  const loadPage = useCallback(async () => {
    const request: PaginationRequest = {
      boundaryBefore: getOldestVisibleBoundaryKey(itemsRef.current),
      sessionEpoch: sessionEpochRef.current,
    };
    requestRef.current = request;
    if (isDebug()) {
      const scroller = scrollRef.current;
      request.debug = {
        generation: ++requestGenerationRef.current,
        scrollTopBefore: scroller?.scrollTop ?? null,
        scrollHeightBefore: scroller?.scrollHeight ?? null,
      };
      paginationDebug("older page started", {
        sessionId,
        trigger: "top-intersection",
        generation: request.debug.generation,
        boundaryBefore: request.boundaryBefore,
        scrollTopBefore: request.debug.scrollTopBefore,
        scrollHeightBefore: request.debug.scrollHeightBefore,
      });
    }
    return loadMore();
  }, [loadMore, scrollRef, sessionId]);

  const isRequestCurrent = useCallback(() => {
    const request = requestRef.current;
    return request === null || request.sessionEpoch === sessionEpochRef.current;
  }, []);

  const shouldContinueWhileIntersecting = useCallback(() => {
    const scrollRoot = scrollRef.current;
    const sentinel = sentinelNodeRef.current;
    const request = requestRef.current;
    const visibleBoundaryChanged =
      request !== null && getOldestVisibleBoundaryKey(itemsRef.current) !== request.boundaryBefore;
    return Boolean(
      hasMoreRef.current &&
      scrollRoot &&
      sentinel &&
      !visibleBoundaryChanged &&
      isElementInPreloadRegion(scrollRoot, sentinel, TRANSCRIPT_SENTINEL_ROOT_MARGIN),
    );
  }, [scrollRef]);
  // A short transcript can intersect preload while still at the newest reply.
  const navigationEpoch = useRef<number | null>(null);
  const waitingForNavigation = useCallback(() => {
    if (navigationEpoch.current === sessionEpochRef.current) return false;
    const scrollRoot = scrollRef.current;
    if (
      isMobile &&
      scrollRoot &&
      scrollRoot.scrollHeight - scrollRoot.clientHeight - scrollRoot.scrollTop <= 1
    ) {
      return true;
    }
    return (
      itemsRef.current.length > 0 && itemsRef.current.every((item) => item.type === "turn_group")
    );
  }, [isMobile, scrollRef, sessionEpochRef]);
  const isCurrentGeometryEligible = useCallback(() => {
    const scrollRoot = scrollRef.current;
    const sentinel = sentinelNodeRef.current;
    if (waitingForNavigation()) return false;
    return Boolean(
      hasMoreRef.current &&
      scrollRoot &&
      sentinel &&
      isElementInPreloadRegion(scrollRoot, sentinel, TRANSCRIPT_SENTINEL_ROOT_MARGIN),
    );
  }, [scrollRef, waitingForNavigation]);

  const sharedSentinel = useSharedLazyLoadSentinel(
    scrollRef,
    hasMore,
    blocked,
    isLoadingMore,
    loadPage,
    {
      rootMargin: TRANSCRIPT_SENTINEL_ROOT_MARGIN,
      rearmWhileIntersecting: true,
      shouldContinueWhileIntersecting,
      // Continuation and lifecycle/input eligibility both require the
      // sentinel to remain inside the transcript's current preload region.
      // The continuation predicate additionally stops after a visible row is
      // added; fresh upward input must still be allowed to start the next
      // request from the new boundary.
      isCurrentGeometryEligible,
      onLoadSettled: reportSettle,
      isRequestCurrent,
    },
  );
  const sentinelRef = useCallback(
    (node: HTMLDivElement | null) => {
      sentinelNodeRef.current = node;
      sharedSentinel.sentinelRef(node);
    },
    [sharedSentinel.sentinelRef],
  );
  const recheck = useCallback(() => {
    if (!showRecoveryRef.current) sharedSentinel.recheck();
  }, [sharedSentinel.recheck]);
  const onHardTopInput = useCallback(() => {
    navigationEpoch.current = sessionEpochRef.current;
    recheck();
  }, [recheck, sessionEpochRef]);
  const onUserGesture = useCallback(() => {
    if (showRecoveryRef.current) return;
    if (
      waitingForNavigation() ||
      (isMobile && navigationEpoch.current !== sessionEpochRef.current)
    ) {
      onHardTopInput();
    } else sharedSentinel.onUserGesture();
  }, [
    isMobile,
    sessionEpochRef,
    sharedSentinel.onUserGesture,
    waitingForNavigation,
    onHardTopInput,
  ]);

  return {
    sentinelRef,
    onHardTopInput,
    onUserGesture,
    retry: sharedSentinel.retry,
    recheck,
    showRecovery,
  };
}

/**
 * Treats an actual upward movement as fresh pagination intent. This is
 * modality-independent (wheel, keyboard, scrollbar, or touch) and only calls
 * the shared sentinel's guarded retry path; normal armed scrolling remains
 * owned by IntersectionObserver.
 */
function useRetryPaginationOnUpwardScroll(
  scrollRef: React.RefObject<HTMLDivElement | null>,
  onUserGesture: () => void,
  recheck: () => void,
  isProgrammaticScrollLocked: () => boolean,
  isInternalScroll?: (scrollTop: number) => boolean,
) {
  useEffect(() => {
    const scroller = scrollRef.current;
    if (!scroller) return;
    let previousScrollTop = scroller.scrollTop;
    let touchStartY: number | null = null;
    let touchHandled = false;
    const canRecheckHardTop = () => scroller.scrollTop <= 0 && !isProgrammaticScrollLocked();
    const onScroll = () => {
      const nextScrollTop = scroller.scrollTop;
      const movedUp = nextScrollTop < previousScrollTop;
      previousScrollTop = nextScrollTop;
      if (movedUp && !isInternalScroll?.(nextScrollTop) && !isProgrammaticScrollLocked())
        onUserGesture();
    };
    const onWheel = (event: WheelEvent) => {
      if (
        event.deltaY < 0 &&
        !isNestedVerticalScrollInput(event.target, scroller, "up") &&
        canRecheckHardTop()
      )
        recheck();
    };
    const onKeyDown = (event: KeyboardEvent) => {
      const movesUp = event.key === "ArrowUp" || event.key === "PageUp" || event.key === "Home";
      if (
        movesUp &&
        !isNestedVerticalScrollInput(event.target, scroller, "up") &&
        canRecheckHardTop()
      )
        recheck();
    };
    const onTouchStart = (event: TouchEvent) => {
      touchStartY = event.touches[0]?.clientY ?? null;
      touchHandled = false;
    };
    const onTouchMove = (event: TouchEvent) => {
      const nextY = event.touches[0]?.clientY;
      if (
        !touchHandled &&
        touchStartY !== null &&
        nextY !== undefined &&
        nextY > touchStartY &&
        !isNestedVerticalScrollInput(event.target, scroller, "up") &&
        canRecheckHardTop()
      ) {
        touchHandled = true;
        recheck();
      }
    };
    scroller.addEventListener("scroll", onScroll, { passive: true });
    scroller.addEventListener("wheel", onWheel, { passive: true });
    scroller.addEventListener("keydown", onKeyDown);
    scroller.addEventListener("touchstart", onTouchStart, { passive: true });
    scroller.addEventListener("touchmove", onTouchMove, { passive: true });
    return () => {
      scroller.removeEventListener("scroll", onScroll);
      scroller.removeEventListener("wheel", onWheel);
      scroller.removeEventListener("keydown", onKeyDown);
      scroller.removeEventListener("touchstart", onTouchStart);
      scroller.removeEventListener("touchmove", onTouchMove);
    };
  }, [isInternalScroll, isProgrammaticScrollLocked, onUserGesture, recheck, scrollRef]);
}

/** Recheck current geometry after activation without treating the first mount as input. */
function useRecheckPaginationOnVisible(isVisible: boolean, recheck: () => void) {
  const { isVisibleRef, activationPendingRef } = useActivationPending(isVisible);
  useEffect(() => {
    if (!isVisible || !activationPendingRef.current) return;
    return scheduleAfterPanelRestore(() => {
      if (!isVisibleRef.current) return;
      activationPendingRef.current = false;
      recheck();
    });
  }, [isVisible, recheck]);
}

/** Duration a programmatic scroll's guard stays held if the browser never
 * reports `scrollend` (Safari lacks it as of writing; some scroll targets
 * fire it inconsistently). Comfortably longer than a `scrollIntoView`
 * smooth-scroll's typical animation so the guard doesn't outlive it in the
 * common case, but still bounded so a missed event can't wedge auto-scroll
 * off indefinitely. */
const PROGRAMMATIC_SCROLL_GUARD_MS = 1000;

type PendingUpwardScroll = { sessionId: string | null; scrollTop: number };

function isPendingUpwardScrollAtEdge(
  pending: PendingUpwardScroll | null,
  sessionId: string | null,
  scrollTop: number,
  gap: number,
): boolean {
  return Boolean(
    pending && pending.sessionId === sessionId && scrollTop >= pending.scrollTop && gap < 3,
  );
}

function useUpwardScrollIntent(
  { scrollRef, sessionId, onUserScrollIntent }: AutoScrollParams,
  panelRestore: React.RefObject<PanelRestore | null>,
) {
  const pendingUpwardScrollRef = useRef<PendingUpwardScroll | null>(null);
  const markUpwardScrollIntent = () => {
    panelRestore.current?.cancel();
    const element = scrollRef.current;
    pendingUpwardScrollRef.current = element ? { sessionId, scrollTop: element.scrollTop } : null;
    onUserScrollIntent?.();
  };
  useEffect(() => {
    const element = scrollRef.current;
    if (!element) return;
    let touchY: number | undefined;
    const onTouchStart = (event: TouchEvent) => {
      touchY = event.touches[0]?.clientY;
    };
    const onTouchMove = (event: TouchEvent) => {
      const y = event.touches[0]?.clientY;
      if (
        touchY !== undefined &&
        y !== undefined &&
        y !== touchY &&
        !isNestedVerticalScrollInput(event.target, element, y < touchY ? "down" : "up")
      ) {
        panelRestore.current?.cancel();
        if (y < touchY) pendingUpwardScrollRef.current = null;
      }
      touchY = y;
    };
    element.addEventListener("touchstart", onTouchStart, { passive: true });
    element.addEventListener("touchmove", onTouchMove, { passive: true });
    return () => {
      element.removeEventListener("touchstart", onTouchStart);
      element.removeEventListener("touchmove", onTouchMove);
    };
  }, [scrollRef, sessionId, panelRestore]);
  return { pendingUpwardScrollRef, markUpwardScrollIntent };
}

/**
 * Retains bounded pre-reflow evidence while tracking the latest measured
 * geometry. Native restoration can move the viewport after one or more resizes
 * in either direction, so reconciliation needs the immediately prior state,
 * the pre-reflow baseline, and recent peaks.
 */
function trackContentReflowEvidence(
  element: HTMLElement,
  lastScrollGeometryRef: React.MutableRefObject<TranscriptScrollGeometry | null>,
  pendingReflowBaselineRef: React.MutableRefObject<TranscriptScrollGeometry | null>,
  peakReflowGeometryRef: React.MutableRefObject<TranscriptScrollGeometry | null>,
  recentReflowGeometriesRef: React.MutableRefObject<TranscriptScrollGeometry[]>,
): void {
  const next = readTranscriptScrollGeometry(element);
  const previous = lastScrollGeometryRef.current;
  if (previous && next.scrollHeight !== previous.scrollHeight) {
    pendingReflowBaselineRef.current ??= previous;
    const peak = peakReflowGeometryRef.current;
    if (!peak || previous.scrollHeight > peak.scrollHeight) {
      peakReflowGeometryRef.current = previous;
    }
    const currentPeak = peakReflowGeometryRef.current;
    if (!currentPeak || next.scrollHeight > currentPeak.scrollHeight) {
      peakReflowGeometryRef.current = next;
    }
    const recent = recentReflowGeometriesRef.current;
    const lastCandidate = recent[recent.length - 1];
    if (!lastCandidate || lastCandidate.scrollHeight !== previous.scrollHeight) {
      recent.push(previous);
      if (recent.length > PENDING_REFLOW_GEOMETRY_LIMIT) recent.shift();
    }
  }
  lastScrollGeometryRef.current = next;
}

/**
 * Auto-scrolls to bottom when new messages arrive (if user is near bottom)
 * or when the agent starts working (isWorking transitions to true) — unless
 * auto-scroll is disabled for this session, in which case both are
 * suppressed and the current position is continuously persisted so it
 * survives a dockview panel remount. Re-enabling catches the view up to the
 * bottom if the transcript progressed past it while disabled (see
 * `useCatchUpOnReEnable`).
 *
 * `isProgrammaticScrollLocked` suppresses both triggers while a user-initiated
 * scroll-to-start/scroll-to-last-prompt animation (see
 * `useProgrammaticScrollGuard`) is still in flight — otherwise a message
 * streaming in mid-animation can silently snap the transcript back to the
 * bottom, cancelling the user's action.
 */
function useFollowIntent({
  scrollRef,
  isVisibleRef,
  isAnimating,
  userReading,
  pendingUpwardScrollRef,
  sessionIdRef,
  isNearBottomRef,
  wheelBottomRef,
  cancelMotion,
}: {
  scrollRef: React.RefObject<HTMLDivElement | null>;
  isVisibleRef: React.RefObject<boolean>;
  isAnimating: () => boolean;
  userReading: React.RefObject<boolean>;
  pendingUpwardScrollRef: React.RefObject<PendingUpwardScroll | null>;
  sessionIdRef: React.RefObject<string | null>;
  isNearBottomRef: React.RefObject<boolean>;
  wheelBottomRef: React.RefObject<number | null>;
  cancelMotion: () => void;
}) {
  const lastScrollGeometryRef = useRef<TranscriptScrollGeometry | null>(null);
  const pendingReflowBaselineRef = useRef<TranscriptScrollGeometry | null>(null);
  const peakReflowGeometryRef = useRef<TranscriptScrollGeometry | null>(null);
  const recentReflowGeometriesRef = useRef<TranscriptScrollGeometry[]>([]);
  useLayoutEffect(() => {
    const element = scrollRef.current;
    if (!element) return;
    const recordGeometry = () =>
      trackContentReflowEvidence(
        element,
        lastScrollGeometryRef,
        pendingReflowBaselineRef,
        peakReflowGeometryRef,
        recentReflowGeometriesRef,
      );
    recordGeometry();
    const observer = new ResizeObserver(recordGeometry);
    const content = element.querySelector("[data-chat-content]");
    if (content) observer.observe(content);
    return () => observer.disconnect();
  }, [scrollRef]);
  const resyncIsNearBottom = useCallback(
    (preserveFollow = false) => {
      const el = scrollRef.current;
      if (!el || !isVisibleRef.current || isAnimating()) return;
      const currentGeometry = readTranscriptScrollGeometry(el);
      const previousGeometry = lastScrollGeometryRef.current;
      const pendingBaseline = pendingReflowBaselineRef.current;
      const peakReflow = peakReflowGeometryRef.current;
      const recentReflowGeometries = recentReflowGeometriesRef.current;
      lastScrollGeometryRef.current = currentGeometry;
      pendingReflowBaselineRef.current = null;
      peakReflowGeometryRef.current = null;
      recentReflowGeometriesRef.current = [];
      // Content reflow cannot revoke bottom-follow without reader input.
      // Explicit navigation releases still reconcile against the actual geometry.
      if (
        shouldPreserveFollowOnReconciliation({
          enabled: preserveFollow,
          isNearBottom: isNearBottomRef.current,
          userReading: userReading.current,
          candidates: [previousGeometry, pendingBaseline, peakReflow, ...recentReflowGeometries],
          current: currentGeometry,
        })
      ) {
        return;
      }
      const scrollTop = el.scrollTop;
      const gap = el.scrollHeight - scrollTop - el.clientHeight;
      const pending = pendingUpwardScrollRef.current;
      // Keep fresh upward intent while a queued scroll still reports the old edge.
      if (
        userReading.current &&
        !isNearBottomRef.current &&
        isPendingUpwardScrollAtEdge(pending, sessionIdRef.current, scrollTop, gap)
      ) {
        isNearBottomRef.current = false;
        return;
      }
      pendingUpwardScrollRef.current = null;
      isNearBottomRef.current = gap < (userReading.current ? 3 : 100);
      if (isNearBottomRef.current) userReading.current = false;
    },
    [
      scrollRef,
      isVisibleRef,
      isAnimating,
      userReading,
      isNearBottomRef,
      pendingUpwardScrollRef,
      sessionIdRef,
    ],
  );
  const markNotNearBottom = useCallback(() => {
    wheelBottomRef.current = null;
    cancelMotion();
    isNearBottomRef.current = false;
  }, [cancelMotion, wheelBottomRef]);
  return { resyncIsNearBottom, markNotNearBottom };
}

type AutoScrollParams = {
  scrollRef: React.RefObject<HTMLDivElement | null>;
  messages: Message[];
  isWorking: boolean;
  sessionId: string | null;
  enabled: boolean;
  motionEnabled?: boolean;
  motionBlocked?: boolean;
  hasUnreadDivider: boolean;
  isProgrammaticScrollLocked: () => boolean;
  isVisible?: boolean;
  initialPlacementPending?: boolean;
  preserveLatestResponseOnResize?: boolean;
  onUserScrollIntent?: () => void;
  isInternalScroll?: (scrollTop: number) => boolean;
};

function useTranscriptFollowMotion(params: {
  scrollRef: React.RefObject<HTMLDivElement | null>;
  motionEnabled: boolean;
  enabled: boolean;
  isVisible: boolean;
  sessionId: string | null;
  isNearBottomRef: React.MutableRefObject<boolean>;
  pendingUpwardScrollRef: React.MutableRefObject<PendingUpwardScroll | null>;
  wheelBottomRef: React.MutableRefObject<number | null>;
  motionBlocked: boolean;
  initialPlacementPending: boolean;
  isProgrammaticScrollLockedRef: React.MutableRefObject<() => boolean>;
  markUpwardScrollIntent: () => void;
  preserveLatestResponseOnResize: boolean;
}) {
  const {
    scrollRef,
    motionEnabled,
    enabled,
    isVisible,
    sessionId,
    isNearBottomRef,
    pendingUpwardScrollRef,
    wheelBottomRef,
    motionBlocked,
    initialPlacementPending,
    isProgrammaticScrollLockedRef,
    markUpwardScrollIntent,
    preserveLatestResponseOnResize,
  } = params;
  const isVisibleRef = useRef(isVisible);
  const sessionIdRef = useRef(sessionId);
  isVisibleRef.current = isVisible;
  sessionIdRef.current = sessionId;
  const {
    followBottom,
    requestResizeFollow,
    pauseForInspection: pauseMotion,
    cancel: cancelMotion,
    isAnimating,
    userReading,
  } = useChatScrollMotion({
    scrollRef,
    motionEnabled,
    enabled,
    isVisible,
    sessionId,
    isNearBottomRef,
    preserveLatestResponseOnResize,
    instant: scrollNativeToBottom,
    onUserScrollIntent: markUpwardScrollIntent,
    isBlocked: () =>
      motionBlocked ||
      initialPlacementPending ||
      isProgrammaticScrollLockedRef.current() ||
      useDockviewStore.getState().pendingChatScrollTop !== null ||
      useDockviewStore.getState().isRestoringLayout,
  });
  const { resyncIsNearBottom, markNotNearBottom } = useFollowIntent({
    scrollRef,
    isVisibleRef,
    isAnimating,
    userReading,
    pendingUpwardScrollRef,
    sessionIdRef,
    isNearBottomRef,
    wheelBottomRef,
    cancelMotion,
  });
  const pauseForInspection = useCallback(() => {
    pauseMotion();
    wheelBottomRef.current = null;
    pendingUpwardScrollRef.current = null;
  }, [pauseMotion, wheelBottomRef, pendingUpwardScrollRef]);
  const isReadingPaused = useCallback(
    () => userReading.current && !isNearBottomRef.current,
    [isNearBottomRef, userReading],
  );
  return {
    followBottom,
    requestResizeFollow,
    userReading,
    resyncIsNearBottom,
    markNotNearBottom,
    pauseForInspection,
    isReadingPaused,
  };
}

function useAutoScrollFollowMotion(
  params: AutoScrollParams,
  refs: {
    isNearBottomRef: React.MutableRefObject<boolean>;
    pendingUpwardScrollRef: React.MutableRefObject<PendingUpwardScroll | null>;
    wheelBottomRef: React.MutableRefObject<number | null>;
    isProgrammaticScrollLockedRef: React.MutableRefObject<() => boolean>;
    markUpwardScrollIntent: () => void;
  },
) {
  return useTranscriptFollowMotion({
    ...params,
    ...refs,
    motionEnabled: params.motionEnabled ?? false,
    isVisible: params.isVisible ?? true,
    motionBlocked: params.motionBlocked ?? false,
    initialPlacementPending: params.initialPlacementPending ?? false,
    preserveLatestResponseOnResize: params.preserveLatestResponseOnResize ?? false,
  });
}

export function useAutoScroll(params: AutoScrollParams) {
  const {
    scrollRef,
    messages,
    isWorking,
    sessionId,
    enabled,
    isProgrammaticScrollLocked,
    isVisible = true,
    initialPlacementPending = false,
  } = params;
  const storeApi = useAppStoreApi();
  const isNearBottomRef = useRef(true);
  const panelRestore = useRef<PanelRestore | null>(null);
  const { pendingUpwardScrollRef, markUpwardScrollIntent } = useUpwardScrollIntent(
    params,
    panelRestore,
  );
  const wheelBottomRef = useRef<number | null>(null);
  const prevIsWorkingRef = useRef(isWorking);
  const isVisibleRef = useRef(isVisible);
  const isProgrammaticScrollLockedRef = useRef(isProgrammaticScrollLocked);
  isVisibleRef.current = isVisible;
  isProgrammaticScrollLockedRef.current = isProgrammaticScrollLocked;

  const {
    followBottom,
    requestResizeFollow,
    resyncIsNearBottom,
    markNotNearBottom,
    pauseForInspection,
    isReadingPaused,
  } = useAutoScrollFollowMotion(params, {
    isNearBottomRef,
    pendingUpwardScrollRef,
    wheelBottomRef,
    isProgrammaticScrollLockedRef,
    markUpwardScrollIntent,
  });
  useTranscriptViewportResize({
    ...params,
    isVisible,
    initialPlacementPending,
    requestFollow: requestResizeFollow,
  });

  const {
    syncOwnedScrollTop,
    rememberSessionScrollTop,
    lastScrollTopBySessionRef,
    frozenScrollTopRef,
  } = usePersistedTranscriptScroll({
    panelRestore,
    ...params,
    storeApi,
    resyncIsNearBottom,
    followBottom,
    wheelBottomRef,
    pendingUpwardScrollRef,
    isVisible,
    isVisibleRef,
    initialPlacementPending,
  });

  useAutoScrollOnContent({
    followBottom,
    scrollRef,
    messages,
    isWorking,
    sessionId,
    enabled,
    isNearBottomRef,
    isVisibleRef,
    isProgrammaticScrollLocked,
    prevIsWorkingRef,
    initialPlacementPending,
  });

  useCatchUpOnReEnable(scrollRef, messages, enabled, isNearBottomRef, followBottom);
  const waitingForPanel = useCatchUpOnVisible({
    scrollRef,
    isVisible,
    enabled,
    sessionId,
    isNearBottomRef,
    isProgrammaticScrollLockedRef,
    initialPlacementPending,
    rememberSessionScrollTop,
    lastScrollTopBySessionRef,
    frozenScrollTopRef,
    panelRestore,
  });
  return {
    waitingForPanel,
    panelRestore,
    isNearBottomRef,
    resyncIsNearBottom,
    markNotNearBottom,
    pauseForInspection,
    syncOwnedScrollTop,
    isReadingPaused,
  };
}

// eslint-disable-next-line max-lines-per-function -- persisted placement coordinates user intent, session resets, and layout recovery.
function usePersistedTranscriptScroll({
  panelRestore,
  scrollRef,
  sessionId,
  storeApi,
  resyncIsNearBottom,
  followBottom,
  wheelBottomRef,
  pendingUpwardScrollRef,
  enabled,
  isWorking,
  isVisible,
  isVisibleRef,
  messages,
  initialPlacementPending,
  isInternalScroll,
}: {
  scrollRef: React.RefObject<HTMLDivElement | null>;
  sessionId: string | null;
  panelRestore: React.RefObject<PanelRestore | null>;
  storeApi: ReturnType<typeof useAppStoreApi>;
  resyncIsNearBottom: (preserveFollow?: boolean) => void;
  followBottom: () => void;
  wheelBottomRef: React.RefObject<number | null>;
  pendingUpwardScrollRef: React.RefObject<PendingUpwardScroll | null>;
  enabled: boolean;
  isWorking: boolean;
  isVisible: boolean;
  isVisibleRef: React.RefObject<boolean>;
  messages: Message[];
  initialPlacementPending: boolean;
  isInternalScroll?: (scrollTop: number) => boolean;
}) {
  const frozenScrollTopRef = useRef<{ sessionId: string | null; scrollTop: number } | null>(null);
  const lastScrollTopBySessionRef = useRef(new Map<string, number>());
  const userScrollIntentUntilRef = useRef(0);
  useLayoutEffect(() => {
    userScrollIntentUntilRef.current = 0;
  }, [sessionId, isVisible]);
  const latestSessionIdRef = useRef(sessionId);
  latestSessionIdRef.current = sessionId;
  const rememberSessionScrollTop = useCallback((targetSessionId: string, scrollTop: number) => {
    lastScrollTopBySessionRef.current.set(targetSessionId, scrollTop);
    while (lastScrollTopBySessionRef.current.size > 2) {
      const oldestSessionId = lastScrollTopBySessionRef.current.keys().next().value;
      if (oldestSessionId === undefined) break;
      lastScrollTopBySessionRef.current.delete(oldestSessionId);
    }
  }, []);
  const syncOwnedScrollTop = useCallback(
    (scrollTop: number) => {
      if (!enabled) frozenScrollTopRef.current = { sessionId, scrollTop };
      if (sessionId) {
        storeApi.getState().setTranscriptScrollTop(sessionId, scrollTop);
        rememberSessionScrollTop(sessionId, scrollTop);
      }
    },
    [enabled, rememberSessionScrollTop, sessionId, storeApi],
  );
  useEffect(() => {
    const el = scrollRef.current;
    if (!el) return;
    wheelBottomRef.current = null;
    const isCurrentSession = () => isVisibleRef.current && latestSessionIdRef.current === sessionId;
    const markUserScrollIntent = (event?: Event) => {
      if (event instanceof WheelEvent && isNestedWheelEvent(event, el)) return;
      if (interruptsPanelRestore(event, el)) {
        panelRestore.current?.cancel();
      }
      userScrollIntentUntilRef.current = Date.now() + USER_SCROLL_INTENT_WINDOW_MS;
      wheelBottomRef.current = null;
      if (
        enabled &&
        isCurrentSession() &&
        event instanceof WheelEvent &&
        !event.ctrlKey &&
        event.deltaMode === 0 &&
        event.deltaY > 0
      ) {
        const bottom = el.scrollHeight - el.clientHeight;
        if (event.deltaY >= bottom - el.scrollTop) wheelBottomRef.current = bottom;
      }
    };
    const clearUserScrollIntent = () => {
      userScrollIntentUntilRef.current = 0;
      wheelBottomRef.current = null;
    };
    const markScrollKeyIntent = (event: KeyboardEvent) =>
      handleTranscriptScrollKey(event, el, markUserScrollIntent, () => {
        pendingUpwardScrollRef.current = null;
      });
    /** Persists the container's current scrollTop for the session (used when
     * auto-scroll is disabled). */
    const captureScrollTop = () => {
      if (!sessionId) return;
      const frozen = frozenScrollTopRef.current;
      const frozenScrollTop = frozen?.sessionId === sessionId ? frozen.scrollTop : undefined;
      const isCurrentVisibleSession =
        latestSessionIdRef.current === sessionId && isVisibleRef.current;
      const scrollTop =
        frozenScrollTop ??
        (isCurrentVisibleSession ? el.scrollTop : lastScrollTopBySessionRef.current.get(sessionId));
      if (scrollTop === undefined) return;
      storeApi.getState().setTranscriptScrollTop(sessionId, scrollTop);
      rememberSessionScrollTop(sessionId, scrollTop);
    };
    // Coalesce persisted writes to at most one per animation frame — native
    // scroll events can fire far more often than that, and each write is a
    // synchronous sessionStorage.setItem plus a store update.
    const coalescer = createFrameCoalescer(captureScrollTop);
    /** Scroll listener: resyncs the near-bottom flag and schedules a
     * coalesced persistence of the scroll position. */
    const onScroll = () => {
      if (!isCurrentSession()) return;
      if (panelRestore.current || !el.clientHeight) return;
      const hasUserScrollIntent = userScrollIntentUntilRef.current >= Date.now();
      const internalScroll = isInternalScroll?.(el.scrollTop) ?? false;
      if (!internalScroll) {
        const wheelBottom = wheelBottomRef.current;
        // Resume only a recent wheel that reached its observed edge.
        if (hasUserScrollIntent && wheelBottom !== null && wheelBottom - el.scrollTop < 3) {
          wheelBottomRef.current = null;
          followBottom();
        } else {
          resyncIsNearBottom(enabled);
        }
        // A layout change can clamp a disabled transcript's scrollTop and emit a
        // native scroll event. Only adopt an offset when a recent user gesture
        // explains the movement; otherwise the layout effect must restore the
        // frozen offset on the next render.
        if (!enabled && hasUserScrollIntent) {
          frozenScrollTopRef.current = { sessionId, scrollTop: el.scrollTop };
        }
      }
      if (sessionId && (enabled || hasUserScrollIntent)) {
        rememberSessionScrollTop(sessionId, el.scrollTop);
      }
      coalescer.schedule();
    };
    el.addEventListener("wheel", markUserScrollIntent, { passive: true });
    el.addEventListener("touchstart", markUserScrollIntent, { passive: true });
    el.addEventListener("touchmove", markUserScrollIntent, { passive: true });
    el.addEventListener("pointerdown", markUserScrollIntent, { passive: true });
    el.addEventListener("pointerup", clearUserScrollIntent, { passive: true });
    el.addEventListener("pointercancel", clearUserScrollIntent, { passive: true });
    el.addEventListener("touchend", clearUserScrollIntent, { passive: true });
    el.addEventListener("touchcancel", clearUserScrollIntent, { passive: true });
    el.addEventListener("keydown", markScrollKeyIntent);
    el.addEventListener("scrollend", clearUserScrollIntent);
    el.addEventListener("scroll", onScroll, { passive: true });
    return () => {
      wheelBottomRef.current = null;
      el.removeEventListener("wheel", markUserScrollIntent);
      el.removeEventListener("touchstart", markUserScrollIntent);
      el.removeEventListener("touchmove", markUserScrollIntent);
      el.removeEventListener("pointerdown", markUserScrollIntent);
      el.removeEventListener("pointerup", clearUserScrollIntent);
      el.removeEventListener("pointercancel", clearUserScrollIntent);
      el.removeEventListener("touchend", clearUserScrollIntent);
      el.removeEventListener("touchcancel", clearUserScrollIntent);
      el.removeEventListener("keydown", markScrollKeyIntent);
      el.removeEventListener("scrollend", clearUserScrollIntent);
      el.removeEventListener("scroll", onScroll);
      // Final capture on unmount so a disabled session's exact position
      // survives a dockview panel teardown/remount (e.g. navigating away
      // and back), even if no scroll event fired right before it, and even
      // if a coalesced write above was still pending.
      if (!initialPlacementPending || latestSessionIdRef.current !== sessionId) coalescer.flush();
      else coalescer.cancel();
    };
  }, [
    scrollRef,
    sessionId,
    storeApi,
    panelRestore,
    resyncIsNearBottom,
    followBottom,
    wheelBottomRef,
    pendingUpwardScrollRef,
    isVisible,
    enabled,
    rememberSessionScrollTop,
    frozenScrollTopRef,
    userScrollIntentUntilRef,
    initialPlacementPending,
    isInternalScroll,
  ]);

  // Own the disabled offset across every transcript layout update. Sending a
  // prompt can briefly shrink the scroll range before the new message row is
  // committed, which makes the browser clamp scrollTop even with
  // overflow-anchor disabled. Keep the pre-update offset and reapply it after
  // each message/working-state render so that transient clamp cannot move
  // the reader. Real user scroll events update the owned offset above.
  useLayoutEffect(() => {
    if (initialPlacementPending) return;
    const el = scrollRef.current;
    if (!el || !isVisibleRef.current) return;
    const frozen = frozenScrollTopRef.current;
    const frozenScrollTop = frozen?.sessionId === sessionId ? frozen.scrollTop : null;
    const wasEnabled = frozenScrollTop === null || enabled;
    if (enabled) {
      if (frozen?.sessionId === sessionId) frozenScrollTopRef.current = null;
      return;
    }
    if (wasEnabled || frozenScrollTop === null) {
      frozenScrollTopRef.current = { sessionId, scrollTop: el.scrollTop };
      if (sessionId) rememberSessionScrollTop(sessionId, el.scrollTop);
      return;
    }
    el.scrollTop = frozenScrollTop;
  }, [
    enabled,
    initialPlacementPending,
    isVisible,
    isWorking,
    messages,
    rememberSessionScrollTop,
    scrollRef,
    sessionId,
  ]);

  return {
    syncOwnedScrollTop,
    rememberSessionScrollTop,
    lastScrollTopBySessionRef,
    frozenScrollTopRef,
  };
}

function useAutoScrollOnContent({
  followBottom,
  scrollRef,
  messages,
  isWorking,
  sessionId,
  enabled,
  isNearBottomRef,
  isVisibleRef,
  isProgrammaticScrollLocked,
  prevIsWorkingRef,
  initialPlacementPending,
}: {
  followBottom: () => void;
  scrollRef: React.RefObject<HTMLDivElement | null>;
  messages: Message[];
  isWorking: boolean;
  sessionId: string | null;
  enabled: boolean;
  isNearBottomRef: React.RefObject<boolean>;
  isVisibleRef: React.RefObject<boolean>;
  isProgrammaticScrollLocked: () => boolean;
  prevIsWorkingRef: React.MutableRefObject<boolean>;
  initialPlacementPending: boolean;
}) {
  const lastLoggedMessageCountRef = useRef(messages.length);
  const wasInitialPlacementPendingRef = useRef(initialPlacementPending);

  // When isWorking transitions to true, force scroll to bottom (unless
  // disabled, locked, or a layout rebuild scroll restore is pending).
  useEffect(() => {
    if (
      isWorking &&
      !prevIsWorkingRef.current &&
      isVisibleRef.current &&
      !initialPlacementPending &&
      shouldAutoScrollToBottom({
        isNearBottom: isNearBottomRef.current,
        isProgrammaticScrollLocked: isProgrammaticScrollLocked(),
        hasPendingLayoutRestore: useDockviewStore.getState().pendingChatScrollTop !== null,
      }) &&
      enabled
    ) {
      const el = scrollRef.current;
      if (el) {
        followBottom();
        isNearBottomRef.current = true;
        placementDebug("work-start bottom", { sessionId });
      }
    }
    prevIsWorkingRef.current = isWorking;
  }, [
    isWorking,
    sessionId,
    scrollRef,
    followBottom,
    enabled,
    isProgrammaticScrollLocked,
    initialPlacementPending,
  ]);

  // Auto-scroll on new messages if near bottom (unless disabled, locked, or a
  // layout rebuild scroll restore is pending).
  useLayoutEffect(() => {
    const el = scrollRef.current;
    if (!el || !isVisibleRef.current) return;
    if (initialPlacementPending) {
      wasInitialPlacementPendingRef.current = true;
      lastLoggedMessageCountRef.current = messages.length;
      return;
    }
    if (wasInitialPlacementPendingRef.current) {
      wasInitialPlacementPendingRef.current = false;
      lastLoggedMessageCountRef.current = messages.length;
      return;
    }
    if (
      shouldAutoScrollToBottom({
        isNearBottom: isNearBottomRef.current,
        isProgrammaticScrollLocked: isProgrammaticScrollLocked(),
        hasPendingLayoutRestore: useDockviewStore.getState().pendingChatScrollTop !== null,
      }) &&
      enabled
    ) {
      followBottom();
      if (messages.length !== lastLoggedMessageCountRef.current) {
        placementDebug("message-update bottom", {
          sessionId,
          messageCount: messages.length,
        });
      }
    }
    lastLoggedMessageCountRef.current = messages.length;
  }, [
    messages,
    sessionId,
    scrollRef,
    followBottom,
    enabled,
    isProgrammaticScrollLocked,
    initialPlacementPending,
  ]);
}

type PanelRestore = { cancel: () => void; place?: () => void };

function restoreWhenMeasurable(
  el: HTMLElement,
  panelRestore: React.RefObject<PanelRestore | null>,
  place: () => void,
  setWaiting: (value: boolean) => void,
) {
  let observer: ResizeObserver | undefined;
  let cancelFrames: (() => void) | undefined;
  const cancel = () => {
    observer?.disconnect();
    cancelFrames?.();
    panelRestore.current = null;
    setWaiting(false);
  };
  const restore = () => {
    if (panelRestore.current?.cancel !== cancel || !el.isConnected || !el.clientHeight) return;
    observer?.disconnect();
    panelRestore.current.place = place;
    place();
    if (!panelRestore.current) return;
    setWaiting(false);
    cancelFrames = scheduleAfterPanelRestore(() => {
      if (el.isConnected && el.clientHeight) place();
      cancel();
    });
  };
  panelRestore.current = { cancel };
  if (el.isConnected && el.clientHeight) restore();
  else {
    observer = new ResizeObserver(restore);
    observer.observe(el);
  }
  return cancel;
}

function useCatchUpOnVisible({
  scrollRef,
  isVisible,
  sessionId,
  enabled,
  initialPlacementPending,
  isNearBottomRef,
  isProgrammaticScrollLockedRef,
  panelRestore,
  rememberSessionScrollTop,
  lastScrollTopBySessionRef,
  frozenScrollTopRef,
}: {
  scrollRef: React.RefObject<HTMLDivElement | null>;
  isVisible: boolean;
  sessionId: string | null;
  enabled: boolean;
  initialPlacementPending: boolean;
  isNearBottomRef: React.RefObject<boolean>;
  isProgrammaticScrollLockedRef: React.RefObject<() => boolean>;
  panelRestore: React.RefObject<PanelRestore | null>;
} & Pick<
  ReturnType<typeof usePersistedTranscriptScroll>,
  "rememberSessionScrollTop" | "lastScrollTopBySessionRef" | "frozenScrollTopRef"
>) {
  const { activationPendingRef } = useActivationPending(isVisible);
  const [waiting, setWaiting] = useState(!isVisible);
  const previousSession = useRef(sessionId);
  // A new timeline visit can mount loading rows in a second commit before paint.
  useLayoutEffect(() => {
    panelRestore.current?.place?.();
  });
  useLayoutEffect(() => {
    const sameSession = previousSession.current === sessionId;
    previousSession.current = sessionId;
    if (!isVisible) {
      setWaiting(true);
      return;
    }
    if (!activationPendingRef.current) return;
    activationPendingRef.current = false;
    const el = scrollRef.current;
    const frozen = frozenScrollTopRef.current;
    const saved =
      !enabled && frozen?.sessionId === sessionId
        ? frozen.scrollTop
        : lastScrollTopBySessionRef.current.get(sessionId ?? "");
    const following = enabled && isNearBottomRef.current;
    if (
      !el ||
      !sameSession ||
      initialPlacementPending ||
      (!following && typeof saved !== "number")
    ) {
      setWaiting(false);
      return;
    }
    const place = () => {
      const state = useDockviewStore.getState();
      if (
        scrollRef.current !== el ||
        isProgrammaticScrollLockedRef.current() ||
        state.isRestoringLayout ||
        state.pendingChatScrollTop !== null ||
        state.scrollTarget?.sessionId === sessionId ||
        following !== (enabled && isNearBottomRef.current)
      ) {
        // A competing owner consumes this activation even if its lock ends before the retry.
        panelRestore.current?.cancel();
        return;
      }
      if (following) scrollNativeToBottom(el);
      else if (typeof saved === "number") el.scrollTop = saved;
      // Placement scroll events are suppressed. Keep the original target for retries.
      if (enabled && sessionId) rememberSessionScrollTop(sessionId, el.scrollTop);
      releasePortalScrollRestoration(el);
    };
    return restoreWhenMeasurable(el, panelRestore, place, setWaiting);
  }, [
    activationPendingRef,
    panelRestore,
    enabled,
    frozenScrollTopRef,
    initialPlacementPending,
    isNearBottomRef,
    isProgrammaticScrollLockedRef,
    isVisible,
    rememberSessionScrollTop,
    lastScrollTopBySessionRef,
    scrollRef,
    sessionId,
  ]);
  return waiting;
}

/**
 * Catches the view up to the bottom when the user re-enables auto-scroll,
 * but only if the transcript actually appended content while disabled —
 * never on a manual scroll or a prepend, which don't change baselineRef's
 * identity. A one-time mount-time init covers panels that remount already
 * disabled (no live transition to capture a baseline from).
 */
function useCatchUpOnReEnable(
  scrollRef: React.RefObject<HTMLDivElement | null>,
  messages: Message[],
  enabled: boolean,
  isNearBottomRef: React.RefObject<boolean>,
  followBottom: () => void,
) {
  const prevEnabledRef = useRef(enabled);
  const baselineRef = useRef<{
    count: number;
    lastId: string | null;
    lastUpdatedAt: string | undefined;
  } | null>(null);
  const hasInitializedBaselineRef = useRef(false);
  useEffect(() => {
    const wasEnabled = prevEnabledRef.current;
    prevEnabledRef.current = enabled;
    /** Snapshots the current transcript tail (count, last id, last updated
     * timestamp) as the disable-time baseline for detecting progression. */
    const captureBaseline = () => {
      const last = messages[messages.length - 1];
      baselineRef.current = {
        count: messages.length,
        lastId: last?.id ?? null,
        lastUpdatedAt: last?.updated_at,
      };
    };

    // First run: if the panel mounted already disabled (e.g. a session
    // opened, or remounted via a dockview rebuild, with a persisted
    // disabled preference), there was no in-process disable transition to
    // capture a baseline from — establish one now from whatever the
    // transcript looks like at mount, so a later re-enable can still detect
    // genuine progression instead of never catching up.
    if (!hasInitializedBaselineRef.current) {
      hasInitializedBaselineRef.current = true;
      if (!enabled) captureBaseline();
      return;
    }

    if (wasEnabled === enabled) return;
    if (!enabled) {
      // Transitioning to disabled: capture the baseline used to detect real
      // progression (a new row, or the trailing row streaming more content)
      // once re-enabled.
      captureBaseline();
      return;
    }
    // Transitioning to enabled.
    const el = scrollRef.current;
    const baseline = baselineRef.current;
    baselineRef.current = null;
    if (!el || !baseline) return;
    const lastNow = messages[messages.length - 1];
    const appendedSinceDisable = hasTranscriptAppendedSinceBaseline({
      baselineCount: baseline.count,
      currentCount: messages.length,
      baselineLastId: baseline.lastId,
      currentLastId: lastNow?.id ?? null,
      baselineLastUpdatedAt: baseline.lastUpdatedAt,
      currentLastUpdatedAt: lastNow?.updated_at,
    });
    const isAtBottom = !hasTranscriptProgressedPastView({
      scrollTop: el.scrollTop,
      scrollHeight: el.scrollHeight,
      clientHeight: el.clientHeight,
    });
    if (
      shouldCatchUpOnAutoScrollEnable({
        wasEnabled,
        nowEnabled: enabled,
        appendedSinceDisable,
        isAtBottom,
      })
    ) {
      followBottom();
      isNearBottomRef.current = true;
    }
  }, [enabled, scrollRef, messages, followBottom]);
}

/**
 * Guards a user-initiated smooth scroll (scroll-to-start / scroll-to-last-
 * prompt) against `useAutoScroll`'s follow-bottom behavior firing mid-flight
 * — e.g. the agent streams a new message while the scroll is still animating,
 * which would otherwise snap the transcript back to the bottom and silently
 * cancel the user's action. Held until the requested alignment is verified,
 * with a bounded timeout fallback, then resyncs the
 * near-bottom state from the ACTUAL scroll position — never assumed — before
 * releasing.
 */
function useProgrammaticScrollGuard(
  lockedRef: React.RefObject<boolean>,
  resyncIsNearBottom: () => void,
  onRelease: () => void,
) {
  const cleanupRef = useRef<(() => void) | null>(null);

  const release = useCallback(() => {
    const cleanup = cleanupRef.current;
    if (!cleanup) return;
    cleanup();
    cleanupRef.current = null;
    lockedRef.current = false;
    resyncIsNearBottom();
    onRelease();
  }, [lockedRef, onRelease, resyncIsNearBottom]);

  const runGuardedScroll = useCallback(
    (performScroll: () => void) => {
      cleanupRef.current?.();
      lockedRef.current = true;
      const finish = () => {
        if (cleanupRef.current === cleanup) release();
      };
      const timeoutId = window.setTimeout(finish, PROGRAMMATIC_SCROLL_GUARD_MS);
      const cleanup = () => window.clearTimeout(timeoutId);
      cleanupRef.current = cleanup;
      performScroll();
      return finish;
    },
    [lockedRef, release],
  );

  useEffect(() => () => cleanupRef.current?.(), []);

  return { runGuardedScroll, releaseProgrammaticScroll: release };
}

function getScrollAlignmentDelta(
  elementRect: DOMRect,
  containerRect: DOMRect,
  margin: number,
  alignStart: boolean,
) {
  if (alignStart) return elementRect.top - containerRect.top - margin;
  return (
    elementRect.top +
    elementRect.height / 2 -
    (containerRect.top + containerRect.height / 2) -
    margin / 2
  );
}

function findScrollTarget(
  scrollElement: HTMLDivElement | null,
  messageId: string,
  target: ScrollToMessageOptions["target"],
) {
  const row = scrollElement && findMessageRow(scrollElement, messageId);
  const completedRow = row?.closest<HTMLElement>("[data-completed-turn-row]");
  if (scrollElement && completedRow?.hidden && completedRow.id) {
    const toggle = Array.from(
      scrollElement.querySelectorAll<HTMLButtonElement>(
        '[data-testid="completed-turn-toggle"][aria-controls]',
      ),
    ).find((button) =>
      button.getAttribute("aria-controls")?.split(/\s+/).includes(completedRow.id),
    );
    toggle?.click();
  }
  return target === "agent-response"
    ? row?.querySelector<HTMLElement>("[data-agent-message-body][data-message-id]")
    : row;
}

/**
 * Returns a `scrollToMessage(messageId, options?)` callback and its cancel
 * operation. The callback scrolls the message row or agent response into view
 * under the programmatic scroll guard, then verifies the requested alignment.
 * It returns false when the row isn't rendered yet; a superseding request
 * invalidates in-flight verification. When the requested alignment exceeds
 * the scroll range, the nearest reachable position is accepted.
 */
export function useScrollToMessage(
  scrollRef: React.RefObject<HTMLDivElement | null>,
  runGuardedScroll: (performScroll: () => void) => (() => void) | void,
  motionEnabled = true,
  startAlignedTargetRef?: React.MutableRefObject<string | null>,
  onPositionClaim?: () => void,
) {
  // Bumped on every scrollToMessage call; in-flight verifiers of a superseded
  // request bail on the next frame so stale work can never land the
  // transcript on an older prompt after a newer one consumed.
  const generationRef = useRef(0);
  const cancel = useCallback(() => {
    generationRef.current += 1;
    if (startAlignedTargetRef) startAlignedTargetRef.current = null;
  }, [startAlignedTargetRef]);
  useLayoutEffect(() => {
    if (motionEnabled || generationRef.current === 0) return;
    cancel();
    const element = scrollRef.current;
    // A same-position write cancels native smooth scrolling without choosing a new target.
    if (element) {
      const currentTop = element.scrollTop;
      element.scrollTop = currentTop;
    }
  }, [cancel, motionEnabled, scrollRef]);
  useEffect(() => () => cancel(), [cancel]);
  const scrollToMessage = useCallback(
    (
      messageId: string,
      options?: {
        align?: "start" | "center";
        behavior?: "smooth" | "auto";
        target?: "message" | "agent-response";
      },
    ) => {
      // Advance the generation BEFORE the lookup: a superseding request whose
      // row is not rendered yet still returns false, but must invalidate any
      // in-flight verifier so it can never force-land on a stale prompt.
      const generation = ++generationRef.current;
      if (startAlignedTargetRef) startAlignedTargetRef.current = null;
      const el = findScrollTarget(scrollRef.current, messageId, options?.target);
      if (!el) return false;
      onPositionClaim?.();
      const alignStart = options?.align === "start";
      if (alignStart && startAlignedTargetRef) startAlignedTargetRef.current = messageId;
      if (scrollRef.current) cancelChatScrollMotion(scrollRef.current);
      let finishScroll: (() => void) | undefined;
      const finishGuard = runGuardedScroll(() => {
        el.scrollIntoView({
          block: alignStart ? "start" : "center",
          behavior: motionEnabled ? (options?.behavior ?? "smooth") : "auto",
        });
        const container = scrollRef.current;
        if (!container) return;
        // A dockview panel re-show (a transcript jump activates the chat)
        // makes SessionPanelContent restore its saved scrollTop in a
        // rAF that can cancel the scroll, and some runtimes no-op a smooth
        // scrollIntoView entirely. Watch a bounded frame window: follow an
        // in-progress animation toward the target, and force-land the
        // alignment whenever the container settles misaligned (movement
        // stopped short or never started). Bail immediately if a newer
        // scroll request superseded this one.
        let frames = 0;
        let lastAbsDelta = Infinity;
        let alignedFrames = 0;
        /** Frame-watch verifier: follows an in-progress animation toward the
         * target and force-lands the alignment once the container settles
         * misaligned; bails when superseded or the nodes disconnect. */
        const verify = () => {
          frames += 1;
          if (frames > 30 || !container.isConnected || !el.isConnected) return;
          if (generationRef.current !== generation) return; // superseded
          const elementRect = el.getBoundingClientRect();
          // The anchored bar can resize during this jump, changing scroll-margin-top.
          const margin = parseFloat(getComputedStyle(el).scrollMarginTop) || 0;
          const containerRect = container.getBoundingClientRect();
          const delta = getScrollAlignmentDelta(elementRect, containerRect, margin, alignStart);
          const absDelta = Math.abs(delta);
          if (absDelta <= 2) {
            if (alignedFrames > 0) {
              finishScroll?.();
              return; // aligned across consecutive frames
            }
            alignedFrames = 1;
            requestAnimationFrame(verify);
            return;
          }
          alignedFrames = 0;
          if (absDelta < lastAbsDelta) {
            // Animation still moving toward the target — keep watching.
            lastAbsDelta = absDelta;
            requestAnimationFrame(verify);
            return;
          }
          // Settled (or never moved): land the requested alignment. Browsers
          // clamp scrollTop at the scroll range, so accept that boundary as
          // the nearest reachable position instead of retrying forever.
          const hasScrollMetrics = container.scrollHeight > 0 || container.clientHeight > 0;
          const maxScrollTop = Math.max(0, container.scrollHeight - container.clientHeight);
          const desiredScrollTop = container.scrollTop + delta;
          const nextScrollTop = hasScrollMetrics
            ? Math.min(maxScrollTop, Math.max(0, desiredScrollTop))
            : desiredScrollTop;
          if (hasScrollMetrics && nextScrollTop === container.scrollTop) {
            finishScroll?.();
            return;
          }
          container.scrollTop = nextScrollTop;
          lastAbsDelta = Infinity;
          requestAnimationFrame(verify);
        };
        requestAnimationFrame(verify);
      });
      if (typeof finishGuard === "function") finishScroll = finishGuard;
      return true;
    },
    [onPositionClaim, runGuardedScroll, scrollRef, motionEnabled, startAlignedTargetRef],
  );
  return { scrollToMessage, cancel };
}

type InitialScrollApplyParams = {
  element: HTMLDivElement;
  sessionId: string | null;
  enabled: boolean;
  storeApi: ReturnType<typeof useAppStoreApi>;
  didInitialScroll: React.RefObject<boolean>;
  activationPendingRef: React.RefObject<boolean>;
  isVisibleRef: React.RefObject<boolean>;
  isNearBottomRef: React.RefObject<boolean>;
  pendingChatScrollTop: PendingChatScrollRestore | null;
  completedChatScrollRestore: { sessionId: string | null; token: number } | null;
  deferredLayoutRestoreTokenRef: React.RefObject<number | null>;
  isCurrentVisit: () => boolean;
  completeInitialPlacement: () => void;
  envSwitchPlacementToken: number | null;
  hasUnreadDivider: boolean;
  isProgrammaticScrollLocked: () => boolean;
  phase: "provisional" | "final";
};

function markInitialScrollConsumed(
  didInitialScroll: React.RefObject<boolean>,
  activationPendingRef: React.RefObject<boolean>,
  completeInitialPlacement: () => void,
): void {
  didInitialScroll.current = true;
  activationPendingRef.current = false;
  completeInitialPlacement();
}

function completeEnvSwitchPlacement(envSwitchPlacementToken: number | null): void {
  if (envSwitchPlacementToken !== null) {
    if (isDebug()) {
      placementDebug("placement request completed", { token: envSwitchPlacementToken });
    }
    useDockviewStore.getState().completePendingChatInitialPlacement(envSwitchPlacementToken);
  }
}

function isCurrentEnvSwitchPlacement(
  pending: { sessionId: string; token: number } | null,
  sessionId: string | null,
  token: number | null,
): boolean {
  if (token === null) return true;
  return pending?.token === token && pending.sessionId === sessionId;
}

export type CompetingInitialScrollOwner =
  | "layout-restore"
  | "explicit-target"
  | "unread-divider"
  | "programmatic-scroll";

export function resolveCompetingInitialScrollOwner(params: {
  hasPendingLayoutRestore: boolean;
  hasExplicitScrollTarget: boolean;
  hasUnreadDivider: boolean;
  enabled: boolean;
  isProgrammaticScrollLocked: () => boolean;
}): CompetingInitialScrollOwner | null {
  if (params.hasPendingLayoutRestore) return "layout-restore";
  if (params.hasExplicitScrollTarget) return "explicit-target";
  if (params.enabled && params.hasUnreadDivider) return "unread-divider";
  if (params.isProgrammaticScrollLocked()) return "programmatic-scroll";
  return null;
}

function resolveInitialPlacementOwner(enabled: boolean): "bottom" | "saved-position" {
  return enabled ? "bottom" : "saved-position";
}

function reportInitialPlacement(params: {
  phase: InitialScrollApplyParams["phase"];
  element: HTMLDivElement;
  sessionId: string | null;
  token: number | null;
  enabled: boolean;
}): void {
  if (!isDebug()) return;
  placementDebug(`${params.phase} placement`, {
    sessionId: params.sessionId,
    token: params.token,
    owner: resolveInitialPlacementOwner(params.enabled),
    scrollTop: params.element.scrollTop,
    scrollHeight: params.element.scrollHeight,
    clientHeight: params.element.clientHeight,
  });
}

function completeFinalEnvSwitchPlacement(
  phase: InitialScrollApplyParams["phase"],
  token: number | null,
): void {
  if (phase === "final") completeEnvSwitchPlacement(token);
}

function finishAppliedInitialPlacement(params: {
  phase: InitialScrollApplyParams["phase"];
  enabled: boolean;
  scrollTop: number;
  element: HTMLDivElement;
  envSwitchPlacementToken: number | null;
  syncNearBottom: () => void;
}): void {
  if (params.phase === "provisional") return;
  if (params.enabled || params.scrollTop <= 0 || params.element.scrollTop >= params.scrollTop - 1) {
    completeEnvSwitchPlacement(params.envSwitchPlacementToken);
    return;
  }
  scheduleClampedScrollRestore({
    element: params.element,
    targetScrollTop: params.scrollTop,
    onApply: params.syncNearBottom,
    onComplete: () => completeEnvSwitchPlacement(params.envSwitchPlacementToken),
  });
}

type InitialScrollPlacementResult = "applied" | "deferred";

function getInitialPlacementDockviewState(
  params: InitialScrollApplyParams,
): ReturnType<typeof useDockviewStore.getState> | null {
  if (!params.isVisibleRef.current || !params.isCurrentVisit()) return null;
  const dockviewState = useDockviewStore.getState();
  if (
    !isCurrentEnvSwitchPlacement(
      dockviewState.pendingChatInitialPlacement,
      params.sessionId,
      params.envSwitchPlacementToken,
    )
  ) {
    return null;
  }
  return dockviewState;
}

function handleLayoutRestoreOwnership(
  params: InitialScrollApplyParams,
): InitialScrollPlacementResult | null {
  const pendingLayoutRestore =
    params.pendingChatScrollTop?.sessionId === params.sessionId
      ? params.pendingChatScrollTop
      : null;
  if (pendingLayoutRestore) {
    params.deferredLayoutRestoreTokenRef.current = pendingLayoutRestore.token;
    placementDebug(`${params.phase} placement deferred`, {
      sessionId: params.sessionId,
      owner: "layout-restore",
      token: pendingLayoutRestore.token,
    });
    return "deferred";
  }

  const deferredToken = params.deferredLayoutRestoreTokenRef.current;
  if (deferredToken === null) return null;
  params.deferredLayoutRestoreTokenRef.current = null;
  if (
    params.completedChatScrollRestore?.sessionId !== params.sessionId ||
    params.completedChatScrollRestore.token !== deferredToken
  ) {
    return null;
  }

  markInitialScrollConsumed(
    params.didInitialScroll,
    params.activationPendingRef,
    params.completeInitialPlacement,
  );
  completeEnvSwitchPlacement(params.envSwitchPlacementToken);
  placementDebug(`${params.phase} placement delegated`, {
    sessionId: params.sessionId,
    owner: "layout-restore",
    token: params.envSwitchPlacementToken,
  });
  return "applied";
}

function resolveCompetingInitialPlacement(
  params: InitialScrollApplyParams,
  owner: CompetingInitialScrollOwner,
): InitialScrollPlacementResult {
  if (params.phase === "provisional" || owner === "programmatic-scroll") {
    placementDebug(`${params.phase} placement deferred`, {
      sessionId: params.sessionId,
      owner,
      token: params.envSwitchPlacementToken,
    });
    return "deferred";
  }

  placementDebug(`${params.phase} placement delegated`, {
    sessionId: params.sessionId,
    owner,
    token: params.envSwitchPlacementToken,
  });
  markInitialScrollConsumed(
    params.didInitialScroll,
    params.activationPendingRef,
    params.completeInitialPlacement,
  );
  completeEnvSwitchPlacement(params.envSwitchPlacementToken);
  return "applied";
}

function applyInitialScrollPosition(params: InitialScrollApplyParams): "applied" | "deferred" {
  const {
    element,
    sessionId,
    enabled,
    storeApi,
    didInitialScroll,
    activationPendingRef,
    isNearBottomRef,
    completeInitialPlacement,
    envSwitchPlacementToken,
    hasUnreadDivider,
    isProgrammaticScrollLocked,
    phase,
  } = params;
  const dockviewState = getInitialPlacementDockviewState(params);
  if (!dockviewState) return "deferred";
  const restoreOutcome = handleLayoutRestoreOwnership(params);
  if (restoreOutcome) return restoreOutcome;
  const hasPendingLayoutRestore = false;
  const hasExplicitScrollTarget =
    sessionId !== null && dockviewState.scrollTarget?.sessionId === sessionId;
  const competingOwner = resolveCompetingInitialScrollOwner({
    hasPendingLayoutRestore,
    hasExplicitScrollTarget,
    hasUnreadDivider,
    enabled,
    isProgrammaticScrollLocked,
  });
  if (competingOwner) return resolveCompetingInitialPlacement(params, competingOwner);
  const storedScrollTop = sessionId ? getStoredAutoScrollTop(sessionId) : null;
  const inMemoryScrollTop = sessionId
    ? storeApi.getState().transcriptAutoScroll.scrollTopBySessionId[sessionId]
    : undefined;
  const savedScrollTop = sessionId
    ? (storedScrollTop ?? inMemoryScrollTop ?? undefined)
    : undefined;
  const scrollTop = resolveNativeInitialScrollTop({
    enabled,
    hasPendingLayoutRestore,
    savedScrollTop,
    scrollHeight: element.scrollHeight,
  });
  if (phase === "final") {
    markInitialScrollConsumed(didInitialScroll, activationPendingRef, completeInitialPlacement);
  }
  if (scrollTop === null) {
    completeFinalEnvSwitchPlacement(phase, envSwitchPlacementToken);
    return phase === "final" ? "applied" : "deferred";
  }

  const syncNearBottom = () => {
    isNearBottomRef.current = !hasTranscriptProgressedPastView({
      scrollTop,
      scrollHeight: element.scrollHeight,
      clientHeight: element.clientHeight,
    });
  };
  cancelChatScrollMotion(element);
  element.scrollTop = scrollTop;
  syncNearBottom();
  reportInitialPlacement({
    phase,
    element,
    sessionId,
    token: envSwitchPlacementToken,
    enabled,
  });
  finishAppliedInitialPlacement({
    phase,
    enabled,
    scrollTop,
    element,
    envSwitchPlacementToken,
    syncNearBottom,
  });
  return "applied";
}

function shouldSkipProvisionalPlacement(
  phase: InitialScrollApplyParams["phase"],
  enabled: boolean,
  hasUnreadDivider: boolean,
  provisionalApplied: boolean,
): boolean {
  return phase === "provisional" && ((enabled && hasUnreadDivider) || provisionalApplied);
}

function useInitialPlacementLatches(
  sessionId: string | null,
  envSwitchPlacementToken: number | null,
) {
  const visitRef = useRef({ sessionId, token: envSwitchPlacementToken, id: 1 });
  const didInitialScroll = useRef(false);
  const readerPositionClaimed = useRef(false);
  const startAlignedTargetRef = useRef<string | null>(null);
  const provisionalAppliedRef = useRef(false);
  const deferredLayoutRestoreTokenRef = useRef<number | null>(null);
  const [completedVisitId, setCompletedVisitId] = useState<number | null>(null);
  if (
    visitRef.current.sessionId !== sessionId ||
    (envSwitchPlacementToken !== null && envSwitchPlacementToken !== visitRef.current.token)
  ) {
    visitRef.current = {
      sessionId,
      token: envSwitchPlacementToken,
      id: visitRef.current.id + 1,
    };
    didInitialScroll.current = false;
    readerPositionClaimed.current = false;
    startAlignedTargetRef.current = null;
    provisionalAppliedRef.current = false;
    deferredLayoutRestoreTokenRef.current = null;
  } else if (envSwitchPlacementToken !== null) {
    visitRef.current.token = envSwitchPlacementToken;
  }
  const visitId = visitRef.current.id;
  const isCurrentVisit = useCallback(() => visitRef.current.id === visitId, [visitId]);
  const completeInitialPlacement = useCallback(() => {
    if (!isCurrentVisit()) return;
    didInitialScroll.current = true;
    setCompletedVisitId(visitId);
  }, [isCurrentVisit, visitId]);
  return {
    didInitialScroll,
    readerPositionClaimed,
    startAlignedTargetRef,
    provisionalAppliedRef,
    deferredLayoutRestoreTokenRef,
    isCurrentVisit,
    completeInitialPlacement,
    initialPlacementPending: completedVisitId !== visitId,
  };
}

type InitialPlacementLatches = ReturnType<typeof useInitialPlacementLatches>;

function useNativePlacementOwnership(sessionId: string | null) {
  const pendingChatInitialPlacement = useDockviewStore(
    (state) => state.pendingChatInitialPlacement,
  );
  const isRestoringLayout = useDockviewStore((state) => state.isRestoringLayout);
  const pendingChatScrollTop = useDockviewStore((state) => state.pendingChatScrollTop);
  const completedChatScrollRestore = useDockviewStore((state) => state.completedChatScrollRestore);
  const envSwitchPlacementToken =
    pendingChatInitialPlacement?.sessionId === sessionId ? pendingChatInitialPlacement.token : null;
  const placementLatches = useInitialPlacementLatches(sessionId, envSwitchPlacementToken);
  const claimReaderPosition = useReaderPositionClaim(placementLatches, envSwitchPlacementToken);
  const isReaderPositionClaimed = useIsReaderPositionClaimed(placementLatches);
  const [placementRevision, notifyPlacementRelease] = useState(0);
  const onPlacementReleased = useCallback(
    () => notifyPlacementRelease((revision) => revision + 1),
    [],
  );
  return {
    envSwitchPlacementToken,
    placementLatches,
    initialPlacementPending: placementLatches.initialPlacementPending,
    claimReaderPosition,
    isReaderPositionClaimed,
    isRestoringLayout,
    pendingChatScrollTop,
    completedChatScrollRestore,
    placementRevision,
    onPlacementReleased,
  };
}

function useReaderPositionClaim(
  placementLatches: InitialPlacementLatches,
  envSwitchPlacementToken: number | null,
) {
  return useCallback(() => {
    placementLatches.readerPositionClaimed.current = true;
    placementLatches.didInitialScroll.current = true;
    placementLatches.completeInitialPlacement();
    completeEnvSwitchPlacement(envSwitchPlacementToken);
  }, [envSwitchPlacementToken, placementLatches]);
}

function useIsReaderPositionClaimed(placementLatches: InitialPlacementLatches) {
  return useCallback(() => placementLatches.readerPositionClaimed.current, [placementLatches]);
}

type InitialScrollPositionParams = {
  scrollRef: React.RefObject<HTMLDivElement | null>;
  itemCount: number;
  sessionId: string | null;
  enabled: boolean;
  hasUnreadDivider: boolean;
  isNearBottomRef: React.RefObject<boolean>;
  isVisible: boolean;
  historyRefreshPending: boolean;
  pendingChatScrollTop: PendingChatScrollRestore | null;
  completedChatScrollRestore: { sessionId: string | null; token: number } | null;
  placementRevision: number;
  envSwitchPlacementToken: number | null;
  isRestoringLayout: boolean;
  isProgrammaticScrollLocked: () => boolean;
  placementLatches: InitialPlacementLatches;
};

type InitialScrollPositionEffectParams = Omit<InitialScrollPositionParams, "placementLatches"> & {
  storeApi: ReturnType<typeof useAppStoreApi>;
  didInitialScroll: React.RefObject<boolean>;
  provisionalAppliedRef: React.RefObject<boolean>;
  isVisibleRef: React.RefObject<boolean>;
  activationPendingRef: React.RefObject<boolean>;
  deferredLayoutRestoreTokenRef: React.RefObject<number | null>;
  isCurrentVisit: () => boolean;
  completeInitialPlacement: () => void;
};

function handleEmptyTranscriptPlacement(params: {
  hasEmptyTranscript: boolean;
  envSwitchPlacementToken: number | null;
  historyRefreshPending: boolean;
  didInitialScroll: React.RefObject<boolean>;
  activationPendingRef: React.RefObject<boolean>;
  completeInitialPlacement: () => void;
}): boolean {
  if (!params.hasEmptyTranscript) return false;
  if (!params.historyRefreshPending) {
    markInitialScrollConsumed(
      params.didInitialScroll,
      params.activationPendingRef,
      params.completeInitialPlacement,
    );
    completeEnvSwitchPlacement(params.envSwitchPlacementToken);
  }
  return true;
}

function runInitialScrollPositionEffect(
  params: InitialScrollPositionEffectParams,
): void | (() => void) {
  const {
    scrollRef,
    itemCount,
    sessionId,
    enabled,
    hasUnreadDivider,
    isNearBottomRef,
    isVisible,
    historyRefreshPending,
    pendingChatScrollTop,
    completedChatScrollRestore,
    envSwitchPlacementToken,
    isRestoringLayout,
    isProgrammaticScrollLocked,
    storeApi,
    didInitialScroll,
    provisionalAppliedRef,
    isVisibleRef,
    activationPendingRef,
    deferredLayoutRestoreTokenRef,
    isCurrentVisit,
    completeInitialPlacement,
  } = params;
  if (!isCurrentVisit()) return;
  // Capture only this visit's matching restore before visibility can defer it.
  if (pendingChatScrollTop?.sessionId === sessionId) {
    deferredLayoutRestoreTokenRef.current = pendingChatScrollTop.token;
  }
  if (!isVisible || isRestoringLayout) return;
  const hasEmptyTranscript = handleEmptyTranscriptPlacement({
    hasEmptyTranscript: itemCount === 0,
    envSwitchPlacementToken,
    historyRefreshPending,
    didInitialScroll,
    activationPendingRef,
    completeInitialPlacement,
  });
  if (didInitialScroll.current || hasEmptyTranscript) return;
  const element = scrollRef.current;
  if (!element) return;

  const phase = historyRefreshPending ? "provisional" : "final";
  if (
    shouldSkipProvisionalPlacement(phase, enabled, hasUnreadDivider, provisionalAppliedRef.current)
  ) {
    return;
  }
  const applyInitialScroll = () => {
    if (!isCurrentVisit() || didInitialScroll.current) return;
    const outcome = applyInitialScrollPosition({
      element,
      sessionId,
      enabled,
      storeApi,
      didInitialScroll,
      activationPendingRef,
      isVisibleRef,
      isNearBottomRef,
      pendingChatScrollTop,
      completedChatScrollRestore,
      deferredLayoutRestoreTokenRef,
      isCurrentVisit,
      completeInitialPlacement,
      envSwitchPlacementToken,
      hasUnreadDivider,
      isProgrammaticScrollLocked,
      phase,
    });
    if (phase === "provisional" && outcome === "applied") {
      provisionalAppliedRef.current = true;
      activationPendingRef.current = false;
    }
  };

  if (activationPendingRef.current && !provisionalAppliedRef.current) {
    return scheduleAfterPanelRestore(applyInitialScroll);
  }
  applyInitialScroll();
}

function useInitialScrollPosition({
  scrollRef,
  itemCount,
  sessionId,
  enabled,
  hasUnreadDivider,
  isNearBottomRef,
  isVisible,
  historyRefreshPending,
  pendingChatScrollTop,
  completedChatScrollRestore,
  placementRevision,
  envSwitchPlacementToken,
  isRestoringLayout,
  isProgrammaticScrollLocked,
  placementLatches,
}: InitialScrollPositionParams) {
  const storeApi = useAppStoreApi();
  const {
    didInitialScroll,
    provisionalAppliedRef,
    deferredLayoutRestoreTokenRef,
    isCurrentVisit,
    completeInitialPlacement,
  } = placementLatches;
  const { isVisibleRef, activationPendingRef } = useActivationPending(
    isVisible,
    envSwitchPlacementToken,
  );
  useLayoutEffect(
    () =>
      runInitialScrollPositionEffect({
        scrollRef,
        itemCount,
        sessionId,
        enabled,
        hasUnreadDivider,
        isNearBottomRef,
        isVisible,
        historyRefreshPending,
        pendingChatScrollTop,
        completedChatScrollRestore,
        placementRevision,
        envSwitchPlacementToken,
        isRestoringLayout,
        isProgrammaticScrollLocked,
        storeApi,
        didInitialScroll,
        provisionalAppliedRef,
        isVisibleRef,
        activationPendingRef,
        deferredLayoutRestoreTokenRef,
        isCurrentVisit,
        completeInitialPlacement,
      }),
    [
      itemCount,
      sessionId,
      enabled,
      hasUnreadDivider,
      isNearBottomRef,
      storeApi,
      isVisible,
      historyRefreshPending,
      pendingChatScrollTop,
      completedChatScrollRestore,
      placementRevision,
      envSwitchPlacementToken,
      isRestoringLayout,
      isProgrammaticScrollLocked,
      scrollRef,
    ],
  );
}

type NativeScrollManagementParams = {
  scrollRef: React.RefObject<HTMLDivElement | null>;
  items: RenderItem[];
  messages: Message[];
  isWorking: boolean;
  sessionId: string | null;
  enabled: boolean;
  motionEnabled?: boolean;
  hasUnreadDivider: boolean;
  /** Initial/refetch loading: the sentinel's hard block (never fires, never joins). */
  messagesLoading: boolean;
  historyRefreshPending?: boolean;
  hasMore: boolean;
  isLoadingMore: boolean;
  loadMore: () => Promise<number>;
  isVisible: boolean;
};

function usePrependAwareMessageScroll({
  scrollRef,
  items,
  isLoadingMore,
  isProgrammaticScrollLocked,
  runGuardedScroll,
  motionEnabled,
  onPositionClaim,
  startAlignedTargetRef,
}: {
  scrollRef: React.RefObject<HTMLDivElement | null>;
  items: RenderItem[];
  isLoadingMore: boolean;
  isProgrammaticScrollLocked: () => boolean;
  runGuardedScroll: (performScroll: () => void) => void;
  motionEnabled: boolean;
  onPositionClaim: () => void;
  startAlignedTargetRef: React.MutableRefObject<string | null>;
}) {
  const { scrollToMessage: handleScrollToMessage, cancel: cancelScrollToMessage } =
    useScrollToMessage(
      scrollRef,
      runGuardedScroll,
      motionEnabled,
      startAlignedTargetRef,
      onPositionClaim,
    );
  const beginOlderLoad = useScrollPositionOnPrepend(
    scrollRef,
    items,
    isLoadingMore,
    isProgrammaticScrollLocked,
    startAlignedTargetRef,
  );
  return { handleScrollToMessage, beginOlderLoad, cancelScrollToMessage };
}

function useNativePagination(
  params: NativeScrollManagementParams,
  initialPlacementPending: boolean,
  isProgrammaticScrollLocked: () => boolean,
  beginOlderLoad: () => void,
  isInternalScroll: (scrollTop: number) => boolean,
) {
  const {
    scrollRef,
    items,
    sessionId,
    messagesLoading,
    isLoadingMore,
    hasMore,
    loadMore,
    isVisible,
  } = params;
  const loadMoreWithPrependBaseline = useCallback(() => {
    beginOlderLoad();
    return loadMore();
  }, [beginOlderLoad, loadMore]);
  const {
    sentinelRef,
    onHardTopInput,
    onUserGesture,
    retry: retryLoadMore,
    recheck,
    showRecovery,
  } = useLazyLoadSentinel({
    scrollRef,
    items,
    sessionId,
    hasMore,
    blocked: messagesLoading || initialPlacementPending,
    isLoadingMore,
    loadMore: loadMoreWithPrependBaseline,
  });
  useRetryPaginationOnUpwardScroll(
    scrollRef,
    onUserGesture,
    onHardTopInput,
    isProgrammaticScrollLocked,
    isInternalScroll,
  );
  useRecheckPaginationOnVisible(isVisible, recheck);
  return { sentinelRef, retryLoadMore, showRecovery };
}

function useNativeProgrammaticScrollOwnership(params: {
  programmaticScrollLockRef: React.RefObject<boolean>;
  resyncIsNearBottom: () => void;
  onPlacementReleased: () => void;
}) {
  const { programmaticScrollLockRef, resyncIsNearBottom, onPlacementReleased } = params;
  const { runGuardedScroll, releaseProgrammaticScroll } = useProgrammaticScrollGuard(
    programmaticScrollLockRef,
    resyncIsNearBottom,
    onPlacementReleased,
  );
  return { runGuardedScroll, releaseProgrammaticScroll };
}

function useNativePaginationAndInitialPlacement(
  params: NativeScrollManagementParams,
  placement: {
    initialPlacementPending: boolean;
    waitingForPanel: boolean;
    isProgrammaticScrollLocked: () => boolean;
    isNearBottomRef: React.RefObject<boolean>;
    pendingChatScrollTop: PendingChatScrollRestore | null;
    completedChatScrollRestore: { sessionId: string | null; token: number } | null;
    placementRevision: number;
    envSwitchPlacementToken: number | null;
    isRestoringLayout: boolean;
    placementLatches: InitialPlacementLatches;
    cancelScrollToMessage: () => void;
    releaseProgrammaticScroll: () => void;
    syncOwnedScrollTop: (scrollTop: number) => void;
    beginOlderLoad: () => void;
    resyncIsNearBottom: () => void;
  },
  isInternalScroll: (scrollTop: number) => boolean,
) {
  const prepareOlderPage = useCallback(() => {
    placement.beginOlderLoad();
    placement.resyncIsNearBottom();
  }, [placement.beginOlderLoad, placement.resyncIsNearBottom]);
  const { sentinelRef, retryLoadMore, showRecovery } = useNativePagination(
    params,
    placement.initialPlacementPending || placement.waitingForPanel,
    placement.isProgrammaticScrollLocked,
    prepareOlderPage,
    isInternalScroll,
  );
  const scrollToLatest = useScrollToLatestAction({
    scrollRef: params.scrollRef,
    sessionId: params.sessionId,
    cancelScrollToMessage: placement.cancelScrollToMessage,
    releaseProgrammaticScroll: placement.releaseProgrammaticScroll,
    placementLatches: placement.placementLatches,
    envSwitchPlacementToken: placement.envSwitchPlacementToken,
    isNearBottomRef: placement.isNearBottomRef,
    syncOwnedScrollTop: placement.syncOwnedScrollTop,
  });
  useInitialScrollPosition({
    scrollRef: params.scrollRef,
    itemCount: params.items.length,
    sessionId: params.sessionId,
    enabled: params.enabled,
    hasUnreadDivider: params.hasUnreadDivider,
    isNearBottomRef: placement.isNearBottomRef,
    isVisible: params.isVisible,
    historyRefreshPending: params.messagesLoading || (params.historyRefreshPending ?? false),
    pendingChatScrollTop: placement.pendingChatScrollTop,
    completedChatScrollRestore: placement.completedChatScrollRestore,
    placementRevision: placement.placementRevision,
    envSwitchPlacementToken: placement.envSwitchPlacementToken,
    isRestoringLayout: placement.isRestoringLayout,
    isProgrammaticScrollLocked: placement.isProgrammaticScrollLocked,
    placementLatches: placement.placementLatches,
  });
  return { sentinelRef, retryLoadMore, showRecovery, scrollToLatest };
}

type NativeScrollPolicyOptions = {
  isProgrammaticScrollLocked: () => boolean;
  initialPlacementPending: boolean;
  motionEnabled: boolean;
  onUserScrollIntent: () => void;
};

function useNativeScrollPolicy(
  params: NativeScrollManagementParams,
  options: NativeScrollPolicyOptions,
) {
  const { isInternalScroll, noteInternalTranscriptScroll } = useInternalScrollMarker();
  const automatic = useAutoScroll({
    ...params,
    hasUnreadDivider: params.hasUnreadDivider,
    isProgrammaticScrollLocked: options.isProgrammaticScrollLocked,
    initialPlacementPending: options.initialPlacementPending,
    // A placed transcript can receive missed messages before refresh settles.
    // Follow those rows before paint while initial placement still owns new visits.
    motionEnabled: options.motionEnabled && !params.historyRefreshPending,
    motionBlocked: params.messagesLoading || params.isLoadingMore,
    onUserScrollIntent: options.onUserScrollIntent,
    isInternalScroll,
  });
  const inspection = useActivityInspectionScroll({
    scrollRef: params.scrollRef,
    sessionId: params.sessionId,
    isVisible: params.isVisible,
    initialPlacementPending: options.initialPlacementPending,
    isProgrammaticScrollLocked: options.isProgrammaticScrollLocked,
    pauseMotion: automatic.pauseForInspection,
    resyncIsNearBottom: automatic.resyncIsNearBottom,
    noteInternalTranscriptScroll,
    syncOwnedScrollTop: automatic.syncOwnedScrollTop,
  });
  return {
    ...automatic,
    ...inspection,
    isInternalScroll,
    noteInternalTranscriptScroll,
  };
}

type NativeScrollNavigationOptions = {
  isProgrammaticScrollLocked: () => boolean;
  runGuardedScroll: (performScroll: () => void) => void;
  motionEnabled: boolean;
  onPositionClaim: () => void;
  startAlignedTargetRef: React.MutableRefObject<string | null>;
  cancelTranscriptInspection: () => void;
  isInternalScroll: (scrollTop: number) => boolean;
  placement: Omit<
    Parameters<typeof useNativePaginationAndInitialPlacement>[1],
    "cancelScrollToMessage" | "beginOlderLoad" | "isProgrammaticScrollLocked"
  >;
};

function useNativeScrollNavigation(
  params: NativeScrollManagementParams,
  options: NativeScrollNavigationOptions,
) {
  const {
    handleScrollToMessage: scrollToMessage,
    beginOlderLoad,
    cancelScrollToMessage,
  } = usePrependAwareMessageScroll({
    scrollRef: params.scrollRef,
    items: params.items,
    isLoadingMore: params.isLoadingMore,
    isProgrammaticScrollLocked: options.isProgrammaticScrollLocked,
    runGuardedScroll: options.runGuardedScroll,
    motionEnabled: options.motionEnabled,
    onPositionClaim: options.onPositionClaim,
    startAlignedTargetRef: options.startAlignedTargetRef,
  });
  const pagination = useNativePaginationAndInitialPlacement(
    params,
    {
      ...options.placement,
      isProgrammaticScrollLocked: options.isProgrammaticScrollLocked,
      cancelScrollToMessage,
      beginOlderLoad,
    },
    options.isInternalScroll,
  );
  const handleScrollToMessage = useCallback(
    (messageId: string, navigation?: { align?: "start" | "center" }) => {
      options.cancelTranscriptInspection();
      return scrollToMessage(messageId, navigation);
    },
    [options.cancelTranscriptInspection, scrollToMessage],
  );
  const scrollToLatest = useCallback(() => {
    options.cancelTranscriptInspection();
    return pagination.scrollToLatest();
  }, [options.cancelTranscriptInspection, pagination.scrollToLatest]);
  return { ...pagination, handleScrollToMessage, scrollToLatest };
}

function useScrollToLatestAction(params: {
  scrollRef: React.RefObject<HTMLDivElement | null>;
  sessionId: string | null;
  cancelScrollToMessage: () => void;
  releaseProgrammaticScroll: () => void;
  placementLatches: InitialPlacementLatches;
  envSwitchPlacementToken: number | null;
  isNearBottomRef: React.RefObject<boolean>;
  syncOwnedScrollTop: (scrollTop: number) => void;
}) {
  const {
    scrollRef,
    sessionId,
    cancelScrollToMessage,
    releaseProgrammaticScroll,
    placementLatches,
    envSwitchPlacementToken,
    isNearBottomRef,
    syncOwnedScrollTop,
  } = params;
  return useCallback(() => {
    const element = scrollRef.current;
    if (!element) return false;

    cancelScrollToMessage();
    releaseProgrammaticScroll();

    const dockviewState = useDockviewStore.getState();
    const pendingRestore = dockviewState.pendingChatScrollTop;
    if (sessionId && pendingRestore?.sessionId === sessionId) {
      dockviewState.completePendingChatScrollTop(pendingRestore.token, false);
    }
    placementLatches.readerPositionClaimed.current = true;
    placementLatches.didInitialScroll.current = true;
    placementLatches.completeInitialPlacement();
    completeEnvSwitchPlacement(envSwitchPlacementToken);

    scrollNativeToBottom(element);
    isNearBottomRef.current = true;
    syncOwnedScrollTop(element.scrollTop);
    element.focus({ preventScroll: true });
    return true;
  }, [
    cancelScrollToMessage,
    envSwitchPlacementToken,
    isNearBottomRef,
    placementLatches,
    releaseProgrammaticScroll,
    scrollRef,
    sessionId,
    syncOwnedScrollTop,
  ]);
}

function useReaderClaimWithTarget(
  startAlignedTargetRef: React.MutableRefObject<string | null>,
  claimPosition: () => void,
) {
  return useCallback(() => {
    startAlignedTargetRef.current = null;
    claimPosition();
  }, [claimPosition, startAlignedTargetRef]);
}

function usePausedReadingGuard(
  isPaused: () => boolean,
  explicitPositionOwnedRef: React.MutableRefObject<boolean>,
) {
  return useCallback(
    () => !explicitPositionOwnedRef.current && isPaused(),
    [explicitPositionOwnedRef, isPaused],
  );
}

function useNativeReaderPositionClaims(
  startAlignedTargetRef: React.MutableRefObject<string | null>,
  claimProgrammaticPosition: () => void,
) {
  const explicitPositionOwnedRef = useRef(false);
  const claimExplicitProgrammaticPosition = useCallback(() => {
    explicitPositionOwnedRef.current = true;
    claimProgrammaticPosition();
  }, [claimProgrammaticPosition]);
  const claimUserPosition = useCallback(() => {
    explicitPositionOwnedRef.current = false;
    claimProgrammaticPosition();
  }, [claimProgrammaticPosition]);
  const claimReaderPosition = useReaderClaimWithTarget(startAlignedTargetRef, claimUserPosition);
  return {
    explicitPositionOwnedRef,
    claimExplicitProgrammaticPosition,
    claimReaderPosition,
  };
}

function useInternalScrollMarker() {
  const silentScrollRef = useRef<SilentTranscriptScroll | null>(null);
  const silentScrollTokenRef = useRef(0);
  const isInternalScroll = useCallback(
    (scrollTop: number) => isSilentTranscriptScroll(silentScrollRef, scrollTop),
    [],
  );
  const noteInternalTranscriptScroll = useCallback((target: number) => {
    const token = ++silentScrollTokenRef.current;
    silentScrollRef.current = { target, token, expiresAt: Date.now() + 250 };
    if (typeof requestAnimationFrame === "function") {
      requestAnimationFrame(() => {
        if (silentScrollRef.current?.token === token) silentScrollRef.current = null;
      });
    }
  }, []);
  return { isInternalScroll, noteInternalTranscriptScroll };
}

/**
 * Composes every native-renderer scroll behavior — auto-follow-bottom (honoring
 * the session's auto-scroll toggle, with position persistence and re-enable
 * catch-up), the programmatic-scroll guard that protects scroll-to-start/
 * scroll-to-last-prompt from streaming-content races, prepend scroll
 * preservation, lazy-load sentinel observation, and the initial scroll
 * position — behind one call so `NativeMessageList` only wires a scroll
 * container, item list, and the auto-scroll preference through it.
 */
export function useNativeScrollManagement(params: NativeScrollManagementParams) {
  const { sessionId, motionEnabled = false } = params;
  const {
    envSwitchPlacementToken,
    placementLatches,
    initialPlacementPending,
    claimReaderPosition: claimProgrammaticPosition,
    isReaderPositionClaimed,
    isRestoringLayout,
    pendingChatScrollTop,
    completedChatScrollRestore,
    placementRevision,
    onPlacementReleased,
  } = useNativePlacementOwnership(sessionId);
  const { startAlignedTargetRef } = placementLatches;
  const { explicitPositionOwnedRef, claimExplicitProgrammaticPosition, claimReaderPosition } =
    useNativeReaderPositionClaims(startAlignedTargetRef, claimProgrammaticPosition);
  const programmaticScrollLockRef = useRef(false);
  const isProgrammaticScrollLocked = useCallback(() => programmaticScrollLockRef.current, []);
  const {
    isNearBottomRef,
    resyncIsNearBottom,
    markNotNearBottom,
    syncOwnedScrollTop,
    waitingForPanel,
    panelRestore,
    isReadingPaused: autoPaused,
    inspect: handleTranscriptInspection,
    cancel: cancelTranscriptInspection,
    isInternalScroll,
    noteInternalTranscriptScroll,
  } = useNativeScrollPolicy(params, {
    isProgrammaticScrollLocked,
    initialPlacementPending,
    motionEnabled,
    onUserScrollIntent: claimReaderPosition,
  });
  const { runGuardedScroll, releaseProgrammaticScroll } = useNativeProgrammaticScrollOwnership({
    programmaticScrollLockRef,
    resyncIsNearBottom,
    onPlacementReleased,
  });
  const isReadingPaused = usePausedReadingGuard(autoPaused, explicitPositionOwnedRef);
  const onDividerScroll = useCallback(() => {
    // Only a divider that actually positioned the transcript supersedes restoration.
    panelRestore.current?.cancel();
    markNotNearBottom();
  }, [markNotNearBottom, panelRestore]);
  const cancelPendingPlacement = useCallback(() => {
    panelRestore.current?.cancel();
    cancelTranscriptInspection();
  }, [panelRestore, cancelTranscriptInspection]);
  const { handleScrollToMessage, sentinelRef, retryLoadMore, showRecovery, scrollToLatest } =
    useNativeScrollNavigation(params, {
      isProgrammaticScrollLocked,
      runGuardedScroll,
      motionEnabled,
      onPositionClaim: claimExplicitProgrammaticPosition,
      startAlignedTargetRef,
      cancelTranscriptInspection: cancelPendingPlacement,
      isInternalScroll,
      placement: {
        waitingForPanel,
        initialPlacementPending,
        isNearBottomRef,
        pendingChatScrollTop,
        completedChatScrollRestore,
        placementRevision,
        envSwitchPlacementToken,
        isRestoringLayout,
        placementLatches,
        releaseProgrammaticScroll,
        syncOwnedScrollTop,
        resyncIsNearBottom,
      },
    });

  return {
    handleScrollToMessage,
    claimReaderPosition,
    isReaderPositionClaimed,
    scrollToLatest,
    sentinelRef,
    resyncIsNearBottom,
    markNotNearBottom: onDividerScroll,
    pauseForInspection: handleTranscriptInspection,
    isProgrammaticScrollLocked,
    isReadingPaused,
    noteInternalTranscriptScroll,
    initialPlacementPending,
    retryLoadMore,
    showRecovery,
  };
}
