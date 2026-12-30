/* eslint-disable max-lines -- native scroll behavior and regression cases share one harness. */
import { SessionPanelContent } from "@kandev/ui/pannel-session";
import { useCallback, useLayoutEffect, useRef, useState, type ReactNode, type Ref } from "react";
import { act, cleanup, fireEvent, render, screen } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import type { Message } from "@/lib/types/http";
import type { RenderItem } from "@/hooks/use-processed-messages";

const sharedSentinelCalls = vi.hoisted(() => [] as unknown[][]);
const sharedSentinelUserGesture = vi.hoisted(() => vi.fn());
const sharedSentinelRetry = vi.hoisted(() => vi.fn());
const sharedSentinelRecheck = vi.hoisted(() => vi.fn());
const transcriptScrollTopBySessionId = vi.hoisted(() => new Map<string, number>());
const sharedLatestVisibilityChange = vi.hoisted(() => vi.fn());
const transcriptScrollTopWrites = vi.hoisted(() =>
  vi.fn((sessionId: string, scrollTop: number) => {
    transcriptScrollTopBySessionId.set(sessionId, scrollTop);
  }),
);
const mockDockviewListeners = vi.hoisted(() => new Set<(state: unknown) => void>());
function notifyMockDockviewListeners() {
  for (const listener of mockDockviewListeners) listener(mockDockviewState);
}
const mockDockviewState = vi.hoisted(
  () =>
    ({
      pendingChatScrollTop: null as {
        scrollTop: number;
        sessionId: string | null;
        token: number;
      } | null,
      completedChatScrollRestore: null as { sessionId: string | null; token: number } | null,
      pendingChatInitialPlacement: null,
      isRestoringLayout: false,
      scrollTarget: null,
      completePendingChatInitialPlacement: vi.fn((token: number) => {
        if (mockDockviewState.pendingChatInitialPlacement?.token === token) {
          mockDockviewState.pendingChatInitialPlacement = null;
        }
      }),
      setPendingChatScrollTop: vi.fn(
        (pending: { scrollTop: number; sessionId: string | null; token: number }) => {
          mockDockviewState.pendingChatScrollTop = pending;
          mockDockviewState.completedChatScrollRestore = null;
          notifyMockDockviewListeners();
        },
      ),
      completePendingChatScrollTop: vi.fn((token: number, applied: boolean) => {
        const pending = mockDockviewState.pendingChatScrollTop;
        if (!pending || pending.token !== token) return;
        mockDockviewState.pendingChatScrollTop = null;
        mockDockviewState.completedChatScrollRestore = applied
          ? { sessionId: pending.sessionId, token }
          : null;
        notifyMockDockviewListeners();
      }),
    }) as {
      pendingChatScrollTop: {
        scrollTop: number;
        sessionId: string | null;
        token: number;
      } | null;
      completedChatScrollRestore: { sessionId: string | null; token: number } | null;
      pendingChatInitialPlacement: { sessionId: string; token: number } | null;
      isRestoringLayout: boolean;
      scrollTarget: { sessionId: string } | null;
      completePendingChatInitialPlacement: ReturnType<typeof vi.fn>;
      setPendingChatScrollTop: ReturnType<typeof vi.fn>;
      completePendingChatScrollTop: ReturnType<typeof vi.fn>;
    },
);

vi.mock("@/hooks/use-lazy-load-sentinel", () => ({
  useLazyLoadSentinel: (...args: unknown[]) => {
    sharedSentinelCalls.push(args);
    return {
      sentinelRef: () => {},
      onUserGesture: sharedSentinelUserGesture,
      retry: sharedSentinelRetry,
      recheck: sharedSentinelRecheck,
    };
  },
}));

vi.mock("@/lib/state/dockview-store", () => ({
  useDockviewStore: Object.assign(
    (selector: (state: typeof mockDockviewState) => unknown) => selector(mockDockviewState),
    {
      getState: () => mockDockviewState,
      subscribe: (listener: (state: typeof mockDockviewState) => void) => {
        const callback = listener as (state: unknown) => void;
        mockDockviewListeners.add(callback);
        return () => mockDockviewListeners.delete(callback);
      },
    },
  ),
}));

vi.mock("@/components/state-provider", () => ({
  useAppStoreApi: () => ({
    getState: () => ({
      setTranscriptScrollTop: transcriptScrollTopWrites,
      transcriptAutoScroll: {
        scrollTopBySessionId: Object.fromEntries(transcriptScrollTopBySessionId),
      },
    }),
  }),
}));

vi.mock("react-i18next", () => ({
  useTranslation: () => ({ t: (key: string) => key }),
}));

import {
  shouldRenderTurnChangeFallback,
  shouldShowTurnChangedFiles,
  hasTimedCompletedTail,
  TranscriptReadingAnchorBoundary,
  turnChangeFallbackIndex,
  useScrollToDividerOrBottom,
  wrapCompletedRows,
} from "./message-list-native";
import { useTranscriptEdgeTracking } from "./message-list-native";
import { getItemKey, type LastPromptEdge } from "./message-list-shared";
import { preserveChatScrollDuringLayout } from "@/lib/state/dockview-scroll-preserve";
import {
  isElementInPreloadRegion,
  resolvePaginationStopReason,
  TRANSCRIPT_SENTINEL_ROOT_MARGIN,
  useAutoScroll,
  useNativeScrollManagement,
  useScrollToMessage,
} from "./message-list-native-scroll";

const DIVIDER_KEY = "m2";
const DIVIDER_SCROLL_CONTAINER_TEST_ID = "divider-scroll-container";
const SCROLL_TO_MESSAGE_ROOT = "scroll-to-message-root";
const MISSING_SCROLL_CONTAINER_ERROR = "scroll container did not render";
const TARGET_MESSAGE_ID = "target";
const HANDLE_RENDER_ERROR = "handle did not render";
const HARNESS_RENDER_ERROR = "harness did not render";
const NATIVE_NAVIGATION_TARGET = "navigation-target";
const NATIVE_NAVIGATION_SELECTOR = "#msg-navigation-target";
const NATIVE_SCROLL_MANAGEMENT_TEST_ID = "native-scroll-management-container";
const AUTO_SCROLL_CONTAINER_TEST_ID = "auto-scroll-container";
const CACHED_MESSAGE_ID = "cached-message";
const SETTLED_MESSAGE_ID = "settled-message";
const LATEST_MESSAGE_ID = "latest-message";
const TEST_MESSAGES = [{} as Message];
/** Always returns false: the harness never locks programmatic scrolling. */
const NEVER_LOCKED = () => false;

function StatefulDisclosure() {
  const [expanded, setExpanded] = useState(false);
  return (
    <button
      type="button"
      data-testid="nested-output"
      aria-expanded={expanded}
      onClick={() => setExpanded(true)}
    >
      output
    </button>
  );
}

describe("completed turn row placement", () => {
  it("keeps nested expanded output focused when a completed summary appears", () => {
    const items = [
      { type: "message", message: { id: "prompt" } as Message },
      { type: "message", message: { id: "read" } as Message },
      { type: "message", message: { id: "reply" } as Message },
    ] as RenderItem[];
    const rows = items.map((item, index) => (
      <div key={getItemKey(item)}>{index === 1 ? <StatefulDisclosure /> : index}</div>
    ));
    let canHoldPosition = true;
    const openByKey = new Map<string, boolean>();
    const options = {
      sessionId: "session-1",
      dividerBeforeItemKey: null,
      inspected: () => false,
      canHoldReadingPosition: () => canHoldPosition,
      openByKey,
      onOpenChange: (key: string, open: boolean) => openByKey.set(key, open),
    };
    const view = render(<>{wrapCompletedRows(rows, items, new Map(), options)}</>);
    const output = screen.getByTestId("nested-output");
    fireEvent.click(output);
    output.focus();

    const spans = new Map([[1, { id: "turn-1", end: 2, seconds: null }]]);
    view.rerender(<>{wrapCompletedRows(rows, items, spans, options)}</>);
    canHoldPosition = false;
    view.rerender(<>{wrapCompletedRows(rows, items, spans, options)}</>);

    expect(view.container.querySelector('[data-testid="nested-output"]')).toBe(output);
    expect(output.getAttribute("aria-expanded")).toBe("true");
    expect(document.activeElement).toBe(output);
  });

  it("keeps an initially closed turn closed when reading position changes", () => {
    const items = [
      { type: "message", message: { id: "prompt" } as Message },
      { type: "message", message: { id: "read" } as Message },
      { type: "message", message: { id: "reply" } as Message },
    ] as RenderItem[];
    const rows = items.map((item, index) => (
      <div key={getItemKey(item)}>{index === 1 ? <StatefulDisclosure /> : index}</div>
    ));
    let canHoldPosition = false;
    const openByKey = new Map<string, boolean>();
    const options = {
      sessionId: "session-1",
      dividerBeforeItemKey: null,
      inspected: () => false,
      canHoldReadingPosition: () => canHoldPosition,
      openByKey,
      onOpenChange: (key: string, open: boolean) => openByKey.set(key, open),
    };
    const view = render(<>{wrapCompletedRows(rows, items, new Map(), options)}</>);
    const output = screen.getByTestId("nested-output");
    fireEvent.click(output);

    const spans = new Map([[1, { id: "turn-1", end: 2, seconds: null }]]);
    view.rerender(<>{wrapCompletedRows(rows, items, spans, options)}</>);
    expect(output.parentElement?.hasAttribute("hidden")).toBe(true);
    canHoldPosition = true;
    view.rerender(<>{wrapCompletedRows(rows, items, spans, options)}</>);
    expect(output.parentElement?.hasAttribute("hidden")).toBe(true);

    fireEvent.click(screen.getByTestId("completed-turn-toggle"));
    view.rerender(<>{wrapCompletedRows(rows, items, spans, options)}</>);
    expect(output.parentElement?.hasAttribute("hidden")).toBe(false);
    expect(output.getAttribute("aria-expanded")).toBe("true");
  });
});

describe("completed turn footer duration", () => {
  it("hides the footer duration only when a timed summary reaches the transcript tail", () => {
    expect(hasTimedCompletedTail([{ id: "turn-1", end: 2, seconds: null }], 3)).toBe(false);
    expect(hasTimedCompletedTail([{ id: "turn-1", end: 2, seconds: 0 }], 3)).toBe(true);
    expect(hasTimedCompletedTail([{ id: "turn-1", end: 1, seconds: 12 }], 3)).toBe(false);
  });
});

describe("turn change transcript fallback placement", () => {
  it("does not render a fallback before user settings load", () => {
    expect(shouldRenderTurnChangeFallback(undefined, messageItems, false, false)).toBe(false);
    expect(shouldShowTurnChangedFiles(false, true)).toBe(false);
    expect(shouldShowTurnChangedFiles(true, true)).toBe(true);
    expect(shouldShowTurnChangedFiles(true, false)).toBe(false);
  });

  const messageItems = [
    {
      type: "message",
      message: { id: "reply-1", turn_id: "turn-1", created_at: "2026-10-08T10:00:00Z" } as Message,
    },
    {
      type: "message",
      message: { id: "tool-2", turn_id: "turn-2", created_at: "2026-10-08T10:02:00Z" } as Message,
    },
    {
      type: "message",
      message: { id: "reply-2", turn_id: "turn-2", created_at: "2026-10-08T10:03:00Z" } as Message,
    },
  ] as RenderItem[];

  it("keeps cards under their own final replies when multiple turns are loaded", () => {
    expect(shouldRenderTurnChangeFallback("reply-1", messageItems, true)).toBe(false);
    expect(shouldRenderTurnChangeFallback("reply-2", messageItems, false)).toBe(false);
    expect(turnChangeFallbackIndex(messageItems, "turn-2")).toBe(2);
  });

  it("waits for older pages before treating a missing anchor as a no-reply terminal row", () => {
    expect(shouldRenderTurnChangeFallback("reply-old", messageItems, true)).toBe(false);
    expect(shouldRenderTurnChangeFallback(undefined, messageItems, true)).toBe(false);
    expect(shouldRenderTurnChangeFallback(undefined, messageItems, false)).toBe(true);
  });

  it("places a cancellation fallback at its chronological turn row", () => {
    expect(turnChangeFallbackIndex(messageItems, "cancelled-turn", "2026-10-08T10:02:30Z")).toBe(1);
    expect(turnChangeFallbackIndex(messageItems, "turn-2")).toBe(2);
  });

  it("ignores calendar-invalid wire timestamps when placing fallback cards", () => {
    const malformedMessageItems = [
      {
        type: "message",
        message: {
          id: "before",
          turn_id: "turn-before",
          created_at: "2026-02-28T10:00:00Z",
        } as Message,
      },
      {
        type: "message",
        message: {
          id: "malformed",
          turn_id: "turn-malformed",
          created_at: "2026-02-30T10:00:00Z",
        } as Message,
      },
      {
        type: "message",
        message: {
          id: "after",
          turn_id: "turn-after",
          created_at: "2026-03-05T10:00:00Z",
        } as Message,
      },
    ] as RenderItem[];

    expect(
      turnChangeFallbackIndex(malformedMessageItems, "cancelled", "2026-03-03T10:00:00Z"),
    ).toBe(0);
    expect(turnChangeFallbackIndex(messageItems, "invalid-terminal", "2026-02-30T10:02:30Z")).toBe(
      2,
    );
  });
});

function touchEvent(type: "touchstart" | "touchmove", clientY: number): TouchEvent {
  const event = new Event(type) as TouchEvent;
  Object.defineProperty(event, "touches", { value: [{ clientY }] });
  return event;
}

/** Renders a scroll container wired to useScrollToDividerOrBottom with mocked divider geometry. */
function Harness({
  itemCount,
  anchoredBarOffsetPx,
  dividerKey = DIVIDER_KEY,
  onDividerScroll,
  scrollLayoutKey = "initial",
  dividerDocumentTop = 250,
  isVisible = true,
  scrollHeight = 0,
  enabled = true,
  sessionId = null,
  isProgrammaticScrollLocked = NEVER_LOCKED,
}: {
  itemCount: number;
  anchoredBarOffsetPx: number;
  dividerKey?: string | null;
  onDividerScroll?: () => void;
  scrollLayoutKey?: string;
  dividerDocumentTop?: number;
  isVisible?: boolean;
  scrollHeight?: number;
  enabled?: boolean;
  sessionId?: string | null;
  isProgrammaticScrollLocked?: () => boolean;
}) {
  const scrollRef = useRef<HTMLDivElement>(null);
  useLayoutEffect(() => {
    const scrollContainer = scrollRef.current;
    if (!scrollContainer) return;
    Object.defineProperty(scrollContainer, "scrollHeight", {
      configurable: true,
      value: scrollHeight,
    });
    Object.defineProperty(scrollContainer, "getBoundingClientRect", {
      configurable: true,
      value: () => createRect(100, 400),
    });
    const divider = scrollContainer.querySelector<HTMLElement>(`[id="msg-${DIVIDER_KEY}"]`);
    if (!divider) return;
    Object.defineProperty(divider, "getBoundingClientRect", {
      configurable: true,
      value: () => createRect(dividerDocumentTop - scrollContainer.scrollTop, 20),
    });
  }, [dividerDocumentTop]);
  const scrollOptions = {
    onDividerScroll,
    scrollLayoutKey,
    enabled,
    sessionId,
    isProgrammaticScrollLocked,
    isVisible,
  } as Parameters<typeof useScrollToDividerOrBottom>[4];
  useScrollToDividerOrBottom(scrollRef, itemCount, dividerKey, anchoredBarOffsetPx, scrollOptions);
  return (
    <div ref={scrollRef} data-testid={DIVIDER_SCROLL_CONTAINER_TEST_ID}>
      <div id="msg-m1" />
      <div id={`msg-${DIVIDER_KEY}`} />
    </div>
  );
}

/** Builds a DOMRect-like object positioned at the given top with the given height. */
function createRect(top: number, height: number): DOMRect {
  return {
    x: 0,
    y: top,
    top,
    bottom: top + height,
    left: 0,
    right: 100,
    width: 100,
    height,
    toJSON: () => ({}),
  } as DOMRect;
}

/** Renders a scroll container running useAutoScroll and exposes its markNotNearBottom callback. */
function AutoScrollHarness({
  isWorking,
  hasUnreadDivider,
  messages = TEST_MESSAGES,
  markRef,
  enabled = true,
  motionEnabled = false,
  isVisible = true,
  sessionId = null,
  metrics,
  initialPlacementPending = false,
}: {
  isWorking: boolean;
  hasUnreadDivider: boolean;
  messages?: Message[];
  markRef?: { current?: () => void };
  enabled?: boolean;
  motionEnabled?: boolean;
  isVisible?: boolean;
  sessionId?: string | null;
  metrics?: NativeScrollMetrics;
  initialPlacementPending?: boolean;
}) {
  const scrollRef = useRef<HTMLDivElement>(null);
  useNativeScrollMetrics(scrollRef, metrics);
  const useAutoScrollWithVisibility = useAutoScroll as unknown as (
    params: Parameters<typeof useAutoScroll>[0] & { isVisible: boolean },
  ) => ReturnType<typeof useAutoScroll>;
  const { markNotNearBottom } = useAutoScrollWithVisibility({
    scrollRef,
    messages,
    isWorking,
    sessionId,
    enabled,
    motionEnabled,
    initialPlacementPending,
    hasUnreadDivider,
    isProgrammaticScrollLocked: NEVER_LOCKED,
    isVisible,
  });
  if (markRef) markRef.current = markNotNearBottom;
  return (
    <div ref={scrollRef} data-testid={AUTO_SCROLL_CONTAINER_TEST_ID}>
      <div data-chat-content />
    </div>
  );
}

/** Stubs scrollHeight (1000) and clientHeight (400) onto an element. */
function setScrollMetrics(element: HTMLElement) {
  Object.defineProperty(element, "scrollHeight", { configurable: true, value: 1000 });
  Object.defineProperty(element, "clientHeight", { configurable: true, value: 400 });
}

afterEach(() => {
  cleanup();
  mockDockviewState.pendingChatScrollTop = null;
  mockDockviewState.completedChatScrollRestore = null;
  mockDockviewState.pendingChatInitialPlacement = null;
  mockDockviewState.isRestoringLayout = false;
  mockDockviewState.scrollTarget = null;
  mockDockviewState.completePendingChatInitialPlacement.mockClear();
  mockDockviewState.setPendingChatScrollTop.mockClear();
  mockDockviewState.completePendingChatScrollTop.mockClear();
  mockDockviewListeners.clear();
  sharedSentinelCalls.length = 0;
  sharedSentinelUserGesture.mockReset();
  sharedSentinelRetry.mockReset();
  sharedSentinelRecheck.mockReset();
  transcriptScrollTopBySessionId.clear();
  transcriptScrollTopWrites.mockClear();
  vi.restoreAllMocks();
});

function transcriptMessage(id: string): RenderItem {
  return { type: "message", message: { id } as Message };
}

function setOptionalRef<T>(ref: { current: T } | undefined, value: T) {
  if (ref) ref.current = value;
}

function transcriptActivity(id: string, turnId = id): RenderItem {
  return { type: "turn_group", id, turnId, messages: [] };
}

type NativeScrollMetrics = {
  scrollHeight: number;
  scrollTop: number;
  clientHeight: number;
};

function useNativeScrollMetrics(
  scrollRef: { current: HTMLDivElement | null },
  metrics?: NativeScrollMetrics,
  clampScrollTop = false,
) {
  useLayoutEffect(() => {
    const element = scrollRef.current;
    if (!element || !metrics) return;
    Object.defineProperties(element, {
      scrollHeight: { configurable: true, get: () => metrics.scrollHeight },
      clientHeight: { configurable: true, get: () => metrics.clientHeight },
      scrollTop: {
        configurable: true,
        get: () => metrics.scrollTop,
        set: (value: number) => {
          metrics.scrollTop = clampScrollTop
            ? Math.max(0, Math.min(value, metrics.scrollHeight - metrics.clientHeight))
            : value;
        },
      },
    });
  }, [clampScrollTop, metrics, scrollRef]);
}

function useNativeScrollHarnessPlacement({
  scrollRef,
  items,
  sessionId,
  dividerBeforeItemKey,
  enabled,
  includeDividerPlacement,
  isProgrammaticScrollLocked,
  isVisible,
  historyRefreshPending,
  onDividerScroll,
  claimReaderPosition,
  isReaderPositionClaimed,
}: {
  scrollRef: { current: HTMLDivElement | null };
  items: RenderItem[];
  sessionId: string | null;
  dividerBeforeItemKey: string | null;
  enabled: boolean;
  includeDividerPlacement: boolean;
  isProgrammaticScrollLocked: () => boolean;
  isVisible: boolean;
  historyRefreshPending: boolean;
  onDividerScroll: () => void;
  claimReaderPosition: () => void;
  isReaderPositionClaimed: () => boolean;
}) {
  useScrollToDividerOrBottom(
    scrollRef,
    includeDividerPlacement ? items.length : 0,
    dividerBeforeItemKey,
    0,
    {
      enabled,
      sessionId,
      isProgrammaticScrollLocked,
      isVisible,
      historyRefreshPending,
      onDividerScroll,
      onUserScrollIntent: includeDividerPlacement ? claimReaderPosition : undefined,
      isReaderPositionClaimed: includeDividerPlacement ? isReaderPositionClaimed : undefined,
    },
  );
}

function interruptActivation(mode: string, root: Element, metrics: NativeScrollMetrics) {
  const interrupted = ["interrupt", "thumb", "key"].includes(mode);
  if (interrupted) {
    if (mode === "interrupt") fireEvent.wheel(root, { deltaY: -30 });
    if (mode === "thumb") fireEvent.pointerDown(root);
    if (mode === "key") fireEvent.keyDown(root, { key: "ArrowUp" });
    metrics.scrollTop -= 30;
    fireEvent.scroll(root);
  }
  return interrupted;
}

const SECOND_RETURN = "two returns";
function activationScrollTop(mode: string) {
  if (mode === "target") return 0;
  if (mode === "paused unread" || mode === "paused") return 970;
  if (mode === "disabled") return 1000;
  return 1600;
}

function activationPanel(mode: string, metrics: NativeScrollMetrics) {
  const items = [transcriptMessage("tab")];
  const messages: Message[] = [];
  const inspectRef = { current: null } as {
    current: ReturnType<typeof useNativeScrollManagement>["pauseForInspection"] | null;
  };
  const latestRef: { current: (() => boolean) | null } = { current: null };
  const panel = (visible: boolean, refreshing = false) => (
    <NativeScrollManagementHarness
      realPanel
      messages={refreshing ? [{ id: "missed" } as Message] : messages}
      historyRefreshPending={refreshing}
      items={items}
      sessionId="tab"
      metrics={metrics}
      clampScrollTop
      inspectRef={inspectRef}
      latestRef={latestRef}
      includeDividerPlacement={mode.endsWith("unread")}
      dividerBeforeItemKey={
        mode.endsWith("unread") && metrics.scrollHeight === 2000 ? "boundary" : null
      }
      hasUnreadDivider={mode.endsWith("unread") && metrics.scrollHeight === 2000}
      enabled={mode !== "disabled"}
      isVisible={visible}
    />
  );
  return { panel, latestRef, inspectRef };
}

function prepareReader(
  mode: string,
  metrics: NativeScrollMetrics,
  root: Element,
  latestRef: NonNullable<NativeHarnessProps["latestRef"]>,
) {
  metrics.scrollTop = 1000;
  if (mode.startsWith("paused")) {
    fireEvent.wheel(root, { deltaY: -30 });
    metrics.scrollTop = 970;
  }
  if (mode === "claimed unread")
    act(() => {
      latestRef.current?.();
    });
  if (mode === "disabled") fireEvent.wheel(root, { deltaY: 10 });
  fireEvent.scroll(root);
}

function panelFrames() {
  const frames: FrameRequestCallback[] = [];
  const observers = new Map<ResizeObserverCallback, Set<Element>>();
  vi.stubGlobal(
    "ResizeObserver",
    class {
      nodes = new Set<Element>();
      constructor(private callback: ResizeObserverCallback) {
        observers.set(callback, this.nodes);
      }
      observe(el: Element) {
        this.nodes.add(el);
      }
      unobserve(el: Element) {
        this.nodes.delete(el);
      }
      disconnect() {
        observers.delete(this.callback);
      }
    },
  );
  vi.stubGlobal("requestAnimationFrame", (frame: FrameRequestCallback) => frames.push(frame));
  const tick = () =>
    act(() => {
      for (const frame of frames.splice(0)) frame(0);
    });
  const resize = (root: Element, metrics: NativeScrollMetrics, height: number) =>
    act(() => {
      metrics.clientHeight = height;
      const entry = {
        target: root,
        contentRect: { width: 400, height },
      } as ResizeObserverEntry;
      // An observer registered by a callback belongs to the next delivery.
      const currentObservers = [...observers];
      for (const [notify, nodes] of currentObservers)
        if (nodes.has(root)) notify([entry], {} as ResizeObserver);
    });

  return { tick, emit: resize };
}

