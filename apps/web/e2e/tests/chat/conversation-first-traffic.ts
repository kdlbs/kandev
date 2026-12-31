import type { CDPSession, Page, WebSocket } from "@playwright/test";
import type {
  BaselineHttpExchange,
  BaselineTrafficCapture,
  BaselineTrafficSnapshot,
  BaselineWebSocketExchange,
  CursorKind,
  FrameProbeState,
  PageCallerEvent,
  SentinelEvent,
  ScrollInputEvent,
  SentinelEvidence,
} from "./conversation-first-helpers";

type ProtocolStack = {
  callFrames?: Array<{
    functionName?: string;
    url?: string;
    lineNumber?: number;
    columnNumber?: number;
  }>;
  parent?: ProtocolStack;
};

type CdpRequestEvent = {
  requestId: string;
  request: { url: string; method: string };
  type?: string;
  initiator?: { type?: string; stack?: ProtocolStack };
};

type CdpRequestRecord = {
  phase: TrafficPhase;
  document: boolean;
  history?: BaselineHttpExchange;
};

type TrafficPhase = {
  name: string;
  startedAtMs: number;
  documentBytes: number;
  httpHistory: BaselineHttpExchange[];
  websocketHistory: BaselineWebSocketExchange[];
  pending: Set<string>;
  waiters: Set<() => void>;
  bodyReads: Promise<void>[];
  bodyErrors: string[];
};

type PayloadMetrics = {
  rowPayloadBytes: number | null;
  rowCount: number | null;
  hasMore: boolean | null;
  nextCursor: string | null;
  firstRowId: string | null;
  lastRowId: string | null;
};

function responseRows(record: Record<string, unknown>): unknown[] | null {
  if (Array.isArray(record.messages)) return record.messages;
  if (Array.isArray(record.rows)) return record.rows;
  return null;
}

function responseCursor(record: Record<string, unknown>): string | null {
  if (record.projection === "timeline_v1" && typeof record.before === "string")
    return record.before;
  if (typeof record.cursor === "string") return record.cursor;
  if (typeof record.next_cursor === "string") return record.next_cursor;
  return null;
}

function payloadMetrics(value: unknown): PayloadMetrics {
  if (!value || typeof value !== "object") {
    return {
      rowPayloadBytes: null,
      rowCount: null,
      hasMore: null,
      nextCursor: null,
      firstRowId: null,
      lastRowId: null,
    };
  }
  const record = value as Record<string, unknown>;
  const rows = responseRows(record);
  const first = rows?.[0] as Record<string, unknown> | undefined;
  const last = rows?.[rows.length - 1] as Record<string, unknown> | undefined;
  return {
    rowPayloadBytes: rows ? Buffer.byteLength(JSON.stringify(rows), "utf8") : null,
    rowCount: rows?.length ?? null,
    hasMore: typeof record.has_more === "boolean" ? record.has_more : null,
    nextCursor: responseCursor(record),
    firstRowId: typeof first?.id === "string" ? first.id : null,
    lastRowId: typeof last?.id === "string" ? last.id : null,
  };
}

function classifyCursor(values: Record<string, unknown>): CursorKind {
  if (typeof values.before === "string" && values.before) return "older-cursor";
  if (typeof values.after === "string" && values.after) return "newer-cursor";
  if (typeof values.around === "string" && values.around) return "around";
  return "latest-window";
}

function classifyTrigger(
  kind: CursorKind,
  callerStack: string[],
  sentinel: SentinelEvidence | null,
): string {
  if (sentinel) return "transcript-sentinel";
  if (kind === "around") return "targeted-around";
  const stack = callerStack.join(" ").toLowerCase();
  if (stack.includes("drainoldermessages") || stack.includes("use-drain-older")) {
    return "explicit-drain";
  }
  if (stack.includes("requestsessionmessages") || stack.includes("dofetchmessages")) {
    return "subscription-refresh";
  }
  if (stack.includes("lazyloadsentinel") || stack.includes("older-message-pagination")) {
    return "older-page";
  }
  return "unattributed";
}

function flattenStack(stack: ProtocolStack | undefined): string[] {
  const frames: string[] = [];
  for (let current = stack; current && frames.length < 20; current = current.parent) {
    for (const frame of current.callFrames ?? []) {
      frames.push(
        `${frame.functionName ?? "<anonymous>"} ${frame.url ?? ""}:${frame.lineNumber ?? 0}:${frame.columnNumber ?? 0}`,
      );
      if (frames.length >= 20) break;
    }
  }
  return frames;
}

// Member reads count as history traffic, so eager downloads cannot go unnoticed.
const HISTORY_PATH =
  /\/api\/v1\/(?:task-sessions|agent-sessions)\/([^/]+)\/(?:messages|activity-groups|subagents\/[^/]+\/(?:messages|children))(?:\/|$)/;

