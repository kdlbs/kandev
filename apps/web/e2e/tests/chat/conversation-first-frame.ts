import type { BrowserContext, Page } from "@playwright/test";
import type {
  BaselineTrafficCapture,
  ConversationFrameReport,
  ConversationPhase,
  FrameProbeState,
  FrameSample,
  SentinelEvent,
  SentinelEvidence,
} from "./conversation-first-helpers";

export async function installConversationFrameProbe(
  context: BrowserContext,
  marker: string,
  sessionId: string,
  phase = "document-navigation",
): Promise<void> {
  await context.addInitScript(
    ({ marker, sessionId, phase }) => {
      type Probe = FrameProbeState;
      const win = window as unknown as {
        __conversationBaselineProbe?: Probe;
        __KANDEV_BOOT_PAYLOAD__?: unknown;
      };
      win.__conversationBaselineProbe = {
        marker,
        sessionId,
        phase,
        phaseStartedAtMs: 0,
        running: true,
        bootRowCount: null,
        bootPayloadBytes: null,
        bootHistoryPayloadBytes: null,
        bootAtMs: null,
        firstPaint: null,
        firstCorrectMs: null,
        samples: [],
        httpCalls: [],
        websocketCalls: [],
        sentinelEvents: [],
        scrollInputEvents: [],
        activeLoads: new Map(),
        requestedPage: null,
      };
      const state = win.__conversationBaselineProbe;
      if (!state) throw new Error("Conversation frame probe state was not created");
      const byteLength = (value: unknown) =>
        new TextEncoder().encode(JSON.stringify(value)).byteLength;
      let bootPayload: unknown;
      Object.defineProperty(win, "__KANDEV_BOOT_PAYLOAD__", {
        configurable: true,
        enumerable: true,
        get: () => bootPayload,
        set: (payload: unknown) => {
          bootPayload = payload;
          const boot = payload as {
            routeData?: {
              taskDetail?: {
                initialState?: {
                  messages?: { bySession?: Record<string, unknown[]> };
                  timelineBoot?: { sessionId: string; window: unknown };
                };
              };
            };
          };
          const initial = boot?.routeData?.taskDetail?.initialState;
          const rows = initial?.messages?.bySession?.[sessionId];
          state.bootPayloadBytes = byteLength(payload);
          state.bootRowCount = rows?.length ?? 0;
          const history =
            initial?.timelineBoot?.sessionId === sessionId ? initial.timelineBoot.window : rows;
          state.bootHistoryPayloadBytes = history ? byteLength(history) : 0;
          state.bootAtMs = performance.now() - state.phaseStartedAtMs;
        },
      });
      // A top load can span many requests and continue after intersection ends.
      // Match the app's batch and exact cursor, not elapsed time since observation.
      Object.assign(window, { __KANDEV_DEBUG: true });
      const originalDebug = console.debug;
      const intersecting = () => state.sentinelEvents.at(-1)?.isIntersecting ?? false;
      console.debug = (...args: unknown[]) => {
        const line = args[0];
        if (typeof line === "string" && line.startsWith("[messages:")) {
          const sid = /sessionId="?([\w-]+)/.exec(line)?.[1];
          if (sid && line.includes("older page started") && line.includes("top-intersection")) {
            state.activeLoads.set(sid, {
              eventId: Number(/generation=(\d+)/.exec(line)?.[1]),
              relation: "top-intersection",
              atMs: performance.now() - state.phaseStartedAtMs,
              isIntersecting: intersecting(),
            });
          }
          if (sid && line.includes("older page settled")) state.activeLoads.delete(sid);
          if (sid && line.includes("loadMore: requesting older page")) {
            const before = /before="?([\w-]+)/.exec(line)?.[1];
            if (before) state.requestedPage = { sessionId: sid, before };
          }
        }
        originalDebug(...args);
      };
      const captureStack = () => (new Error().stack ?? "").split("\n").slice(2, 14);
      const currentSentinel = (url: URL): SentinelEvidence | null => {
        const page = state.requestedPage;
        if (
          !page ||
          url.searchParams.get("before") !== page.before ||
          !url.pathname.endsWith(`/${page.sessionId}/messages`)
        )
          return null;
        state.requestedPage = null;
        return state.activeLoads.get(page.sessionId) ?? null;
      };
      const isHistoryUrl = (url: URL) =>
        /\/api\/v1\/(?:task-sessions|agent-sessions)\/[^/]+\/(?:messages|activity-groups|subagents\/[^/]+\/(?:messages|children))(?:\/|$)/.test(
          url.pathname,
        );
      const originalFetch = window.fetch;
      window.fetch = function (input: RequestInfo | URL, init?: RequestInit): Promise<Response> {
        const request = input instanceof Request ? input : null;
        const url = new URL(request?.url ?? String(input), location.href);
        const method = (init?.method ?? request?.method ?? "GET").toUpperCase();
        if (isHistoryUrl(url)) {
          state.httpCalls.push({
            transport: "http",
            atMs: performance.now() - state.phaseStartedAtMs,
            method,
            url: url.href,
            stack: captureStack(),
            sentinel: currentSentinel(url),
          });
        }
        return originalFetch.call(this, input, init);
      };
      const originalSend = WebSocket.prototype.send;
      WebSocket.prototype.send = function (
        data: string | ArrayBufferLike | Blob | ArrayBufferView,
      ) {
        if (typeof data === "string") {
          for (const part of data.split("\n")) {
            try {
              const frame = JSON.parse(part) as Record<string, unknown>;
              if (frame.type !== "request" || frame.action !== "message.list") continue;
              const payload =
                frame.payload && typeof frame.payload === "object"
                  ? (frame.payload as Record<string, unknown>)
                  : {};
              state.websocketCalls.push({
                transport: "websocket",
                atMs: performance.now() - state.phaseStartedAtMs,
                id: String(frame.id ?? ""),
                action: "message.list",
                sessionId: typeof payload.session_id === "string" ? payload.session_id : undefined,
                payload,
                stack: captureStack(),
              });
            } catch {
              continue;
            }
          }
        }
        return originalSend.call(this, data);
      };
      const isSentinel = (target: Element) =>
        target.classList.contains("h-px") &&
        target.parentElement?.hasAttribute("data-chat-content") === true &&
        target.closest(".chat-message-list") !== null;
      const NativeObserver = window.IntersectionObserver;
      Object.defineProperty(window, "IntersectionObserver", {
        configurable: true,
        writable: true,
        value: class extends NativeObserver {
          constructor(callback: IntersectionObserverCallback, options?: IntersectionObserverInit) {
            super((entries, observer) => {
              let active: SentinelEvent | null = null;
              for (const entry of entries.filter((candidate) => isSentinel(candidate.target))) {
                const target = entry.target as HTMLElement;
                const rect = target.getBoundingClientRect();
                active = {
                  eventId: state.sentinelEvents.length + 1,
                  atMs: performance.now() - state.phaseStartedAtMs,
                  sessionId:
                    target.closest<HTMLElement>(".chat-message-list")?.dataset.sessionId ??
                    state.sessionId,
                  target: `${target.tagName.toLowerCase()}.${Array.from(target.classList).join(".")}`,
                  rootMargin: options?.rootMargin ?? "0px",
                  isIntersecting: entry.isIntersecting,
                  ratio: entry.intersectionRatio,
                  top: rect.top,
                  bottom: rect.bottom,
                  callbackStack: captureStack(),
                };
                state.sentinelEvents.push(active);
              }
              callback(entries, observer);
            }, options);
          }
        },
      });
      const scrollKeys = new Set([
        "ArrowUp",
        "ArrowDown",
        "PageUp",
        "PageDown",
        "Home",
        "End",
        " ",
      ]);
      window.addEventListener(
        "wheel",
        () =>
          state.scrollInputEvents.push({
            type: "wheel",
            atMs: performance.now() - state.phaseStartedAtMs,
          }),
        { capture: true, passive: true },
      );
      window.addEventListener(
        "touchmove",
        () =>
          state.scrollInputEvents.push({
            type: "touchmove",
            atMs: performance.now() - state.phaseStartedAtMs,
          }),
        { capture: true, passive: true },
      );
      window.addEventListener(
        "keydown",
        (event) => {
          if (!scrollKeys.has(event.key)) return;
          state.scrollInputEvents.push({
            type: "keydown",
            atMs: performance.now() - state.phaseStartedAtMs,
            key: event.key,
          });
        },
        { capture: true },
      );
      const visibleInList = (rect: DOMRect, bounds: DOMRect) =>
        rect.bottom > bounds.top && rect.top < bounds.bottom;
      const captureFirstPaint = (
        list: HTMLElement,
        listRect: DOMRect,
        elapsedMs: number,
        bottomGap: number,
      ) => {
        if (state.firstPaint) return;
        const rowIds = Array.from(list.querySelectorAll<HTMLElement>("[id^='msg-']"))
          .filter((row) => visibleInList(row.getBoundingClientRect(), listRect))
          .map((row) => row.id);
        if (rowIds.length) state.firstPaint = { elapsedMs, rowIds, bottomGap };
      };
      const findTarget = (list: HTMLElement | null) =>
        list
          ? Array.from(list.querySelectorAll<HTMLElement>("[id^='msg-']")).find((row) =>
              row.textContent?.includes(state.marker),
            )
          : undefined;
      const isTargetVisible = (targetRect: DOMRect | null, listRect: DOMRect | null) =>
        Boolean(targetRect && listRect && visibleInList(targetRect, listRect)) &&
        Boolean(targetRect && targetRect.bottom > 0 && targetRect.top < window.innerHeight);
      const isCorrectlyPlaced = (
        targetVisible: boolean,
        targetRect: DOMRect | null,
        listRect: DOMRect | null,
        bottomGap: number | null,
      ) => {
        if (!targetVisible || !targetRect || !listRect || bottomGap === null) return false;
        return (
          Math.abs(bottomGap) <= 1 &&
          targetRect.top >= listRect.top - 1 &&
          targetRect.bottom <= listRect.bottom + 1
        );
      };
      const readContainer = () => {
        const list = document.querySelector<HTMLElement>(".chat-message-list");
        if (!list) return { list: null, listRect: null, bottomGap: null, scrollTop: null };
        return {
          list,
          listRect: list.getBoundingClientRect(),
          bottomGap: list.scrollHeight - list.scrollTop - list.clientHeight,
          scrollTop: list.scrollTop,
        };
      };
      const readBounds = (rect: DOMRect | null) => ({
        top: rect ? rect.top : null,
        bottom: rect ? rect.bottom : null,
      });
      const readFrame = (): FrameSample => {
        const elapsedMs = performance.now() - state.phaseStartedAtMs;
        const container = readContainer();
        if (container.list && container.listRect && container.bottomGap !== null) {
          captureFirstPaint(container.list, container.listRect, elapsedMs, container.bottomGap);
        }
        const target = findTarget(container.list);
        const targetRect = target ? target.getBoundingClientRect() : null;
        const targetVisible = isTargetVisible(targetRect, container.listRect);
        const correctPlacement = isCorrectlyPlaced(
          targetVisible,
          targetRect,
          container.listRect,
          container.bottomGap,
        );
        const targetBounds = readBounds(targetRect);
        const listBounds = readBounds(container.listRect);
        return {
          elapsedMs,
          listPresent: container.list !== null,
          targetPresent: target !== undefined,
          targetVisible,
          targetTop: targetBounds.top,
          targetBottom: targetBounds.bottom,
          listTop: listBounds.top,
          listBottom: listBounds.bottom,
          bottomGap: container.bottomGap,
          scrollTop: container.scrollTop,
          correctPlacement,
        };
      };
      const tick = () => {
        if (state.running) {
          const sample = readFrame();
          state.samples.push(sample);
          if (state.firstCorrectMs === null && sample.correctPlacement) {
            state.firstCorrectMs = sample.elapsedMs;
          }
        }
        requestAnimationFrame(tick);
      };
      requestAnimationFrame(tick);
    },
    { marker, sessionId, phase },
  );
}