function NativeScrollHarnessContent({
  realPanel,
  scrollRef,
  sentinelRef,
  sessionId,
  dividerBeforeItemKey,
}: {
  realPanel?: boolean;
  scrollRef: Ref<HTMLDivElement>;
  sentinelRef: Ref<HTMLDivElement>;
  sessionId: string | null;
  dividerBeforeItemKey: string | null;
}) {
  if (realPanel)
    return (
      <SessionPanelContent restoreScroll={false} ref={scrollRef}>
        <div ref={sentinelRef} />
        {dividerBeforeItemKey && <div id={`msg-${dividerBeforeItemKey}`} />}
      </SessionPanelContent>
    );
  return (
    <div
      className="chat-message-list"
      data-session-id={sessionId ?? undefined}
      data-testid={NATIVE_SCROLL_MANAGEMENT_TEST_ID}
      ref={scrollRef}
      tabIndex={-1}
    >
      <div ref={sentinelRef} />
      {dividerBeforeItemKey ? <div id={`msg-${dividerBeforeItemKey}`} /> : null}
      <div id="msg-navigation-target" />
    </div>
  );
}

type NativeHarnessProps = {
  items: RenderItem[];
  messages?: Message[];
  metrics?: NativeScrollMetrics;
  loadMore?: () => Promise<number>;
  sessionId?: string | null;
  isLoadingMore?: boolean;
  recoveryRef?: { current: boolean };
  isVisible?: boolean;
  enabled?: boolean;
  historyRefreshPending?: boolean;
  hasUnreadDivider?: boolean;
  hasMore?: boolean;
  latestRef?: { current: (() => boolean) | null };
  scrollToMessageRef?: {
    current: ((messageId: string, options?: { align?: "start" | "center" }) => boolean) | null;
  };
  programmaticLockRef?: { current: (() => boolean) | null };
  isWorking?: boolean;
  inspectRef?: {
    current: ReturnType<typeof useNativeScrollManagement>["pauseForInspection"] | null;
  };
  realPanel?: boolean;
  clampScrollTop?: boolean;
  includeDividerPlacement?: boolean;
  dividerBeforeItemKey?: string | null;
  motionEnabled?: boolean;
  readerClaimRef?: { current: (() => void) | null };
  internalScrollRef?: { current: ((scrollTop: number) => void) | null };
};

function NativeScrollManagementHarness({
  inspectRef,
  realPanel,
  items,
  messages = [],
  metrics,
  loadMore = async () => 0,
  sessionId = null,
  isLoadingMore = false,
  recoveryRef,
  isVisible = true,
  enabled = false,
  historyRefreshPending = false,
  hasUnreadDivider = false,
  hasMore = true,
  latestRef,
  scrollToMessageRef,
  programmaticLockRef,
  isWorking = false,
  clampScrollTop = false,
  includeDividerPlacement = false,
  dividerBeforeItemKey = null,
  motionEnabled = false,
  readerClaimRef,
  internalScrollRef,
}: NativeHarnessProps) {
  const scrollRef = useRef<HTMLDivElement>(null);
  useNativeScrollMetrics(scrollRef, metrics, clampScrollTop);
  const {
    sentinelRef,
    showRecovery,
    scrollToLatest,
    handleScrollToMessage,
    claimReaderPosition,
    isReaderPositionClaimed,
    isProgrammaticScrollLocked,
    markNotNearBottom,
    pauseForInspection,
    noteInternalTranscriptScroll,
  } = useNativeScrollManagement({
    scrollRef,
    items,
    messages,
    isWorking,
    sessionId,
    enabled,
    hasUnreadDivider,
    messagesLoading: false,
    hasMore,
    isLoadingMore,
    loadMore,
    isVisible,
    historyRefreshPending,
    motionEnabled,
  });
  useNativeScrollHarnessPlacement({
    scrollRef,
    items,
    sessionId,
    dividerBeforeItemKey,
    enabled,
    includeDividerPlacement,
    isProgrammaticScrollLocked,
    isVisible,
    historyRefreshPending,
    onDividerScroll: markNotNearBottom,
    claimReaderPosition,
    isReaderPositionClaimed,
  });
  setOptionalRef(inspectRef, pauseForInspection);
  setOptionalRef(latestRef, scrollToLatest);
  setOptionalRef(scrollToMessageRef, handleScrollToMessage);
  setOptionalRef(programmaticLockRef, isProgrammaticScrollLocked);
  setOptionalRef(recoveryRef, showRecovery);
  setOptionalRef(readerClaimRef, claimReaderPosition);
  setOptionalRef(internalScrollRef, noteInternalTranscriptScroll);
  const contentProps = { realPanel, scrollRef, sentinelRef, sessionId, dividerBeforeItemKey };
  return <NativeScrollHarnessContent {...contentProps} />;
}

function retainedStartFixture(motionEnabled = false) {
  const frames: FrameRequestCallback[] = [];
  vi.stubGlobal("requestAnimationFrame", (frame: FrameRequestCallback) => {
    frames.push(frame);
    return frames.length;
  });
  vi.stubGlobal("cancelAnimationFrame", () => {});
  const geometry = { documentTop: 120, margin: 92 };
  const metrics = { scrollHeight: 416, scrollTop: 0, clientHeight: 400 };
  const scrollToMessageRef: NonNullable<
    Parameters<typeof NativeScrollManagementHarness>[0]["scrollToMessageRef"]
  > = { current: null };
  const latestRef = { current: null as (() => boolean) | null };
  const readerClaimRef = { current: null as (() => void) | null };
  const programmaticLockRef = { current: null as (() => boolean) | null };
  const props = {
    items: [transcriptMessage(NATIVE_NAVIGATION_TARGET)],
    metrics,
    motionEnabled,
    sessionId: "retained-session",
    scrollToMessageRef,
    latestRef,
    readerClaimRef,
    programmaticLockRef,
    clampScrollTop: true,
    includeDividerPlacement: true,
  };
  const view = render(<NativeScrollManagementHarness {...props} />);
  const root = view.container.querySelector<HTMLElement>(
    `[data-testid="${NATIVE_SCROLL_MANAGEMENT_TEST_ID}"]`,
  )!;
  const row = root.querySelector<HTMLElement>(NATIVE_NAVIGATION_SELECTOR)!;
  Object.defineProperty(root, "getBoundingClientRect", { value: () => createRect(80, 400) });
  Object.defineProperty(row, "getBoundingClientRect", {
    value: () => createRect(80 + geometry.documentTop - metrics.scrollTop, 20),
  });
  vi.spyOn(window, "getComputedStyle").mockImplementation(
    () => ({ scrollMarginTop: `${geometry.margin}px` }) as CSSStyleDeclaration,
  );
  vi.spyOn(row, "scrollIntoView").mockImplementation(() => {
    root.scrollTop = geometry.documentTop - geometry.margin;
  });
  const flushFrames = (limit = 6) => {
    for (let i = 0; i < limit && frames.length; i++) frames.shift()!(i);
  };
  const jump = () =>
    act(() => {
      expect(scrollToMessageRef.current?.(NATIVE_NAVIGATION_TARGET, { align: "start" })).toBe(true);
      flushFrames();
      root.dispatchEvent(new Event("scroll"));
      root.dispatchEvent(new Event("scrollend"));
      vi.advanceTimersByTime(300);
    });
  const prepend = (sessionId = props.sessionId) => {
    geometry.documentTop += 500;
    metrics.scrollHeight += 600;
    props.items = [transcriptMessage(`older-${geometry.documentTop}`), ...props.items];
    view.rerender(<NativeScrollManagementHarness {...props} sessionId={sessionId} />);
  };
  return {
    ...view,
    root,
    row,
    metrics,
    geometry,
    jump,
    flushFrames,
    prepend,
    props,
    latestRef,
    readerClaimRef,
    scrollToMessageRef,
    programmaticLockRef,
  };
}

// @covers AC-UI-PINNED-PROMPT-AVAILABILITY-001.2, .7, .8
describe("retained start target", () => {
  beforeEach(() => vi.useFakeTimers({ toFake: ["setTimeout", "clearTimeout"] }));
  afterEach(() => vi.useRealTimers());
  it.each([false, true])(
    "retains start alignment after guard release and successive delayed prepends (motion=%s)",
    (motion) => {
      const fixture = retainedStartFixture(motion);
      fixture.jump();
      expect(fixture.programmaticLockRef.current?.()).toBe(false);
      expect(fixture.metrics.scrollTop).toBe(16); // Nearest reachable initial landing.
      fixture.prepend();
      expect(
        fixture.row.getBoundingClientRect().top - fixture.root.getBoundingClientRect().top,
      ).toBe(92);
      fixture.geometry.margin = 110;
      fixture.prepend();
      expect(
        fixture.row.getBoundingClientRect().top - fixture.root.getBoundingClientRect().top,
      ).toBe(110);
    },
  );

  it.each(["wheel", "keyboard", "touch", "claim"])(
    "yields to existing %s reader intent before prepend",
    (intent) => {
      const fixture = retainedStartFixture();
      fixture.jump();
      act(() => {
        if (intent === "wheel") fixture.root.dispatchEvent(new WheelEvent("wheel", { deltaY: -1 }));
        if (intent === "keyboard")
          fixture.root.dispatchEvent(
            new KeyboardEvent("keydown", { key: "PageUp", bubbles: true }),
          );
        if (intent === "touch") {
          fixture.root.dispatchEvent(touchEvent("touchstart", 100));
          fixture.root.dispatchEvent(touchEvent("touchmove", 120));
        }
        if (intent === "claim") fixture.readerClaimRef.current?.();
        fixture.root.scrollTop = 0;
        fixture.root.dispatchEvent(new Event("scroll"));
      });
      fixture.prepend();
      expect(fixture.metrics.scrollTop).toBe(500);
    },
  );

  it("yields to an absent superseding request", () => {
    const fixture = retainedStartFixture();
    fixture.jump();
    act(() =>
      expect(fixture.scrollToMessageRef.current?.("absent", { align: "start" })).toBe(false),
    );
    fixture.prepend();
    expect(fixture.row.getBoundingClientRect().top - fixture.root.getBoundingClientRect().top).toBe(
      104,
    );
  });

  it("clears the target before a different session's prepend", () => {
    const fixture = retainedStartFixture();
    fixture.jump();
    fixture.rerender(
      <NativeScrollManagementHarness {...fixture.props} sessionId="different-session" />,
    );
    act(() => {
      fixture.root.scrollTop = 16;
      fixture.root.dispatchEvent(new Event("scroll"));
    });
    fixture.prepend("different-session");
    expect(fixture.row.getBoundingClientRect().top - fixture.root.getBoundingClientRect().top).toBe(
      104,
    );
  });
});

describe("retained start target ownership", () => {
  beforeEach(() => vi.useFakeTimers({ toFake: ["setTimeout", "clearTimeout"] }));
  afterEach(() => vi.useRealTimers());

  it("yields to a centered superseding request", () => {
    const fixture = retainedStartFixture();
    fixture.jump();
    act(() => {
      fixture.scrollToMessageRef.current?.(NATIVE_NAVIGATION_TARGET, { align: "center" });
      fixture.flushFrames(40);
    });
    expect(fixture.programmaticLockRef.current?.()).toBe(false);
    const topBeforePrepend =
      fixture.row.getBoundingClientRect().top - fixture.root.getBoundingClientRect().top;
    fixture.prepend();
    expect(fixture.row.getBoundingClientRect().top - fixture.root.getBoundingClientRect().top).toBe(
      topBeforePrepend,
    );
  });

  it("clears the target on explicit latest navigation", () => {
    const fixture = retainedStartFixture();
    fixture.jump();
    act(() => {
      expect(fixture.latestRef.current?.()).toBe(true);
      fixture.root.dispatchEvent(new Event("scroll"));
    });
    fixture.prepend();
    expect(fixture.row.getBoundingClientRect().top - fixture.root.getBoundingClientRect().top).toBe(
      104,
    );
  });

  it("clears the target at the existing placement boundary", () => {
    const fixture = retainedStartFixture();
    fixture.jump();
    mockDockviewState.pendingChatInitialPlacement = { sessionId: "retained-session", token: 100 };
    fixture.rerender(<NativeScrollManagementHarness {...fixture.props} />);
    act(() => {
      fixture.root.scrollTop = 16;
      fixture.root.dispatchEvent(new Event("scroll"));
    });
    fixture.prepend();
    expect(fixture.row.getBoundingClientRect().top - fixture.root.getBoundingClientRect().top).toBe(
      104,
    );
  });

  it("keeps the retained target local to its message list", () => {
    const first = retainedStartFixture();
    const second = retainedStartFixture();
    first.jump();
    act(() => {
      second.root.scrollTop = 16;
      second.root.dispatchEvent(new Event("scroll"));
    });
    second.prepend();
    expect(second.row.getBoundingClientRect().top - second.root.getBoundingClientRect().top).toBe(
      104,
    );
    first.prepend();
    expect(first.row.getBoundingClientRect().top - first.root.getBoundingClientRect().top).toBe(92);
  });
});

describe("retained start target supersession", () => {
  beforeEach(() => vi.useFakeTimers({ toFake: ["setTimeout", "clearTimeout"] }));
  afterEach(() => vi.useRealTimers());

  it("preserves the newer start target instead of the previous row", () => {
    const fixture = retainedStartFixture();
    fixture.jump();
    const newer = document.createElement("div");
    newer.id = "msg-new-target";
    fixture.root.append(newer);
    Object.defineProperty(newer, "getBoundingClientRect", {
      value: () => createRect(100 + fixture.geometry.documentTop - fixture.metrics.scrollTop, 20),
    });
    vi.spyOn(newer, "scrollIntoView").mockImplementation(() => {
      fixture.root.scrollTop = fixture.geometry.documentTop + 20 - fixture.geometry.margin;
    });
    act(() => {
      expect(fixture.scrollToMessageRef.current?.("new-target", { align: "start" })).toBe(true);
      fixture.root.dispatchEvent(new Event("scrollend"));
    });
    fixture.prepend();
    expect(newer.getBoundingClientRect().top - fixture.root.getBoundingClientRect().top).toBe(92);
    expect(fixture.row.getBoundingClientRect().top - fixture.root.getBoundingClientRect().top).toBe(
      72,
    );
  });
});

describe("resolvePaginationStopReason", () => {
  it.each([
    { boundaryUnchanged: true, hasMore: true, expected: "visible-boundary-unchanged" },
    { boundaryUnchanged: false, hasMore: true, expected: "visible-boundary-added" },
    { boundaryUnchanged: true, hasMore: false, expected: "exhausted" },
    { boundaryUnchanged: false, hasMore: false, expected: "exhausted" },
  ])(
    "resolves pagination stop reason for $expected",
    ({ boundaryUnchanged, hasMore, expected }) => {
      expect(resolvePaginationStopReason(boundaryUnchanged, hasMore)).toBe(expected);
    },
  );
});

describe("isElementInPreloadRegion", () => {
  it("uses current root and sentinel geometry instead of a stale intersection", () => {
    const root = document.createElement("div");
    const sentinel = document.createElement("div");
    Object.defineProperty(root, "getBoundingClientRect", {
      configurable: true,
      value: () => createRect(100, 400),
    });
    Object.defineProperty(sentinel, "getBoundingClientRect", {
      configurable: true,
      value: () => createRect(-102, 1),
    });

    expect(isElementInPreloadRegion(root, sentinel, TRANSCRIPT_SENTINEL_ROOT_MARGIN)).toBe(false);

    Object.defineProperty(sentinel, "getBoundingClientRect", {
      configurable: true,
      value: () => createRect(-50, 1),
    });
    expect(isElementInPreloadRegion(root, sentinel, TRANSCRIPT_SENTINEL_ROOT_MARGIN)).toBe(true);
  });
});

