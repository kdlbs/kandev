export type ScrollMotion = {
  request: () => void;
  cancel: () => void;
  dispose: () => void;
  isRunning: () => boolean;
};

export type VerticalScrollDirection = "up" | "down";

const activeMotions = new WeakMap<HTMLElement, ScrollMotion>();
const EARLIER_SCROLL_KEYS = new Set(["ArrowUp", "PageUp", "Home"]);
const SCROLL_INTENT_THRESHOLD_PX = 6;
const SCROLL_EPSILON_PX = 0.5;
const VERTICAL_OVERFLOW_VALUES = new Set(["auto", "scroll", "overlay"]);

function hasContainedOverscrollY(style: CSSStyleDeclaration): boolean {
  const value = style.overscrollBehaviorY || style.overscrollBehavior;
  return value === "contain" || value === "none";
}

function isScrollableDescendant(
  element: Element,
  direction: VerticalScrollDirection,
): { consumes: boolean; contains: boolean } | null {
  if (!(element instanceof HTMLElement)) return null;
  const style = getComputedStyle(element);
  if (!VERTICAL_OVERFLOW_VALUES.has(style.overflowY)) return null;
  const maxScrollTop = Math.max(0, element.scrollHeight - element.clientHeight);
  if (maxScrollTop <= SCROLL_EPSILON_PX) return null;
  const consumes =
    direction === "up"
      ? element.scrollTop > SCROLL_EPSILON_PX
      : element.scrollTop < maxScrollTop - SCROLL_EPSILON_PX;
  return { consumes, contains: hasContainedOverscrollY(style) };
}

export type NestedScrollInputOwner = "transcript" | "nested" | "nested-edge";

/**
 * Classifies vertical input at the transcript boundary. Only ancestors between
 * the event target and the transcript are considered. A consuming descendant
 * or a contained boundary owns the gesture; otherwise a scrollable descendant
 * is at a chaining edge that may have already consumed the final step.
 */
export function classifyNestedVerticalScrollInput(
  target: EventTarget | null,
  transcript: HTMLElement,
  direction: VerticalScrollDirection,
): NestedScrollInputOwner {
  if (!(target instanceof Element) || target === transcript) return "transcript";
  let hasScrollableDescendant = false;
  let current: Element | null = target;
  while (current && current !== transcript) {
    const result = isScrollableDescendant(current, direction);
    if (result) {
      hasScrollableDescendant = true;
      if (result.consumes || result.contains) return "nested";
    }
    current = current.parentElement;
  }
  return hasScrollableDescendant ? "nested-edge" : "transcript";
}

export function isNestedVerticalScrollInput(
  target: EventTarget | null,
  transcript: HTMLElement,
  direction: VerticalScrollDirection,
): boolean {
  return classifyNestedVerticalScrollInput(target, transcript, direction) === "nested";
}

const NESTED_EDGE_SETTLE_MS = 120;
type PendingNestedEdge = { timer: ReturnType<typeof setTimeout> | null };
type RecordProgrammaticScroll = (scrollTop: number) => void;

/** Passive wheel and touch listeners can observe the nested surface after the
 * browser already applied its final scroll step. Pause only once the transcript
 * itself moves upward, not when the input stops at the nested edge or layout
 * clamping keeps the transcript at its bottom. */
function createNestedEdgeChainingGate(element: HTMLElement, interrupt: () => void) {
  let lastScrollTop = element.scrollTop;
  let pending: PendingNestedEdge | null = null;
  const isAtBottom = () =>
    element.scrollHeight - element.scrollTop - element.clientHeight <= SCROLL_EPSILON_PX;
  const movedUpSinceLastObservation = () =>
    element.scrollTop < lastScrollTop - SCROLL_EPSILON_PX && !isAtBottom();
  const cancelPending = () => {
    if (pending?.timer != null) clearTimeout(pending.timer);
    pending = null;
  };
  const interruptNow = () => {
    cancelPending();
    lastScrollTop = element.scrollTop;
    interrupt();
  };
  const recordProgrammaticScroll: RecordProgrammaticScroll = (scrollTop) => {
    lastScrollTop = scrollTop;
  };
  const onTranscriptScroll = () => {
    const current = element.scrollTop;
    if (pending && movedUpSinceLastObservation()) interruptNow();
    lastScrollTop = current;
  };
  const handleNestedEdge = () => {
    if (movedUpSinceLastObservation()) {
      interruptNow();
      return true;
    }
    cancelPending();
    lastScrollTop = element.scrollTop;
    const entry: PendingNestedEdge = { timer: null };
    pending = entry;
    entry.timer = setTimeout(() => {
      if (pending !== entry) return;
      pending = null;
      if (movedUpSinceLastObservation()) {
        interruptNow();
        return;
      }
      lastScrollTop = element.scrollTop;
    }, NESTED_EDGE_SETTLE_MS);
    return false;
  };
  return {
    onTranscriptScroll,
    handleNestedEdge,
    interruptNow,
    cancelPending,
    recordProgrammaticScroll,
    dispose: cancelPending,
  };
}