export async function waitForConversationStable(page: Page): Promise<void> {
  await page.waitForFunction(
    () => {
      const probe = (window as Window & { __conversationBaselineProbe?: FrameProbeState })
        .__conversationBaselineProbe;
      if (!probe || probe.activeLoads.size || !probe.firstPaint) return false;
      const last = probe.samples.at(-1);
      if (!last?.listPresent || !last.targetPresent) return false;
      const since = Math.max(
        probe.firstPaint.elapsedMs,
        probe.httpCalls.at(-1)?.atMs ?? 0,
        probe.websocketCalls.at(-1)?.atMs ?? 0,
      );
      return (
        last.elapsedMs - since >= 250 &&
        probe.samples
          .slice(-5)
          .every(
            (frame) => frame.targetTop === last.targetTop && frame.bottomGap === last.bottomGap,
          )
      );
    },
    undefined,
    { timeout: 60_000 },
  );
}

export async function resetConversationFrameProbe(
  page: Page,
  marker: string,
  sessionId: string,
  phase: string,
): Promise<void> {
  await page.evaluate(
    ({ marker, sessionId, phase }) => {
      const state = (window as unknown as { __conversationBaselineProbe?: FrameProbeState })
        .__conversationBaselineProbe;
      if (!state) throw new Error("Conversation frame probe was not installed");
      state.marker = marker;
      state.sessionId = sessionId;
      state.phase = phase;
      state.phaseStartedAtMs = performance.now();
      state.bootRowCount = null;
      state.bootPayloadBytes = null;
      state.bootHistoryPayloadBytes = null;
      state.bootAtMs = null;
      state.firstPaint = null;
      state.firstCorrectMs = null;
      state.samples = [];
      state.httpCalls = [];
      state.websocketCalls = [];
      state.sentinelEvents = [];
      state.scrollInputEvents = [];
      state.requestedPage = null;
      state.running = true;
    },
    { marker, sessionId, phase },
  );
}

