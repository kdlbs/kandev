import {
  CONTEXT_WINDOW_BEHAVIOR,
  CONTEXT_WINDOW_BUDGET_MS,
  CONTEXT_WINDOW_VERSION,
  MAX_CONTEXT_BUFFER_EVENTS,
  MAX_CONTEXT_STEP_STARTS,
  decodeContextWindowBinding,
  type BehaviorConfig,
  type ContextWindowBinding,
  type ContextWindowPayload,
  type Observation,
  type ObservationPayload,
} from "../protocol.js";
import type { Behavior, BehaviorContext } from "./types.js";

export type ContextModelLimitLookup = (
  providerId: string,
  modelId: string,
) => Promise<number | undefined> | number | undefined;

export interface ContextWindowBehaviorOptions {
  readonly lookupModelLimit?: ContextModelLimitLookup;
  readonly now?: () => number;
  readonly setTimeout?: (callback: () => void, ms: number) => unknown;
  readonly clearTimeout?: (handle: unknown) => void;
  readonly budgetMs?: number;
}

interface NativeEvent {
  readonly id?: unknown;
  readonly type: string;
  readonly data?: unknown;
  readonly created?: unknown;
}

interface StepStart {
  readonly stepId: string;
  readonly ordinal: number;
  readonly providerId: string;
  readonly modelId: string;
  readonly modelKey: string;
}

interface ContextSample {
  readonly turnId: string;
  readonly stepId: string;
  readonly stepOrdinal: number;
  readonly providerId: string;
  readonly modelId: string;
  readonly size: number;
  readonly used: number;
}

interface InflightLookup {
  readonly key: string;
  readonly epoch: number;
  readonly token: number;
  readonly promise: Promise<number | undefined>;
}

interface PendingStep {
  readonly binding: ContextWindowBinding;
  readonly start: StepStart;
  readonly used: number;
}

interface LookupFailure {
  readonly attempts: number;
  readonly retryAt: number;
}

const MAX_SAFE_TOKEN_COUNT = Number.MAX_SAFE_INTEGER;
export const CONTEXT_MODEL_LOOKUP_TIMEOUT_MS = 5_000;
export const CONTEXT_MODEL_LOOKUP_RETRY_INITIAL_MS = 1_000;
export const CONTEXT_MODEL_LOOKUP_RETRY_MAX_MS = 60_000;

/**
 * Publishes the latest valid per-step context measurement for the bound
 * foreground turn. The behavior owns turn fencing, model-limit lookups, and
 * publication coalescing before core assigns observation identities.
 */
export class ContextWindowBehavior implements Behavior {
  readonly id = CONTEXT_WINDOW_BEHAVIOR;
  readonly version = CONTEXT_WINDOW_VERSION;
  readonly eventTypes = ["session.step.started", "session.step.ended"] as const;

  private readonly lookup: ContextModelLimitLookup | undefined;
  private readonly now: () => number;
  private readonly schedule: (callback: () => void, ms: number) => unknown;
  private readonly cancel: (handle: unknown) => void;
  private readonly budgetMs: number;

  private context: BehaviorContext | undefined;
  private binding: ContextWindowBinding | undefined;
  private nativeOrderSessionId = "";
  private nativeOrderCreated: number | undefined;
  private disposed = false;
  private startupBuffering = true;
  private readonly buffered: NativeEvent[] = [];
  private readonly stepStarts = new Map<string, StepStart>();
  private readonly seenStepIds = new Set<string>();
  private nextStepOrdinal = 0;
  private latestEndedOrdinal = 0;
  private currentModelKey = "";
  private lookupEpoch = 0;
  private nextLookupToken = 0;
  private readonly modelLimits = new Map<string, number>();
  private readonly lookupFailures = new Map<string, LookupFailure>();
  private inflight: InflightLookup | undefined;
  private pendingStep: PendingStep | undefined;
  private lookupTimeout: unknown;
  private lookupTimeoutScheduled = false;
  private candidate: ContextSample | undefined;
  private outstanding: ContextSample | undefined;
  private lastAccepted: ContextSample | undefined;
  private nextEligibleAt = 0;
  private timer: unknown;
  private timerScheduled = false;

  constructor(options: ContextWindowBehaviorOptions = {}) {
    this.lookup = options.lookupModelLimit;
    this.now = options.now ?? (() => performance.now());
    this.schedule = options.setTimeout ?? ((callback, ms) => globalThis.setTimeout(callback, ms));
    this.cancel =
      options.clearTimeout ??
      ((handle) => globalThis.clearTimeout(handle as ReturnType<typeof globalThis.setTimeout>));
    this.budgetMs = options.budgetMs ?? CONTEXT_WINDOW_BUDGET_MS;
  }