// eslint-disable-next-line max-lines-per-function -- pagination invariants share one fixture and lifecycle.
describe("useNativeScrollManagement transcript pagination", () => {
  // @covers AC-UI-TRANSCRIPT-AUTO-SCROLL-001.11
  // @covers AC-UI-TRANSCRIPT-AUTO-SCROLL-001.14
  it("places cached enabled history before refresh and reconciles after it settles", () => {
    const frames: Array<FrameRequestCallback> = [];
    vi.stubGlobal("requestAnimationFrame", (callback: FrameRequestCallback) => {
      frames.push(callback);
      return frames.length;
    });
    const metrics = { scrollHeight: 600, scrollTop: 275, clientHeight: 400 };
    mockDockviewState.pendingChatInitialPlacement = { sessionId: "session-b", token: 7 };
    mockDockviewState.isRestoringLayout = true;
    try {
      const { rerender } = render(
        <NativeScrollManagementHarness
          items={[transcriptMessage(CACHED_MESSAGE_ID)]}
          metrics={metrics}
          sessionId="session-b"
          enabled
          historyRefreshPending
        />,
      );
      const scrollContainer = screen.getByTestId(NATIVE_SCROLL_MANAGEMENT_TEST_ID);

      expect(scrollContainer.scrollTop).toBe(275);
      expect(sharedSentinelCalls.at(-1)?.[2]).toBe(true);

      mockDockviewState.isRestoringLayout = false;
      rerender(
        <NativeScrollManagementHarness
          items={[transcriptMessage(CACHED_MESSAGE_ID)]}
          metrics={metrics}
          sessionId="session-b"
          enabled
          historyRefreshPending
        />,
      );
      act(() => {
        for (let frame = frames.shift(); frame; frame = frames.shift()) frame(0);
      });

      expect(scrollContainer.scrollTop).toBe(600);
      expect(mockDockviewState.pendingChatInitialPlacement).toEqual({
        sessionId: "session-b",
        token: 7,
      });

      metrics.scrollHeight = 1400;
      rerender(
        <NativeScrollManagementHarness
          items={[transcriptMessage(SETTLED_MESSAGE_ID)]}
          metrics={metrics}
          sessionId="session-b"
          enabled
        />,
      );

      expect(scrollContainer.scrollTop).toBe(1400);
      expect(mockDockviewState.pendingChatInitialPlacement).toBeNull();
      act(() => {
        for (let frame = frames.shift(); frame; frame = frames.shift()) frame(0);
      });
    } finally {
      vi.unstubAllGlobals();
    }
  });

  it("keeps a manual reader position when cached history refresh completes", () => {
    const metrics = { scrollHeight: 600, scrollTop: 275, clientHeight: 400 };
    const { rerender } = render(
      <NativeScrollManagementHarness
        items={[transcriptMessage(CACHED_MESSAGE_ID)]}
        metrics={metrics}
        sessionId="session-b"
        enabled
        includeDividerPlacement
        historyRefreshPending
      />,
    );
    const scrollContainer = screen.getByTestId(NATIVE_SCROLL_MANAGEMENT_TEST_ID);
    expect(metrics.scrollTop).toBe(600);

    act(() => {
      scrollContainer.dispatchEvent(new WheelEvent("wheel", { deltaY: -240, bubbles: true }));
      metrics.scrollTop = 100;
      scrollContainer.dispatchEvent(new Event("scroll"));
    });
    metrics.scrollHeight = 1400;
    rerender(
      <NativeScrollManagementHarness
        items={[transcriptMessage(CACHED_MESSAGE_ID)]}
        metrics={metrics}
        sessionId="session-b"
        enabled
        includeDividerPlacement
      />,
    );

    expect(metrics.scrollTop).toBe(100);
  });

  it("keeps a disabled reader wheel across the initial placement listener change", () => {
    const metrics = { scrollHeight: 1400, clientHeight: 400, scrollTop: 700 };
    const props = {
      metrics,
      sessionId: "gesture",
      items: [transcriptMessage("gesture")],
      includeDividerPlacement: true,
    };
    const { rerender } = render(<NativeScrollManagementHarness {...props} historyRefreshPending />);
    const root = screen.getByTestId(NATIVE_SCROLL_MANAGEMENT_TEST_ID);
    fireEvent.wheel(root, { deltaY: -30 });
    rerender(<NativeScrollManagementHarness {...props} />);
    metrics.scrollTop = 670;
    fireEvent.scroll(root);
    rerender(<NativeScrollManagementHarness {...props} isWorking />);
    expect(metrics.scrollTop).toBe(670);
  });

  it("lets a placed unread divider win on return", () => {
    const { tick } = panelFrames();
    const metrics = { scrollHeight: 1400, clientHeight: 400, scrollTop: 1000 };
    const props = {
      metrics,
      sessionId: "unread",
      items: [transcriptMessage("tab")],
      includeDividerPlacement: true,
      enabled: true,
      clampScrollTop: true,
    };
    try {
      const { rerender } = render(<NativeScrollManagementHarness {...props} />);
      tick();
      tick();
      rerender(
        <NativeScrollManagementHarness
          {...props}
          isVisible={false}
          hasUnreadDivider
          dividerBeforeItemKey="boundary"
        />,
      );
      metrics.scrollTop = 0;
      vi.spyOn(
        document.getElementById("msg-boundary")!,
        "getBoundingClientRect",
      ).mockImplementation(() => createRect(320 - metrics.scrollTop, 20));
      rerender(
        <NativeScrollManagementHarness
          {...props}
          hasUnreadDivider
          dividerBeforeItemKey="boundary"
        />,
      );
      tick();
      tick();
      tick();
      expect(metrics.scrollTop).toBe(320);
    } finally {
      vi.unstubAllGlobals();
    }
  });

  it("does not confuse delegated initial placement with reader ownership", async () => {
    const metrics = { scrollHeight: 1800, scrollTop: 0, clientHeight: 400 };
    const getBoundingClientRect = HTMLElement.prototype.getBoundingClientRect;
    vi.spyOn(HTMLElement.prototype, "getBoundingClientRect").mockImplementation(function (
      this: HTMLElement,
    ) {
      if (this.dataset.testid === NATIVE_SCROLL_MANAGEMENT_TEST_ID) return createRect(0, 400);
      if (this.id === "msg-unread-boundary") return createRect(320 - metrics.scrollTop, 20);
      return getBoundingClientRect.call(this);
    });

    render(
      <NativeScrollManagementHarness
        items={[transcriptMessage(CACHED_MESSAGE_ID)]}
        metrics={metrics}
        sessionId="session-unread-divider"
        enabled
        hasUnreadDivider
        includeDividerPlacement
        dividerBeforeItemKey="unread-boundary"
      />,
    );

    await expect.poll(() => metrics.scrollTop).toBe(320);
  });

  it("keeps an explicit message-navigation position when cached history refresh completes", () => {
    const frames: Array<FrameRequestCallback> = [];
    vi.stubGlobal("requestAnimationFrame", (callback: FrameRequestCallback) => {
      frames.push(callback);
      return frames.length;
    });
    const scrollIntoView = vi
      .spyOn(HTMLElement.prototype, "scrollIntoView")
      .mockImplementation(() => {});
    const metrics = { scrollHeight: 600, scrollTop: 275, clientHeight: 400 };
    const scrollToMessageRef: {
      current: ((messageId: string, options?: { align?: "start" | "center" }) => boolean) | null;
    } = { current: null };
    try {
      const { rerender, container } = render(
        <NativeScrollManagementHarness
          items={[transcriptMessage(CACHED_MESSAGE_ID)]}
          metrics={metrics}
          sessionId="session-b"
          enabled
          includeDividerPlacement
          historyRefreshPending
          scrollToMessageRef={scrollToMessageRef}
        />,
      );
      const scrollContainer = screen.getByTestId(NATIVE_SCROLL_MANAGEMENT_TEST_ID);
      const target = container.querySelector<HTMLElement>(NATIVE_NAVIGATION_SELECTOR);
      if (!target) throw new Error(HARNESS_RENDER_ERROR);
      Object.defineProperty(scrollContainer, "getBoundingClientRect", {
        configurable: true,
        value: () => createRect(0, 400),
      });
      Object.defineProperty(target, "getBoundingClientRect", {
        configurable: true,
        value: () => createRect(0, 20),
      });

      expect(scrollToMessageRef.current?.(NATIVE_NAVIGATION_TARGET, { align: "start" })).toBe(true);
      metrics.scrollTop = 100;
      act(() => {
        for (let frame = frames.shift(); frame; frame = frames.shift()) frame(0);
        scrollContainer.dispatchEvent(new Event("scrollend"));
      });
      metrics.scrollHeight = 1400;
      rerender(
        <NativeScrollManagementHarness
          items={[transcriptMessage(CACHED_MESSAGE_ID)]}
          metrics={metrics}
          sessionId="session-b"
          enabled
          includeDividerPlacement
          scrollToMessageRef={scrollToMessageRef}
        />,
      );

      expect(metrics.scrollTop).toBe(100);
    } finally {
      vi.unstubAllGlobals();
      scrollIntoView.mockRestore();
    }
  });

  it("lets explicit latest supersede near-edge upward intent", () => {
    const metrics = { scrollHeight: 1000, scrollTop: 600, clientHeight: 400 };
    const latestRef: { current: (() => boolean) | null } = { current: null };
    const props = { metrics, sessionId: "session-latest", enabled: true, latestRef };
    const view = render(
      <NativeScrollManagementHarness {...props} items={[transcriptMessage(LATEST_MESSAGE_ID)]} />,
    );
    const element = screen.getByTestId(NATIVE_SCROLL_MANAGEMENT_TEST_ID);
    act(() => {
      metrics.scrollTop = 599;
      element.dispatchEvent(new WheelEvent("wheel", { deltaY: -1 }));
      element.dispatchEvent(new Event("scroll"));
      expect(latestRef.current?.()).toBe(true);
      metrics.scrollTop = 600;
      element.dispatchEvent(new Event("scroll"));
    });
    metrics.scrollHeight = 1021;
    view.rerender(
      <NativeScrollManagementHarness
        {...props}
        items={[transcriptMessage(LATEST_MESSAGE_ID), transcriptMessage("next-message")]}
      />,
    );
    expect(metrics.scrollTop).toBe(2_147_483_647);
  });

  // @covers AC-UI-TRANSCRIPT-AUTO-SCROLL-001.18
  it("jumps to the transcript end without changing the disabled auto-scroll preference", () => {
    const metrics = { scrollHeight: 1000, scrollTop: 300, clientHeight: 400 };
    const latestRef: { current: (() => boolean) | null } = { current: null };
    render(
      <NativeScrollManagementHarness
        items={[transcriptMessage(LATEST_MESSAGE_ID)]}
        metrics={metrics}
        sessionId="session-latest"
        enabled={false}
        latestRef={latestRef}
      />,
    );
    const element = screen.getByTestId(NATIVE_SCROLL_MANAGEMENT_TEST_ID);
    element.scrollTop = metrics.scrollTop;
    let scrollTop = metrics.scrollTop;
    Object.defineProperty(element, "scrollTop", {
      configurable: true,
      get: () => scrollTop,
      set: (value: number) => {
        scrollTop = Math.max(0, Math.min(value, metrics.scrollHeight - metrics.clientHeight));
      },
    });

    act(() => {
      latestRef.current?.();
    });

    expect(scrollTop).toBe(600);
    expect(transcriptScrollTopWrites).toHaveBeenLastCalledWith("session-latest", 600);
    expect(latestRef.current).not.toBeNull();
  });

  it("keeps a reader jump owned when an earlier motion emits scrollend before streaming", () => {
    const frames: Array<FrameRequestCallback> = [];
    vi.stubGlobal("requestAnimationFrame", (callback: FrameRequestCallback) => {
      frames.push(callback);
      return frames.length;
    });
    const scrollIntoView = vi
      .spyOn(HTMLElement.prototype, "scrollIntoView")
      .mockImplementation(() => {});
    const metrics = { scrollHeight: 1000, scrollTop: 600, clientHeight: 400 };
    const scrollToMessageRef: {
      current: ((messageId: string, options?: { align?: "start" | "center" }) => boolean) | null;
    } = { current: null };
    const programmaticLockRef: { current: (() => boolean) | null } = { current: null };
    try {
      const { rerender, container } = render(
        <NativeScrollManagementHarness
          items={[transcriptMessage(LATEST_MESSAGE_ID)]}
          messages={TEST_MESSAGES}
          metrics={metrics}
          sessionId="session-reader-jump"
          enabled
          scrollToMessageRef={scrollToMessageRef}
          programmaticLockRef={programmaticLockRef}
        />,
      );
      const scroller = screen.getByTestId(NATIVE_SCROLL_MANAGEMENT_TEST_ID);
      metrics.scrollTop = 600;
      act(() => {
        scroller.dispatchEvent(new Event("scroll"));
        expect(scrollToMessageRef.current?.(NATIVE_NAVIGATION_TARGET, { align: "start" })).toBe(
          true,
        );
        // The cancelled follow-bottom motion can finish before the new jump's frames.
        scroller.dispatchEvent(new Event("scrollend"));
      });
      metrics.scrollHeight = 1100;
      rerender(
        <NativeScrollManagementHarness
          items={[transcriptMessage(LATEST_MESSAGE_ID)]}
          messages={[...TEST_MESSAGES, {} as Message]}
          metrics={metrics}
          sessionId="session-reader-jump"
          enabled
          scrollToMessageRef={scrollToMessageRef}
          programmaticLockRef={programmaticLockRef}
        />,
      );
      expect(metrics.scrollTop).toBe(600);
      expect(programmaticLockRef.current?.()).toBe(true);
      const target = container.querySelector<HTMLElement>(NATIVE_NAVIGATION_SELECTOR);
      if (!target) throw new Error(HARNESS_RENDER_ERROR);
      Object.defineProperty(scroller, "getBoundingClientRect", {
        configurable: true,
        value: () => createRect(0, 400),
      });
      Object.defineProperty(target, "getBoundingClientRect", {
        configurable: true,
        value: () => createRect(0, 20),
      });
      act(() => {
        for (let frame = frames.shift(); frame; frame = frames.shift()) frame(0);
      });
      expect(programmaticLockRef.current?.()).toBe(false);
    } finally {
      vi.unstubAllGlobals();
      scrollIntoView.mockRestore();
    }
  });

  it("supersedes an in-flight prompt verifier and keeps latest follow ownership", () => {
    const frames: Array<FrameRequestCallback> = [];
    vi.stubGlobal("requestAnimationFrame", (callback: FrameRequestCallback) => {
      frames.push(callback);
      return frames.length;
    });
    vi.stubGlobal("cancelAnimationFrame", () => {});
    const scrollIntoView = vi
      .spyOn(HTMLElement.prototype, "scrollIntoView")
      .mockImplementation(() => {});
    const metrics = { scrollHeight: 1000, scrollTop: 0, clientHeight: 400 };
    const latestRef: { current: (() => boolean) | null } = { current: null };
    const scrollToMessageRef: {
      current: ((messageId: string, options?: { align?: "start" | "center" }) => boolean) | null;
    } = { current: null };
    const programmaticLockRef: { current: (() => boolean) | null } = { current: null };

    try {
      const { rerender, container } = render(
        <NativeScrollManagementHarness
          items={[transcriptMessage(LATEST_MESSAGE_ID)]}
          metrics={metrics}
          sessionId="session-latest"
          enabled
          latestRef={latestRef}
          scrollToMessageRef={scrollToMessageRef}
          programmaticLockRef={programmaticLockRef}
          clampScrollTop
        />,
      );
      const scrollContainer = screen.getByTestId(NATIVE_SCROLL_MANAGEMENT_TEST_ID);
      const target = container.querySelector<HTMLElement>(NATIVE_NAVIGATION_SELECTOR);
      if (!target) throw new Error(HARNESS_RENDER_ERROR);
      scrollContainer.scrollTop = 0;
      Object.defineProperty(scrollContainer, "getBoundingClientRect", {
        configurable: true,
        value: () => createRect(0, 400),
      });
      Object.defineProperty(target, "getBoundingClientRect", {
        configurable: true,
        value: () => createRect(120 - metrics.scrollTop, 20),
      });

      expect(scrollToMessageRef.current?.(NATIVE_NAVIGATION_TARGET, { align: "start" })).toBe(true);
      expect(programmaticLockRef.current?.()).toBe(true);

      act(() => {
        expect(latestRef.current?.()).toBe(true);
      });
      act(() => {
        for (let frame = frames.shift(); frame; frame = frames.shift()) frame(0);
      });

      expect(metrics.scrollTop).toBe(600);
      expect(programmaticLockRef.current?.()).toBe(false);

      metrics.scrollHeight = 1250;
      rerender(
        <NativeScrollManagementHarness
          items={[transcriptMessage(LATEST_MESSAGE_ID), transcriptMessage("new-output")]}
          messages={TEST_MESSAGES}
          metrics={metrics}
          sessionId="session-latest"
          enabled
          isWorking
          isVisible
          latestRef={latestRef}
          scrollToMessageRef={scrollToMessageRef}
          programmaticLockRef={programmaticLockRef}
          clampScrollTop
        />,
      );

      expect(metrics.scrollTop).toBe(850);
    } finally {
      vi.unstubAllGlobals();
      scrollIntoView.mockRestore();
    }
  });

  it("does not let a scheduled activation placement overwrite an explicit latest jump", () => {
    const frames: Array<FrameRequestCallback> = [];
    vi.stubGlobal("requestAnimationFrame", (callback: FrameRequestCallback) => {
      frames.push(callback);
      return frames.length;
    });
    const metrics = { scrollHeight: 1000, scrollTop: 300, clientHeight: 400 };
    const latestRef: { current: (() => boolean) | null } = { current: null };
    try {
      const { rerender } = render(
        <NativeScrollManagementHarness
          items={[transcriptMessage(LATEST_MESSAGE_ID)]}
          metrics={metrics}
          sessionId="session-latest"
          enabled={false}
          isVisible={false}
          latestRef={latestRef}
        />,
      );
      const element = screen.getByTestId(NATIVE_SCROLL_MANAGEMENT_TEST_ID);
      let scrollTop = metrics.scrollTop;
      Object.defineProperty(element, "scrollTop", {
        configurable: true,
        get: () => scrollTop,
        set: (value: number) => {
          scrollTop = Math.max(0, Math.min(value, metrics.scrollHeight - metrics.clientHeight));
        },
      });

      rerender(
        <NativeScrollManagementHarness
          items={[transcriptMessage(LATEST_MESSAGE_ID)]}
          metrics={metrics}
          sessionId="session-latest"
          enabled={false}
          isVisible
          latestRef={latestRef}
        />,
      );
      act(() => {
        latestRef.current?.();
      });
      expect(document.activeElement).toBe(element);
      expect(scrollTop).toBe(600);

      act(() => {
        for (let frame = frames.shift(); frame; frame = frames.shift()) frame(0);
      });

      expect(scrollTop).toBe(600);
    } finally {
      vi.unstubAllGlobals();
    }
  });

  // @covers AC-UI-TRANSCRIPT-AUTO-SCROLL-001.12
  // @covers AC-UI-TRANSCRIPT-AUTO-SCROLL-001.14
  it("restores the incoming saved offset before refresh and reconciles afterward", () => {
    const frames: Array<FrameRequestCallback> = [];
    vi.stubGlobal("requestAnimationFrame", (callback: FrameRequestCallback) => {
      frames.push(callback);
      return frames.length;
    });
    transcriptScrollTopBySessionId.set("session-a", 810);
    transcriptScrollTopBySessionId.set("session-b", 320);
    const metrics = { scrollHeight: 1400, scrollTop: 810, clientHeight: 400 };
    mockDockviewState.pendingChatInitialPlacement = { sessionId: "session-b", token: 8 };
    mockDockviewState.isRestoringLayout = true;
    try {
      const { rerender } = render(
        <NativeScrollManagementHarness
          items={[transcriptMessage(CACHED_MESSAGE_ID)]}
          metrics={metrics}
          sessionId="session-b"
          historyRefreshPending
        />,
      );
      const scrollContainer = screen.getByTestId(NATIVE_SCROLL_MANAGEMENT_TEST_ID);
      expect(scrollContainer.scrollTop).toBe(810);

      mockDockviewState.isRestoringLayout = false;
      rerender(
        <NativeScrollManagementHarness
          items={[transcriptMessage(CACHED_MESSAGE_ID)]}
          metrics={metrics}
          sessionId="session-b"
          historyRefreshPending
        />,
      );
      act(() => {
        for (let frame = frames.shift(); frame; frame = frames.shift()) frame(0);
      });

      expect(scrollContainer.scrollTop).toBe(320);
      expect(mockDockviewState.pendingChatInitialPlacement).toEqual({
        sessionId: "session-b",
        token: 8,
      });

      metrics.scrollTop = 915;
      rerender(
        <NativeScrollManagementHarness
          items={[transcriptMessage(SETTLED_MESSAGE_ID)]}
          metrics={metrics}
          sessionId="session-b"
        />,
      );

      expect(scrollContainer.scrollTop).toBe(320);
      expect(scrollContainer.scrollTop).not.toBe(810);
      act(() => {
        for (let frame = frames.shift(); frame; frame = frames.shift()) frame(0);
      });
    } finally {
      vi.unstubAllGlobals();
    }
  });

  it("leaves provisional placement to an active unread-divider target", () => {
    const frames: Array<FrameRequestCallback> = [];
    vi.stubGlobal("requestAnimationFrame", (callback: FrameRequestCallback) => {
      frames.push(callback);
      return frames.length;
    });
    const metrics = { scrollHeight: 900, scrollTop: 210, clientHeight: 400 };
    mockDockviewState.pendingChatInitialPlacement = { sessionId: "session-b", token: 9 };
    try {
      render(
        <NativeScrollManagementHarness
          items={[transcriptMessage(CACHED_MESSAGE_ID)]}
          metrics={metrics}
          sessionId="session-b"
          enabled
          hasUnreadDivider
          historyRefreshPending
        />,
      );
      act(() => {
        for (let frame = frames.shift(); frame; frame = frames.shift()) frame(0);
      });

      expect(screen.getByTestId(NATIVE_SCROLL_MANAGEMENT_TEST_ID).scrollTop).toBe(210);
      expect(mockDockviewState.pendingChatInitialPlacement).toEqual({
        sessionId: "session-b",
        token: 9,
      });
    } finally {
      vi.unstubAllGlobals();
    }
  });

  it("restores the persisted disabled position when the in-memory offset is stale", () => {
    const frames: Array<FrameRequestCallback> = [];
    vi.stubGlobal("requestAnimationFrame", (callback: FrameRequestCallback) => {
      frames.push(callback);
      return frames.length;
    });
    transcriptScrollTopBySessionId.set("session-b", 0);
    window.sessionStorage.setItem("kandev.transcript-auto-scroll-top.session-b", "320");
    const metrics = { scrollHeight: 900, scrollTop: 210, clientHeight: 400 };
    mockDockviewState.pendingChatInitialPlacement = { sessionId: "session-b", token: 12 };
    try {
      const { rerender } = render(
        <NativeScrollManagementHarness
          items={[transcriptMessage(CACHED_MESSAGE_ID)]}
          metrics={metrics}
          sessionId="session-b"
          enabled={false}
          hasUnreadDivider
          historyRefreshPending
        />,
      );
      act(() => {
        for (let frame = frames.shift(); frame; frame = frames.shift()) frame(0);
      });

      expect(metrics.scrollTop).toBe(320);
      expect(mockDockviewState.pendingChatInitialPlacement).toEqual({
        sessionId: "session-b",
        token: 12,
      });

      rerender(
        <NativeScrollManagementHarness
          items={[transcriptMessage(SETTLED_MESSAGE_ID)]}
          metrics={metrics}
          sessionId="session-b"
          enabled={false}
          hasUnreadDivider
        />,
      );
      act(() => {
        for (let frame = frames.shift(); frame; frame = frames.shift()) frame(0);
      });

      expect(metrics.scrollTop).toBe(320);
      expect(mockDockviewState.pendingChatInitialPlacement).toBeNull();
    } finally {
      window.sessionStorage.removeItem("kandev.transcript-auto-scroll-top.session-b");
      vi.unstubAllGlobals();
    }
  });

  it("leaves final placement to an unread-divider target when refresh settles", () => {
    const frames: Array<FrameRequestCallback> = [];
    vi.stubGlobal("requestAnimationFrame", (callback: FrameRequestCallback) => {
      frames.push(callback);
      return frames.length;
    });
    const metrics = { scrollHeight: 900, scrollTop: 210, clientHeight: 400 };
    mockDockviewState.pendingChatInitialPlacement = { sessionId: "session-b", token: 10 };
    try {
      const { rerender } = render(
        <NativeScrollManagementHarness
          items={[transcriptMessage(CACHED_MESSAGE_ID)]}
          metrics={metrics}
          sessionId="session-b"
          enabled
          historyRefreshPending
        />,
      );
      act(() => {
        for (let frame = frames.shift(); frame; frame = frames.shift()) frame(0);
      });

      expect(metrics.scrollTop).toBe(900);
      expect(mockDockviewState.pendingChatInitialPlacement).toEqual({
        sessionId: "session-b",
        token: 10,
      });

      metrics.scrollTop = 480;
      rerender(
        <NativeScrollManagementHarness
          items={[transcriptMessage(SETTLED_MESSAGE_ID)]}
          metrics={metrics}
          sessionId="session-b"
          enabled
          hasUnreadDivider
        />,
      );

      expect(metrics.scrollTop).toBe(480);
      expect(mockDockviewState.pendingChatInitialPlacement).toBeNull();
      act(() => {
        for (let frame = frames.shift(); frame; frame = frames.shift()) frame(0);
      });
    } finally {
      vi.unstubAllGlobals();
    }
  });

  it("logs when initial placement delegates to the unread divider", () => {
    const consoleDebug = vi.spyOn(console, "debug").mockImplementation(() => undefined);
    const frames: Array<FrameRequestCallback> = [];
    vi.stubGlobal("requestAnimationFrame", (callback: FrameRequestCallback) => {
      frames.push(callback);
      return frames.length;
    });
    mockDockviewState.pendingChatInitialPlacement = { sessionId: "session-b", token: 11 };
    try {
      render(
        <NativeScrollManagementHarness
          items={[transcriptMessage(CACHED_MESSAGE_ID)]}
          sessionId="session-b"
          enabled
          hasUnreadDivider
        />,
      );
      act(() => {
        for (let frame = frames.shift(); frame; frame = frames.shift()) frame(0);
      });

      const output = consoleDebug.mock.calls.flat().join("\n");
      expect(output).toContain(
        "[messages:scroll-placement] final placement delegated sessionId=session-b owner=unread-divider",
      );
    } finally {
      consoleDebug.mockRestore();
      vi.unstubAllGlobals();
    }
  });

  // @covers AC-UI-TRANSCRIPT-AUTO-SCROLL-001.16
  it("reconciles ordinary cached entry after refresh without an env-switch token", () => {
    const metrics = { scrollHeight: 900, scrollTop: 125, clientHeight: 400 };

    const { rerender } = render(
      <NativeScrollManagementHarness
        items={[transcriptMessage(CACHED_MESSAGE_ID)]}
        metrics={metrics}
        sessionId="session-b"
        enabled
        historyRefreshPending
      />,
    );

    expect(screen.getByTestId(NATIVE_SCROLL_MANAGEMENT_TEST_ID).scrollTop).toBe(900);
    expect(sharedSentinelCalls.at(-1)?.[2]).toBe(true);

    metrics.scrollHeight = 1400;
    rerender(
      <NativeScrollManagementHarness
        items={[transcriptMessage(SETTLED_MESSAGE_ID)]}
        metrics={metrics}
        sessionId="session-b"
        enabled
      />,
    );

    expect(metrics.scrollTop).toBe(1400);
    expect(sharedSentinelCalls.at(-1)?.[2]).toBe(false);
  });

  // @covers AC-UI-TRANSCRIPT-AUTO-SCROLL-001.16
  it("retries deferred initial placement after a temporary layout owner releases", () => {
    const metrics = { scrollHeight: 1000, scrollTop: 275, clientHeight: 400 };
    mockDockviewState.pendingChatScrollTop = { scrollTop: 42, sessionId: "session-b", token: 1 };
    const { rerender } = render(
      <NativeScrollManagementHarness
        items={[transcriptMessage(CACHED_MESSAGE_ID)]}
        messages={TEST_MESSAGES}
        metrics={metrics}
        sessionId="session-b"
        enabled
      />,
    );

    expect(metrics.scrollTop).toBe(275);

    mockDockviewState.pendingChatScrollTop = null;
    rerender(
      <NativeScrollManagementHarness
        items={[transcriptMessage(CACHED_MESSAGE_ID)]}
        messages={TEST_MESSAGES}
        metrics={metrics}
        sessionId="session-b"
        enabled
      />,
    );

    expect(metrics.scrollTop).toBe(1000);
  });

  it("does not defer initial placement for another session's layout restore", () => {
    const metrics = { scrollHeight: 1000, scrollTop: 275, clientHeight: 400 };
    mockDockviewState.pendingChatScrollTop = {
      scrollTop: 42,
      sessionId: "session-a",
      token: 1,
    };

    render(
      <NativeScrollManagementHarness
        items={[transcriptMessage(CACHED_MESSAGE_ID)]}
        metrics={metrics}
        sessionId="session-b"
        enabled
      />,
    );

    expect(metrics.scrollTop).toBe(1000);
  });

  it("ignores a historical restore completion without a pending restore", () => {
    const metrics = { scrollHeight: 1000, scrollTop: 275, clientHeight: 400 };
    mockDockviewState.completedChatScrollRestore = { sessionId: "session-b", token: 1 };

    render(
      <NativeScrollManagementHarness
        items={[transcriptMessage(CACHED_MESSAGE_ID)]}
        metrics={metrics}
        sessionId="session-b"
        enabled
      />,
    );

    expect(metrics.scrollTop).toBe(1000);
  });

  it("keeps a completed same-session layout restore through hidden activation", () => {
    const frames: Array<{ id: number; callback: FrameRequestCallback }> = [];
    let nextFrameId = 0;
    vi.stubGlobal("requestAnimationFrame", (callback: FrameRequestCallback) => {
      const id = ++nextFrameId;
      frames.push({ id, callback });
      return id;
    });
    vi.stubGlobal("cancelAnimationFrame", () => {});
    const metrics = { scrollHeight: 1000, scrollTop: 137, clientHeight: 400 };
    mockDockviewState.isRestoringLayout = true;

    try {
      const { rerender } = render(
        <NativeScrollManagementHarness
          items={[transcriptMessage(CACHED_MESSAGE_ID)]}
          metrics={metrics}
          sessionId="session-layout"
          enabled
          isVisible={false}
        />,
      );

      preserveChatScrollDuringLayout();
      const restoreToken = mockDockviewState.pendingChatScrollTop?.token;
      expect(restoreToken).toEqual(expect.any(Number));

      mockDockviewState.isRestoringLayout = false;
      notifyMockDockviewListeners();
      metrics.scrollTop = 0;

      rerender(
        <NativeScrollManagementHarness
          items={[transcriptMessage(CACHED_MESSAGE_ID)]}
          metrics={metrics}
          sessionId="session-layout"
          enabled
          isVisible
        />,
      );

      // The layout helper's one-frame restore wins before deferred activation.
      act(() => {
        const restoreFrame = frames.shift();
        restoreFrame?.callback(0);
      });
      expect(metrics.scrollTop).toBe(137);
      expect(mockDockviewState.completedChatScrollRestore).toEqual({
        sessionId: "session-layout",
        token: restoreToken,
      });

      // Mirror the store subscription rerender: restore completion changes
      // effect inputs and cancels the earlier activation callback.
      rerender(
        <NativeScrollManagementHarness
          items={[transcriptMessage(CACHED_MESSAGE_ID)]}
          metrics={metrics}
          sessionId="session-layout"
          enabled
          isVisible
        />,
      );
      act(() => {
        for (let frame = frames.shift(); frame; frame = frames.shift()) frame.callback(0);
      });

      expect(metrics.scrollTop).toBe(137);
    } finally {
      vi.unstubAllGlobals();
    }
  });

  it("defers the native initial placement until a hidden transcript is active", () => {
    const frames: Array<FrameRequestCallback> = [];
    vi.stubGlobal("requestAnimationFrame", (callback: FrameRequestCallback) => {
      frames.push(callback);
      return frames.length;
    });
    const metrics = { scrollHeight: 1000, scrollTop: 250, clientHeight: 400 };
    try {
      const { rerender } = render(
        <NativeScrollManagementHarness
          items={[transcriptMessage("initial-message")]}
          metrics={metrics}
          enabled
          isVisible={false}
        />,
      );
      const scrollContainer = screen.getByTestId(NATIVE_SCROLL_MANAGEMENT_TEST_ID);
      expect(scrollContainer.scrollTop).toBe(250);

      rerender(
        <NativeScrollManagementHarness
          items={[transcriptMessage("initial-message")]}
          metrics={metrics}
          enabled
          isVisible
        />,
      );
      metrics.scrollTop = 250;
      act(() => {
        for (let frame = frames.shift(); frame; frame = frames.shift()) frame(0);
      });

      expect(scrollContainer.scrollTop).toBe(1000);
    } finally {
      vi.unstubAllGlobals();
    }
  });

  // @covers AC-UI-TRANSCRIPT-AUTO-SCROLL-001.9, .10, .20
  it.each([
    "early resize",
    "loading rows",
    "refreshing history",
    "late resize",
    "zero height",
    "paused",
    "disabled",
    "interrupt",
    "thumb",
    "key",
    "target",
    "claimed unread",
    "paused unread",
    SECOND_RETURN,
    "hide again",
  ])("restores follow before the first activation frame with %s", (mode) => {
    const { tick, emit } = panelFrames();
    const metrics = { scrollHeight: 1400, clientHeight: 400, scrollTop: 1000 };
    const { panel, latestRef, inspectRef } = activationPanel(mode, metrics);
    try {
      const { container, rerender } = render(panel(true));
      const root = container.querySelector(".overflow-y-auto")!;
      const resize = (height: number) => emit(root, metrics, height);
      tick();
      tick();
      prepareReader(mode, metrics, root, latestRef);
      tick();
      rerender(panel(false));
      resize(0);
      metrics.scrollHeight = 2000;
      metrics.scrollTop = 0;
      if (mode === "target") mockDockviewState.scrollTarget = { sessionId: "tab" };
      if (!["zero height", "hide again", SECOND_RETURN].includes(mode)) metrics.clientHeight = 400;
      rerender(panel(true));
      if (mode === "hide again") {
        rerender(panel(false));
        resize(400);
        tick();
        tick();
        expect(metrics.scrollTop).toBe(0);
        return;
      }
      if (["zero height", SECOND_RETURN].includes(mode)) {
        tick();
        tick();
        tick();
        expect(sharedSentinelCalls.at(-1)?.[2]).toBe(true);
        resize(400);
        expect(sharedSentinelCalls.at(-1)?.[2]).toBe(false);
      }
      const target = activationScrollTop(mode);
      expect(metrics.scrollTop).toBe(target);
      if (mode === "refreshing history") {
        tick();
        tick();
        metrics.scrollHeight += 57;
        rerender(panel(true, true));
        expect(metrics.scrollTop).toBe(1657);
        return;
      }
      if (mode === "loading rows") {
        metrics.scrollHeight += 32;
        rerender(panel(true));
        expect(metrics.scrollTop).toBe(1632);
        return;
      }
      fireEvent.scroll(root);
      if (mode === "target") mockDockviewState.scrollTarget = null;
      const early = mode === "early resize";
      if (early) resize(400);
      tick();
      if (!early) resize(400);
      const interrupted = interruptActivation(mode, root, metrics);
      if (mode === SECOND_RETURN) metrics.scrollHeight += 100;
      tick();
      tick();
      if (mode !== SECOND_RETURN) {
        expect(metrics.scrollTop).toBe(interrupted ? 1570 : target);
        return;
      }
      act(() =>
        inspectRef.current?.({
          anchor: root.firstElementChild as HTMLElement,
          revealGroup: false,
        }),
      );
      metrics.scrollHeight += 600;
      tick();
      expect(metrics.scrollTop).toBe(1700);
      rerender(panel(false));
      metrics.scrollTop = 0;
      rerender(panel(true));
      tick();
      tick();
      expect(metrics.scrollTop).toBe(1700);
    } finally {
      vi.unstubAllGlobals();
    }
  });

  it("rechecks restored geometry once when a hidden transcript becomes visible", () => {
    const requestAnimationFrame = vi
      .spyOn(window, "requestAnimationFrame")
      .mockImplementation((callback) => {
        callback(0);
        return 1;
      });
    const { rerender } = render(<NativeScrollManagementHarness items={[]} isVisible={false} />);

    rerender(<NativeScrollManagementHarness items={[]} isVisible />);

    expect(sharedSentinelRecheck).toHaveBeenCalledTimes(1);
    requestAnimationFrame.mockRestore();
  });

  it("waits for upward intent when folded activity fits at latest and resets on session change", () => {
    const metrics = { scrollHeight: 400, scrollTop: 0, clientHeight: 400 };
    const view = (sessionId: string | null) => (
      <NativeScrollManagementHarness
        sessionId={sessionId}
        items={[transcriptActivity("tools")]}
        clampScrollTop
        includeDividerPlacement={false}
        metrics={metrics}
      />
    );
    const { rerender } = render(view(null));
    const eligible = () =>
      (
        sharedSentinelCalls[sharedSentinelCalls.length - 1][5] as {
          isCurrentGeometryEligible: () => boolean;
        }
      ).isCurrentGeometryEligible();
    expect(eligible()).toBe(false);
    act(() => {
      screen
        .getByTestId(NATIVE_SCROLL_MANAGEMENT_TEST_ID)
        .dispatchEvent(new WheelEvent("wheel", { deltaY: -1 }));
    });
    expect(sharedSentinelRecheck).toHaveBeenCalledTimes(1);
    expect(eligible()).toBe(true);
    rerender(view("second"));
    expect(eligible()).toBe(false);
  });

  it("rechecks pagination on upward input at the hard top without a scroll event", () => {
    const metrics = { scrollHeight: 1000, scrollTop: 0, clientHeight: 400 };
    render(<NativeScrollManagementHarness items={[]} metrics={metrics} />);
    const scroller = screen.getByTestId(NATIVE_SCROLL_MANAGEMENT_TEST_ID);

    act(() => {
      scroller.dispatchEvent(new WheelEvent("wheel", { deltaY: -1 }));
    });

    expect(sharedSentinelRecheck).toHaveBeenCalledTimes(1);
  });

  it("rechecks pagination for every upward keyboard command at the hard top", () => {
    const metrics = { scrollHeight: 1000, scrollTop: 0, clientHeight: 400 };
    render(<NativeScrollManagementHarness items={[]} metrics={metrics} />);
    const scroller = screen.getByTestId(NATIVE_SCROLL_MANAGEMENT_TEST_ID);

    for (const key of ["ArrowUp", "PageUp", "Home"]) {
      act(() => {
        scroller.dispatchEvent(new KeyboardEvent("keydown", { key }));
      });
    }

    expect(sharedSentinelRecheck).toHaveBeenCalledTimes(3);
  });

  it("ignores keyboard input away from the hard top and non-upward commands", () => {
    const metrics = { scrollHeight: 1000, scrollTop: 50, clientHeight: 400 };
    render(<NativeScrollManagementHarness items={[]} metrics={metrics} />);
    const scroller = screen.getByTestId(NATIVE_SCROLL_MANAGEMENT_TEST_ID);

    act(() => {
      scroller.dispatchEvent(new KeyboardEvent("keydown", { key: "ArrowUp" }));
      metrics.scrollTop = 0;
      scroller.dispatchEvent(new KeyboardEvent("keydown", { key: "ArrowDown" }));
    });

    expect(sharedSentinelRecheck).not.toHaveBeenCalled();
  });

  it("rechecks once for a directional touch gesture at the hard top", () => {
    const metrics = { scrollHeight: 1000, scrollTop: 0, clientHeight: 400 };
    render(<NativeScrollManagementHarness items={[]} metrics={metrics} />);
    const scroller = screen.getByTestId(NATIVE_SCROLL_MANAGEMENT_TEST_ID);

    act(() => {
      scroller.dispatchEvent(touchEvent("touchstart", 300));
      scroller.dispatchEvent(touchEvent("touchmove", 350));
      scroller.dispatchEvent(touchEvent("touchmove", 400));
    });

    expect(sharedSentinelRecheck).toHaveBeenCalledTimes(1);
  });

  it("ignores non-upward touch input and touch input away from the hard top", () => {
    const metrics = { scrollHeight: 1000, scrollTop: 0, clientHeight: 400 };
    render(<NativeScrollManagementHarness items={[]} metrics={metrics} />);
    const scroller = screen.getByTestId(NATIVE_SCROLL_MANAGEMENT_TEST_ID);

    act(() => {
      scroller.dispatchEvent(touchEvent("touchstart", 300));
      scroller.dispatchEvent(touchEvent("touchmove", 250));
      metrics.scrollTop = 50;
      scroller.dispatchEvent(touchEvent("touchstart", 300));
      scroller.dispatchEvent(touchEvent("touchmove", 350));
    });

    expect(sharedSentinelRecheck).not.toHaveBeenCalled();
  });

  it("retries a disarmed short page on the next upward scroll", () => {
    const metrics = { scrollHeight: 1000, scrollTop: 100, clientHeight: 400 };
    render(<NativeScrollManagementHarness items={[]} metrics={metrics} />);
    const scroller = screen.getByTestId(NATIVE_SCROLL_MANAGEMENT_TEST_ID);

    act(() => {
      metrics.scrollTop = 80;
      scroller.dispatchEvent(new Event("scroll"));
    });
    expect(sharedSentinelUserGesture).toHaveBeenCalledTimes(1);

    act(() => {
      metrics.scrollTop = 120;
      scroller.dispatchEvent(new Event("scroll"));
    });
    expect(sharedSentinelUserGesture).toHaveBeenCalledTimes(1);
  });

  it("re-arms the native sentinel with a current-geometry continuation decision", () => {
    render(<NativeScrollManagementHarness items={[]} />);

    const options = sharedSentinelCalls[0]?.[5];
    expect(options).toEqual({
      rootMargin: "200px 0px 0px 0px",
      rearmWhileIntersecting: true,
      shouldContinueWhileIntersecting: expect.any(Function),
      isCurrentGeometryEligible: expect.any(Function),
      onLoadSettled: expect.any(Function),
      isRequestCurrent: expect.any(Function),
    });
  });

  it("shows recovery only after no progress and clears it after success or session change", () => {
    const recoveryRef = { current: false };
    const { rerender } = render(
      <NativeScrollManagementHarness items={[]} sessionId="session-1" recoveryRef={recoveryRef} />,
    );
    const options = sharedSentinelCalls.at(-1)?.[5] as {
      onLoadSettled: (result: {
        count: number;
        rejected: boolean;
        continuation: "no-progress" | "continued";
      }) => void;
    };

    act(() => {
      options.onLoadSettled({ count: 0, rejected: false, continuation: "no-progress" });
    });
    expect(recoveryRef.current).toBe(true);

    act(() => {
      options.onLoadSettled({ count: 20, rejected: false, continuation: "continued" });
    });
    expect(recoveryRef.current).toBe(false);

    act(() => {
      options.onLoadSettled({ count: 0, rejected: true, continuation: "no-progress" });
    });
    expect(recoveryRef.current).toBe(true);
    rerender(
      <NativeScrollManagementHarness items={[]} sessionId="session-2" recoveryRef={recoveryRef} />,
    );
    expect(recoveryRef.current).toBe(false);
  });

  it("ignores a settlement from the previous session epoch", async () => {
    const recoveryRef = { current: false };
    let resolveLoad: (value: number) => void = () => {};
    const loadMore = vi.fn(
      () =>
        new Promise<number>((resolve) => {
          resolveLoad = resolve;
        }),
    );
    const { rerender } = render(
      <NativeScrollManagementHarness
        items={[]}
        sessionId="session-1"
        loadMore={loadMore}
        recoveryRef={recoveryRef}
      />,
    );
    const initialCall = sharedSentinelCalls.at(-1);
    const loadPage = initialCall?.[4] as () => Promise<number>;
    const oldOptions = initialCall?.[5] as {
      onLoadSettled: (result: {
        count: number;
        rejected: boolean;
        continuation: "rejected";
      }) => void;
    };
    const pendingLoad = loadPage();

    rerender(
      <NativeScrollManagementHarness
        items={[]}
        sessionId="session-2"
        loadMore={loadMore}
        recoveryRef={recoveryRef}
      />,
    );
    act(() => {
      oldOptions.onLoadSettled({ count: 0, rejected: true, continuation: "rejected" });
    });
    expect(recoveryRef.current).toBe(false);

    resolveLoad(0);
    await pendingLoad;
  });

  it("continues while the sentinel remains in preload and the visible boundary is stable", async () => {
    const loadMore = vi.fn(async () => 20);
    const newest = transcriptMessage("newest");
    const { rerender } = render(
      <NativeScrollManagementHarness
        items={[transcriptActivity("activity-before", "turn-1"), newest]}
        loadMore={loadMore}
      />,
    );
    const wrappedLoadMore = sharedSentinelCalls.at(-1)?.[4] as () => Promise<number>;

    await wrappedLoadMore();
    rerender(
      <NativeScrollManagementHarness
        items={[transcriptActivity("activity-after", "turn-1"), newest]}
        loadMore={loadMore}
      />,
    );
    let options = sharedSentinelCalls.at(-1)?.[5] as {
      shouldContinueWhileIntersecting: () => boolean;
    };
    expect(options.shouldContinueWhileIntersecting()).toBe(true);

    await wrappedLoadMore();
    rerender(
      <NativeScrollManagementHarness
        items={[transcriptActivity("activity-new", "turn-2"), newest]}
        loadMore={loadMore}
      />,
    );
    options = sharedSentinelCalls.at(-1)?.[5] as {
      shouldContinueWhileIntersecting: () => boolean;
    };
    expect(options.shouldContinueWhileIntersecting()).toBe(false);
  });

  it("anchors a prepend below a fixed task description row", () => {
    const metrics = { scrollHeight: 100, scrollTop: 40, clientHeight: 50 };
    const taskDescription = transcriptMessage("task-description");
    const newest = transcriptMessage("newest");
    const { rerender } = render(
      <NativeScrollManagementHarness items={[taskDescription, newest]} metrics={metrics} />,
    );

    act(() => {
      metrics.scrollTop = 40;
      screen.getByTestId(NATIVE_SCROLL_MANAGEMENT_TEST_ID).dispatchEvent(new Event("scroll"));
    });
    metrics.scrollHeight = 200;
    rerender(
      <NativeScrollManagementHarness
        items={[taskDescription, transcriptMessage("older"), newest]}
        metrics={metrics}
      />,
    );

    expect(metrics.scrollTop).toBe(140);
  });

  it("anchors a stored prompt replacing the synthetic task description", () => {
    const metrics = { scrollHeight: 100, scrollTop: 40, clientHeight: 50 };
    const taskDescription = transcriptMessage("task-description");
    const newest = transcriptMessage("newest");
    const { rerender } = render(
      <NativeScrollManagementHarness items={[taskDescription, newest]} metrics={metrics} />,
    );

    act(() => {
      metrics.scrollTop = 40;
      screen.getByTestId(NATIVE_SCROLL_MANAGEMENT_TEST_ID).dispatchEvent(new Event("scroll"));
    });
    metrics.scrollHeight = 200;
    rerender(
      <NativeScrollManagementHarness
        items={[transcriptMessage("stored-prompt"), newest]}
        metrics={metrics}
      />,
    );

    expect(metrics.scrollTop).toBe(140);
  });

  it("anchors each committed prepend while an accumulated load remains active", () => {
    const metrics = { scrollHeight: 100, scrollTop: 40, clientHeight: 50 };
    const activity = transcriptActivity("activity-old", "turn-1");
    const newest = transcriptMessage("newest");
    const { rerender } = render(
      <NativeScrollManagementHarness items={[activity, newest]} metrics={metrics} />,
    );

    act(() => {
      screen
        .getByTestId(NATIVE_SCROLL_MANAGEMENT_TEST_ID)
        .dispatchEvent(new WheelEvent("wheel", { deltaY: -1 }));
      metrics.scrollTop = 40;
      screen.getByTestId(NATIVE_SCROLL_MANAGEMENT_TEST_ID).dispatchEvent(new Event("scroll"));
    });
    rerender(
      <NativeScrollManagementHarness items={[activity, newest]} metrics={metrics} isLoadingMore />,
    );
    metrics.scrollHeight = 200;
    rerender(
      <NativeScrollManagementHarness
        items={[transcriptActivity("activity-new", "turn-1"), newest]}
        metrics={metrics}
        isLoadingMore
      />,
    );

    expect(metrics.scrollTop).toBe(140);
  });

  it("freezes the prepend baseline synchronously when an older load starts", async () => {
    const page = Promise.withResolvers<number>();
    const metrics = { scrollHeight: 100, scrollTop: 40, clientHeight: 50 };
    const activity = transcriptActivity("activity-old", "turn-1");
    const newest = transcriptMessage("newest");
    const { rerender } = render(
      <NativeScrollManagementHarness
        items={[activity, newest]}
        metrics={metrics}
        loadMore={() => page.promise}
      />,
    );

    act(() => {
      metrics.scrollTop = 40;
      screen.getByTestId(NATIVE_SCROLL_MANAGEMENT_TEST_ID).dispatchEvent(new Event("scroll"));
    });
    const wrappedLoadMore = sharedSentinelCalls.at(-1)?.[4] as () => Promise<number>;
    const pendingLoad = wrappedLoadMore();
    act(() => {
      metrics.scrollTop = 80;
      screen.getByTestId(NATIVE_SCROLL_MANAGEMENT_TEST_ID).dispatchEvent(new Event("scroll"));
    });
    metrics.scrollHeight = 200;
    rerender(
      <NativeScrollManagementHarness
        items={[transcriptActivity("activity-new", "turn-1"), newest]}
        metrics={metrics}
        loadMore={() => page.promise}
        isLoadingMore
      />,
    );

    expect(metrics.scrollTop).toBe(140);
    page.resolve(20);
    await pendingLoad;
  });
});