export async function stopConversationFrameProbe(page: Page): Promise<ConversationFrameReport> {
  return page.evaluate(() => {
    const state = (window as unknown as { __conversationBaselineProbe?: FrameProbeState })
      .__conversationBaselineProbe;
    if (!state) throw new Error("Conversation frame probe was not installed");
    state.running = false;
    const anchor = state.samples.find(
      (sample) => sample.targetVisible && sample.targetTop !== null,
    );
    const visibleSamples = state.samples.filter(
      (sample) => sample.targetVisible && sample.targetTop !== null,
    );
    // After the first reveal, an offscreen target is the largest possible movement.
    const placedSamples = anchor
      ? state.samples.slice(state.samples.indexOf(anchor)).filter((s) => s.targetTop !== null)
      : [];
    const maxDisplacement = anchor
      ? placedSamples.reduce(
          (maximum, sample) =>
            Math.max(
              maximum,
              Math.abs((sample.targetTop ?? anchor.targetTop ?? 0) - anchor.targetTop!),
            ),
          0,
        )
      : 0;
    const [navigation] = performance.getEntriesByType(
      "navigation",
    ) as PerformanceNavigationTiming[];
    return {
      phase: state.phase,
      navigation:
        state.bootAtMs === null || !navigation
          ? null
          : {
              responseEnd: navigation.responseEnd,
              unloadEventStart: navigation.unloadEventStart,
              domInteractive: navigation.domInteractive,
            },
      bootRowCount: state.bootRowCount,
      bootPayloadBytes: state.bootPayloadBytes,
      bootHistoryPayloadBytes: state.bootHistoryPayloadBytes,
      bootAtMs: state.bootAtMs,
      firstCorrectMs: state.firstCorrectMs,
      firstPaint: state.firstPaint,
      targetVisibleFrames: visibleSamples.length,
      targetAbsentFrames: state.samples.filter((sample) => !sample.targetPresent).length,
      anchorTop: anchor?.targetTop ?? null,
      maxDisplacement,
      scrollInputEvents: [...state.scrollInputEvents],
      samples: [...state.samples],
    };
  });
}

export async function captureConversationPhase(
  page: Page,
  traffic: BaselineTrafficCapture,
  marker: string,
): Promise<ConversationPhase> {
  await page.waitForFunction((expected) => document.body.textContent?.includes(expected), marker, {
    timeout: 60_000,
  });
  await waitForConversationStable(page);
  if (!(await traffic.waitForSettled(5_000))) throw new Error("Unsettled history traffic");
  await waitForConversationStable(page);
  const frame = await stopConversationFrameProbe(page);
  const trafficReport = await traffic.snapshot(frame.bootHistoryPayloadBytes);
  return { frame, traffic: trafficReport };
}