  start(context: BehaviorContext): void {
    this.context = context;
  }

  configure(config: BehaviorConfig): void {
    if (this.disposed) return;
    let next: ContextWindowBinding | undefined;
    try {
      next = decodeContextWindowBinding(config.data);
    } catch (error) {
      this.resetBindingState();
      this.binding = undefined;
      this.buffered.length = 0;
      throw error;
    }
    const previous = this.binding;
    if (sameBinding(previous, next)) return;
    const replay =
      previous === undefined && next !== undefined && this.startupBuffering
        ? this.buffered.slice()
        : [];
    this.buffered.length = 0;
    this.resetBindingState();
    this.binding = next;
    if (next !== undefined) this.startupBuffering = false;
    for (const event of replay) this.handleBoundEvent(event);
  }

  observationKey(
    payload: ObservationPayload,
    nativeSessionId: string,
    nativeGeneration: number,
  ): string {
    if (!isContextWindowPayload(payload)) return "";
    return [
      nativeSessionId,
      String(nativeGeneration),
      payload.turnId,
      payload.stepId,
      String(payload.stepOrdinal),
    ].join(":");
  }

  handleEvent(event: {
    readonly id?: unknown;
    readonly type: string;
    readonly data?: unknown;
    readonly created?: unknown;
  }): void {
    if (this.disposed) return;
    const native: NativeEvent = {
      ...(event.id === undefined ? {} : { id: event.id }),
      type: event.type,
      ...(event.data === undefined ? {} : { data: event.data }),
      ...(event.created === undefined ? {} : { created: event.created }),
    };
    if (!this.binding) {
      if (!this.startupBuffering) return;
      if (this.buffered.length >= MAX_CONTEXT_BUFFER_EVENTS) {
        this.buffered.shift();
        this.context?.log("context_buffer_gap");
      }
      this.buffered.push(native);
      return;
    }
    this.handleBoundEvent(native);
  }

  handleDeliveryAccepted(observation: Observation): void {
    if (!this.matchesCurrentObservation(observation)) return;
    const payload = observation.payload as ContextWindowPayload;
    const outstanding = this.outstanding;
    if (
      !outstanding ||
      outstanding.turnId !== payload.turnId ||
      outstanding.stepId !== payload.stepId ||
      outstanding.stepOrdinal !== payload.stepOrdinal
    ) {
      return;
    }
    this.outstanding = undefined;
    this.lastAccepted = outstanding;
    if (this.candidate && sameValue(this.candidate, outstanding)) {
      this.candidate = undefined;
      this.clearTimer();
      return;
    }
    this.drain(this.now());
  }

  handleDeliveryGap(observation: Observation, _reason: string): void {
    if (!this.matchesCurrentObservation(observation)) return;
    const payload = observation.payload as ContextWindowPayload;
    const outstanding = this.outstanding;
    if (
      !outstanding ||
      outstanding.turnId !== payload.turnId ||
      outstanding.stepId !== payload.stepId ||
      outstanding.stepOrdinal !== payload.stepOrdinal
    ) {
      return;
    }
    this.outstanding = undefined;
    this.drain(this.now());
  }

  dispose(): void {
    this.disposed = true;
    this.startupBuffering = false;
    this.resetBindingState();
    this.seenStepIds.clear();
    this.nativeOrderSessionId = "";
    this.nativeOrderCreated = undefined;
    this.binding = undefined;
    this.buffered.length = 0;
    this.context = undefined;
  }

  private resetBindingState(): void {
    this.clearTimer();
    this.clearLookupTimeout();
    this.lookupEpoch += 1;
    this.inflight = undefined;
    this.pendingStep = undefined;
    this.modelLimits.clear();
    this.lookupFailures.clear();
    this.stepStarts.clear();
    this.nextStepOrdinal = 0;
    this.latestEndedOrdinal = 0;
    this.currentModelKey = "";
    this.candidate = undefined;
    this.outstanding = undefined;
    this.lastAccepted = undefined;
    this.nextEligibleAt = 0;
  }

  private matchesCurrentObservation(observation: Observation): boolean {
    const binding = this.binding;
    if (
      !binding ||
      observation.behaviorId !== this.id ||
      observation.behaviorVersion !== this.version
    ) {
      return false;
    }
    if (
      observation.nativeSessionId !== binding.nativeSessionId ||
      observation.nativeGeneration !== binding.nativeGeneration ||
      !isContextWindowPayload(observation.payload)
    ) {
      return false;
    }
    return observation.payload.turnId === binding.turnId;
  }