// eslint-disable-next-line max-lines-per-function -- this suite keeps the related scroll invariants together.
describe("useScrollToDividerOrBottom — anchored-bar offset", () => {
  it("places an enabled transcript at the bottom on its first render", () => {
    render(<Harness itemCount={2} anchoredBarOffsetPx={0} dividerKey={null} scrollHeight={1000} />);

    expect(screen.getByTestId(DIVIDER_SCROLL_CONTAINER_TEST_ID).scrollTop).toBe(1000);
  });

  it("waits for an inactive transcript to become visible before placing the initial view", () => {
    const frames: Array<FrameRequestCallback> = [];
    vi.stubGlobal("requestAnimationFrame", (callback: FrameRequestCallback) => {
      frames.push(callback);
      return frames.length;
    });
    try {
      const { rerender } = render(
        <Harness
          itemCount={2}
          anchoredBarOffsetPx={0}
          dividerKey={null}
          isVisible={false}
          scrollHeight={1000}
        />,
      );
      const scrollContainer = screen.getByTestId(DIVIDER_SCROLL_CONTAINER_TEST_ID) as HTMLElement;

      expect(scrollContainer.scrollTop).toBe(0);

      rerender(
        <Harness
          itemCount={2}
          anchoredBarOffsetPx={0}
          dividerKey={null}
          isVisible
          scrollHeight={1000}
        />,
      );
      // Model SessionPanelContent restoring its saved absolute offset after
      // the panel becomes measurable. The activation placement must happen
      // after that restore, not before it.
      scrollContainer.scrollTop = 250;
      expect(scrollContainer.scrollTop).toBe(250);

      act(() => frames.shift()?.(0));
      expect(scrollContainer.scrollTop).toBe(250);

      act(() => frames.shift()?.(0));
      expect(scrollContainer.scrollTop).toBe(1000);
    } finally {
      vi.unstubAllGlobals();
    }
  });

  it("starts and bounds the divider settling window at hidden-session activation", () => {
    vi.useFakeTimers();
    let currentTime = 0;
    vi.spyOn(Date, "now").mockImplementation(() => currentTime);
    const frames: Array<FrameRequestCallback> = [];
    vi.stubGlobal("requestAnimationFrame", (callback: FrameRequestCallback) => {
      frames.push(callback);
      return frames.length;
    });
    try {
      const { rerender } = render(
        <Harness itemCount={2} anchoredBarOffsetPx={0} isVisible={false} scrollHeight={1000} />,
      );
      const scrollContainer = screen.getByTestId(DIVIDER_SCROLL_CONTAINER_TEST_ID) as HTMLElement;

      vi.advanceTimersByTime(4001);
      currentTime = 4001;

      rerender(<Harness itemCount={2} anchoredBarOffsetPx={0} isVisible scrollHeight={1000} />);
      act(() => {
        let frame = frames.shift();
        while (frame) {
          frame(0);
          frame = frames.shift();
        }
      });
      // The deadline starts at activation, so the divider still wins even
      // though the persistent hidden portal was mounted for more than 4s.
      expect(scrollContainer.scrollTop).toBe(150);

      rerender(
        <Harness
          itemCount={2}
          anchoredBarOffsetPx={76}
          isVisible
          scrollHeight={1000}
          scrollLayoutKey="activation-window"
        />,
      );
      expect(scrollContainer.scrollTop).toBe(74);

      vi.advanceTimersByTime(4001);
      currentTime = 8002;
      rerender(
        <Harness
          itemCount={2}
          anchoredBarOffsetPx={100}
          isVisible
          scrollHeight={1000}
          scrollLayoutKey="settled"
        />,
      );
      expect(scrollContainer.scrollTop).toBe(74);
    } finally {
      vi.unstubAllGlobals();
      vi.useRealTimers();
    }
  });

  it("does not replace a pending layout restore with activation placement", () => {
    const frames: Array<FrameRequestCallback> = [];
    vi.stubGlobal("requestAnimationFrame", (callback: FrameRequestCallback) => {
      frames.push(callback);
      return frames.length;
    });
    mockDockviewState.pendingChatScrollTop = { scrollTop: 42, sessionId: "session-1", token: 1 };
    try {
      const { rerender } = render(
        <Harness
          itemCount={2}
          anchoredBarOffsetPx={0}
          dividerKey={null}
          isVisible={false}
          scrollHeight={1000}
        />,
      );
      const scrollContainer = screen.getByTestId(DIVIDER_SCROLL_CONTAINER_TEST_ID);
      scrollContainer.scrollTop = 250;

      rerender(
        <Harness
          itemCount={2}
          anchoredBarOffsetPx={0}
          dividerKey={null}
          isVisible
          scrollHeight={1000}
        />,
      );
      act(() => {
        for (const frame of frames.splice(0)) frame(0);
      });

      expect(scrollContainer.scrollTop).toBe(250);
      mockDockviewState.pendingChatScrollTop = null;
      rerender(
        <Harness
          itemCount={2}
          anchoredBarOffsetPx={0}
          dividerKey={null}
          isVisible
          scrollHeight={1000}
          scrollLayoutKey="restored"
        />,
      );
      expect(scrollContainer.scrollTop).toBe(250);
    } finally {
      vi.unstubAllGlobals();
    }
  });

  it("does not replace an explicit message target with activation placement", () => {
    const frames: Array<FrameRequestCallback> = [];
    vi.stubGlobal("requestAnimationFrame", (callback: FrameRequestCallback) => {
      frames.push(callback);
      return frames.length;
    });
    mockDockviewState.scrollTarget = { sessionId: "session-1" };
    try {
      const { rerender } = render(
        <Harness
          itemCount={2}
          anchoredBarOffsetPx={0}
          dividerKey={null}
          sessionId="session-1"
          isVisible={false}
          scrollHeight={1000}
        />,
      );
      const scrollContainer = screen.getByTestId(DIVIDER_SCROLL_CONTAINER_TEST_ID);
      scrollContainer.scrollTop = 250;

      rerender(
        <Harness
          itemCount={2}
          anchoredBarOffsetPx={0}
          dividerKey={null}
          sessionId="session-1"
          isVisible
          scrollHeight={1000}
        />,
      );
      act(() => {
        for (const frame of frames.splice(0)) frame(0);
      });

      expect(scrollContainer.scrollTop).toBe(250);
      mockDockviewState.scrollTarget = null;
      rerender(
        <Harness
          itemCount={2}
          anchoredBarOffsetPx={0}
          dividerKey={null}
          sessionId="session-1"
          isVisible
          scrollHeight={1000}
          scrollLayoutKey="target-consumed"
        />,
      );
      expect(scrollContainer.scrollTop).toBe(250);
    } finally {
      vi.unstubAllGlobals();
    }
  });

  it("does not bottom-place a disabled transcript during activation", () => {
    const frames: Array<FrameRequestCallback> = [];
    vi.stubGlobal("requestAnimationFrame", (callback: FrameRequestCallback) => {
      frames.push(callback);
      return frames.length;
    });
    try {
      const { rerender } = render(
        <Harness
          itemCount={2}
          anchoredBarOffsetPx={0}
          dividerKey={null}
          enabled={false}
          isVisible={false}
          scrollHeight={1000}
        />,
      );
      const scrollContainer = screen.getByTestId(DIVIDER_SCROLL_CONTAINER_TEST_ID);
      scrollContainer.scrollTop = 250;

      rerender(
        <Harness
          itemCount={2}
          anchoredBarOffsetPx={0}
          dividerKey={null}
          enabled={false}
          isVisible
          scrollHeight={1000}
        />,
      );
      act(() => {
        for (const frame of frames.splice(0)) frame(0);
      });

      expect(scrollContainer.scrollTop).toBe(250);
    } finally {
      vi.unstubAllGlobals();
    }
  });

  it("cancels pending activation placement when the transcript becomes inactive again", () => {
    const frames: Array<FrameRequestCallback> = [];
    vi.stubGlobal("requestAnimationFrame", (callback: FrameRequestCallback) => {
      frames.push(callback);
      return frames.length;
    });
    try {
      const { rerender } = render(
        <Harness
          itemCount={2}
          anchoredBarOffsetPx={0}
          dividerKey={null}
          isVisible={false}
          scrollHeight={1000}
        />,
      );
      const scrollContainer = screen.getByTestId(DIVIDER_SCROLL_CONTAINER_TEST_ID) as HTMLElement;
      scrollContainer.scrollTop = 250;

      rerender(
        <Harness
          itemCount={2}
          anchoredBarOffsetPx={0}
          dividerKey={null}
          isVisible
          scrollHeight={1000}
        />,
      );
      rerender(
        <Harness
          itemCount={2}
          anchoredBarOffsetPx={0}
          dividerKey={null}
          isVisible={false}
          scrollHeight={1000}
        />,
      );

      act(() => {
        for (const frame of frames.splice(0)) frame(0);
      });
      expect(scrollContainer.scrollTop).toBe(250);
    } finally {
      vi.unstubAllGlobals();
    }
  });

  it("re-scrolls the divider when the anchored bar's measured height arrives", () => {
    const { rerender } = render(<Harness itemCount={2} anchoredBarOffsetPx={0} />);
    const scrollContainer = document.querySelector<HTMLElement>(
      `[data-testid="${DIVIDER_SCROLL_CONTAINER_TEST_ID}"]`,
    );
    if (!scrollContainer) throw new Error(MISSING_SCROLL_CONTAINER_ERROR);
    expect(scrollContainer.scrollTop).toBe(150);

    rerender(<Harness itemCount={2} anchoredBarOffsetPx={76} />);

    expect(scrollContainer.scrollTop).toBe(74);
  });

  it("reasserts the divider after a loading layout shift with the same item count", () => {
    const { rerender } = render(
      <Harness itemCount={2} anchoredBarOffsetPx={0} scrollLayoutKey="loading" />,
    );
    const scrollContainer = document.querySelector<HTMLElement>(
      `[data-testid="${DIVIDER_SCROLL_CONTAINER_TEST_ID}"]`,
    );
    if (!scrollContainer) throw new Error(MISSING_SCROLL_CONTAINER_ERROR);
    expect(scrollContainer.scrollTop).toBe(150);

    rerender(
      <Harness
        itemCount={2}
        anchoredBarOffsetPx={0}
        scrollLayoutKey="settled"
        dividerDocumentTop={166}
      />,
    );

    expect(scrollContainer.scrollTop).toBe(66);
  });

  it("resynchronizes auto-scroll state after placing the divider", () => {
    const onDividerScroll = vi.fn();

    render(<Harness itemCount={2} anchoredBarOffsetPx={0} onDividerScroll={onDividerScroll} />);

    expect(onDividerScroll).toHaveBeenCalledTimes(1);
  });

  it("does not follow the bottom when work starts with an unread divider", () => {
    const markRef: { current?: () => void } = {};
    const { rerender } = render(
      <AutoScrollHarness isWorking={false} hasUnreadDivider={true} markRef={markRef} />,
    );
    const scrollContainer = document.querySelector<HTMLElement>(
      `[data-testid="${AUTO_SCROLL_CONTAINER_TEST_ID}"]`,
    );
    if (!scrollContainer) throw new Error("auto-scroll container did not render");
    setScrollMetrics(scrollContainer);
    scrollContainer.scrollTop = 123;
    markRef.current!();
    scrollContainer.dispatchEvent(new Event("scroll"));

    rerender(<AutoScrollHarness isWorking={true} hasUnreadDivider={true} />);

    expect(scrollContainer.scrollTop).toBe(123);
  });

  // @covers AC-UI-TRANSCRIPT-AUTO-SCROLL-001.19
  it.each([
    { motionEnabled: false, label: "motion disabled" },
    { motionEnabled: true, label: "motion enabled" },
  ])("pauses after a 30px upward wheel with $label", ({ motionEnabled }) => {
    const metrics = { scrollHeight: 1000, scrollTop: 600, clientHeight: 400 };
    const { rerender } = render(
      <AutoScrollHarness
        isWorking={false}
        hasUnreadDivider={false}
        motionEnabled={motionEnabled}
        metrics={metrics}
      />,
    );
    const scrollContainer = screen.getByTestId(AUTO_SCROLL_CONTAINER_TEST_ID);
    act(() => {
      scrollContainer.dispatchEvent(new WheelEvent("wheel", { deltaY: -30 }));
      metrics.scrollTop = 570;
      scrollContainer.dispatchEvent(new Event("scroll"));
    });

    rerender(
      <AutoScrollHarness
        isWorking={false}
        hasUnreadDivider={false}
        motionEnabled={motionEnabled}
        messages={[...TEST_MESSAGES, {} as Message]}
        metrics={metrics}
      />,
    );

    expect(metrics.scrollTop).toBe(570);
  });

  it.each([
    { motionEnabled: false, label: "motion disabled" },
    { motionEnabled: true, label: "motion enabled" },
  ])(
    "keeps upward intent when a queued follow scroll arrives before native movement ($label)",
    ({ motionEnabled }) => {
      let time = 0;
      let serial = 0;
      const frames = new Map<number, FrameRequestCallback>();
      vi.stubGlobal("requestAnimationFrame", (callback: FrameRequestCallback) => {
        frames.set(++serial, callback);
        return serial;
      });
      vi.stubGlobal("cancelAnimationFrame", (id: number) => frames.delete(id));
      const flushMotion = () => {
        for (let frame = 0; frame < 14; frame++)
          act(() => {
            time += 16;
            const callbacks = [...frames.values()];
            frames.clear();
            callbacks.forEach((callback) => callback(time));
          });
      };
      const metrics = { scrollHeight: 1000, scrollTop: 600, clientHeight: 400 };
      const props = {
        isWorking: false,
        hasUnreadDivider: false,
        motionEnabled,
        metrics,
        sessionId: "reading-session",
      };
      const view = render(<AutoScrollHarness {...props} />);
      try {
        const element = screen.getByTestId(AUTO_SCROLL_CONTAINER_TEST_ID);
        act(() => {
          element.dispatchEvent(new WheelEvent("wheel", { deltaY: -160 }));
          element.dispatchEvent(new Event("scroll"));
        });
        metrics.scrollHeight = 1021;
        view.rerender(
          <AutoScrollHarness {...props} messages={[...TEST_MESSAGES, {} as Message]} />,
        );
        act(() => {
          metrics.scrollTop = 440;
          element.dispatchEvent(new Event("scroll"));
        });
        metrics.scrollHeight = 1042;
        view.rerender(
          <AutoScrollHarness
            {...props}
            messages={[...TEST_MESSAGES, {} as Message, {} as Message]}
          />,
        );
        flushMotion();
        expect(metrics.scrollTop).toBe(440);

        act(() => {
          element.dispatchEvent(new WheelEvent("wheel", { deltaY: 1_000_000 }));
          metrics.scrollTop = 642;
          element.dispatchEvent(new Event("scroll"));
        });
        metrics.scrollHeight = 1063;
        view.rerender(
          <AutoScrollHarness
            {...props}
            messages={[...TEST_MESSAGES, {} as Message, {} as Message, {} as Message]}
          />,
        );
        flushMotion();
        if (motionEnabled) expect(Math.abs(metrics.scrollTop - 663)).toBeLessThanOrEqual(1);
        else expect(metrics.scrollTop).toBe(2_147_483_647);
      } finally {
        view.unmount();
        vi.unstubAllGlobals();
      }
    },
  );

  it("does not carry pending upward intent into another session", () => {
    const metrics = { scrollHeight: 1000, scrollTop: 600, clientHeight: 400 };
    const props = { isWorking: false, hasUnreadDivider: false, metrics };
    const view = render(<AutoScrollHarness {...props} sessionId="first" />);
    const element = screen.getByTestId(AUTO_SCROLL_CONTAINER_TEST_ID);
    act(() => {
      element.dispatchEvent(new WheelEvent("wheel", { deltaY: -160 }));
      element.dispatchEvent(new Event("scroll"));
    });
    view.rerender(<AutoScrollHarness {...props} sessionId="second" />);
    act(() => element.dispatchEvent(new Event("scroll")));
    metrics.scrollHeight = 1021;
    view.rerender(
      <AutoScrollHarness
        {...props}
        sessionId="second"
        messages={[...TEST_MESSAGES, {} as Message]}
      />,
    );
    expect(metrics.scrollTop).toBe(2_147_483_647);
  });

  it("resumes at bottom when native upward movement precedes its wheel handler", () => {
    const metrics = { scrollHeight: 1000, scrollTop: 600, clientHeight: 400 };
    const props = {
      isWorking: false,
      hasUnreadDivider: false,
      metrics,
      sessionId: "reading-session",
    };
    const view = render(<AutoScrollHarness {...props} />);
    const element = screen.getByTestId(AUTO_SCROLL_CONTAINER_TEST_ID);
    act(() => {
      metrics.scrollTop = 440;
      element.dispatchEvent(new WheelEvent("wheel", { deltaY: -160 }));
      element.dispatchEvent(new Event("scroll"));
    });
    metrics.scrollHeight = 1021;
    view.rerender(<AutoScrollHarness {...props} messages={[...TEST_MESSAGES, {} as Message]} />);
    expect(metrics.scrollTop).toBe(440);
    act(() => {
      element.dispatchEvent(new KeyboardEvent("keydown", { key: "PageDown", bubbles: true }));
      metrics.scrollTop = 621;
      element.dispatchEvent(new Event("scroll"));
    });
    metrics.scrollHeight = 1042;
    view.rerender(
      <AutoScrollHarness {...props} messages={[...TEST_MESSAGES, {} as Message, {} as Message]} />,
    );
    expect(metrics.scrollTop).toBe(2_147_483_647);
  });

  it.each(["PageDown", "ArrowDown", " ", "End", "touch"])(
    "resumes near-edge reading after fresh downward %s input",
    (input) => {
      const metrics = { scrollHeight: 1000, scrollTop: 600, clientHeight: 400 };
      const props = { isWorking: false, hasUnreadDivider: false, metrics };
      const view = render(<AutoScrollHarness {...props} />);
      const element = screen.getByTestId(AUTO_SCROLL_CONTAINER_TEST_ID);
      act(() => {
        metrics.scrollTop = 599;
        element.dispatchEvent(new WheelEvent("wheel", { deltaY: -1 }));
        element.dispatchEvent(new Event("scroll"));
        if (input === "touch") {
          element.dispatchEvent(touchEvent("touchstart", 100));
          element.dispatchEvent(touchEvent("touchmove", 80));
        } else {
          element.dispatchEvent(new KeyboardEvent("keydown", { key: input, bubbles: true }));
        }
        metrics.scrollTop = 600;
        element.dispatchEvent(new Event("scroll"));
      });
      metrics.scrollHeight = 1021;
      view.rerender(<AutoScrollHarness {...props} messages={[...TEST_MESSAGES, {} as Message]} />);
      expect(metrics.scrollTop).toBe(2_147_483_647);
    },
  );

  it.each(["textarea", "editable", "prevented"])(
    "keeps upward reading when End belongs to a nested %s target",
    (kind) => {
      const metrics = { scrollHeight: 1000, scrollTop: 600, clientHeight: 400 };
      const props = { isWorking: false, hasUnreadDivider: false, metrics };
      const view = render(<AutoScrollHarness {...props} />);
      const element = screen.getByTestId(AUTO_SCROLL_CONTAINER_TEST_ID);
      const target = document.createElement(kind === "textarea" ? "textarea" : "div");
      if (kind === "editable") target.setAttribute("contenteditable", "true");
      element.append(target);
      // Native scrollTop is clamped after the initial bottom placement.
      metrics.scrollTop = 600;
      act(() => {
        element.dispatchEvent(new WheelEvent("wheel", { deltaY: -160 }));
        const key = new KeyboardEvent("keydown", { key: "End", bubbles: true, cancelable: true });
        if (kind === "prevented") key.preventDefault();
        target.dispatchEvent(key);
        element.dispatchEvent(new Event("scroll"));
      });
      metrics.scrollHeight = 1021;
      view.rerender(<AutoScrollHarness {...props} messages={[...TEST_MESSAGES, {} as Message]} />);
      expect(metrics.scrollTop).toBe(600);
    },
  );

  it("lets keyboard End supersede pending upward intent", () => {
    const metrics = { scrollHeight: 1000, scrollTop: 600, clientHeight: 400 };
    const props = {
      isWorking: false,
      hasUnreadDivider: false,
      metrics,
      sessionId: "reading-session",
    };
    const view = render(<AutoScrollHarness {...props} />);
    const element = screen.getByTestId(AUTO_SCROLL_CONTAINER_TEST_ID);
    act(() => {
      element.dispatchEvent(new WheelEvent("wheel", { deltaY: -160 }));
      element.dispatchEvent(new Event("scroll"));
      element.dispatchEvent(new KeyboardEvent("keydown", { key: "End", bubbles: true }));
      metrics.scrollHeight = 1021;
      metrics.scrollTop = 621;
      element.dispatchEvent(new Event("scroll"));
    });
    metrics.scrollHeight = 1042;
    view.rerender(<AutoScrollHarness {...props} messages={[...TEST_MESSAGES, {} as Message]} />);
    expect(metrics.scrollTop).toBe(2_147_483_647);
  });

  it("resumes following at the measured bottom when content grows before the wheel scroll settles", () => {
    const metrics = { scrollHeight: 1000, scrollTop: 600, clientHeight: 400 };
    render(<AutoScrollHarness isWorking={false} hasUnreadDivider={false} metrics={metrics} />);
    const element = screen.getByTestId(AUTO_SCROLL_CONTAINER_TEST_ID);
    act(() => {
      element.dispatchEvent(new WheelEvent("wheel", { deltaY: -120 }));
      metrics.scrollTop = 480;
      element.dispatchEvent(new Event("scroll"));
      element.dispatchEvent(new WheelEvent("wheel", { deltaY: 1_000_000 }));
      metrics.scrollHeight = 1021;
      metrics.scrollTop = 600;
      element.dispatchEvent(new Event("scroll"));
    });
    expect(metrics.scrollTop).toBe(2_147_483_647);
  });

  it("keeps a partial downward wheel in history when later geometry reaches the old edge", () => {
    const metrics = { scrollHeight: 1000, scrollTop: 600, clientHeight: 400 };
    render(<AutoScrollHarness isWorking={false} hasUnreadDivider={false} metrics={metrics} />);
    const element = screen.getByTestId(AUTO_SCROLL_CONTAINER_TEST_ID);
    act(() => {
      element.dispatchEvent(new WheelEvent("wheel", { deltaY: -120 }));
      metrics.scrollTop = 480;
      element.dispatchEvent(new Event("scroll"));
      element.dispatchEvent(new WheelEvent("wheel", { deltaY: 50 }));
      metrics.scrollTop = 530;
      element.dispatchEvent(new Event("scroll"));
      metrics.scrollHeight = 1021;
      metrics.scrollTop = 600;
      element.dispatchEvent(new Event("scroll"));
    });
    expect(metrics.scrollTop).toBe(600);
  });

  it("keeps smooth follow timing after a wheel reaches the edge before appended content", () => {
    let time = 0;
    let serial = 0;
    const frames = new Map<number, FrameRequestCallback>();
    vi.stubGlobal("requestAnimationFrame", (callback: FrameRequestCallback) => {
      frames.set(++serial, callback);
      return serial;
    });
    vi.stubGlobal("cancelAnimationFrame", (id: number) => frames.delete(id));
    const metrics = { scrollHeight: 1000, scrollTop: 600, clientHeight: 400 };
    const view = render(
      <AutoScrollHarness
        isWorking={false}
        hasUnreadDivider={false}
        metrics={metrics}
        motionEnabled
      />,
    );
    try {
      const element = screen.getByTestId(AUTO_SCROLL_CONTAINER_TEST_ID);
      act(() => {
        element.dispatchEvent(new WheelEvent("wheel", { deltaY: -120 }));
        metrics.scrollTop = 480;
        element.dispatchEvent(new Event("scroll"));
        element.dispatchEvent(new WheelEvent("wheel", { deltaY: 1_000_000 }));
        metrics.scrollHeight = 1021;
        metrics.scrollTop = 600;
        element.dispatchEvent(new Event("scroll"));
      });
      expect(metrics.scrollTop).toBe(600);
      for (let frame = 0; frame < 14; frame++)
        act(() => {
          time += 16;
          const callbacks = [...frames.values()];
          frames.clear();
          callbacks.forEach((callback) => callback(time));
        });
      expect(Math.abs(metrics.scrollTop - 621)).toBeLessThanOrEqual(1);
    } finally {
      view.unmount();
      vi.unstubAllGlobals();
    }
  });

  it("keeps a reversed wheel intent in history when an older downward scroll arrives", () => {
    const metrics = { scrollHeight: 1000, scrollTop: 480, clientHeight: 400 };
    render(<AutoScrollHarness isWorking={false} hasUnreadDivider={false} metrics={metrics} />);
    const element = screen.getByTestId(AUTO_SCROLL_CONTAINER_TEST_ID);
    act(() => {
      element.dispatchEvent(new WheelEvent("wheel", { deltaY: 1_000_000 }));
      element.dispatchEvent(new WheelEvent("wheel", { deltaY: -30 }));
      metrics.scrollHeight = 1021;
      metrics.scrollTop = 600;
      element.dispatchEvent(new Event("scroll"));
    });
    expect(metrics.scrollTop).toBe(600);
  });

  it("does not follow an expired wheel intent after unrelated geometry changes", () => {
    const now = vi.spyOn(Date, "now").mockReturnValue(1000);
    try {
      const metrics = { scrollHeight: 1000, scrollTop: 480, clientHeight: 400 };
      render(<AutoScrollHarness isWorking={false} hasUnreadDivider={false} metrics={metrics} />);
      const element = screen.getByTestId(AUTO_SCROLL_CONTAINER_TEST_ID);
      act(() => {
        element.dispatchEvent(new WheelEvent("wheel", { deltaY: 1_000_000 }));
        element.dispatchEvent(new WheelEvent("wheel", { deltaY: -1 }));
        element.dispatchEvent(new WheelEvent("wheel", { deltaY: 1_000_000 }));
        now.mockReturnValue(1251);
        metrics.scrollHeight = 1021;
        metrics.scrollTop = 600;
        element.dispatchEvent(new Event("scroll"));
      });
      expect(metrics.scrollTop).toBe(600);
    } finally {
      now.mockRestore();
    }
  });

  it("keeps an explicit reader position after a pending downward wheel", () => {
    const metrics = { scrollHeight: 1000, scrollTop: 480, clientHeight: 400 };
    const markRef: { current?: () => void } = {};
    render(
      <AutoScrollHarness
        isWorking={false}
        hasUnreadDivider={false}
        metrics={metrics}
        markRef={markRef}
      />,
    );
    const element = screen.getByTestId(AUTO_SCROLL_CONTAINER_TEST_ID);
    act(() => {
      element.dispatchEvent(new WheelEvent("wheel", { deltaY: 1_000_000 }));
      markRef.current?.();
      metrics.scrollHeight = 1021;
      metrics.scrollTop = 600;
      element.dispatchEvent(new Event("scroll"));
    });
    expect(metrics.scrollTop).toBe(600);
  });

  it("does not read transcript bounds for an inactive downward wheel", () => {
    render(<AutoScrollHarness isWorking={false} hasUnreadDivider={false} isVisible={false} />);
    const element = screen.getByTestId(AUTO_SCROLL_CONTAINER_TEST_ID);
    let reads = 0;
    Object.defineProperty(element, "scrollHeight", {
      configurable: true,
      get: () => {
        reads++;
        return 1000;
      },
    });
    act(() => element.dispatchEvent(new WheelEvent("wheel", { deltaY: 1_000_000 })));
    expect(reads).toBe(0);
  });

  // @covers AC-UI-TRANSCRIPT-AUTO-SCROLL-001.20
  it("does not force a reader to bottom when work starts", () => {
    const metrics = { scrollHeight: 1000, scrollTop: 600, clientHeight: 400 };
    const { rerender } = render(
      <AutoScrollHarness isWorking={false} hasUnreadDivider={false} metrics={metrics} />,
    );
    const scrollContainer = screen.getByTestId(AUTO_SCROLL_CONTAINER_TEST_ID);
    act(() => {
      scrollContainer.dispatchEvent(new WheelEvent("wheel", { deltaY: -250 }));
      metrics.scrollTop = 350;
      scrollContainer.dispatchEvent(new Event("scroll"));
    });

    rerender(
      <AutoScrollHarness
        isWorking
        hasUnreadDivider={false}
        messages={TEST_MESSAGES}
        metrics={metrics}
      />,
    );

    expect(metrics.scrollTop).toBe(350);
  });

  it("logs a work-start bottom write separately from initial placement", () => {
    const consoleDebug = vi.spyOn(console, "debug").mockImplementation(() => undefined);
    try {
      const { rerender } = render(
        <AutoScrollHarness isWorking={false} hasUnreadDivider={false} sessionId="session-1" />,
      );
      const scrollContainer = screen.getByTestId(AUTO_SCROLL_CONTAINER_TEST_ID);
      setScrollMetrics(scrollContainer);

      rerender(<AutoScrollHarness isWorking hasUnreadDivider={false} sessionId="session-1" />);

      const output = consoleDebug.mock.calls.flat().join("\n");
      expect(output).toContain("[messages:scroll-placement] work-start bottom sessionId=session-1");
    } finally {
      consoleDebug.mockRestore();
    }
  });

  it("does not follow appended messages after the divider scroll marks the reader away from bottom", () => {
    const markRef: { current?: () => void } = {};
    const { rerender } = render(
      <AutoScrollHarness isWorking={false} hasUnreadDivider={true} markRef={markRef} />,
    );
    const scrollContainer = document.querySelector<HTMLElement>(
      `[data-testid="${AUTO_SCROLL_CONTAINER_TEST_ID}"]`,
    );
    if (!scrollContainer) throw new Error("auto-scroll container did not render");
    setScrollMetrics(scrollContainer);
    scrollContainer.scrollTop = 123;
    markRef.current?.();

    rerender(
      <AutoScrollHarness
        isWorking={false}
        hasUnreadDivider={true}
        messages={[...TEST_MESSAGES, {} as Message]}
        markRef={markRef}
      />,
    );

    expect(scrollContainer.scrollTop).toBe(123);
  });

  it("uses a WebKit-safe maximum offset for pinned appends", () => {
    const { rerender } = render(
      <AutoScrollHarness isWorking={false} hasUnreadDivider={false} messages={TEST_MESSAGES} />,
    );
    const scrollContainer = screen.getByTestId(AUTO_SCROLL_CONTAINER_TEST_ID);
    let scrollTop = 600;
    let writes = 0;
    Object.defineProperties(scrollContainer, {
      scrollHeight: {
        configurable: true,
        get: () => {
          throw new Error("pinned append must not read scrollHeight");
        },
      },
      clientHeight: { configurable: true, value: 400 },
      scrollTop: {
        configurable: true,
        get: () => scrollTop,
        set: (value: number) => {
          writes += 1;
          scrollTop = value;
        },
      },
    });

    expect(() => {
      rerender(
        <AutoScrollHarness
          isWorking={false}
          hasUnreadDivider={false}
          messages={[...TEST_MESSAGES, {} as Message]}
        />,
      );
    }).not.toThrow();
    expect(writes).toBe(1);
    expect(scrollTop).toBe(2_147_483_647);
  });

  it("logs a message-update bottom write separately from initial placement", () => {
    const consoleDebug = vi.spyOn(console, "debug").mockImplementation(() => undefined);
    try {
      const { rerender } = render(
        <AutoScrollHarness
          isWorking={false}
          hasUnreadDivider={false}
          messages={TEST_MESSAGES}
          sessionId="session-1"
        />,
      );
      const scrollContainer = screen.getByTestId(AUTO_SCROLL_CONTAINER_TEST_ID);
      setScrollMetrics(scrollContainer);

      rerender(
        <AutoScrollHarness
          isWorking={false}
          hasUnreadDivider={false}
          messages={[...TEST_MESSAGES, {} as Message]}
          sessionId="session-1"
        />,
      );

      const output = consoleDebug.mock.calls.flat().join("\n");
      expect(output).toContain(
        "[messages:scroll-placement] message-update bottom sessionId=session-1",
      );
    } finally {
      consoleDebug.mockRestore();
    }
  });

  it("restores the disabled offset after a transient layout clamp", () => {
    const { rerender } = render(
      <AutoScrollHarness isWorking={false} hasUnreadDivider={false} enabled />,
    );
    const scrollContainer = document.querySelector<HTMLElement>(
      `[data-testid="${AUTO_SCROLL_CONTAINER_TEST_ID}"]`,
    );
    if (!scrollContainer) throw new Error("auto-scroll container did not render");
    setScrollMetrics(scrollContainer);
    scrollContainer.scrollTop = 600;

    rerender(<AutoScrollHarness isWorking={false} hasUnreadDivider={false} enabled={false} />);
    // Model the browser temporarily reducing the maximum scroll offset while
    // the composer clears, before the appended transcript row is committed.
    scrollContainer.scrollTop = 568;
    act(() => {
      scrollContainer.dispatchEvent(new Event("scroll"));
    });
    rerender(
      <AutoScrollHarness
        isWorking
        hasUnreadDivider={false}
        enabled={false}
        messages={[...TEST_MESSAGES, {} as Message]}
      />,
    );

    expect(scrollContainer.scrollTop).toBe(600);
  });

  it("cancels an unconfirmed position when initial placement detaches before its frame", () => {
    const frames = new Map<number, FrameRequestCallback>();
    let frameId = 0;
    vi.stubGlobal("requestAnimationFrame", (callback: FrameRequestCallback) => {
      frames.set(++frameId, callback);
      return frameId;
    });
    vi.stubGlobal("cancelAnimationFrame", (id: number) => frames.delete(id));
    const view = render(
      <AutoScrollHarness
        isWorking={false}
        hasUnreadDivider={false}
        sessionId="unconfirmed-placement"
        initialPlacementPending
        metrics={{ scrollHeight: 1000, scrollTop: 275, clientHeight: 400 }}
      />,
    );
    try {
      const root = screen.getByTestId(AUTO_SCROLL_CONTAINER_TEST_ID);
      act(() => root.dispatchEvent(new Event("scroll")));
      expect(frames.size).toBe(1);
      const late = [...frames.values()][0];
      view.unmount();
      const remainingFrames = frames.size;
      act(() => late(16));
      expect(transcriptScrollTopWrites).not.toHaveBeenCalled();
      expect(remainingFrames).toBe(0);
    } finally {
      view.unmount();
      vi.unstubAllGlobals();
    }
  });

  it("persists the last visible disabled offset through hide, unmount, and remount", () => {
    const metrics = { scrollHeight: 1000, scrollTop: 300, clientHeight: 400 };
    const sessionId = "session-1";
    const { rerender, unmount } = render(
      <AutoScrollHarness
        isWorking={false}
        hasUnreadDivider={false}
        enabled={false}
        isVisible
        sessionId={sessionId}
        metrics={metrics}
      />,
    );
    const scrollContainer = screen.getByTestId(AUTO_SCROLL_CONTAINER_TEST_ID);
    metrics.scrollTop = 275;
    act(() => {
      scrollContainer.dispatchEvent(new Event("wheel"));
      scrollContainer.dispatchEvent(new Event("scroll"));
    });

    rerender(
      <AutoScrollHarness
        isWorking={false}
        hasUnreadDivider={false}
        enabled={false}
        isVisible={false}
        sessionId={sessionId}
        metrics={metrics}
      />,
    );
    unmount();

    expect(transcriptScrollTopWrites).toHaveBeenLastCalledWith(sessionId, 275);

    metrics.scrollTop = 0;
    render(
      <NativeScrollManagementHarness
        items={[transcriptMessage("restored-message")]}
        metrics={metrics}
        sessionId={sessionId}
        enabled={false}
      />,
    );

    expect(metrics.scrollTop).toBe(275);
  });

  it("does not write hidden appended content and catches up after activation", () => {
    const frames: Array<FrameRequestCallback> = [];
    vi.stubGlobal("requestAnimationFrame", (callback: FrameRequestCallback) => {
      frames.push(callback);
      return frames.length;
    });
    const metrics = { scrollHeight: 1000, scrollTop: 600, clientHeight: 400 };
    try {
      const { rerender } = render(
        <AutoScrollHarness isWorking={false} hasUnreadDivider={false} metrics={metrics} />,
      );
      const scrollContainer = screen.getByTestId(AUTO_SCROLL_CONTAINER_TEST_ID);
      metrics.scrollTop = 600;

      rerender(
        <AutoScrollHarness
          isWorking={false}
          hasUnreadDivider={false}
          messages={[...TEST_MESSAGES, {} as Message]}
          isVisible={false}
          metrics={metrics}
        />,
      );
      expect(scrollContainer.scrollTop).toBe(600);

      rerender(
        <AutoScrollHarness
          isWorking={false}
          hasUnreadDivider={false}
          messages={[...TEST_MESSAGES, {} as Message]}
          isVisible
          metrics={metrics}
        />,
      );
      metrics.scrollTop = 600;
      act(() => {
        for (let frame = frames.shift(); frame; frame = frames.shift()) frame(0);
      });

      expect(scrollContainer.scrollTop).toBe(2_147_483_647);
    } finally {
      vi.unstubAllGlobals();
    }
  });

  it.each([
    { label: "disabled", enabled: false },
    { label: "manually away while enabled", enabled: true },
  ])("preserves the $label reader position on activation", ({ enabled }) => {
    const frames: Array<FrameRequestCallback> = [];
    vi.stubGlobal("requestAnimationFrame", (callback: FrameRequestCallback) => {
      frames.push(callback);
      return frames.length;
    });
    const metrics = { scrollHeight: 1000, scrollTop: 300, clientHeight: 400 };
    try {
      const markRef: { current?: () => void } = {};
      const { rerender } = render(
        <AutoScrollHarness
          isWorking={false}
          hasUnreadDivider={false}
          enabled={enabled}
          markRef={markRef}
          metrics={metrics}
        />,
      );
      const scrollContainer = screen.getByTestId(AUTO_SCROLL_CONTAINER_TEST_ID);
      metrics.scrollTop = 300;
      scrollContainer.dispatchEvent(new Event("scroll"));
      if (!enabled) markRef.current?.();

      rerender(
        <AutoScrollHarness
          isWorking={false}
          hasUnreadDivider={false}
          enabled={enabled}
          markRef={markRef}
          isVisible={false}
          messages={[...TEST_MESSAGES, {} as Message]}
          metrics={metrics}
        />,
      );
      metrics.scrollTop = 300;
      rerender(
        <AutoScrollHarness
          isWorking={false}
          hasUnreadDivider={false}
          enabled={enabled}
          markRef={markRef}
          isVisible
          messages={[...TEST_MESSAGES, {} as Message]}
          metrics={metrics}
        />,
      );
      metrics.scrollTop = 300;
      act(() => {
        for (const frame of frames.splice(0)) frame(0);
      });

      expect(scrollContainer.scrollTop).toBe(300);
    } finally {
      vi.unstubAllGlobals();
    }
  });

  it("adopts an offset from an explicit user scroll while disabled", () => {
    const { rerender } = render(
      <AutoScrollHarness isWorking={false} hasUnreadDivider={false} enabled />,
    );
    const scrollContainer = screen.getByTestId(AUTO_SCROLL_CONTAINER_TEST_ID);
    setScrollMetrics(scrollContainer);
    scrollContainer.scrollTop = 600;

    rerender(<AutoScrollHarness isWorking={false} hasUnreadDivider={false} enabled={false} />);
    act(() => {
      scrollContainer.dispatchEvent(new Event("wheel"));
      scrollContainer.scrollTop = 400;
      scrollContainer.dispatchEvent(new Event("scroll"));
    });
    rerender(
      <AutoScrollHarness
        isWorking
        hasUnreadDivider={false}
        enabled={false}
        messages={[...TEST_MESSAGES, {} as Message]}
      />,
    );

    expect(scrollContainer.scrollTop).toBe(400);
  });

  it("never re-scrolls once the reader has started scrolling, even if the anchored bar's height changes afterward", () => {
    const { rerender, container } = render(<Harness itemCount={2} anchoredBarOffsetPx={0} />);
    const scrollContainer = container.querySelector<HTMLElement>(
      `[data-testid="${DIVIDER_SCROLL_CONTAINER_TEST_ID}"]`,
    );
    if (!scrollContainer) throw new Error(MISSING_SCROLL_CONTAINER_ERROR);
    expect(scrollContainer.scrollTop).toBe(150);

    scrollContainer.dispatchEvent(new WheelEvent("wheel", { deltaY: -1, bubbles: true }));

    rerender(<Harness itemCount={2} anchoredBarOffsetPx={76} />);

    expect(scrollContainer.scrollTop).toBe(150);
  });

  it("never scrolls the divider when there is no unread boundary, regardless of anchored-bar height changes", () => {
    const { rerender } = render(
      <Harness itemCount={2} anchoredBarOffsetPx={0} dividerKey={null} />,
    );
    const scrollContainer = document.querySelector<HTMLElement>(
      `[data-testid="${DIVIDER_SCROLL_CONTAINER_TEST_ID}"]`,
    );
    if (!scrollContainer) throw new Error(MISSING_SCROLL_CONTAINER_ERROR);
    expect(scrollContainer.scrollTop).toBe(0);

    rerender(<Harness itemCount={2} anchoredBarOffsetPx={76} dividerKey={null} />);

    expect(scrollContainer.scrollTop).toBe(0);
  });

  it("stops re-scrolling once the settling window has elapsed, even without any user interaction", () => {
    vi.useFakeTimers();

    const { rerender } = render(<Harness itemCount={2} anchoredBarOffsetPx={0} />);
    const scrollContainer = document.querySelector<HTMLElement>(
      `[data-testid="${DIVIDER_SCROLL_CONTAINER_TEST_ID}"]`,
    );
    if (!scrollContainer) throw new Error(MISSING_SCROLL_CONTAINER_ERROR);
    expect(scrollContainer.scrollTop).toBe(150);

    // Past the 4s settling window (e.g. a scrollbar drag with no
    // wheel/touch/key event to catch — the correction must freeze anyway).
    vi.advanceTimersByTime(4001);
    rerender(<Harness itemCount={2} anchoredBarOffsetPx={76} />);

    expect(scrollContainer.scrollTop).toBe(150);
    vi.useRealTimers();
  });
});

