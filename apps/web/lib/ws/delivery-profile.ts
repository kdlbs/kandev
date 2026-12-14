export type DeliveryProfileStage =
  | "send"
  | "callback"
  | "dispatch"
  | "parse"
  | "long_task"
  | "visible_current";

export type DeliveryProfileOutcome = "ok" | "missing_send" | "parse_error" | "late_response";

export type DeliveryProfileSample = {
  stage: DeliveryProfileStage;
  requestId: string | null;
  /** FNV-1a hash of requestId, matching the backend delivery-timing key. */
  requestKey?: number;
  action: string | null;
  bytes: number;
  atMs: number;
  durationMs?: number;
  sendToCallbackMs?: number;
  callbackToDispatchMs?: number;
  sendToDispatchMs?: number;
  outcome?: DeliveryProfileOutcome;
};

type PendingSend = { action: string | null; at: number; bytes: number; requestKey?: number };

function requestKey(value: string | null): number | undefined {
  if (!value) return undefined;
  let hash = 0x811c9dc5;
  for (let index = 0; index < value.length; index += 1) {
    hash ^= value.charCodeAt(index);
    hash = Math.imul(hash, 0x01000193);
  }
  return hash >>> 0;
}
type CollectorOptions = { enabled?: boolean; capacity?: number; now?: () => number };

const DEFAULT_CAPACITY = 2048;
const PENDING_SEND_LIMIT = 512;
const MESSAGE_TOKEN_LIMIT = 256;

/**
 * Bounded, ephemeral browser-side delivery diagnostics. Timestamps are local
 * monotonic performance.now() values; nothing here is comparable with a
 * different host's wall clock. No payloads or identity labels are retained.
 */
function dispatchTiming(sentAt: number | undefined, callbackAt: number, dispatchedAt: number) {
  return {
    sendToCallbackMs: sentAt === undefined ? undefined : callbackAt - sentAt,
    callbackToDispatchMs: dispatchedAt - callbackAt,
    sendToDispatchMs: sentAt === undefined ? undefined : dispatchedAt - sentAt,
  };
}

function dispatchOutcome(hasSend: boolean, requestId: string | null, timedOut: boolean) {
  if (hasSend || !requestId) return "ok";
  if (timedOut) return "late_response";
  return "missing_send";
}

export class DeliveryProfileCollector {
  private readonly enabledFlag: boolean;
  private readonly capacity: number;
  private readonly now: () => number;
  private readonly samples: DeliveryProfileSample[] = [];
  private pendingSends = new Map<string, PendingSend>();
  private sendTimes = new Map<number, number>();
  private timedOutRequests = new Map<number, number>();
  private messageEntries = new Map<number, number>();
  private messageCallbacks = new Map<number, number>();
  private nextToken = 0;
  private nextSynthetic = 0;
  private start: number;
  private sampleCount = 0;
  private sampleNext = 0;
  private lastDispatchAt: number | null = null;
  private firstVisibleAt: number | null = null;
  private longTaskObserver: PerformanceObserver | null = null;

  constructor(options: CollectorOptions = {}) {
    this.enabledFlag = options.enabled ?? false;
    this.capacity = Math.max(1, options.capacity ?? DEFAULT_CAPACITY);
    this.now = options.now ?? (() => performance.now());
    this.start = this.now();
  }

  get enabled() {
    return this.enabledFlag;
  }

  recordSend(requestId: string | null, action: string | null, bytes: number) {
    if (!this.enabledFlag) return;
    const at = this.now();
    const key = requestKey(requestId);
    if (requestId) {
      this.pendingSends.set(requestId, { action, at, bytes, requestKey: key });
      if (key !== undefined) {
        this.sendTimes.set(key, at);
        this.trimSendTimes();
      }
      this.trimPendingSends();
      // A new interaction starts a new marker measurement.
      this.firstVisibleAt = null;
    }
    this.push({ stage: "send", requestId, requestKey: key, action, bytes, atMs: at - this.start });
  }

  beginMessage(bytes: number): number {
    if (!this.enabledFlag) return -1;
    this.nextToken += 1;
    const token = this.nextToken;
    this.messageEntries.set(token, this.now());
    this.trimMessageTokens();
    this.push({
      stage: "callback",
      requestId: null,
      action: null,
      bytes,
      atMs: this.now() - this.start,
    });
    return token;
  }

  recordParsed(token: number, requestId: string | null, action: string | null) {
    if (!this.enabledFlag || token < 0) return;
    const at = this.now();
    this.messageCallbacks.set(token, at);
    this.push({
      stage: "parse",
      requestId,
      requestKey: requestKey(requestId),
      action,
      bytes: 0,
      atMs: at - this.start,
      durationMs: at - (this.messageEntries.get(token) ?? at),
      outcome: "ok",
    });
  }

  recordParseError(token: number, bytes: number) {
    if (!this.enabledFlag || token < 0) return;
    this.push({
      stage: "parse",
      requestId: null,
      action: null,
      bytes,
      atMs: this.now() - this.start,
      outcome: "parse_error",
    });
  }

  recordDispatched(token: number, requestId: string | null, action: string | null) {
    if (!this.enabledFlag || token < 0) return;
    const at = this.now();
    const send = requestId ? this.pendingSends.get(requestId) : undefined;
    if (send && requestId) this.pendingSends.delete(requestId);
    const callbackAt = this.messageEntries.get(token) ?? this.messageCallbacks.get(token) ?? at;
    this.lastDispatchAt = at;
    const key = send?.requestKey ?? requestKey(requestId);
    const timedOut = key !== undefined && this.timedOutRequests.delete(key);
    this.push({
      stage: "dispatch",
      requestId,
      requestKey: key,
      action,
      bytes: 0,
      atMs: at - this.start,
      ...dispatchTiming(send?.at, callbackAt, at),
      outcome: dispatchOutcome(send !== undefined, requestId, timedOut),
    });
  }