function isHistoryUrl(url: URL): boolean {
  return HISTORY_PATH.test(url.pathname);
}

function sessionIdFromUrl(url: URL): string | null {
  const match = HISTORY_PATH.exec(url.pathname);
  if (!match) return null;
  try {
    return decodeURIComponent(match[1]);
  } catch {
    return match[1];
  }
}

function queryValues(url: URL): Record<string, string> {
  const result: Record<string, string> = {};
  url.searchParams.forEach((value, key) => {
    result[key] = result[key] === undefined ? value : `${result[key]},${value}`;
  });
  return result;
}

function newTrafficPhase(name: string): TrafficPhase {
  return {
    name,
    startedAtMs: Date.now(),
    documentBytes: 0,
    httpHistory: [],
    websocketHistory: [],
    pending: new Set(),
    waiters: new Set(),
    bodyReads: [],
    bodyErrors: [],
  };
}

class ManagedBaselineTrafficCapture implements BaselineTrafficCapture {
  private phase = newTrafficPhase("initial");
  private readonly requestRecords = new Map<string, CdpRequestRecord>();
  private nextSocketId = 0;

  constructor(
    private readonly page: Page,
    private readonly cdp: CDPSession,
  ) {}

  async initialize(): Promise<void> {
    await this.cdp.send("Network.enable");
    await this.cdp.send("Network.setCacheDisabled", { cacheDisabled: true });
    this.cdp.on("Network.requestWillBeSent", (event) => this.onRequest(event));
    this.cdp.on("Network.responseReceived", (event) => this.onResponse(event));
    this.cdp.on("Network.loadingFinished", (event) => this.onFinished(event.requestId));
    this.cdp.on("Network.loadingFailed", (event) =>
      this.onFailed(event.requestId, event.errorText),
    );
    this.page.on("websocket", (socket) => this.onWebSocket(socket));
  }

  beginPhase(name: string): void {
    this.phase = newTrafficPhase(name);
  }

  async waitForSettled(timeoutMs = 5_000): Promise<boolean> {
    return this.waitForPending(this.phase, timeoutMs);
  }

  async snapshot(bootHistoryPayloadBytes: number | null): Promise<BaselineTrafficSnapshot> {
    const phase = this.phase;
    this.phase = newTrafficPhase("after-capture");
    const networkSettled = phase.pending.size === 0;
    await Promise.all(phase.bodyReads);
    const browser = await this.readBrowserEvidence();
    this.attachBrowserCallers(phase, browser.httpCalls, browser.websocketCalls);
    const httpBytes = phase.httpHistory.reduce(
      (total, exchange) => total + (exchange.rowPayloadBytes ?? 0),
      0,
    );
    const websocketBytes = phase.websocketHistory.reduce(
      (total, exchange) => total + (exchange.rowPayloadBytes ?? 0),
      0,
    );
    const bootBytes = bootHistoryPayloadBytes ?? 0;
    return {
      phase: phase.name,
      startedAt: new Date(phase.startedAtMs).toISOString(),
      networkSettled,
      pendingRequests: [...phase.pending],
      documentBytes: phase.documentBytes,
      httpHistory: phase.httpHistory,
      websocketHistory: phase.websocketHistory,
      historyPayloadBytes: {
        boot: bootBytes,
        http: httpBytes,
        websocket: websocketBytes,
        total: bootBytes + httpBytes + websocketBytes,
      },
      httpResponseBytes: phase.httpHistory.reduce(
        (total, exchange) => total + (exchange.responseBytes ?? 0),
        0,
      ),
      websocketResponseBytes: phase.websocketHistory.reduce(
        (total, exchange) => total + (exchange.responseBytes ?? 0),
        0,
      ),
      responseCaptureErrors: [...phase.bodyErrors],
      sentinelEvents: browser.sentinelEvents,
      scrollInputEvents: browser.scrollInputEvents,
    };
  }

  async close(): Promise<void> {
    await this.cdp.detach();
  }

  private onRequest(event: CdpRequestEvent): void {
    const url = new URL(event.request.url);
    const isDocument = event.type === "Document" && url.pathname.startsWith("/t/");
    if (!isDocument && !isHistoryUrl(url)) return;
    const record: CdpRequestRecord = { phase: this.phase, document: isDocument };
    if (isHistoryUrl(url)) {
      record.history = this.createHttpExchange(event, url);
      this.phase.httpHistory.push(record.history);
      this.phase.pending.add(`http:${event.requestId}`);
    }
    this.requestRecords.set(event.requestId, record);
  }