type ScrollToMessageHandle = (
  messageId: string,
  options?: { align?: "start" | "center" },
) => boolean;

/** Renders a scroll root containing the given message rows and reports the useScrollToMessage handle. */
function ScrollToMessageHarness({
  rows,
  onHandle,
  motionEnabled = true,
  children,
}: {
  rows: string[];
  motionEnabled?: boolean;
  onHandle: (handle: ScrollToMessageHandle) => void;
  children?: ReactNode;
}) {
  const scrollRef = useRef<HTMLDivElement>(null);
  const { scrollToMessage } = useScrollToMessage(
    scrollRef,
    (performScroll) => performScroll(),
    motionEnabled,
  );
  useLayoutEffect(() => {
    onHandle(scrollToMessage);
  }, [onHandle, scrollToMessage]);
  return (
    <div ref={scrollRef} data-testid={SCROLL_TO_MESSAGE_ROOT}>
      {children ?? rows.map((id) => <div key={id} id={`msg-${id}`} />)}
    </div>
  );
}

function testOpensCompletedTurnBeforeNavigation(scrollReceivers: HTMLElement[]) {
  let scroll!: ScrollToMessageHandle;
  const handleToggle = vi.fn(() => {
    const row = document.querySelector<HTMLElement>('[id="msg-completed-target"]');
    if (row) row.hidden = false;
  });
  const view = render(
    <ScrollToMessageHarness
      rows={[]}
      onHandle={(fn) => {
        scroll = fn;
      }}
    >
      <button
        type="button"
        data-testid="completed-turn-toggle"
        aria-controls="msg-completed-target"
        onClick={handleToggle}
      />
      <div id="msg-completed-target" data-completed-turn-row="session-1:turn-1" hidden />
    </ScrollToMessageHarness>,
  );
  const row = view.container.querySelector<HTMLElement>('[id="msg-completed-target"]')!;

  act(() => {
    expect(scroll("completed-target")).toBe(true);
  });

  expect(handleToggle).toHaveBeenCalledOnce();
  expect(row.hidden).toBe(false);
  expect(scrollReceivers).toEqual([row]);
}

