import { useEffect, useRef, type RefObject } from "react";
import { isVisualViewportKeyboardOpen } from "@/hooks/use-visual-viewport-offset";
import { getTranscriptResponseScrollDelta } from "./transcript-response-alignment";

export type TranscriptViewportOptions = {
  scrollRef: RefObject<HTMLDivElement | null>;
  sessionId: string | null;
  enabled: boolean;
  isVisible: boolean;
  initialPlacementPending: boolean;
  isProgrammaticScrollLocked: () => boolean;
  requestFollow?: () => void;
  preserveLatestResponseOnResize?: boolean;
};

type LatestResponseViewport = { top: number; bottom: number };

type ViewportSnapshot = {
  width: number;
  height: number;
  atBottom: boolean;
  latestResponse?: LatestResponseViewport;
  latestResponseVisible: boolean;
};

type PendingViewportSnapshot = {
  snapshot: ViewportSnapshot;
  capturedAt: number;
};

const MAX_PENDING_VIEWPORT_SNAPSHOT_AGE_MS = 1000;

function readViewport(element: HTMLElement): ViewportSnapshot {
  const viewport = element.getBoundingClientRect();
  const responses = element.querySelectorAll<HTMLElement>(
    "[data-agent-message-body][data-message-id]",
  );
  const latest = responses[responses.length - 1]?.getBoundingClientRect();
  const latestResponse = latest
    ? { top: latest.top - viewport.top, bottom: latest.bottom - viewport.top }
    : undefined;
  return {
    width: element.clientWidth,
    height: element.clientHeight,
    atBottom: element.scrollHeight - element.scrollTop - element.clientHeight < 3,
    latestResponse,
    latestResponseVisible: Boolean(
      latestResponse &&
      latestResponse.top >= -1 &&
      latestResponse.bottom <= element.clientHeight + 1,
    ),
  };
}

function keepVisibleLatestResponse(
  element: HTMLElement,
  previous: ViewportSnapshot,
  current: ViewportSnapshot,
) {
  if (!previous.latestResponseVisible || !current.latestResponse) return;
  const correction = getTranscriptResponseScrollDelta(
    current.latestResponse,
    {
      top: 0,
      bottom: current.height,
    },
    0,
  );
  if (correction) element.scrollTop += correction;
}

function schedulePendingViewportAdjustment(
  element: HTMLElement,
  snapshotRef: { current: PendingViewportSnapshot | null },
  frameRef: { current: number },
  applyPending: () => void,
) {
  const pending = snapshotRef.current;
  if (!pending || performance.now() - pending.capturedAt > MAX_PENDING_VIEWPORT_SNAPSHOT_AGE_MS) {
    snapshotRef.current = { snapshot: readViewport(element), capturedAt: performance.now() };
  }
  if (frameRef.current) return;
  frameRef.current = requestAnimationFrame(() => {
    frameRef.current = 0;
    applyPending();
  });
}

function shouldPreserveLatestResponse(preserveOnResize: boolean): boolean {
  const viewport = window.visualViewport;
  return (
    preserveOnResize ||
    Boolean(
      viewport && isVisualViewportKeyboardOpen(window.innerHeight, viewport.height, viewport.scale),
    )
  );
}

function applyPendingViewportSnapshot(
  element: HTMLDivElement,
  snapshotRef: { current: PendingViewportSnapshot | null },
  preserveLatestResponseOnResizeRef: { current: boolean },
  isProgrammaticScrollLocked: () => boolean,
) {
  const pending = snapshotRef.current;
  if (!pending) return;
  const previousSnapshot = pending.snapshot;
  const current = readViewport(element);
  if (current.height <= 0) return;
  if (current.height === previousSnapshot.height && current.width === previousSnapshot.width) {
    if (performance.now() - pending.capturedAt > MAX_PENDING_VIEWPORT_SNAPSHOT_AGE_MS) {
      snapshotRef.current = null;
    }
    return;
  }
  if (
    current.height !== previousSnapshot.height &&
    current.width === previousSnapshot.width &&
    shouldPreserveLatestResponse(preserveLatestResponseOnResizeRef.current) &&
    previousSnapshot.latestResponseVisible &&
    !current.latestResponseVisible &&
    !isProgrammaticScrollLocked()
  ) {
    keepVisibleLatestResponse(element, previousSnapshot, current);
  }
  snapshotRef.current = null;
}

/** Footer allocation changes must not turn a bottom-following reader into a history reader. */
export function useTranscriptViewportResize({
  scrollRef,
  sessionId,
  enabled,
  isVisible,
  initialPlacementPending,
  isProgrammaticScrollLocked,
  requestFollow,
  preserveLatestResponseOnResize = false,
}: TranscriptViewportOptions) {
  const preserveLatestResponseOnResizeRef = useRef(preserveLatestResponseOnResize);
  const pendingViewportSnapshotRef = useRef<PendingViewportSnapshot | null>(null);
  const pendingViewportSessionRef = useRef(sessionId);
  preserveLatestResponseOnResizeRef.current = preserveLatestResponseOnResize;
  useEffect(() => {
    if (pendingViewportSessionRef.current !== sessionId) {
      pendingViewportSnapshotRef.current = null;
      pendingViewportSessionRef.current = sessionId;
    }
    const element = scrollRef.current;
    if (!element) return;
    if (!isVisible || initialPlacementPending) {
      pendingViewportSnapshotRef.current = null;
      return;
    }
    const applyPending = () =>
      applyPendingViewportSnapshot(
        element,
        pendingViewportSnapshotRef,
        preserveLatestResponseOnResizeRef,
        isProgrammaticScrollLocked,
      );
    applyPending();
    let previous = readViewport(element);
    const recordScroll = () => {
      const current = readViewport(element);
      // Native clamping may emit scroll before the resize observer sees new geometry.
      if (current.width === previous.width && current.height === previous.height)
        previous = current;
    };
    const observer = new ResizeObserver(() => {
      applyPending();
      const current = readViewport(element);
      const heightChanged =
        current.height !== previous.height && previous.height > 0 && current.height > 0;
      if (heightChanged && current.width === previous.width && !isProgrammaticScrollLocked()) {
        if (preserveLatestResponseOnResizeRef.current) {
          keepVisibleLatestResponse(element, previous, current);
        } else if (enabled && previous.atBottom) {
          if (requestFollow) requestFollow();
          else element.scrollTop = element.scrollHeight - element.clientHeight;
        }
      }
      previous = readViewport(element);
    });
    const viewportResizeFrame = { current: 0 };
    const handleViewportResize = () =>
      schedulePendingViewportAdjustment(
        element,
        pendingViewportSnapshotRef,
        viewportResizeFrame,
        applyPending,
      );
    const visualViewport = window.visualViewport;
    observer.observe(element);
    visualViewport?.addEventListener("resize", handleViewportResize);
    window.addEventListener("resize", handleViewportResize);
    element.addEventListener("scroll", recordScroll, { passive: true });
    return () => {
      if (viewportResizeFrame.current) cancelAnimationFrame(viewportResizeFrame.current);
      observer.disconnect();
      visualViewport?.removeEventListener("resize", handleViewportResize);
      window.removeEventListener("resize", handleViewportResize);
      element.removeEventListener("scroll", recordScroll);
    };
  }, [
    scrollRef,
    sessionId,
    enabled,
    isVisible,
    initialPlacementPending,
    isProgrammaticScrollLocked,
    preserveLatestResponseOnResize,
    requestFollow,
  ]);
}