function createWheelIntentHandler(
  element: HTMLElement,
  gate: ReturnType<typeof createNestedEdgeChainingGate>,
) {
  return (event: WheelEvent) => {
    if (event.ctrlKey || event.deltaY >= 0) return;
    const owner = classifyNestedVerticalScrollInput(event.target, element, "up");
    if (owner === "nested") return;
    if (owner === "nested-edge") {
      gate.handleNestedEdge();
      return;
    }
    gate.interruptNow();
  };
}

function createTouchIntentHandlers(
  element: HTMLElement,
  gate: ReturnType<typeof createNestedEdgeChainingGate>,
) {
  let touchY: number | undefined;
  const onTouchStart = (event: TouchEvent) => {
    gate.cancelPending();
    touchY = event.touches[0]?.clientY;
  };
  const onTouchEnd = () => {
    touchY = undefined;
  };
  const onTouchMove = (event: TouchEvent) => {
    const y = event.touches[0]?.clientY;
    if (touchY === undefined || y === undefined) return;
    if (y < touchY) {
      touchY = y;
      gate.cancelPending();
      return;
    }
    if (y - touchY < SCROLL_INTENT_THRESHOLD_PX) return;
    const owner = classifyNestedVerticalScrollInput(event.target, element, "up");
    if (owner === "nested") return;
    if (owner === "nested-edge") {
      if (gate.handleNestedEdge()) touchY = undefined;
      return;
    }
    touchY = undefined;
    gate.interruptNow();
  };
  return { onTouchStart, onTouchMove, onTouchEnd };
}

export function cancelChatScrollMotion(element: HTMLElement): void {
  activeMotions.get(element)?.cancel();
}

export function listenForScrollIntent(
  element: HTMLElement,
  interrupt: () => void,
  onProgrammaticScroll?: (record: RecordProgrammaticScroll) => void,
): () => void {
  const gate = createNestedEdgeChainingGate(element, interrupt);
  onProgrammaticScroll?.(gate.recordProgrammaticScroll);
  const onKey = (event: KeyboardEvent) => {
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
    if (
      (EARLIER_SCROLL_KEYS.has(event.key) || (event.key === " " && event.shiftKey)) &&
      classifyNestedVerticalScrollInput(target, element, "up") !== "nested"
    )
      gate.interruptNow();
  };
  const { onPointerDown, onPointerMove, onPointerEnd } = createScrollbarIntentHandlers(
    element,
    gate.interruptNow,
  );
  const { onTouchStart, onTouchMove, onTouchEnd } = createTouchIntentHandlers(element, gate);
  const onWheel = createWheelIntentHandler(element, gate);
  element.addEventListener("wheel", onWheel, { passive: true });
  element.addEventListener("pointerdown", onPointerDown, { passive: true });
  element.addEventListener("pointermove", onPointerMove, { passive: true });
  element.ownerDocument.defaultView?.addEventListener("pointerup", onPointerEnd);
  element.ownerDocument.defaultView?.addEventListener("pointercancel", onPointerEnd);
  element.addEventListener("touchstart", onTouchStart, { passive: true });
  element.addEventListener("touchmove", onTouchMove, { passive: true });
  element.addEventListener("touchend", onTouchEnd);
  element.addEventListener("touchcancel", onTouchEnd);
  element.addEventListener("keydown", onKey);
  element.addEventListener("scroll", gate.onTranscriptScroll, { passive: true });
  return () => {
    gate.dispose();
    element.removeEventListener("wheel", onWheel);
    element.removeEventListener("pointerdown", onPointerDown);
    element.removeEventListener("pointermove", onPointerMove);
    element.ownerDocument.defaultView?.removeEventListener("pointerup", onPointerEnd);
    element.ownerDocument.defaultView?.removeEventListener("pointercancel", onPointerEnd);
    element.removeEventListener("touchstart", onTouchStart);
    element.removeEventListener("touchmove", onTouchMove);
    element.removeEventListener("touchend", onTouchEnd);
    element.removeEventListener("touchcancel", onTouchEnd);
    element.removeEventListener("keydown", onKey);
    element.removeEventListener("scroll", gate.onTranscriptScroll);
  };
}