describe("useScrollToMessage — root-scoped row lookup", () => {
  let scrollIntoView: ReturnType<typeof vi.spyOn>;
  let scrollReceivers: HTMLElement[];

  beforeEach(() => {
    scrollReceivers = [];
    scrollIntoView = vi.spyOn(HTMLElement.prototype, "scrollIntoView").mockImplementation(function (
      this: HTMLElement,
    ) {
      scrollReceivers.push(this);
    });
  });

  afterEach(() => {
    scrollIntoView.mockRestore();
  });

  /** Renders a ScrollToMessageHarness for the given rows and returns its scroll handle. */
  function renderHandle(rows: string[]) {
    const boxed: { current: ScrollToMessageHandle | null } = { current: null };
    render(
      <ScrollToMessageHarness
        rows={rows}
        onHandle={(next) => {
          boxed.current = next;
        }}
      />,
    );
    const handle = boxed.current;
    if (!handle) throw new Error("scroll handle did not render");
    return handle;
  }

  it("navigates to the owning disclosure for a folded tool hit", () => {
    let scroll!: ScrollToMessageHandle;
    const view = render(
      <ScrollToMessageHarness
        rows={["turn-group-a"]}
        onHandle={(fn) => {
          scroll = fn;
        }}
      />,
    );
    const row = view.container.querySelector<HTMLElement>("#msg-turn-group-a")!;
    row.dataset.activityMembers = "a b";
    act(() => {
      expect(scroll("b")).toBe(true);
    });
    expect(scrollReceivers).toEqual([row]);
  });

  it("returns false and does not scroll when the row is absent from the owning root", () => {
    const handle = renderHandle(["other"]);

    expect(handle("missing")).toBe(false);
    expect(scrollIntoView).not.toHaveBeenCalled();
  });

  it("returns true and scrolls the row into view with the requested alignment", () => {
    const handle = renderHandle([TARGET_MESSAGE_ID]);

    expect(handle(TARGET_MESSAGE_ID, { align: "start" })).toBe(true);
    expect(scrollIntoView).toHaveBeenCalledWith({
      block: "start",
      behavior: "smooth",
    });

    scrollIntoView.mockClear();
    expect(handle(TARGET_MESSAGE_ID)).toBe(true);
    expect(scrollIntoView).toHaveBeenCalledWith({
      block: "center",
      behavior: "smooth",
    });
  });

  it("resolves and scrolls only the matching row when duplicate ids exist across mounted lists", () => {
    const firstHandle: { current: ScrollToMessageHandle | null } = { current: null };
    const secondHandle: { current: ScrollToMessageHandle | null } = { current: null };
    const results = render(
      <>
        <ScrollToMessageHarness
          rows={["dup"]}
          onHandle={(next) => {
            firstHandle.current = next;
          }}
        />
        <ScrollToMessageHarness
          rows={["dup"]}
          onHandle={(next) => {
            secondHandle.current = next;
          }}
        />
      </>,
    );
    const h1 = firstHandle.current;
    const h2 = secondHandle.current;
    if (!h1 || !h2) throw new Error("handles did not render");
    const rows = results.container.querySelectorAll("#msg-dup");

    expect(h1("dup")).toBe(true);
    expect(h2("dup")).toBe(true);
    // Each handle scrolled its own list's row. A document-global
    // implementation would resolve both handles to the SAME (first) row and
    // still call scrollIntoView twice — pin the receivers instead: the first
    // handle's target must live in the first root and the second handle's in
    // the second root.
    const roots = results.container.querySelectorAll(`[data-testid="${SCROLL_TO_MESSAGE_ROOT}"]`);
    expect(roots).toHaveLength(2);
    expect(scrollIntoView).toHaveBeenCalledTimes(2);
    expect(scrollReceivers).toHaveLength(2);
    expect(roots[0].contains(scrollReceivers[0])).toBe(true);
    expect(roots[0].contains(scrollReceivers[1])).toBe(false);
    expect(roots[1].contains(scrollReceivers[1])).toBe(true);
    expect(roots[1].contains(scrollReceivers[0])).toBe(false);
    expect(rows).toHaveLength(2);
  });
});

describe("completed turn scroll navigation", () => {
  let scrollIntoView: ReturnType<typeof vi.spyOn>;
  let scrollReceivers: HTMLElement[];

  beforeEach(() => {
    scrollReceivers = [];
    scrollIntoView = vi.spyOn(HTMLElement.prototype, "scrollIntoView").mockImplementation(function (
      this: HTMLElement,
    ) {
      scrollReceivers.push(this);
    });
  });

  afterEach(() => scrollIntoView.mockRestore());

  it("opens a completed turn before navigating to one of its hidden rows", () =>
    testOpensCompletedTurnBeforeNavigation(scrollReceivers));
});

// eslint-disable-next-line max-lines-per-function -- keeps both canceled-scroll regressions together.
describe("useScrollToMessage — canceled-scroll landing", () => {
  it("rechecks start alignment when the anchored-bar margin grows during the jump", () => {
    const frames: Array<() => void> = [];
    vi.stubGlobal("requestAnimationFrame", (callback: () => void) => {
      frames.push(callback);
      return frames.length;
    });
    vi.stubGlobal("cancelAnimationFrame", () => {});
    let margin = 17;
    vi.spyOn(window, "getComputedStyle").mockImplementation(
      () => ({ scrollMarginTop: `${margin}px` }) as CSSStyleDeclaration,
    );
    vi.spyOn(HTMLElement.prototype, "scrollIntoView").mockImplementation(function (
      this: HTMLElement,
    ) {
      // The jump begins before the measured anchored-bar height is applied.
      const root = this.parentElement;
      if (root) root.scrollTop = 120 - 17;
    });
    try {
      const boxedHandle: { current: ScrollToMessageHandle | null } = { current: null };
      const { container } = render(
        <ScrollToMessageHarness
          rows={[TARGET_MESSAGE_ID]}
          onHandle={(next) => {
            boxedHandle.current = next;
          }}
        />,
      );
      const handle = boxedHandle.current;
      if (!handle) throw new Error(HANDLE_RENDER_ERROR);
      const root = container.querySelector<HTMLElement>(
        `[data-testid="${SCROLL_TO_MESSAGE_ROOT}"]`,
      );
      const target = container.querySelector(`#msg-${TARGET_MESSAGE_ID}`);
      if (!root || !target) throw new Error(HARNESS_RENDER_ERROR);
      Object.defineProperty(root, "scrollTop", {
        configurable: true,
        writable: true,
        value: 0,
      });
      Object.defineProperty(root, "scrollHeight", { configurable: true, value: 1000 });
      Object.defineProperty(root, "clientHeight", { configurable: true, value: 400 });
      Object.defineProperty(root, "getBoundingClientRect", {
        configurable: true,
        value: () => createRect(0, 400),
      });
      Object.defineProperty(target, "getBoundingClientRect", {
        configurable: true,
        value: () => createRect(120 - root.scrollTop, 20),
      });

      expect(handle(TARGET_MESSAGE_ID, { align: "start" })).toBe(true);
      act(() => {
        const firstFrame = frames.shift();
        if (firstFrame) firstFrame();
      });
      margin = 92;
      for (let i = 0; i < 10; i += 1) {
        act(() => {
          const pending = frames.splice(0);
          for (const frame of pending) frame();
        });
      }

      expect(root.scrollTop).toBe(28);
    } finally {
      vi.unstubAllGlobals();
      vi.restoreAllMocks();
    }
  });

  it("force-lands the alignment when the smooth scroll is canceled without moving", () => {
    // Round-12 regression: the verifier must NOT exit on the first frame of
    // movement (or no movement). A dockview restore that cancels the smooth
    // scroll leaves the row misaligned; the verifier watches a bounded frame
    // window and lands the requested alignment.
    const frames: Array<() => void> = [];
    vi.stubGlobal("requestAnimationFrame", (callback: () => void) => {
      frames.push(callback);
      return frames.length;
    });
    vi.stubGlobal("cancelAnimationFrame", () => {});
    const scrollIntoView = vi
      .spyOn(HTMLElement.prototype, "scrollIntoView")
      .mockImplementation(() => {});
    try {
      const boxedHandle: { current: ScrollToMessageHandle | null } = { current: null };
      const { container } = render(
        <ScrollToMessageHarness
          rows={[TARGET_MESSAGE_ID]}
          onHandle={(next) => {
            boxedHandle.current = next;
          }}
        />,
      );
      const handle = boxedHandle.current;
      if (!handle) throw new Error(HANDLE_RENDER_ERROR);
      const root = container.querySelector<HTMLElement>(
        `[data-testid="${SCROLL_TO_MESSAGE_ROOT}"]`,
      );
      const target = container.querySelector(`#msg-${TARGET_MESSAGE_ID}`);
      if (!root || !target) throw new Error(HARNESS_RENDER_ERROR);
      Object.defineProperty(root, "scrollTop", {
        configurable: true,
        writable: true,
        value: 0,
      });
      Object.defineProperty(root, "getBoundingClientRect", {
        configurable: true,
        value: () => createRect(0, 400),
      });
      // The target sits 120px below the scrollport top and moves with scroll.
      Object.defineProperty(target, "getBoundingClientRect", {
        configurable: true,
        value: () => createRect(120 - root.scrollTop, 20),
      });

      expect(handle(TARGET_MESSAGE_ID, { align: "start" })).toBe(true);

      // The smooth scroll never moves the container on its own; the verifier
      // must land the alignment within its bounded window.
      for (let i = 0; i < 10; i += 1) {
        act(() => {
          const pending = frames.splice(0);
          for (const frame of pending) frame();
        });
      }
      expect(root.scrollTop).toBe(120);
    } finally {
      vi.unstubAllGlobals();
      scrollIntoView.mockRestore();
    }
  });

  it("does not correct a centered row that is offset by scroll margin", () => {
    const frames: Array<() => void> = [];
    vi.stubGlobal("requestAnimationFrame", (callback: () => void) => {
      frames.push(callback);
      return frames.length;
    });
    vi.stubGlobal("cancelAnimationFrame", () => {});
    const scrollIntoView = vi
      .spyOn(HTMLElement.prototype, "scrollIntoView")
      .mockImplementation(() => {});
    vi.spyOn(window, "getComputedStyle").mockReturnValue({
      scrollMarginTop: "20px",
    } as CSSStyleDeclaration);
    try {
      const boxedHandle: { current: ScrollToMessageHandle | null } = { current: null };
      const { container } = render(
        <ScrollToMessageHarness
          rows={[TARGET_MESSAGE_ID]}
          onHandle={(next) => {
            boxedHandle.current = next;
          }}
        />,
      );
      const handle = boxedHandle.current;
      if (!handle) throw new Error(HANDLE_RENDER_ERROR);
      const root = container.querySelector<HTMLElement>(
        `[data-testid="${SCROLL_TO_MESSAGE_ROOT}"]`,
      );
      const target = container.querySelector(`#msg-${TARGET_MESSAGE_ID}`);
      if (!root || !target) throw new Error(HARNESS_RENDER_ERROR);
      let scrollTop = 0;
      let writes = 0;
      Object.defineProperties(root, {
        scrollTop: {
          configurable: true,
          get: () => scrollTop,
          set: (value: number) => {
            writes += 1;
            scrollTop = value;
          },
        },
        scrollHeight: { configurable: true, value: 1000 },
        clientHeight: { configurable: true, value: 400 },
        getBoundingClientRect: {
          configurable: true,
          value: () => createRect(0, 400),
        },
      });
      Object.defineProperty(target, "getBoundingClientRect", {
        configurable: true,
        // Center alignment with a 20px scroll margin places the row center
        // 10px below the viewport center.
        value: () => createRect(200, 20),
      });

      expect(handle(TARGET_MESSAGE_ID)).toBe(true);
      for (let i = 0; i < 2; i += 1) {
        act(() => {
          const pending = frames.splice(0);
          for (const frame of pending) frame();
        });
      }

      expect(writes).toBe(0);
      expect(scrollTop).toBe(0);
    } finally {
      vi.unstubAllGlobals();
      scrollIntoView.mockRestore();
    }
  });

  it("accepts the nearest reachable position when start alignment is beyond the scroll range", () => {
    const frames: Array<() => void> = [];
    vi.stubGlobal("requestAnimationFrame", (callback: () => void) => {
      frames.push(callback);
      return frames.length;
    });
    vi.stubGlobal("cancelAnimationFrame", () => {});
    const scrollIntoView = vi
      .spyOn(HTMLElement.prototype, "scrollIntoView")
      .mockImplementation(() => {});
    try {
      const boxedHandle: { current: ScrollToMessageHandle | null } = { current: null };
      const { container } = render(
        <ScrollToMessageHarness
          rows={[TARGET_MESSAGE_ID]}
          onHandle={(next) => {
            boxedHandle.current = next;
          }}
        />,
      );
      const handle = boxedHandle.current;
      if (!handle) throw new Error(HANDLE_RENDER_ERROR);
      const root = container.querySelector<HTMLElement>(
        `[data-testid="${SCROLL_TO_MESSAGE_ROOT}"]`,
      );
      const target = container.querySelector(`#msg-${TARGET_MESSAGE_ID}`);
      if (!root || !target) throw new Error(HARNESS_RENDER_ERROR);
      let scrollTop = 0;
      Object.defineProperties(root, {
        scrollTop: {
          configurable: true,
          get: () => scrollTop,
          set: (value: number) => {
            scrollTop = Math.min(value, 100);
          },
        },
        scrollHeight: { configurable: true, value: 500 },
        clientHeight: { configurable: true, value: 400 },
        getBoundingClientRect: {
          configurable: true,
          value: () => createRect(0, 400),
        },
      });
      Object.defineProperty(target, "getBoundingClientRect", {
        configurable: true,
        value: () => createRect(180 - scrollTop, 20),
      });

      expect(handle(TARGET_MESSAGE_ID, { align: "start" })).toBe(true);
      act(() => frames.splice(0).forEach((frame) => frame()));
      act(() => frames.splice(0).forEach((frame) => frame()));
      act(() => frames.splice(0).forEach((frame) => frame()));
      act(() => frames.splice(0).forEach((frame) => frame()));

      expect(scrollTop).toBe(100);
      expect(frames).toHaveLength(0);
    } finally {
      vi.unstubAllGlobals();
      scrollIntoView.mockRestore();
    }
  });
});