  private createHttpExchange(event: CdpRequestEvent, url: URL): BaselineHttpExchange {
    const query = queryValues(url);
    const queryRecord: Record<string, unknown> = query;
    const initiatorStack = flattenStack(event.initiator?.stack);
    const kind = classifyCursor(queryRecord);
    return {
      requestId: event.requestId,
      atMs: Date.now() - this.phase.startedAtMs,
      method: event.request.method,
      url: `${url.pathname}${url.search}`,
      absoluteUrl: event.request.url,
      sessionId: sessionIdFromUrl(url),
      query,
      kind,
      before: query.before ?? null,
      after: query.after ?? null,
      around: query.around ?? null,
      callerStack: [],
      initiatorType: event.initiator?.type ?? null,
      initiatorStack,
      trigger: classifyTrigger(kind, initiatorStack, null),
      sentinel: null,
    };
  }

  private onResponse(event: { requestId: string; response: { status: number } }): void {
    const record = this.requestRecords.get(event.requestId);
    if (!record?.history) return;
    record.history.status = event.response.status;
    record.history.responseAtMs = Date.now() - record.phase.startedAtMs;
  }

  private onFinished(requestId: string): void {
    const record = this.requestRecords.get(requestId);
    if (!record) return;
    if (record.history) record.phase.pending.delete(`http:${requestId}`);
    record.phase.bodyReads.push(this.readResponseBody(requestId, record));
    this.signalWaiters(record.phase);
  }

  private async readResponseBody(requestId: string, record: CdpRequestRecord): Promise<void> {
    try {
      const result = await this.cdp.send("Network.getResponseBody", { requestId });
      const body = result.base64Encoded
        ? Buffer.from(result.body, "base64").toString("utf8")
        : result.body;
      if (record.document) record.phase.documentBytes += Buffer.byteLength(body, "utf8");
      if (record.history) {
        Object.assign(record.history, payloadMetrics(JSON.parse(body) as unknown));
        record.history.responseBytes = Buffer.byteLength(body, "utf8");
      }
    } catch (error) {
      const detail = error instanceof Error ? error.message : String(error);
      if (record.history) record.history.responseError = detail;
      else record.phase.bodyErrors.push(detail);
    }
  }

  private onFailed(requestId: string, errorText: string): void {
    const record = this.requestRecords.get(requestId);
    if (!record?.history) return;
    record.history.responseError = errorText;
    record.history.responseAtMs = Date.now() - record.phase.startedAtMs;
    record.phase.pending.delete(`http:${requestId}`);
    this.signalWaiters(record.phase);
  }

  private onWebSocket(socket: WebSocket): void {
    const socketId = ++this.nextSocketId;
    const openedIn = this.phase;
    try {
      if (new URL(socket.url()).pathname !== "/ws") return;
    } catch {
      return;
    }
    const requests = new Map<
      string,
      { exchange: BaselineWebSocketExchange; phase: TrafficPhase; pendingKey: string }
    >();
    socket.on("framesent", (event) => {
      // A pending read on the outgoing document can disappear when its socket closes.
      if (this.phase.name === "tool-reload" && this.phase !== openedIn) return;
      this.onWebSocketFrame("sent", socketId, requests, event.payload);
    });
    socket.on("framereceived", (event) =>
      this.onWebSocketFrame("received", socketId, requests, event.payload),
    );
  }

  private onWebSocketFrame(
    direction: "sent" | "received",
    socketId: number,
    requests: Map<
      string,
      { exchange: BaselineWebSocketExchange; phase: TrafficPhase; pendingKey: string }
    >,
    payload: string | Buffer | Uint8Array,
  ): void {
    const text = typeof payload === "string" ? payload : new TextDecoder().decode(payload);
    for (const part of text.split("\n")) {
      if (!part.trim()) continue;
      let frame: Record<string, unknown>;
      try {
        frame = JSON.parse(part) as Record<string, unknown>;
      } catch {
        continue;
      }
      if (direction === "sent") this.recordWebSocketRequest(frame, socketId, requests);
      else this.recordWebSocketResponse(frame, part, requests);
    }
  }

  private recordWebSocketRequest(
    frame: Record<string, unknown>,
    socketId: number,
    requests: Map<
      string,
      { exchange: BaselineWebSocketExchange; phase: TrafficPhase; pendingKey: string }
    >,
  ): void {
    if (frame.type !== "request" || frame.action !== "message.list" || !frame.id) return;
    const payload =
      frame.payload && typeof frame.payload === "object"
        ? (frame.payload as Record<string, unknown>)
        : {};
    const id = String(frame.id);
    const kind = classifyCursor(payload);
    const pendingKey = `ws:${socketId}:${id}`;
    const exchange: BaselineWebSocketExchange = {
      id,
      atMs: Date.now() - this.phase.startedAtMs,
      action: "message.list",
      sessionId: typeof payload.session_id === "string" ? payload.session_id : null,
      kind,
      payload,
      callerStack: [],
      trigger: classifyTrigger(kind, [], null),
      sentinel: null,
    };
    this.phase.websocketHistory.push(exchange);
    this.phase.pending.add(pendingKey);
    requests.set(id, { exchange, phase: this.phase, pendingKey });
  }