  private handleBoundEvent(event: NativeEvent): void {
    const binding = this.binding;
    const data = asRecord(event.data);
    if (!binding || !data) return;
    const sessionID = stringValue(data.sessionID);
    if (!sessionID || sessionID !== binding.nativeSessionId) return;
    if (event.type !== "session.step.started" && event.type !== "session.step.ended") return;
    if (!this.acceptNativeOrder(sessionID, event.created)) return;
    if (event.type === "session.step.started") {
      this.onStepStarted(data);
      return;
    }
    this.onStepEnded(data);
  }

  private acceptNativeOrder(sessionID: string, created: unknown): boolean {
    if (this.nativeOrderSessionId !== sessionID) {
      this.nativeOrderSessionId = sessionID;
      this.nativeOrderCreated = undefined;
    }
    if (typeof created !== "number" || !Number.isFinite(created)) {
      return this.nativeOrderCreated === undefined;
    }
    const watermark = this.nativeOrderCreated;
    if (watermark !== undefined) {
      if (created < watermark) return false;
      if (created > watermark) this.nativeOrderCreated = created;
    } else {
      this.nativeOrderCreated = created;
    }
    return true;
  }

  private onStepStarted(data: Record<string, unknown>): void {
    const stepId = stringValue(data.assistantMessageID);
    const model = asRecord(data.model);
    const providerId = stringValue(model?.providerID);
    const modelId = stringValue(model?.id);
    if (!stepId || !providerId || !modelId) return;
    const binding = this.binding;
    if (!binding) return;
    const stepIdentity = `${binding.nativeSessionId}\u0000${stepId}`;
    if (this.stepStarts.has(stepId) || this.seenStepIds.has(stepIdentity)) return;
    const ordinal = ++this.nextStepOrdinal;
    const modelKey = `${providerId}\u0000${modelId}`;
    if (this.currentModelKey && this.currentModelKey !== modelKey) {
      this.invalidateForModelChange();
    }
    this.currentModelKey = modelKey;
    this.rememberStepId(stepIdentity);
    this.stepStarts.set(stepId, { stepId, ordinal, providerId, modelId, modelKey });
    while (this.stepStarts.size > MAX_CONTEXT_STEP_STARTS) {
      const oldest = this.stepStarts.keys().next().value;
      if (!oldest) break;
      this.stepStarts.delete(oldest);
    }
  }

  private rememberStepId(stepId: string): void {
    this.seenStepIds.add(stepId);
    while (this.seenStepIds.size > MAX_CONTEXT_STEP_STARTS) {
      const oldest = this.seenStepIds.values().next().value;
      if (oldest === undefined) break;
      this.seenStepIds.delete(oldest);
    }
  }

  private invalidateForModelChange(): void {
    this.candidate = undefined;
    this.clearTimer();
    this.clearLookupTimeout();
    this.lookupEpoch += 1;
    this.inflight = undefined;
    this.pendingStep = undefined;
    this.modelLimits.clear();
    this.lookupFailures.clear();
  }

  private onStepEnded(data: Record<string, unknown>): void {
    const binding = this.binding;
    if (!binding) return;
    const stepId = stringValue(data.assistantMessageID);
    if (!stepId) return;
    const start = this.stepStarts.get(stepId);
    if (!start) return;
    this.stepStarts.delete(stepId);
    if (start.ordinal < this.latestEndedOrdinal) return;
    this.latestEndedOrdinal = start.ordinal;
    if (start.modelKey !== this.currentModelKey) return;
    const used = totalTokens(data.tokens);
    if (used === undefined) {
      this.pendingStep = undefined;
      return;
    }
    this.pendingStep = { binding, start, used };
    this.requestModelLimit();
  }

  private requestModelLimit(): void {
    const pending = this.pendingStep;
    if (!pending || !this.binding || this.disposed) return;
    if (!sameBinding(this.binding, pending.binding)) {
      this.pendingStep = undefined;
      return;
    }
    if (this.currentModelKey !== pending.start.modelKey) {
      this.pendingStep = undefined;
      return;
    }
    if (this.latestEndedOrdinal !== pending.start.ordinal) {
      this.pendingStep = undefined;
      return;
    }
    const key = pending.start.modelKey;
    const cached = this.modelLimits.get(key);
    if (cached !== undefined) {
      this.pendingStep = undefined;
      this.publishIfValid(pending, cached);
      return;
    }
    if (this.inflight && this.inflight.key === key && this.inflight.epoch === this.lookupEpoch) {
      return;
    }
    const failure = this.lookupFailures.get(key);
    if (failure && this.now() < failure.retryAt) return;
    if (!this.lookup) {
      this.pendingStep = undefined;
      return;
    }
    this.startLookup(pending.start, key);
  }