describe("useScrollToMessage — superseded verifiers", () => {
  it("lets a newer scroll supersede an in-flight verifier without stale force-landing", () => {
    // Round-14 regression: a verifier scheduled by prompt A must not force-
    // land the transcript after a newer prompt B consumed. The generation
    // guard makes A's callback bail; B's lands the target.
    const frames: Array<() => void> = [];
    vi.stubGlobal("requestAnimationFrame", (callback: () => void) => {
      frames.push(callback);
      return frames.length;
    });
    vi.stubGlobal("cancelAnimationFrame", () => {});
    const scrollIntoView = vi
      .spyOn(HTMLElement.prototype, "scrollIntoView")
      .mockImplementation(() => {});
    try {
      const boxedHandle: { current: ScrollToMessageHandle | null } = { current: null };
      const { container } = render(
        <ScrollToMessageHarness
          rows={["target-a", "target-b"]}
          onHandle={(next) => {
            boxedHandle.current = next;
          }}
        />,
      );
      const handle = boxedHandle.current;
      if (!handle) throw new Error(HANDLE_RENDER_ERROR);
      const root = container.querySelector<HTMLElement>(
        `[data-testid="${SCROLL_TO_MESSAGE_ROOT}"]`,
      );
      const targetA = container.querySelector("#msg-target-a");
      const targetB = container.querySelector("#msg-target-b");
      if (!root || !targetA || !targetB) throw new Error(HARNESS_RENDER_ERROR);
      Object.defineProperty(root, "scrollTop", {
        configurable: true,
        writable: true,
        value: 0,
      });
      Object.defineProperty(root, "getBoundingClientRect", {
        configurable: true,
        value: () => createRect(0, 400),
      });
      // A sits at 120px, B at 240px below the scrollport top.
      Object.defineProperty(targetA, "getBoundingClientRect", {
        configurable: true,
        value: () => createRect(120 - root.scrollTop, 20),
      });
      Object.defineProperty(targetB, "getBoundingClientRect", {
        configurable: true,
        value: () => createRect(240 - root.scrollTop, 20),
      });

      expect(handle("target-a", { align: "start" })).toBe(true);
      // B supersedes A before A's verifier ever lands.
      expect(handle("target-b", { align: "start" })).toBe(true);

      for (let i = 0; i < 15; i += 1) {
        act(() => {
          const pending = frames.splice(0);
          for (const frame of pending) frame();
        });
      }
      // The transcript lands on B (240), never on the stale A (120).
      expect(root.scrollTop).toBe(240);
    } finally {
      vi.unstubAllGlobals();
      scrollIntoView.mockRestore();
    }
  });
});

describe("useScrollToMessage — absent superseder", () => {
  it("invalidates an in-flight verifier even when the superseding row is absent", () => {
    // Round-15 regression: a newer scrollToMessage whose row is not rendered
    // yet returns false but must still advance the generation, so A's
    // in-flight verifier can never force-land on the stale prompt.
    const frames: Array<() => void> = [];
    vi.stubGlobal("requestAnimationFrame", (callback: () => void) => {
      frames.push(callback);
      return frames.length;
    });
    vi.stubGlobal("cancelAnimationFrame", () => {});
    const scrollIntoView = vi
      .spyOn(HTMLElement.prototype, "scrollIntoView")
      .mockImplementation(() => {});
    try {
      const boxedHandle: { current: ScrollToMessageHandle | null } = { current: null };
      const { container } = render(
        <ScrollToMessageHarness
          rows={["target-a"]}
          onHandle={(next) => {
            boxedHandle.current = next;
          }}
        />,
      );
      const handle = boxedHandle.current;
      if (!handle) throw new Error(HANDLE_RENDER_ERROR);
      const root = container.querySelector<HTMLElement>(
        `[data-testid="${SCROLL_TO_MESSAGE_ROOT}"]`,
      );
      const targetA = container.querySelector("#msg-target-a");
      if (!root || !targetA) throw new Error(HARNESS_RENDER_ERROR);
      Object.defineProperty(root, "scrollTop", {
        configurable: true,
        writable: true,
        value: 0,
      });
      Object.defineProperty(root, "getBoundingClientRect", {
        configurable: true,
        value: () => createRect(0, 400),
      });
      Object.defineProperty(targetA, "getBoundingClientRect", {
        configurable: true,
        value: () => createRect(120 - root.scrollTop, 20),
      });

      expect(handle("target-a", { align: "start" })).toBe(true);
      // The superseding target row is absent: the call returns false but
      // must invalidate A's pending verifier.
      expect(handle("missing-b", { align: "start" })).toBe(false);

      for (let i = 0; i < 10; i += 1) {
        act(() => {
          const pending = frames.splice(0);
          for (const frame of pending) frame();
        });
      }
      expect(root.scrollTop).toBe(0);
    } finally {
      vi.unstubAllGlobals();
      scrollIntoView.mockRestore();
    }
  });
});

it("smooth follow defers its write and yields to manual input", () => {
  let time = 0;
  let serial = 0;
  const frames = new Map<number, FrameRequestCallback>();
  vi.stubGlobal("requestAnimationFrame", (cb: FrameRequestCallback) => {
    frames.set(++serial, cb);
    return serial;
  });
  vi.stubGlobal("cancelAnimationFrame", (id: number) => frames.delete(id));
  const step = () =>
    act(() => {
      time += 16;
      const callbacks = [...frames.values()];
      frames.clear();
      callbacks.forEach((cb) => cb(time));
    });
  const view = render(
    <AutoScrollHarness isWorking={false} hasUnreadDivider={false} motionEnabled />,
  );
  const el = screen.getByTestId(AUTO_SCROLL_CONTAINER_TEST_ID);
  setScrollMetrics(el);
  el.scrollTop = 0;
  view.rerender(
    <AutoScrollHarness
      isWorking={false}
      hasUnreadDivider={false}
      motionEnabled
      messages={[...TEST_MESSAGES]}
    />,
  );
  expect(el.scrollTop).toBe(0);
  step();
  step();
  expect(el.scrollTop).toBeGreaterThan(0);
  expect(el.scrollTop).toBeLessThan(600);
  const top = el.scrollTop;
  act(() => el.dispatchEvent(new WheelEvent("wheel", { deltaY: -100 })));
  view.rerender(
    <AutoScrollHarness
      isWorking={false}
      hasUnreadDivider={false}
      motionEnabled
      messages={[...TEST_MESSAGES]}
    />,
  );
  step();
  expect(el.scrollTop).toBe(top);
  view.unmount();
  vi.unstubAllGlobals();
});

it("updates explicit navigation when chat motion is disabled", () => {
  let handle: ScrollToMessageHandle | null = null;
  const onHandle = (next: ScrollToMessageHandle) => {
    handle = next;
  };
  const scroll = vi.spyOn(HTMLElement.prototype, "scrollIntoView");
  const view = render(<ScrollToMessageHarness rows={["nav"]} onHandle={onHandle} />);
  act(() => {
    handle!("nav");
  });
  expect(scroll).toHaveBeenLastCalledWith({ block: "center", behavior: "smooth" });
  view.rerender(
    <ScrollToMessageHarness rows={["nav"]} onHandle={onHandle} motionEnabled={false} />,
  );
  act(() => {
    handle!("nav");
  });
  expect(scroll).toHaveBeenLastCalledWith({ block: "center", behavior: "auto" });
});

it("cancels pending navigation landing when reduced motion becomes effective", () => {
  const frames: Array<() => void> = [];
  vi.stubGlobal("requestAnimationFrame", (callback: () => void) => {
    frames.push(callback);
    return frames.length;
  });
  vi.stubGlobal("cancelAnimationFrame", () => {});
  vi.spyOn(HTMLElement.prototype, "scrollIntoView").mockImplementation(() => {});
  let handle: ScrollToMessageHandle | null = null;
  const onHandle = (next: ScrollToMessageHandle) => {
    handle = next;
  };
  const view = render(<ScrollToMessageHarness rows={["cancel"]} onHandle={onHandle} />);
  const root = screen.getByTestId(SCROLL_TO_MESSAGE_ROOT);
  const target = root.querySelector<HTMLElement>("#msg-cancel")!;
  root.getBoundingClientRect = () => createRect(0, 400);
  target.getBoundingClientRect = () => createRect(120 - root.scrollTop, 20);
  act(() => {
    handle!("cancel", { align: "start" });
  });
  view.rerender(
    <ScrollToMessageHarness rows={["cancel"]} onHandle={onHandle} motionEnabled={false} />,
  );
  act(() => {
    for (let i = 0; i < 5 && frames.length; i++) frames.shift()!();
  });
  expect(root.scrollTop).toBe(0);
  view.unmount();
  vi.unstubAllGlobals();
});

const EDGE_PROMPT = { id: "unloaded-prompt", created_at: "2026-08-22T00:00:02Z" } as Message;
const EDGE_OLDER: Extract<RenderItem, { type: "message" }> = {
  type: "message",
  message: { id: "older-edge", created_at: "2026-08-22T00:00:01Z" } as Message,
};
const EDGE_NEWER: Extract<RenderItem, { type: "message" }> = {
  type: "message",
  message: { id: "newer-edge", created_at: "2026-08-22T00:00:03Z" } as Message,
};

function EdgeHarness({
  items,
  prompt = EDGE_PROMPT,
  unloaded,
  onEdge,
}: {
  items: RenderItem[];
  prompt?: Message | null;
  unloaded: boolean;
  onEdge: (edge: LastPromptEdge) => void;
}) {
  const ref = useRef<HTMLDivElement>(null);
  useTranscriptEdgeTracking(ref, {
    lastPromptMessageId: prompt?.id,
    onLastPromptEdgeChange: onEdge,
    firstMessageId: null,
    onFirstMessageHiddenChange: undefined,
    prompt,
    unloaded,
    items,
    hasContent: items.length > 0,
    onLatestVisibilityChange: sharedLatestVisibilityChange,
  });
  return (
    <div data-testid="edge-root" ref={ref}>
      {items.map((item) => (
        <div key={getItemKey(item)} id={`msg-${getItemKey(item)}`} />
      ))}
    </div>
  );
}

describe("unloaded prompt edge tracking", () => {
  beforeEach(() => {
    vi.stubGlobal(
      "ResizeObserver",
      class {
        observe() {}
        disconnect() {}
      },
    );
  });
  afterEach(() => vi.unstubAllGlobals());

  it("reclassifies one-sided windows when rendered items arrive or change", () => {
    const onEdge = vi.fn();
    const view = render(<EdgeHarness items={[]} unloaded onEdge={onEdge} />);
    expect(onEdge).toHaveBeenLastCalledWith("visible");
    view.rerender(<EdgeHarness items={[EDGE_NEWER]} unloaded onEdge={onEdge} />);
    expect(onEdge).toHaveBeenLastCalledWith("above");
    view.rerender(<EdgeHarness items={[EDGE_OLDER]} unloaded onEdge={onEdge} />);
    expect(onEdge).toHaveBeenLastCalledWith("below");
  });

  it("ignores another transcript's duplicate neighbor row and measures a grouped row", () => {
    const onEdge = vi.fn();
    const group: RenderItem = {
      type: "turn_group",
      id: "group-edge",
      turnId: "turn",
      messages: [EDGE_OLDER.message, EDGE_NEWER.message],
    };
    const view = render(
      <>
        <div id="msg-group-edge" />
        <EdgeHarness items={[group]} unloaded onEdge={onEdge} />
      </>,
    );
    const root = screen.getByTestId("edge-root");
    root.getBoundingClientRect = () => createRect(40, 160);
    root.querySelector<HTMLElement>("#msg-group-edge")!.getBoundingClientRect = () =>
      createRect(10, 20);
    act(() => root.dispatchEvent(new Event("scroll")));
    expect(onEdge).toHaveBeenLastCalledWith("above");
    view.unmount();
  });
});

describe("missing prompt row scope", () => {
  beforeEach(() => {
    vi.stubGlobal(
      "ResizeObserver",
      class {
        observe() {}
        disconnect() {}
      },
    );
  });
  afterEach(() => vi.unstubAllGlobals());

  it("keeps cached-but-unrendered and unresolved prompts neutral", () => {
    const onEdge = vi.fn();
    const view = render(<EdgeHarness items={[EDGE_NEWER]} unloaded={false} onEdge={onEdge} />);
    expect(onEdge).toHaveBeenLastCalledWith("visible");
    view.rerender(<EdgeHarness items={[EDGE_NEWER]} prompt={null} unloaded onEdge={onEdge} />);
    expect(onEdge).toHaveBeenLastCalledWith("visible");
  });

  it("keeps an incomplete unordered neighborhood neutral until ordering becomes conclusive", () => {
    const onEdge = vi.fn();
    const malformed: RenderItem = {
      type: "message",
      message: { id: "malformed-edge", created_at: "bad" } as Message,
    };
    const view = render(<EdgeHarness items={[malformed, EDGE_NEWER]} unloaded onEdge={onEdge} />);
    expect(onEdge).toHaveBeenLastCalledWith("visible");
    view.rerender(<EdgeHarness items={[EDGE_NEWER]} unloaded onEdge={onEdge} />);
    expect(onEdge).toHaveBeenLastCalledWith("above");
  });

  it("classifies its own loaded prompt row instead of another transcript's duplicate", () => {
    const onEdge = vi.fn();
    const item: RenderItem = { type: "message", message: EDGE_PROMPT };
    const view = render(
      <>
        <div id="msg-unloaded-prompt" />
        <EdgeHarness items={[item]} unloaded={false} onEdge={onEdge} />
      </>,
    );
    const root = screen.getByTestId("edge-root");
    root.getBoundingClientRect = () => createRect(40, 160);
    root.querySelector<HTMLElement>("#msg-unloaded-prompt")!.getBoundingClientRect = () =>
      createRect(230, 20);
    act(() => root.dispatchEvent(new Event("scroll")));
    expect(onEdge).toHaveBeenLastCalledWith("below");
    view.unmount();
  });

  it("does not measure a duplicate prompt row mounted outside its scroll container", () => {
    const onEdge = vi.fn();
    const view = render(
      <>
        <div id="msg-unloaded-prompt" />
        <EdgeHarness items={[EDGE_NEWER]} unloaded onEdge={onEdge} />
      </>,
    );
    expect(onEdge).toHaveBeenLastCalledWith("above");
    view.unmount();
  });
});

const CHAT_CONTENT_ATTRIBUTE = "data-chat-content";
const RESIZE_FIRST = "resize-first";
const SCROLL_FIRST = "scroll-first";

/** Stubs ResizeObserver so content-resize notifications can be delivered by
 *  the test, including the observers registered by both scroll hooks. */
function stubContentResizeObserver(): Set<() => void> {
  const contentResizes = new Set<() => void>();
  vi.stubGlobal(
    "ResizeObserver",
    class {
      constructor(private callback: ResizeObserverCallback) {}
      observe(element: Element) {
        if (element.hasAttribute(CHAT_CONTENT_ATTRIBUTE)) {
          contentResizes.add(() => this.callback([], this as unknown as ResizeObserver));
        }
      }
      unobserve() {}
      disconnect() {}
    },
  );
  return contentResizes;
}

function installClampedScrollTop(container: HTMLElement, metrics: NativeScrollMetrics) {
  Object.defineProperty(container, "scrollTop", {
    configurable: true,
    get: () => metrics.scrollTop,
    set: (value: number) => {
      metrics.scrollTop = Math.max(0, Math.min(value, metrics.scrollHeight - metrics.clientHeight));
    },
  });
}

it.each([
  { enabled: true, reading: false, pending: false, expected: 900 },
  { enabled: true, reading: false, pending: true, expected: 900 },
  { enabled: true, reading: true, pending: true, expected: 570 },
  { enabled: false, reading: false, pending: true, expected: 600 },
  { enabled: true, reading: false, pending: true, shrink: true, expected: 800 },
  { enabled: true, reading: true, pending: true, shrink: true, expected: 470 },
  { enabled: false, reading: false, pending: true, shrink: true, expected: 500 },
])(
  "handles delayed card growth with enabled=$enabled reading=$reading pending=$pending shrink=$shrink",
  ({ enabled, reading, pending, shrink = false, expected }) => {
    const contentResizes = stubContentResizeObserver();
    const metrics = { scrollHeight: 1000, scrollTop: 600, clientHeight: 400 };
    try {
      const view = render(
        <AutoScrollHarness
          isWorking={false}
          hasUnreadDivider={false}
          metrics={metrics}
          enabled={enabled}
          initialPlacementPending={pending}
        />,
      );
      const container = screen.getByTestId(AUTO_SCROLL_CONTAINER_TEST_ID);
      installClampedScrollTop(container, metrics);
      act(() => {
        if (reading) {
          container.dispatchEvent(new WheelEvent("wheel", { deltaY: -30 }));
          metrics.scrollTop = 570;
        }
        metrics.scrollHeight = 1300;
        if (shrink) {
          contentResizes.forEach((resize) => resize());
          metrics.scrollHeight = 1200;
          metrics.scrollTop -= 100;
        }
        container.dispatchEvent(new Event("scroll"));
        contentResizes.forEach((resize) => resize());
      });
      view.rerender(
        <AutoScrollHarness
          isWorking={false}
          hasUnreadDivider={false}
          metrics={metrics}
          enabled={enabled}
          initialPlacementPending={false}
        />,
      );
      expect(metrics.scrollTop).toBe(expected);
    } finally {
      cleanup();
      vi.unstubAllGlobals();
    }
  },
);

it.each([
  { enabled: true, reading: false, shrinkNotifyFirst: false, expected: 700 },
  { enabled: true, reading: false, shrinkNotifyFirst: true, expected: 700 },
  { enabled: true, reading: true, shrinkNotifyFirst: false, expected: 400 },
  { enabled: false, reading: false, shrinkNotifyFirst: false, expected: 400 },
])(
  "preserves follow through growth then native shrink while placement is blocked (enabled=$enabled reading=$reading shrinkNotifyFirst=$shrinkNotifyFirst)",
  ({ enabled, reading, shrinkNotifyFirst, expected }) => {
    const contentResizes = stubContentResizeObserver();
    const metrics = { scrollHeight: 1000, scrollTop: 600, clientHeight: 400 };
    try {
      const view = render(
        <AutoScrollHarness
          isWorking={false}
          hasUnreadDivider={false}
          metrics={metrics}
          enabled={enabled}
          initialPlacementPending
        />,
      );
      const container = screen.getByTestId(AUTO_SCROLL_CONTAINER_TEST_ID);
      installClampedScrollTop(container, metrics);
      act(() => {
        if (reading) {
          container.dispatchEvent(new WheelEvent("wheel", { deltaY: -30 }));
        }
        // Grow and deliver the first measurement, then shrink. The shrink
        // measurement can arrive before or after native anchoring moves the
        // viewport, so cover both notification orders before the scroll event.
        metrics.scrollHeight = 1300;
        contentResizes.forEach((resize) => resize());
        metrics.scrollHeight = 1100;
        if (shrinkNotifyFirst) contentResizes.forEach((resize) => resize());
        metrics.scrollTop = 400;
        container.dispatchEvent(new Event("scroll"));
      });
      view.rerender(
        <AutoScrollHarness
          isWorking={false}
          hasUnreadDivider={false}
          metrics={metrics}
          enabled={enabled}
          initialPlacementPending={false}
        />,
      );
      expect(metrics.scrollTop).toBe(expected);
    } finally {
      cleanup();
      vi.unstubAllGlobals();
    }
  },
);

it.each([
  { enabled: true, reading: false, expected: 700 },
  { enabled: true, reading: true, expected: 100 },
  { enabled: false, reading: false, expected: 100 },
])(
  "preserves follow through repeated resizes before native restoration (enabled=$enabled reading=$reading)",
  ({ enabled, reading, expected }) => {
    const contentResizes = stubContentResizeObserver();
    const metrics = { scrollHeight: 1000, scrollTop: 600, clientHeight: 400 };
    try {
      const view = render(
        <AutoScrollHarness
          isWorking={false}
          hasUnreadDivider={false}
          metrics={metrics}
          enabled={enabled}
          initialPlacementPending
        />,
      );
      const container = screen.getByTestId(AUTO_SCROLL_CONTAINER_TEST_ID);
      installClampedScrollTop(container, metrics);
      act(() => {
        if (reading) {
          container.dispatchEvent(new WheelEvent("wheel", { deltaY: -30 }));
        }
        // More than four resizes before reconciliation must not evict the
        // peak height needed to explain this upward native restoration.
        metrics.scrollHeight = 1600;
        contentResizes.forEach((resize) => resize());
        for (const height of [1500, 1400, 1300, 1200, 1100]) {
          metrics.scrollHeight = height;
          contentResizes.forEach((resize) => resize());
        }
        metrics.scrollTop = 100;
        container.dispatchEvent(new Event("scroll"));
      });
      view.rerender(
        <AutoScrollHarness
          isWorking={false}
          hasUnreadDivider={false}
          metrics={metrics}
          enabled={enabled}
          initialPlacementPending={false}
        />,
      );
      expect(metrics.scrollTop).toBe(expected);
    } finally {
      cleanup();
      vi.unstubAllGlobals();
    }
  },
);

it.each([
  { order: RESIZE_FIRST, enabled: true, reading: false, expected: 900 },
  { order: SCROLL_FIRST, enabled: true, reading: false, expected: 900 },
  { order: RESIZE_FIRST, enabled: true, reading: true, expected: 500 },
  { order: RESIZE_FIRST, enabled: false, reading: false, expected: 500 },
])(
  "preserves follow through $order native restoration while placement is blocked (enabled=$enabled reading=$reading)",
  ({ order, enabled, reading, expected }) => {
    const contentResizes = stubContentResizeObserver();
    const metrics = { scrollHeight: 1000, scrollTop: 600, clientHeight: 400 };
    try {
      const view = render(
        <AutoScrollHarness
          isWorking={false}
          hasUnreadDivider={false}
          metrics={metrics}
          enabled={enabled}
          initialPlacementPending
        />,
      );
      const container = screen.getByTestId(AUTO_SCROLL_CONTAINER_TEST_ID);
      installClampedScrollTop(container, metrics);
      const simulateNativeRestoration = () => {
        metrics.scrollTop = 500;
        container.dispatchEvent(new Event("scroll"));
      };
      act(() => {
        if (reading) {
          container.dispatchEvent(new WheelEvent("wheel", { deltaY: -30 }));
        }
        metrics.scrollHeight = 1300;
        if (order === RESIZE_FIRST) {
          contentResizes.forEach((resize) => resize());
          simulateNativeRestoration();
        } else {
          simulateNativeRestoration();
          contentResizes.forEach((resize) => resize());
        }
      });
      view.rerender(
        <AutoScrollHarness
          isWorking={false}
          hasUnreadDivider={false}
          metrics={metrics}
          enabled={enabled}
          initialPlacementPending={false}
        />,
      );
      expect(metrics.scrollTop).toBe(expected);
    } finally {
      cleanup();
      vi.unstubAllGlobals();
    }
  },
);

function stubTranscriptFrameStepper() {
  let time = 0;
  let serial = 0;
  const frames = new Map<number, FrameRequestCallback>();
  vi.stubGlobal("requestAnimationFrame", (callback: FrameRequestCallback) => {
    frames.set(++serial, callback);
    return serial;
  });
  vi.stubGlobal("cancelAnimationFrame", (id: number) => frames.delete(id));
  return () => {
    for (let index = 0; index < 20; index += 1) {
      const pending = [...frames.values()];
      frames.clear();
      if (pending.length === 0) return;
      act(() => {
        time += 16;
        pending.forEach((callback) => callback(time));
      });
    }
  };
}