  private recordWebSocketResponse(
    frame: Record<string, unknown>,
    serialized: string,
    requests: Map<
      string,
      { exchange: BaselineWebSocketExchange; phase: TrafficPhase; pendingKey: string }
    >,
  ): void {
    if ((frame.type !== "response" && frame.type !== "error") || !frame.id) return;
    const pending = requests.get(String(frame.id));
    if (!pending) return;
    const { exchange, phase, pendingKey } = pending;
    exchange.responseAtMs = Date.now() - phase.startedAtMs;
    exchange.responseBytes = Buffer.byteLength(serialized, "utf8");
    if (frame.type === "error") {
      exchange.responseError = JSON.stringify(frame.payload ?? frame.action ?? "error");
    } else {
      Object.assign(exchange, payloadMetrics(frame.payload));
    }
    phase.pending.delete(pendingKey);
    this.signalWaiters(phase);
  }

  private async readBrowserEvidence(): Promise<{
    httpCalls: PageCallerEvent[];
    websocketCalls: PageCallerEvent[];
    sentinelEvents: SentinelEvent[];
    scrollInputEvents: ScrollInputEvent[];
  }> {
    return this.page.evaluate(() => {
      const probe = (window as unknown as { __conversationBaselineProbe?: FrameProbeState })
        .__conversationBaselineProbe;
      return {
        httpCalls: probe?.httpCalls ?? [],
        websocketCalls: probe?.websocketCalls ?? [],
        sentinelEvents: probe?.sentinelEvents ?? [],
        scrollInputEvents: probe?.scrollInputEvents ?? [],
      };
    });
  }

  private attachBrowserCallers(
    phase: TrafficPhase,
    httpCalls: PageCallerEvent[],
    websocketCalls: PageCallerEvent[],
  ): void {
    const unused = [...httpCalls];
    for (const exchange of phase.httpHistory) {
      const index = unused.findIndex(
        (call) =>
          call.method === exchange.method &&
          call.url === exchange.absoluteUrl &&
          call.transport === "http",
      );
      if (index >= 0) {
        const [call] = unused.splice(index, 1);
        exchange.callerStack = call.stack;
        exchange.sentinel = call.sentinel ?? null;
      }
      if (exchange.query.author_type === "user") {
        exchange.trigger = "requestPromptMessages";
      } else if (
        exchange.kind === "latest-window" &&
        exchange.query.limit === "50" &&
        exchange.query.include_turns === "true"
      ) {
        exchange.trigger = "session-page-state";
      } else {
        exchange.trigger = classifyTrigger(exchange.kind, exchange.callerStack, exchange.sentinel);
      }
    }
    for (const exchange of phase.websocketHistory) {
      const call = websocketCalls.find((entry) => entry.id === exchange.id);
      if (call) {
        exchange.callerStack = call.stack;
        exchange.sentinel = call.sentinel ?? null;
      }
      if (exchange.payload.projection === "timeline_v1") {
        exchange.trigger = "useSessionTimeline";
        continue;
      }
      exchange.trigger =
        exchange.kind === "latest-window" &&
        exchange.payload.limit === 100 &&
        exchange.payload.include_turns === true
          ? "requestSessionMessages"
          : classifyTrigger(exchange.kind, exchange.callerStack, exchange.sentinel);
    }
  }

  private async waitForPending(phase: TrafficPhase, timeoutMs: number): Promise<boolean> {
    if (phase.pending.size === 0) return true;
    return new Promise((resolve) => {
      let finished = false;
      const complete = (settled: boolean) => {
        if (finished) return;
        finished = true;
        clearTimeout(timer);
        phase.waiters.delete(check);
        resolve(settled);
      };
      const check = () => {
        if (phase.pending.size === 0) complete(true);
      };
      const timer = setTimeout(() => complete(false), timeoutMs);
      phase.waiters.add(check);
      check();
    });
  }

  private signalWaiters(phase: TrafficPhase): void {
    for (const waiter of phase.waiters) waiter();
  }
}

export async function attachBaselineTrafficCapture(page: Page): Promise<BaselineTrafficCapture> {
  const cdp = await page.context().newCDPSession(page);
  const capture = new ManagedBaselineTrafficCapture(page, cdp);
  await capture.initialize();
  return capture;
}