function createScrollbarIntentHandlers(element: HTMLElement, interrupt: () => void) {
  let scrollbarPointerId: number | null = null;
  let scrollbarPointerY: number | undefined;
  const clearScrollbarPointer = () => {
    scrollbarPointerId = null;
    scrollbarPointerY = undefined;
  };
  const onPointerDown = (event: PointerEvent) => {
    clearScrollbarPointer();
    if (event.target !== element || element.offsetWidth <= element.clientWidth) return;
    const bounds = element.getBoundingClientRect();
    const contentLeft = bounds.left + element.clientLeft;
    const contentRight = contentLeft + element.clientWidth;
    if (event.clientX >= contentLeft && event.clientX < contentRight) return;
    const maxScrollTop = Math.max(0, element.scrollHeight - element.clientHeight);
    if (maxScrollTop <= 0) return;
    const thumbHeight = (element.clientHeight * element.clientHeight) / element.scrollHeight;
    const thumbTravel = Math.max(0, element.clientHeight - thumbHeight);
    const thumbTop =
      bounds.top + element.clientTop + (element.scrollTop / maxScrollTop) * thumbTravel;
    if (event.clientY < thumbTop) {
      interrupt();
      return;
    }
    if (event.clientY <= thumbTop + thumbHeight) {
      scrollbarPointerId = event.pointerId;
      scrollbarPointerY = event.clientY;
    }
  };
  const onPointerMove = (event: PointerEvent) => {
    if (scrollbarPointerId !== event.pointerId || scrollbarPointerY === undefined) return;
    const movingUp = scrollbarPointerY - event.clientY >= SCROLL_INTENT_THRESHOLD_PX;
    scrollbarPointerY = event.clientY;
    if (movingUp) {
      clearScrollbarPointer();
      interrupt();
    }
  };
  const onPointerEnd = (event: PointerEvent) => {
    if (scrollbarPointerId === event.pointerId) clearScrollbarPointer();
  };
  return { onPointerDown, onPointerMove, onPointerEnd };
}

/** Geometry is read in frames, never in the message commit that requests follow. */
export function createChatScrollMotion(
  element: HTMLElement,
  canFollow: () => boolean,
  onInterrupt: () => void,
): ScrollMotion {
  let frame: number | null = null;
  let target = -1;
  let start = 0;
  let startedAt = 0;
  let previousFrameAt = 0;
  let disposed = false;
  const cancel = () => {
    if (frame !== null) cancelAnimationFrame(frame);
    frame = null;
    target = -1;
  };
  const tick = (time: number) => {
    frame = null;
    if (!canFollow() || disposed) {
      target = -1;
      return;
    }
    const nextTarget = Math.max(0, element.scrollHeight - element.clientHeight);
    if (nextTarget !== target) {
      // Retarget from the previous frame so uninterrupted growth still advances.
      startedAt = target === -1 ? time : previousFrameAt;
      target = nextTarget;
      start = element.scrollTop;
    }
    previousFrameAt = time;
    const progress = Math.min(1, (time - startedAt) / 180);
    const next = start + (target - start) * (1 - (1 - progress) ** 3);
    element.scrollTop = Math.abs(target - next) < 0.5 ? target : next;
    const settledTop = element.scrollTop;
    recordProgrammaticScroll?.(settledTop);
    if (Math.abs(settledTop - target) <= 1 || progress >= 1) target = -1;
    else frame = requestAnimationFrame(tick);
  };
  const interrupt = () => {
    cancel();
    onInterrupt();
  };
  let recordProgrammaticScroll: RecordProgrammaticScroll | undefined;
  const removeListeners = listenForScrollIntent(element, interrupt, (record) => {
    recordProgrammaticScroll = record;
  });
  const motion: ScrollMotion = {
    request: () => {
      if (!disposed && frame === null && canFollow()) frame = requestAnimationFrame(tick);
    },
    cancel,
    isRunning: () => frame !== null,
    dispose: () => {
      disposed = true;
      cancel();
      removeListeners();
      if (activeMotions.get(element) === motion) activeMotions.delete(element);
    },
  };
  activeMotions.set(element, motion);
  return motion;
}