  private startLookup(start: StepStart, key: string): void {
    const lookup = this.lookup;
    if (!lookup) return;
    const epoch = this.lookupEpoch;
    const token = ++this.nextLookupToken;
    let raw: Promise<number | undefined>;
    try {
      raw = Promise.resolve(lookup(start.providerId, start.modelId));
    } catch {
      this.recordLookupFailure(key, "context_model_lookup_failed");
      return;
    }
    const promise = raw.then(
      (limit) => {
        if (this.inflight?.token !== token) return undefined;
        this.clearLookupTimeout();
        this.inflight = undefined;
        if (this.disposed || epoch !== this.lookupEpoch) return undefined;
        if (limit === undefined || !isPositiveSafeInteger(limit)) {
          this.recordLookupFailure(key, "context_model_limit_invalid");
          return undefined;
        }
        this.modelLimits.set(key, limit);
        this.lookupFailures.delete(key);
        this.finishPendingWithLimit(key, limit);
        return limit;
      },
      () => {
        if (this.inflight?.token !== token) return undefined;
        this.clearLookupTimeout();
        this.inflight = undefined;
        if (!this.disposed && epoch === this.lookupEpoch) {
          this.recordLookupFailure(key, "context_model_lookup_failed");
        }
        return undefined;
      },
    );
    this.inflight = { key, epoch, token, promise };
    this.scheduleLookupTimeout(token);
  }

  private scheduleLookupTimeout(token: number): void {
    this.lookupTimeoutScheduled = true;
    this.lookupTimeout = this.schedule(() => {
      if (!this.lookupTimeoutScheduled) return;
      this.lookupTimeoutScheduled = false;
      this.lookupTimeout = undefined;
      const inflight = this.inflight;
      if (!inflight || inflight.token !== token || this.disposed) return;
      this.inflight = undefined;
      if (inflight.epoch === this.lookupEpoch) {
        this.recordLookupFailure(inflight.key, "context_model_lookup_failed");
      }
    }, CONTEXT_MODEL_LOOKUP_TIMEOUT_MS);
  }

  private clearLookupTimeout(): void {
    if (!this.lookupTimeoutScheduled) return;
    this.lookupTimeoutScheduled = false;
    const handle = this.lookupTimeout;
    this.lookupTimeout = undefined;
    this.cancel(handle);
  }

  private recordLookupFailure(key: string, event: string): void {
    const attempts = (this.lookupFailures.get(key)?.attempts ?? 0) + 1;
    const exponent = Math.min(attempts - 1, 10);
    const delay = Math.min(
      CONTEXT_MODEL_LOOKUP_RETRY_MAX_MS,
      CONTEXT_MODEL_LOOKUP_RETRY_INITIAL_MS * 2 ** exponent,
    );
    this.lookupFailures.set(key, { attempts, retryAt: this.now() + delay });
    this.pendingStep = undefined;
    this.context?.log(event);
  }

  private finishPendingWithLimit(key: string, limit: number): void {
    const pending = this.pendingStep;
    if (!pending || pending.start.modelKey !== key) return;
    if (!sameBinding(this.binding, pending.binding)) return;
    if (this.currentModelKey !== pending.start.modelKey) return;
    if (this.latestEndedOrdinal !== pending.start.ordinal) return;
    this.pendingStep = undefined;
    this.publishIfValid(pending, limit);
  }

  private publishIfValid(pending: PendingStep, limit: number): void {
    if (pending.used > limit) return;
    this.acceptCandidate({
      turnId: pending.binding.turnId,
      stepId: pending.start.stepId,
      stepOrdinal: pending.start.ordinal,
      providerId: pending.start.providerId,
      modelId: pending.start.modelId,
      size: limit,
      used: pending.used,
    });
  }

  private acceptCandidate(sample: ContextSample): void {
    if (!this.binding) return;
    if (!this.outstanding && this.lastAccepted && sameValue(sample, this.lastAccepted)) {
      this.candidate = undefined;
      this.clearTimer();
      return;
    }
    this.candidate = sample;
    const now = this.now();
    if (now >= this.nextEligibleAt && !this.outstanding) {
      this.emitCandidate(now);
      return;
    }
    if (now < this.nextEligibleAt) {
      this.scheduleDeadline(this.nextEligibleAt, now);
    }
  }