function stubTranscriptResizeObservers() {
  const contentResizes = new Set<() => void>();
  const viewportResizes = new Set<() => void>();
  vi.stubGlobal(
    "ResizeObserver",
    class {
      constructor(private callback: ResizeObserverCallback) {}
      observe(element: Element) {
        const run = () => this.callback([], this as unknown as ResizeObserver);
        if (element.hasAttribute(CHAT_CONTENT_ATTRIBUTE)) contentResizes.add(run);
        else viewportResizes.add(run);
      }
      unobserve() {}
      disconnect() {}
    },
  );
  return { contentResizes, viewportResizes };
}

function attachNestedScrollable(
  container: HTMLElement,
  state: { scrollTop: number; scrollHeight: number; clientHeight: number },
) {
  const nested = document.createElement("div");
  const content = document.createElement("span");
  nested.append(content);
  nested.style.overflowY = "auto";
  Object.defineProperties(nested, {
    scrollTop: {
      configurable: true,
      get: () => state.scrollTop,
      set: (value: number) => {
        state.scrollTop = Math.max(0, Math.min(value, state.scrollHeight - state.clientHeight));
      },
    },
    scrollHeight: { configurable: true, get: () => state.scrollHeight },
    clientHeight: { configurable: true, get: () => state.clientHeight },
  });
  container.append(nested);
  return { nested, content };
}

const READING_ANCHOR_ROOT_TEST_ID = "reading-anchor-root";

function readingAnchorItems(ids: string[], includePrepare: boolean): RenderItem[] {
  const messages = ids.map(transcriptMessage);
  if (!includePrepare) return messages;
  const prepare: RenderItem = {
    type: "prepare_progress",
    id: "prepare-progress-reading-anchor",
    sessionId: "anchor-session",
  };
  return messages.length === 0 ? [prepare] : [messages[0], prepare, ...messages.slice(1)];
}

function defineReadingAnchorRootLayout(element: HTMLElement, metrics: NativeScrollMetrics) {
  Object.defineProperties(element, {
    clientHeight: { configurable: true, get: () => metrics.clientHeight },
    scrollHeight: { configurable: true, get: () => metrics.scrollHeight },
    scrollTop: {
      configurable: true,
      get: () => metrics.scrollTop,
      set: (value: number) => {
        metrics.scrollTop = Math.max(
          0,
          Math.min(value, metrics.scrollHeight - metrics.clientHeight),
        );
      },
    },
  });
  Object.defineProperty(element, "getBoundingClientRect", {
    configurable: true,
    value: () => createRect(0, metrics.clientHeight),
  });
}

function defineReadingAnchorRowLayout(row: HTMLElement) {
  Object.defineProperty(row, "getBoundingClientRect", {
    configurable: true,
    value: () => {
      const root = row.closest<HTMLElement>(`[data-testid="${READING_ANCHOR_ROOT_TEST_ID}"]`);
      if (!root) return createRect(0, 0);
      let top = 0;
      for (const candidate of root.querySelectorAll<HTMLElement>("[data-reading-anchor-row]")) {
        const height = Number(candidate.getAttribute("data-row-height") ?? 0);
        if (candidate === row) return createRect(top - root.scrollTop, height);
        top += height;
      }
      return createRect(top - root.scrollTop, 0);
    },
  });
}

function ReadingAnchorHarness({
  items,
  metrics,
  canHold = true,
  enabled = true,
  visible = true,
  initialPlacementPending = false,
  isLoadingMore = false,
  sessionId = "anchor-session",
  prepareHeight = 32,
  onBeforeCorrection = vi.fn(),
}: {
  items: RenderItem[];
  metrics: NativeScrollMetrics;
  canHold?: boolean;
  enabled?: boolean;
  visible?: boolean;
  initialPlacementPending?: boolean;
  isLoadingMore?: boolean;
  sessionId?: string | null;
  prepareHeight?: number;
  onBeforeCorrection?: (scrollTop: number) => void;
}) {
  const scrollRef = useRef<HTMLDivElement>(null);
  const setRootRef = useCallback(
    (element: HTMLDivElement | null) => {
      scrollRef.current = element;
      if (element) defineReadingAnchorRootLayout(element, metrics);
    },
    [metrics],
  );
  return (
    <div data-testid={READING_ANCHOR_ROOT_TEST_ID} ref={setRootRef}>
      <TranscriptReadingAnchorBoundary
        scrollRef={scrollRef}
        sessionId={sessionId}
        items={items}
        enabled={enabled}
        isVisible={visible}
        initialPlacementPending={initialPlacementPending}
        isLoadingMore={isLoadingMore}
        canHoldReadingPosition={() => canHold}
        onBeforeCorrection={onBeforeCorrection}
      >
        <>
          {items.map((item) => {
            const key = getItemKey(item);
            if (item.type === "prepare_progress") {
              return <div key={key} data-reading-anchor-row data-row-height={prepareHeight} />;
            }
            return (
              <div
                key={key}
                id={`msg-${key}`}
                data-reading-anchor-row
                data-row-height="80"
                ref={(element) => {
                  if (element) defineReadingAnchorRowLayout(element);
                }}
              />
            );
          })}
        </>
      </TranscriptReadingAnchorBoundary>
    </div>
  );
}

// @covers AC-UI-TRANSCRIPT-AUTO-SCROLL-001.20, AC-UI-TRANSCRIPT-AUTO-SCROLL-001.23
// eslint-disable-next-line max-lines-per-function -- reading anchor cases share one focused harness.
describe("reading anchor boundary — hold-row and resume", () => {
  it("holds the visible prose when activity is inserted between existing rows", () => {
    const metrics = { scrollHeight: 1000, scrollTop: 90, clientHeight: 400 };
    const prose = readingAnchorItems(["first", "second", "third"], false);
    const transcript = (items: RenderItem[]) => (
      <ReadingAnchorHarness
        items={items}
        metrics={metrics}
        prepareHeight={0}
        onBeforeCorrection={vi.fn()}
      />
    );
    const view = render(transcript(prose));
    view.rerender(transcript([prose[0], transcriptActivity("inserted"), ...prose.slice(1)]));
    expect(metrics.scrollTop).toBe(170);
  });

  it.each([32, 120])(
    "hold-row: preserves the visible row offset across preparation removal (height=%s)",
    (prepareHeight) => {
      const metrics = { scrollHeight: 1000, scrollTop: prepareHeight + 68, clientHeight: 400 };
      const onBeforeCorrection = vi.fn();
      const view = render(
        <ReadingAnchorHarness
          items={readingAnchorItems(["first", "step-27", "step-28"], true)}
          metrics={metrics}
          prepareHeight={prepareHeight}
          onBeforeCorrection={onBeforeCorrection}
        />,
      );
      const root = screen.getByTestId(READING_ANCHOR_ROOT_TEST_ID);
      const row = root.querySelector<HTMLElement>("#msg-step-27")!;
      const beforeOffset = row.getBoundingClientRect().top - root.getBoundingClientRect().top;
      expect(beforeOffset).toBe(12);

      act(() => {
        view.rerender(
          <ReadingAnchorHarness
            items={readingAnchorItems(["first", "step-27", "step-28"], false)}
            metrics={metrics}
            prepareHeight={prepareHeight}
            onBeforeCorrection={onBeforeCorrection}
          />,
        );
      });

      expect(metrics.scrollTop).toBe(68);
      expect(row.getBoundingClientRect().top - root.getBoundingClientRect().top).toBe(beforeOffset);
      expect(onBeforeCorrection).toHaveBeenCalledWith(68);
    },
  );

  it("hold-row: preserves the visible row across preparation entry and clamps to the available range", () => {
    const metrics = { scrollHeight: 1000, scrollTop: 100, clientHeight: 400 };
    const onBeforeCorrection = vi.fn();
    const view = render(
      <ReadingAnchorHarness
        items={readingAnchorItems(["first", "step-27", "step-28"], false)}
        metrics={metrics}
        onBeforeCorrection={onBeforeCorrection}
      />,
    );
    const root = screen.getByTestId(READING_ANCHOR_ROOT_TEST_ID);
    const row = root.querySelector<HTMLElement>("#msg-step-27")!;
    const beforeOffset = row.getBoundingClientRect().top - root.getBoundingClientRect().top;
    act(() => {
      view.rerender(
        <ReadingAnchorHarness
          items={readingAnchorItems(["first", "step-27", "step-28"], true)}
          metrics={metrics}
          onBeforeCorrection={onBeforeCorrection}
        />,
      );
    });
    expect(metrics.scrollTop).toBe(132);
    expect(row.getBoundingClientRect().top - root.getBoundingClientRect().top).toBe(beforeOffset);

    const clampedMetrics = { scrollHeight: 100, scrollTop: 20, clientHeight: 80 };
    const clampedCorrection = vi.fn();
    const prepare: RenderItem = {
      type: "prepare_progress",
      id: "prepare-progress-reading-anchor",
      sessionId: "anchor-session",
    };
    const clampedView = render(
      <ReadingAnchorHarness
        items={[prepare, transcriptMessage("first"), transcriptMessage("step-27")]}
        metrics={clampedMetrics}
        onBeforeCorrection={clampedCorrection}
      />,
    );
    act(() => {
      clampedView.rerender(
        <ReadingAnchorHarness
          items={[transcriptMessage("first"), transcriptMessage("step-27")]}
          metrics={clampedMetrics}
          onBeforeCorrection={clampedCorrection}
        />,
      );
    });
    expect(clampedMetrics.scrollTop).toBe(0);
    expect(clampedCorrection).toHaveBeenCalledWith(0);
  });

  it("hold-row: skips missing anchors, hidden panels, initial placement, navigation locks, and disabled follow", () => {
    const metrics = { scrollHeight: 1000, scrollTop: 150, clientHeight: 400 };
    const onBeforeCorrection = vi.fn();
    const view = render(
      <ReadingAnchorHarness
        items={readingAnchorItems(["first", "step-27", "step-28"], true)}
        metrics={metrics}
        onBeforeCorrection={onBeforeCorrection}
      />,
    );
    act(() => {
      view.rerender(
        <ReadingAnchorHarness
          items={[transcriptMessage("first"), transcriptMessage("new-row")]}
          metrics={metrics}
          onBeforeCorrection={onBeforeCorrection}
        />,
      );
    });
    expect(metrics.scrollTop).toBe(150);
    expect(onBeforeCorrection).not.toHaveBeenCalled();

    const skipCases = [
      { label: "hidden", props: { visible: false } },
      { label: "initial placement", props: { initialPlacementPending: true } },
      { label: "disabled follow", props: { enabled: false } },
      { label: "explicit navigation", props: { canHold: false } },
      { label: "active prepend restore", props: { isLoadingMore: true } },
    ] as const;
    for (const skipCase of skipCases) {
      cleanup();
      metrics.scrollTop = 100;
      const skipCorrection = vi.fn();
      const skipped = render(
        <ReadingAnchorHarness
          items={readingAnchorItems(["first", "step-27"], true)}
          metrics={metrics}
          onBeforeCorrection={skipCorrection}
          {...skipCase.props}
        />,
      );
      act(() => {
        skipped.rerender(
          <ReadingAnchorHarness
            items={readingAnchorItems(["first", "step-27"], false)}
            metrics={metrics}
            onBeforeCorrection={skipCorrection}
            {...skipCase.props}
          />,
        );
      });
      expect(metrics.scrollTop, skipCase.label).toBe(100);
      expect(skipCorrection, skipCase.label).not.toHaveBeenCalled();
    }
  });

  it("resume: prepend, unread ownership, and session switches retain their placement", () => {
    const metrics = { scrollHeight: 1000, scrollTop: 50, clientHeight: 400 };
    const onBeforeCorrection = vi.fn();
    const view = render(
      <ReadingAnchorHarness
        items={readingAnchorItems(["step-27", "step-28"], true)}
        metrics={metrics}
        onBeforeCorrection={onBeforeCorrection}
      />,
    );
    act(() => {
      view.rerender(
        <ReadingAnchorHarness
          items={[
            transcriptMessage("older"),
            transcriptMessage("step-27"),
            transcriptMessage("step-28"),
          ]}
          metrics={metrics}
          onBeforeCorrection={onBeforeCorrection}
        />,
      );
    });
    expect(metrics.scrollTop).toBe(50);
    expect(onBeforeCorrection).not.toHaveBeenCalled();

    metrics.scrollTop = 100;
    view.rerender(
      <ReadingAnchorHarness
        items={readingAnchorItems(["step-27", "step-28"], true)}
        metrics={metrics}
        onBeforeCorrection={onBeforeCorrection}
      />,
    );
    act(() => {
      view.rerender(
        <ReadingAnchorHarness
          sessionId="other-session"
          items={readingAnchorItems(["step-27", "step-28"], false)}
          metrics={metrics}
          onBeforeCorrection={onBeforeCorrection}
        />,
      );
    });
    expect(metrics.scrollTop).toBe(100);
    expect(onBeforeCorrection).not.toHaveBeenCalled();
  });

  it("hold-row: avoids layout reads on ordinary streaming commits", () => {
    const metrics = { scrollHeight: 1000, scrollTop: 100, clientHeight: 400 };
    const view = render(
      <ReadingAnchorHarness
        items={readingAnchorItems(["first", "step-27"], true)}
        metrics={metrics}
      />,
    );
    const root = screen.getByTestId(READING_ANCHOR_ROOT_TEST_ID);
    const row = root.querySelector<HTMLElement>("#msg-step-27")!;
    const rootRect = vi.spyOn(root, "getBoundingClientRect");
    const rowRect = vi.spyOn(row, "getBoundingClientRect");
    act(() => {
      view.rerender(
        <ReadingAnchorHarness
          items={readingAnchorItems(["first", "step-27", "step-28"], true)}
          metrics={metrics}
        />,
      );
    });
    expect(rootRect).not.toHaveBeenCalled();
    expect(rowRect).not.toHaveBeenCalled();
    expect(metrics.scrollTop).toBe(100);
  });

  it("resume: quiet correction keeps paused reading and jump resumes follow only when enabled", () => {
    const metrics = { scrollHeight: 1000, scrollTop: 600, clientHeight: 400 };
    const latestRef: { current: (() => boolean) | null } = { current: null };
    const internalScrollRef: { current: ((scrollTop: number) => void) | null } = {
      current: null,
    };
    const props = {
      metrics,
      sessionId: "resume-reader",
      enabled: true,
      latestRef,
      internalScrollRef,
      clampScrollTop: true,
    };
    const view = render(
      <NativeScrollManagementHarness {...props} items={[transcriptMessage("step-27")]} />,
    );
    const element = screen.getByTestId(NATIVE_SCROLL_MANAGEMENT_TEST_ID);
    act(() => {
      element.dispatchEvent(new WheelEvent("wheel", { deltaY: -30 }));
      metrics.scrollTop = 570;
      element.dispatchEvent(new Event("scroll"));
    });
    sharedSentinelUserGesture.mockClear();
    act(() => {
      internalScrollRef.current?.(550);
      metrics.scrollTop = 550;
      element.dispatchEvent(new Event("scroll"));
    });
    expect(sharedSentinelUserGesture).not.toHaveBeenCalled();
    expect(metrics.scrollTop).toBe(550);

    metrics.scrollHeight = 1300;
    view.rerender(
      <NativeScrollManagementHarness
        {...props}
        items={[transcriptMessage("step-27"), transcriptMessage("step-28")]}
      />,
    );
    expect(metrics.scrollTop).toBe(550);

    act(() => {
      expect(latestRef.current?.()).toBe(true);
    });
    expect(metrics.scrollTop).toBe(900);

    metrics.scrollHeight = 1400;
    view.rerender(
      <NativeScrollManagementHarness
        {...props}
        items={[
          transcriptMessage("step-27"),
          transcriptMessage("step-28"),
          transcriptMessage("step-29"),
        ]}
      />,
    );
    expect(metrics.scrollTop).toBe(1000);
  });
});

// @covers AC-UI-TRANSCRIPT-AUTO-SCROLL-001.19, AC-UI-TRANSCRIPT-AUTO-SCROLL-001.21, AC-UI-TRANSCRIPT-AUTO-SCROLL-001.22
// eslint-disable-next-line max-lines-per-function -- follow intent cases share one focused harness.
describe("transcript follow intents — inner-input and send-lines", () => {
  it("inner-input: keeps follow when a nested preview consumes an upward wheel", () => {
    const metrics = { scrollHeight: 1000, scrollTop: 600, clientHeight: 400 };
    const view = render(
      <AutoScrollHarness
        isWorking={false}
        hasUnreadDivider={false}
        metrics={metrics}
        sessionId="reading-session"
      />,
    );
    const element = screen.getByTestId(AUTO_SCROLL_CONTAINER_TEST_ID);
    installClampedScrollTop(element, metrics);
    metrics.scrollTop = 600;
    const nestedState = { scrollTop: 80, scrollHeight: 500, clientHeight: 200 };
    const { content } = attachNestedScrollable(element, nestedState);

    act(() => {
      content.dispatchEvent(
        new WheelEvent("wheel", { deltaY: -80, bubbles: true, cancelable: true }),
      );
    });
    expect(metrics.scrollTop).toBe(600);

    metrics.scrollHeight = 1300;
    view.rerender(
      <AutoScrollHarness
        isWorking={false}
        hasUnreadDivider={false}
        metrics={metrics}
        sessionId="reading-session"
        messages={[...TEST_MESSAGES, {} as Message]}
      />,
    );
    expect(metrics.scrollTop).toBe(1300 - 400);
  });

  it("inner-input: ignores nested downward wheel bookkeeping while reading history", () => {
    const metrics = { scrollHeight: 1000, scrollTop: 600, clientHeight: 400 };
    render(
      <AutoScrollHarness
        isWorking={false}
        hasUnreadDivider={false}
        metrics={metrics}
        sessionId="reading-session"
      />,
    );
    const element = screen.getByTestId(AUTO_SCROLL_CONTAINER_TEST_ID);
    installClampedScrollTop(element, metrics);
    const nestedState = { scrollTop: 80, scrollHeight: 500, clientHeight: 200 };
    const { content } = attachNestedScrollable(element, nestedState);
    act(() => {
      element.dispatchEvent(new WheelEvent("wheel", { deltaY: -30 }));
      metrics.scrollTop = 570;
      element.dispatchEvent(new Event("scroll"));
      content.dispatchEvent(new WheelEvent("wheel", { deltaY: 100, bubbles: true }));
      metrics.scrollHeight = 1021;
      metrics.scrollTop = 600;
      element.dispatchEvent(new Event("scroll"));
    });
    expect(metrics.scrollTop).toBe(600);
  });

  it.each([false, true])(
    "send-lines: follows through composer shrink, prompt commit, indicator layout, and delayed reply growth (motion=%s)",
    (motionEnabled) => {
      const stepFrames = stubTranscriptFrameStepper();
      const { contentResizes, viewportResizes } = stubTranscriptResizeObservers();
      const metrics = { scrollHeight: 1000, scrollTop: 700, clientHeight: 300 };
      const view = render(
        <AutoScrollHarness
          isWorking={false}
          hasUnreadDivider={false}
          metrics={metrics}
          enabled={false}
          motionEnabled={motionEnabled}
          sessionId="send-lines"
        />,
      );
      try {
        const element = screen.getByTestId(AUTO_SCROLL_CONTAINER_TEST_ID);
        installClampedScrollTop(element, metrics);
        view.rerender(
          <AutoScrollHarness
            isWorking={false}
            hasUnreadDivider={false}
            metrics={metrics}
            motionEnabled={motionEnabled}
            sessionId="send-lines"
          />,
        );
        stepFrames();

        // Composer shrinks after submission: the transcript viewport grows and
        // the browser clamps the old bottom offset.
        metrics.clientHeight = 400;
        metrics.scrollTop = 600;
        act(() => viewportResizes.forEach((resize) => resize()));
        stepFrames();
        expect(metrics.scrollHeight - metrics.scrollTop - metrics.clientHeight).toBe(0);

        // Prompt commit (4 lines), then running indicator layout, then delayed reply.
        metrics.scrollHeight = 1120;
        view.rerender(
          <AutoScrollHarness
            isWorking={false}
            hasUnreadDivider={false}
            metrics={metrics}
            motionEnabled={motionEnabled}
            sessionId="send-lines"
            messages={[...TEST_MESSAGES, {} as Message]}
          />,
        );
        stepFrames();
        expect(Math.abs(metrics.scrollTop - 720)).toBeLessThanOrEqual(1);

        metrics.scrollHeight = 1180;
        view.rerender(
          <AutoScrollHarness
            isWorking
            hasUnreadDivider={false}
            metrics={metrics}
            motionEnabled={motionEnabled}
            sessionId="send-lines"
            messages={[...TEST_MESSAGES, {} as Message]}
          />,
        );
        act(() => contentResizes.forEach((resize) => resize()));
        stepFrames();
        expect(Math.abs(metrics.scrollTop - 780)).toBeLessThanOrEqual(1);

        metrics.scrollHeight = 1400;
        act(() => contentResizes.forEach((resize) => resize()));
        stepFrames();
        expect(Math.abs(metrics.scrollTop - 1000)).toBeLessThanOrEqual(1);
      } finally {
        view.unmount();
        vi.unstubAllGlobals();
      }
    },
  );

  it.each([false, true])(
    "send-lines: viewport height shrink follows to the new bottom (motion=%s)",
    (motionEnabled) => {
      const stepFrames = stubTranscriptFrameStepper();
      const { viewportResizes } = stubTranscriptResizeObservers();
      const metrics = { scrollHeight: 1000, scrollTop: 600, clientHeight: 400 };
      const view = render(
        <AutoScrollHarness
          isWorking={false}
          hasUnreadDivider={false}
          metrics={metrics}
          motionEnabled={motionEnabled}
          sessionId="viewport-resize-follow"
        />,
      );
      try {
        const element = screen.getByTestId(AUTO_SCROLL_CONTAINER_TEST_ID);
        installClampedScrollTop(element, metrics);
        metrics.clientHeight = 300;
        act(() => viewportResizes.forEach((resize) => resize()));
        stepFrames();
        expect(metrics.scrollHeight - metrics.scrollTop - metrics.clientHeight).toBeLessThanOrEqual(
          1,
        );
      } finally {
        view.unmount();
        vi.unstubAllGlobals();
      }
    },
  );

  it("send-lines: a disabled transcript retains its offset through send layout changes", () => {
    const { contentResizes, viewportResizes } = stubTranscriptResizeObservers();
    const metrics = { scrollHeight: 1000, scrollTop: 300, clientHeight: 400 };
    const view = render(
      <AutoScrollHarness
        isWorking={false}
        hasUnreadDivider={false}
        metrics={metrics}
        enabled={false}
        sessionId="send-lines-disabled"
      />,
    );
    try {
      const element = screen.getByTestId(AUTO_SCROLL_CONTAINER_TEST_ID);
      installClampedScrollTop(element, metrics);
      metrics.scrollTop = 300;
      metrics.clientHeight = 300;
      act(() => viewportResizes.forEach((resize) => resize()));
      metrics.scrollHeight = 1300;
      view.rerender(
        <AutoScrollHarness
          isWorking
          hasUnreadDivider={false}
          metrics={metrics}
          enabled={false}
          sessionId="send-lines-disabled"
          messages={[...TEST_MESSAGES, {} as Message]}
        />,
      );
      act(() => contentResizes.forEach((resize) => resize()));
      expect(metrics.scrollTop).toBe(300);
    } finally {
      view.unmount();
      vi.unstubAllGlobals();
    }
  });

  it("send-lines: viewport resize does not resume a paused reader", () => {
    const { viewportResizes } = stubTranscriptResizeObservers();
    const metrics = { scrollHeight: 1000, scrollTop: 600, clientHeight: 400 };
    const view = render(
      <AutoScrollHarness
        isWorking={false}
        hasUnreadDivider={false}
        metrics={metrics}
        sessionId="paused-send"
      />,
    );
    try {
      const element = screen.getByTestId(AUTO_SCROLL_CONTAINER_TEST_ID);
      installClampedScrollTop(element, metrics);
      metrics.scrollTop = 600;
      act(() => {
        element.dispatchEvent(new WheelEvent("wheel", { deltaY: -30 }));
        metrics.scrollTop = 570;
        element.dispatchEvent(new Event("scroll"));
      });
      // Composer grows (viewport shrinks) while a reader who scrolled up is
      // still reachable in history.
      metrics.clientHeight = 300;
      act(() => viewportResizes.forEach((resize) => resize()));
      expect(metrics.scrollTop).toBe(570);
    } finally {
      view.unmount();
      vi.unstubAllGlobals();
    }
  });
});