  endMessage(token: number) {
    if (token < 0) return;
    this.messageCallbacks.delete(token);
    this.messageEntries.delete(token);
  }

  recordRequestTimeout(requestId: string) {
    if (!this.enabledFlag) return;
    const key = requestKey(requestId);
    if (key === undefined) return;
    this.pendingSends.delete(requestId);
    this.timedOutRequests.set(key, this.now());
    this.trimTimedOutRequests();
  }

  recordLongTask(durationMs: number) {
    if (!this.enabledFlag) return;
    this.push({
      stage: "long_task",
      requestId: null,
      action: null,
      bytes: 0,
      atMs: this.now() - this.start,
      durationMs,
      outcome: "ok",
    });
  }

  observeLongTasks() {
    if (
      !this.enabledFlag ||
      typeof PerformanceObserver === "undefined" ||
      typeof window === "undefined" ||
      !PerformanceObserver.supportedEntryTypes?.includes("longtask")
    )
      return;
    this.longTaskObserver = new PerformanceObserver((list) => {
      for (const entry of list.getEntries()) this.recordLongTask(entry.duration);
    });
    this.longTaskObserver.observe({ type: "longtask", buffered: true });
  }

  markFirstVisibleCurrentMarker(requestId?: string | null) {
    if (!this.enabledFlag || this.firstVisibleAt !== null) return;
    const at = this.now();
    this.firstVisibleAt = at;
    const send = requestId ? this.pendingSends.get(requestId) : undefined;
    const key = send?.requestKey ?? requestKey(requestId ?? null);
    const sentAt = key !== undefined ? this.sendTimes.get(key) : undefined;
    this.push({
      stage: "visible_current",
      requestId: requestId ?? null,
      requestKey: key,
      action: send?.action ?? null,
      bytes: 0,
      atMs: at - this.start,
      durationMs: at - (sentAt ?? send?.at ?? this.lastDispatchAt ?? this.start),
      outcome: "ok",
    });
  }

  snapshot(): DeliveryProfileSample[] {
    const result: DeliveryProfileSample[] = [];
    for (let index = 0; index < this.sampleCount; index++) {
      const position = (this.sampleNext - this.sampleCount + index + this.capacity) % this.capacity;
      result.push({ ...this.samples[position] });
    }
    return result;
  }

  reset() {
    this.samples.length = 0;
    this.sampleCount = 0;
    this.sampleNext = 0;
    this.pendingSends.clear();
    this.sendTimes.clear();
    this.timedOutRequests.clear();
    this.messageEntries.clear();
    this.messageCallbacks.clear();
    this.firstVisibleAt = null;
    this.lastDispatchAt = null;
    this.start = this.now();
  }

  dispose() {
    this.longTaskObserver?.disconnect();
    this.longTaskObserver = null;
  }

  private push(sample: DeliveryProfileSample) {
    this.samples[this.sampleNext] = sample;
    this.sampleNext = (this.sampleNext + 1) % this.capacity;
    if (this.sampleCount < this.capacity) this.sampleCount++;
  }

  private trimPendingSends() {
    while (this.pendingSends.size > PENDING_SEND_LIMIT) {
      const oldest = this.pendingSends.keys().next().value;
      if (oldest === undefined) return;
      this.pendingSends.delete(oldest);
    }
  }

  private trimSendTimes() {
    while (this.sendTimes.size > PENDING_SEND_LIMIT) {
      const oldest = this.sendTimes.keys().next().value;
      if (oldest === undefined) return;
      this.sendTimes.delete(oldest);
    }
  }

  private trimTimedOutRequests() {
    while (this.timedOutRequests.size > PENDING_SEND_LIMIT) {
      const oldest = this.timedOutRequests.keys().next().value;
      if (oldest === undefined) return;
      this.timedOutRequests.delete(oldest);
    }
  }

  private trimMessageTokens() {
    while (this.messageEntries.size > MESSAGE_TOKEN_LIMIT) {
      const oldest = this.messageEntries.keys().next().value;
      if (oldest === undefined) return;
      this.messageEntries.delete(oldest);
      this.messageCallbacks.delete(oldest);
    }
  }
}

type DeliveryProfileWindow = Window & {
  __KANDEV_WS_PROFILE?: boolean;
  __kandevWsProfile?: DeliveryProfileCollector;
};

export function isDeliveryProfileEnabled(): boolean {
  if (
    typeof window !== "undefined" &&
    (window as DeliveryProfileWindow).__KANDEV_WS_PROFILE === true
  ) {
    return true;
  }
  const env = (import.meta as ImportMeta & { env?: Record<string, string | undefined> }).env;
  return env?.VITE_KANDEV_NAVIGATION_PROFILE === "1" || env?.KANDEV_NAVIGATION_PROFILE === "1";
}

export function createDeliveryProfileCollector(): DeliveryProfileCollector {
  const enabled = isDeliveryProfileEnabled();
  const collector = new DeliveryProfileCollector({ enabled });
  if (enabled && typeof window !== "undefined") {
    (window as DeliveryProfileWindow).__kandevWsProfile = collector;
    collector.observeLongTasks();
  }
  return collector;
}