  private drain(now: number): void {
    if (!this.binding || !this.candidate) return;
    if (this.lastAccepted && sameValue(this.candidate, this.lastAccepted)) {
      this.candidate = undefined;
      this.clearTimer();
      return;
    }
    if (this.outstanding) return;
    if (now < this.nextEligibleAt) {
      this.scheduleDeadline(this.nextEligibleAt, now);
      return;
    }
    this.emitCandidate(now);
  }

  private emitCandidate(now: number): void {
    const binding = this.binding;
    const candidate = this.candidate;
    const context = this.context;
    if (!binding || !candidate || !context) return;
    this.clearTimer();
    this.candidate = undefined;
    this.outstanding = candidate;
    this.nextEligibleAt = now + this.budgetMs;
    const payload: ContextWindowPayload = {
      kind: "context.window",
      turnId: candidate.turnId,
      stepId: candidate.stepId,
      stepOrdinal: candidate.stepOrdinal,
      providerId: candidate.providerId,
      modelId: candidate.modelId,
      size: candidate.size,
      used: candidate.used,
    };
    context.emit(payload, binding.nativeSessionId, binding.nativeGeneration);
  }

  private scheduleDeadline(deadline: number, now: number): void {
    if (this.timerScheduled) return;
    const delay = Math.max(0, Math.ceil(deadline - now));
    this.timerScheduled = true;
    this.timer = this.schedule(() => {
      this.timerScheduled = false;
      this.timer = undefined;
      if (this.disposed || !this.binding) return;
      this.drain(this.now());
    }, delay);
  }

  private clearTimer(): void {
    if (!this.timerScheduled) return;
    this.timerScheduled = false;
    const handle = this.timer;
    this.timer = undefined;
    this.cancel(handle);
  }
}

function sameBinding(
  left: ContextWindowBinding | undefined,
  right: ContextWindowBinding | undefined,
): boolean {
  if (!left || !right) return left === right;
  return (
    left.nativeSessionId === right.nativeSessionId &&
    left.nativeGeneration === right.nativeGeneration &&
    left.turnId === right.turnId
  );
}

function sameValue(left: ContextSample, right: ContextSample): boolean {
  return (
    left.providerId === right.providerId &&
    left.modelId === right.modelId &&
    left.size === right.size &&
    left.used === right.used
  );
}

function isContextWindowPayload(value: ObservationPayload): value is ContextWindowPayload {
  if (typeof value !== "object" || value === null || Array.isArray(value)) return false;
  const record = value as Record<string, unknown>;
  return (
    record.kind === "context.window" &&
    typeof record.turnId === "string" &&
    typeof record.stepId === "string" &&
    typeof record.stepOrdinal === "number" &&
    typeof record.providerId === "string" &&
    typeof record.modelId === "string" &&
    typeof record.size === "number" &&
    typeof record.used === "number"
  );
}

function totalTokens(value: unknown): number | undefined {
  const tokens = asRecord(value);
  const cache = asRecord(tokens?.cache);
  if (!tokens || !cache) return undefined;
  const input = safeToken(tokens.input);
  const output = safeToken(tokens.output);
  const reasoning = safeToken(tokens.reasoning);
  const cacheRead = safeToken(cache.read);
  const cacheWrite = safeToken(cache.write);
  if (
    input === undefined ||
    output === undefined ||
    reasoning === undefined ||
    cacheRead === undefined ||
    cacheWrite === undefined
  ) {
    return undefined;
  }
  const total = input + output + reasoning + cacheRead + cacheWrite;
  if (!Number.isSafeInteger(total) || total <= 0 || total > MAX_SAFE_TOKEN_COUNT) {
    return undefined;
  }
  return total;
}

function safeToken(value: unknown): number | undefined {
  if (typeof value !== "number" || !Number.isSafeInteger(value) || value < 0) return undefined;
  if (value > MAX_SAFE_TOKEN_COUNT) return undefined;
  return value;
}

function isPositiveSafeInteger(value: number): boolean {
  return Number.isSafeInteger(value) && value > 0 && value <= MAX_SAFE_TOKEN_COUNT;
}

function asRecord(value: unknown): Record<string, unknown> | undefined {
  if (typeof value !== "object" || value === null || Array.isArray(value)) return undefined;
  return value as Record<string, unknown>;
}

function stringValue(value: unknown): string | undefined {
  return typeof value === "string" && value !== "" ? value : undefined;
}
