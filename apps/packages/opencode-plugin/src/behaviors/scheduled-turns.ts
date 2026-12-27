import {
  MAX_SCHEDULED_BUFFER_EVENTS,
  MAX_SCHEDULED_ERROR_BYTES,
  MAX_SCHEDULED_EVENT_IDS,
  MAX_SCHEDULED_TEXT_CHUNK_BYTES,
  MAX_SCHEDULED_TOOL_INPUT_BYTES,
  MAX_SCHEDULED_TOOL_TEXT_BYTES,
  MAX_SCHEDULED_VALUE_BYTES,
  SCHEDULED_LOST_OWNERSHIP_REASON,
  SCHEDULED_TURNS_BEHAVIOR,
  SCHEDULED_TURNS_VERSION,
  decodeScheduledBinding,
  type BehaviorConfig,
  type Observation,
  type ObservationPayload,
  type ScheduledTextDeltaPayload,
  type ScheduledToolStartedPayload,
  type ScheduledToolTerminalPayload,
  type ScheduledTurnBinding,
  type ScheduledTurnPayload,
} from "../protocol.js";
import type { Behavior, BehaviorContext } from "./types.js";

const NATIVE_EVENT_TYPES = [
  "session.inbox.enqueued",
  "session.inbox.delivered",
  "session.inbox.cancelled",
  "session.execution.started",
  "session.execution.succeeded",
  "session.execution.failed",
  "session.execution.interrupted",
  "session.text.started",
  "session.text.delta",
  "session.text.ended",
  "session.tool.input.started",
  "session.tool.input.ended",
  "session.tool.called",
  "session.tool.progress",
  "session.tool.success",
  "session.tool.failed",
] as const;

interface PendingAutomation {
  readonly automationId: string;
  readonly run: number;
  readonly inboxId: string;
}

interface TextPart {
  offset: number;
  text: string;
}

type ScheduledTerminalPayload = Extract<
  ScheduledTurnPayload,
  {
    readonly kind:
      | "scheduled.turn.completed"
      | "scheduled.turn.failed"
      | "scheduled.turn.interrupted";
  }
>;

interface RunDeliveryState {
  readonly key: string;
  readonly automationId: string;
  readonly run: number;
  readonly pending: Set<string>;
  uncertain: boolean;
  terminal: ScheduledTerminalPayload | undefined;
  terminalEmitted: boolean;
  terminalLost: boolean;
}

interface ActiveRun {
  readonly automationId: string;
  readonly run: number;
  readonly inboxId: string;
  readonly textParts: Map<string, TextPart>;
  readonly endedTextParts: Set<string>;
  readonly toolNames: Map<string, string>;
  readonly openTools: Set<string>;
  readonly completedTools: Set<string>;
  readonly delivery: RunDeliveryState;
}

interface NativeEvent {
  readonly id?: unknown;
  readonly type: string;
  readonly data?: unknown;
  readonly created?: unknown;
}

/**
 * Observes native scheduled executions for the root session bound by Kandev.
 * Only an execution whose first delivered inbox item carries positive
 * automation attribution can emit an observation. Child sessions, existing
 * executions consuming a steered inbox item, and ordinary client runs never
 * open a scheduled turn.
 */
export class ScheduledTurnsBehavior implements Behavior {
  readonly id = SCHEDULED_TURNS_BEHAVIOR;
  readonly version = SCHEDULED_TURNS_VERSION;
  readonly stableEventIdentity = true;
  readonly eventTypes = NATIVE_EVENT_TYPES;

  private context: BehaviorContext | undefined;
  private binding: ScheduledTurnBinding | undefined;
  private readonly pendingInbox = new Map<string, PendingAutomation>();
  private readonly buffered: NativeEvent[] = [];
  private readonly heldAfterTerminal: NativeEvent[] = [];
  private readonly seenEventIds = new Set<string>();
  private readonly seenEventOrder: string[] = [];
  private readonly deliveryRuns = new Map<string, RunDeliveryState>();
  private guardedStart: PendingAutomation | undefined;
  constructor(private readonly paused?: (sessionId: string) => boolean) {}
  private awaitingExecution = false;
  private activeRun: ActiveRun | undefined;

  start(context: BehaviorContext): void {
    this.context = context;
  }

  configure(config: BehaviorConfig): void {
    let binding: ScheduledTurnBinding | undefined;
    try {
      binding = decodeScheduledBinding(config.data);
    } catch (error) {
      this.revoke();
      throw error;
    }
    if (binding && this.binding && sameBinding(binding, this.binding)) {
      return;
    }
    if (!binding && !this.binding) {
      return;
    }
    const replay = binding ? this.buffered.slice() : [];
    this.revoke();
    this.binding = binding;
    if (!binding) return;
    for (const recovered of binding.recoveredRuns ?? []) {
      this.emit({
        kind: "scheduled.turn.uncertain",
        automationId: recovered.automationId,
        run: recovered.run,
        reason: SCHEDULED_LOST_OWNERSHIP_REASON,
      });
    }
    for (const event of replay) {
      this.acceptNativeEvent(event);
    }
  }

  observationKey(
    payload: ObservationPayload,
    nativeSessionId: string,
    nativeGeneration: number,
  ): string {
    if (!isScheduledPayload(payload)) return "";
    const prefix = [
      SCHEDULED_TURNS_BEHAVIOR,
      String(SCHEDULED_TURNS_VERSION),
      nativeSessionId,
      payload.automationId,
      String(payload.run),
    ];
    switch (payload.kind) {
      case "scheduled.turn.started":
        return [...prefix, "turn", "started"].join(":");
      case "scheduled.turn.completed":
      case "scheduled.turn.failed":
      case "scheduled.turn.interrupted":
      case "scheduled.turn.uncertain":
        return [...prefix, "turn", payload.kind.slice("scheduled.turn.".length)].join(":");
      case "scheduled.text.delta":
        return [
          ...prefix,
          "text",
          payload.assistantMessageId,
          String(payload.ordinal),
          String(payload.offset),
        ].join(":");
      case "scheduled.tool.started":
        return [...prefix, "tool", payload.toolCallId, "started"].join(":");
      case "scheduled.tool.completed":
      case "scheduled.tool.failed":
        return [...prefix, "tool", payload.toolCallId, payload.status].join(":");
    }
  }

  handleEvent(event: {
    readonly type: string;
    readonly data?: unknown;
    readonly created?: unknown;
  }): void {
    const native = event as NativeEvent;
    if (!this.binding) {
      if (this.buffered.length >= MAX_SCHEDULED_BUFFER_EVENTS) {
        const dropped = this.buffered.shift();
        this.context?.log("scheduled_buffer_gap", { type: dropped?.type ?? "" });
      }
      this.buffered.push(native);
      return;
    }
    this.acceptNativeEvent(native);
  }

  private acceptNativeEvent(event: NativeEvent): void {
    if (this.hasDeferredTerminal()) {
      if (this.heldAfterTerminal.length >= MAX_SCHEDULED_BUFFER_EVENTS) {
        const dropped = this.heldAfterTerminal.shift();
        this.context?.log("scheduled_delivery_hold_gap", { type: dropped?.type ?? "" });
      }
      this.heldAfterTerminal.push(event);
      return;
    }
    this.handleNativeEvent(event);
  }

  private hasDeferredTerminal(): boolean {
    for (const delivery of this.deliveryRuns.values()) {
      if (delivery.terminal && !delivery.terminalEmitted) return true;
    }
    return false;
  }

  handleDeliveryGap(observation: Observation, reason: string): void {
    if (!this.binding || !isScheduledPayload(observation.payload)) return;
    const delivery = this.deliveryRunFor(observation.payload);
    if (!delivery) return;
    const observationKey = this.observationKey(
      observation.payload,
      observation.nativeSessionId,
      observation.nativeGeneration,
    );
    if (!observationKey || !delivery.pending.delete(observationKey)) return;
    if (isTerminalPayloadKind(observation.payload.kind)) {
      delivery.terminalLost = true;
      this.markUncertain(delivery, reason);
      this.dropSettledDelivery(delivery);
      return;
    }
    if (observation.payload.kind !== "scheduled.turn.uncertain") {
      this.markUncertain(delivery, reason);
    }
    this.dropSettledDelivery(delivery);
    this.emitDeferredTerminal(delivery);
  }

  handleDeliveryAccepted(observation: Observation): void {
    if (!this.binding || !isScheduledPayload(observation.payload)) return;
    const delivery = this.deliveryRunFor(observation.payload);
    if (!delivery) return;
    const observationKey = this.observationKey(
      observation.payload,
      observation.nativeSessionId,
      observation.nativeGeneration,
    );
    if (!observationKey || !delivery.pending.delete(observationKey)) return;
    if (isTerminalPayloadKind(observation.payload.kind)) {
      this.deliveryRuns.delete(delivery.key);
      return;
    }
    this.dropSettledDelivery(delivery);
    this.emitDeferredTerminal(delivery);
  }

  dispose(): void {
    this.revoke();
    this.binding = undefined;
    this.context = undefined;
  }

  private revoke(): void {
    this.binding = undefined;
    this.pendingInbox.clear();
    this.seenEventIds.clear();
    this.seenEventOrder.length = 0;
    this.deliveryRuns.clear();
    this.heldAfterTerminal.length = 0;
    this.awaitingExecution = false;
    this.activeRun = undefined;
    this.guardedStart = undefined;
    this.buffered.length = 0;
  }

  private handleNativeEvent(event: NativeEvent): void {
    const binding = this.binding;
    if (!binding) return;
    const data = asRecord(event.data);
    if (!data) return;
    const sessionId = stringValue(data.sessionID);
    if (!sessionId || sessionId !== binding.nativeSessionId) return;
    const eventId = stringValue(event.id);
    if (eventId) {
      if (this.seenEventIds.has(eventId)) return;
      this.rememberEventId(eventId);
    }
    // A paused inbox item may still create a native execution. Defer its
    // projection until the first output or terminal identifies the outcome.
    if (this.guardedStart && !event.type.startsWith("session.inbox.")) {
      const pending = this.guardedStart;
      this.guardedStart = undefined;
      if (
        event.type === "session.execution.failed" &&
        nativeErrorMessage(data.error) === "kandev-wakeup-paused"
      )
        return;
      this.startRun(pending);
    }
    switch (event.type) {
      case "session.inbox.enqueued":
        this.onInboxEnqueued(data);
        break;
      case "session.inbox.delivered":
        this.onInboxDelivered(data);
        break;
      case "session.inbox.cancelled":
        this.onInboxCancelled(data);
        break;
      case "session.execution.started":
        this.onExecutionStarted();
        break;
      case "session.execution.succeeded":
        this.settleActiveRun({ kind: "scheduled.turn.completed", stopReason: "end_turn" });
        break;
      case "session.execution.failed":
        this.settleActiveRun({
          kind: "scheduled.turn.failed",
          stopReason: "error",
          error: truncateUtf8(nativeErrorMessage(data.error), MAX_SCHEDULED_ERROR_BYTES),
        });
        break;
      case "session.execution.interrupted":
        this.settleActiveRun({
          kind: "scheduled.turn.interrupted",
          stopReason: "cancelled",
          reason: truncateUtf8(stringValue(data.reason) ?? "unknown", MAX_SCHEDULED_VALUE_BYTES),
        });
        break;
      case "session.text.started":
        this.onTextStarted(data);
        break;
      case "session.text.delta":
        this.onTextDelta(data);
        break;
      case "session.text.ended":
        this.onTextEnded(data);
        break;
      case "session.tool.input.started":
        this.onToolInputStarted(data);
        break;
      case "session.tool.called":
        this.onToolCalled(data);
        break;
      case "session.tool.success":
        this.onToolTerminal(data, "completed");
        break;
      case "session.tool.failed":
        this.onToolTerminal(data, "failed");
        break;
      default:
        break;
    }
  }

  private onInboxEnqueued(data: Record<string, unknown>): void {
    const inboxId = stringValue(data.inboxID);
    const item = asRecord(data.item);
    const payload = asRecord(item?.payload);
    const metadata = asRecord(payload?.metadata);
    const automation = asRecord(metadata?.automation);
    const automationId = stringValue(automation?.id);
    const run = positiveInteger(automation?.run);
    if (!inboxId || item?.type !== "user" || !automationId || run === undefined) return;
    this.pendingInbox.set(inboxId, { automationId, run, inboxId });
  }

  private onInboxDelivered(data: Record<string, unknown>): void {
    const inboxId = stringValue(data.inboxID);
    const pending = inboxId ? this.pendingInbox.get(inboxId) : undefined;
    if (inboxId) this.pendingInbox.delete(inboxId);
    const awaiting = this.awaitingExecution;
    this.awaitingExecution = false;
    if (!pending) return;
    if (!awaiting || this.activeRun) {
      this.context?.log("scheduled_inbox_consumed_by_existing_execution", {
        automationId: pending.automationId,
        run: pending.run,
      });
      return;
    }
    if (this.binding && this.paused?.(this.binding.nativeSessionId)) this.guardedStart = pending;
    else this.startRun(pending);
  }

  private onInboxCancelled(data: Record<string, unknown>): void {
    const inboxId = stringValue(data.inboxID);
    if (inboxId) this.pendingInbox.delete(inboxId);
  }

  private onExecutionStarted(): void {
    if (this.activeRun) {
      this.context?.log("scheduled_overlapping_execution");
      this.awaitingExecution = false;
      return;
    }
    this.awaitingExecution = true;
  }

  private startRun(pending: PendingAutomation): void {
    const delivery: RunDeliveryState = {
      key: `${pending.automationId}:${pending.run}`,
      automationId: pending.automationId,
      run: pending.run,
      pending: new Set(),
      uncertain: false,
      terminal: undefined,
      terminalEmitted: false,
      terminalLost: false,
    };
    this.deliveryRuns.set(delivery.key, delivery);
    this.activeRun = {
      automationId: pending.automationId,
      run: pending.run,
      inboxId: pending.inboxId,
      textParts: new Map(),
      endedTextParts: new Set(),
      toolNames: new Map(),
      openTools: new Set(),
      completedTools: new Set(),
      delivery,
    };
    this.emitRunObservation(delivery, {
      kind: "scheduled.turn.started",
      automationId: pending.automationId,
      run: pending.run,
      inboxId: pending.inboxId,
    });
  }

  private deliveryRunFor(payload: ScheduledTurnPayload): RunDeliveryState | undefined {
    return this.deliveryRuns.get(`${payload.automationId}:${payload.run}`);
  }

  private emitRunObservation(delivery: RunDeliveryState, payload: ScheduledTurnPayload): void {
    const binding = this.binding;
    if (!binding || !this.context) return;
    const key = this.observationKey(payload, binding.nativeSessionId, binding.nativeGeneration);
    if (!key) return;
    if (!isTerminalPayloadKind(payload.kind)) delivery.pending.add(key);
    this.context.emit(payload, binding.nativeSessionId, binding.nativeGeneration);
  }

  private markUncertain(delivery: RunDeliveryState, reason: string): void {
    if (delivery.uncertain || !this.binding || !this.context) return;
    delivery.uncertain = true;
    this.emitRunObservation(delivery, {
      kind: "scheduled.turn.uncertain",
      automationId: delivery.automationId,
      run: delivery.run,
      reason: truncateUtf8(reason, MAX_SCHEDULED_ERROR_BYTES),
    });
  }

  private dropSettledDelivery(delivery: RunDeliveryState): void {
    if (delivery.terminalLost && delivery.pending.size === 0) {
      this.deliveryRuns.delete(delivery.key);
    }
  }

  private emitDeferredTerminal(delivery: RunDeliveryState): void {
    const terminal = delivery.terminal;
    if (
      !terminal ||
      delivery.terminalEmitted ||
      delivery.pending.size > 0 ||
      !this.binding ||
      !this.context
    ) {
      return;
    }
    const key = this.observationKey(
      terminal,
      this.binding.nativeSessionId,
      this.binding.nativeGeneration,
    );
    if (key) delivery.pending.add(key);
    delivery.terminalEmitted = true;
    this.context.emit(terminal, this.binding.nativeSessionId, this.binding.nativeGeneration);
    this.releaseHeldEvents();
  }

  private releaseHeldEvents(): void {
    while (this.heldAfterTerminal.length > 0 && !this.hasDeferredTerminal()) {
      const event = this.heldAfterTerminal.shift();
      if (event) this.handleNativeEvent(event);
    }
  }

  private settleActiveRun(
    terminal:
      | {
          readonly kind: "scheduled.turn.completed";
          readonly stopReason: string;
        }
      | {
          readonly kind: "scheduled.turn.failed";
          readonly stopReason: string;
          readonly error: string;
        }
      | {
          readonly kind: "scheduled.turn.interrupted";
          readonly stopReason: string;
          readonly reason: string;
        },
  ): void {
    const run = this.activeRun;
    this.awaitingExecution = false;
    if (!run) return;
    this.activeRun = undefined;
    run.delivery.terminal = {
      kind: terminal.kind,
      automationId: run.automationId,
      run: run.run,
      stopReason: terminal.stopReason,
      ...(terminal.kind === "scheduled.turn.failed" ? { error: terminal.error } : {}),
      ...(terminal.kind === "scheduled.turn.interrupted" ? { reason: terminal.reason } : {}),
    };
    this.emitDeferredTerminal(run.delivery);
  }

  private onTextStarted(data: Record<string, unknown>): void {
    const run = this.activeRun;
    const messageId = stringValue(data.assistantMessageID);
    const ordinal = nonNegativeInteger(data.ordinal) ?? 0;
    if (!run || !messageId) return;
    const key = `${messageId}:${ordinal}`;
    if (run.endedTextParts.has(key)) return;
    if (!run.textParts.has(key)) run.textParts.set(key, { offset: 0, text: "" });
  }

  private onTextDelta(data: Record<string, unknown>): void {
    const run = this.activeRun;
    const messageId = stringValue(data.assistantMessageID);
    const ordinal = nonNegativeInteger(data.ordinal) ?? 0;
    const delta = stringValueAllowEmpty(data.delta);
    if (!run || !messageId || !delta) return;
    const key = `${messageId}:${ordinal}`;
    if (run.endedTextParts.has(key)) return;
    this.emitText(run, messageId, ordinal, key, delta);
  }

  private onTextEnded(data: Record<string, unknown>): void {
    const run = this.activeRun;
    const messageId = stringValue(data.assistantMessageID);
    const ordinal = nonNegativeInteger(data.ordinal) ?? 0;
    if (!run || !messageId) return;
    const key = `${messageId}:${ordinal}`;
    if (run.endedTextParts.has(key)) return;
    const full = stringValueAllowEmpty(data.text) ?? "";
    const part = run.textParts.get(key) ?? { offset: 0, text: "" };
    if (full !== "" && full !== part.text) {
      if (full.startsWith(part.text)) {
        const remainder = full.slice(part.text.length);
        if (remainder) this.emitText(run, messageId, ordinal, key, remainder);
      } else if (part.text === "") {
        this.emitText(run, messageId, ordinal, key, full);
      } else {
        this.context?.log("scheduled_text_reconciliation_mismatch", {
          automationId: run.automationId,
          run: run.run,
        });
        this.markUncertain(run.delivery, "scheduled text reconciliation mismatch");
      }
    }
    run.endedTextParts.add(key);
    run.textParts.delete(key);
  }

  private emitText(
    run: ActiveRun,
    assistantMessageId: string,
    ordinal: number,
    key: string,
    text: string,
  ): void {
    const part = run.textParts.get(key) ?? { offset: 0, text: "" };
    run.textParts.set(key, part);
    for (const chunk of splitUtf8Chunks(text, MAX_SCHEDULED_TEXT_CHUNK_BYTES)) {
      const payload: ScheduledTextDeltaPayload = {
        kind: "scheduled.text.delta",
        automationId: run.automationId,
        run: run.run,
        assistantMessageId,
        ordinal,
        offset: part.offset,
        delta: chunk,
      };
      this.emitRunObservation(run.delivery, payload);
      part.offset += Buffer.byteLength(chunk, "utf8");
      part.text += chunk;
    }
  }

  private onToolInputStarted(data: Record<string, unknown>): void {
    const run = this.activeRun;
    const id = stringValue(data.id);
    const name = stringValue(data.name);
    if (!run || !id || !name) return;
    run.toolNames.set(id, name);
  }

  private onToolCalled(data: Record<string, unknown>): void {
    const run = this.activeRun;
    const id = stringValue(data.id);
    if (!run || !id) return;
    if (run.openTools.has(id) || run.completedTools.has(id)) return;
    const name = run.toolNames.get(id) ?? "tool";
    const input = boundedToolInput(asRecord(data.input) ?? data.input);
    const title = toolTitle(name, input);
    const assistantMessageId = stringValue(data.assistantMessageID);
    run.openTools.add(id);
    const payload: ScheduledToolStartedPayload = {
      kind: "scheduled.tool.started",
      automationId: run.automationId,
      run: run.run,
      toolCallId: id,
      name,
      title,
      ...(input === undefined ? {} : { input }),
      ...(assistantMessageId ? { assistantMessageId } : {}),
    };
    this.emitRunObservation(run.delivery, payload);
  }

  private onToolTerminal(data: Record<string, unknown>, status: "completed" | "failed"): void {
    const run = this.activeRun;
    const id = stringValue(data.id);
    if (!run || !id) return;
    if (!run.openTools.has(id) || run.completedTools.has(id)) {
      this.context?.log("scheduled_tool_terminal_without_start", {
        automationId: run.automationId,
        run: run.run,
      });
      if (!run.completedTools.has(id)) {
        this.markUncertain(run.delivery, "scheduled tool terminal without start");
      }
      return;
    }
    run.openTools.delete(id);
    run.completedTools.add(id);
    const assistantMessageId = stringValue(data.assistantMessageID);
    let output: string | undefined;
    if (status === "completed") {
      output = truncateUtf8(extractToolOutput(data.content), MAX_SCHEDULED_TOOL_TEXT_BYTES);
    }
    const error =
      status === "failed"
        ? truncateUtf8(nativeErrorMessage(data.error), MAX_SCHEDULED_ERROR_BYTES)
        : undefined;
    const payload: ScheduledToolTerminalPayload = {
      kind: status === "completed" ? "scheduled.tool.completed" : "scheduled.tool.failed",
      automationId: run.automationId,
      run: run.run,
      toolCallId: id,
      status,
      ...(output ? { output } : {}),
      ...(error ? { error } : {}),
      ...(assistantMessageId ? { assistantMessageId } : {}),
    };
    this.emitRunObservation(run.delivery, payload);
  }

  private emit(payload: ScheduledTurnPayload): void {
    const binding = this.binding;
    if (!binding || !this.context) return;
    this.context.emit(payload, binding.nativeSessionId, binding.nativeGeneration);
  }

  private rememberEventId(eventId: string): void {
    this.seenEventIds.add(eventId);
    this.seenEventOrder.push(eventId);
    while (this.seenEventOrder.length > MAX_SCHEDULED_EVENT_IDS) {
      const oldest = this.seenEventOrder.shift();
      if (oldest) this.seenEventIds.delete(oldest);
    }
  }
}

function sameBinding(left: ScheduledTurnBinding, right: ScheduledTurnBinding): boolean {
  return (
    left.nativeSessionId === right.nativeSessionId &&
    left.nativeGeneration === right.nativeGeneration
  );
}

function isTerminalPayloadKind(kind: string): boolean {
  return (
    kind === "scheduled.turn.completed" ||
    kind === "scheduled.turn.failed" ||
    kind === "scheduled.turn.interrupted"
  );
}

function isScheduledPayload(value: ObservationPayload): value is ScheduledTurnPayload {
  if (typeof value !== "object" || value === null || Array.isArray(value)) return false;
  const record = value as Record<string, unknown>;
  if (typeof record.kind !== "string" || !record.kind.startsWith("scheduled.")) return false;
  if (typeof record.automationId !== "string" || typeof record.run !== "number") return false;
  return true;
}

function splitUtf8Chunks(text: string, maxBytes: number): string[] {
  if (Buffer.byteLength(text, "utf8") <= maxBytes) return [text];
  const chunks: string[] = [];
  let current = "";
  let currentBytes = 0;
  for (const character of text) {
    const bytes = Buffer.byteLength(character, "utf8");
    if (current && currentBytes + bytes > maxBytes) {
      chunks.push(current);
      current = "";
      currentBytes = 0;
    }
    current += character;
    currentBytes += bytes;
  }
  if (current) chunks.push(current);
  return chunks;
}

function truncateUtf8(text: string, maxBytes: number): string {
  if (Buffer.byteLength(text, "utf8") <= maxBytes) return text;
  let result = "";
  let bytes = 0;
  for (const character of text) {
    const length = Buffer.byteLength(character, "utf8");
    if (bytes + length > maxBytes - 3) break;
    result += character;
    bytes += length;
  }
  return `${result}...`;
}

function boundedToolInput(input: unknown): unknown {
  if (input === undefined) return undefined;
  let encoded: string;
  try {
    encoded = JSON.stringify(input) ?? "";
  } catch {
    return undefined;
  }
  if (Buffer.byteLength(encoded, "utf8") <= MAX_SCHEDULED_TOOL_INPUT_BYTES) {
    return input;
  }
  return truncateUtf8(encoded, MAX_SCHEDULED_TOOL_INPUT_BYTES);
}

function toolTitle(name: string, input: unknown): string {
  const record = asRecord(input);
  const description = stringValue(record?.description);
  if (description) return truncateText(description, 160);
  const command = stringValue(record?.command);
  if (command) return truncateText(command, 160);
  return truncateText(name, 160);
}

function truncateText(value: string, limit: number): string {
  return value.length <= limit ? value : `${value.slice(0, limit - 1)}…`;
}

function extractToolOutput(content: unknown): string {
  if (typeof content === "string") return content;
  if (!Array.isArray(content)) return "";
  const pieces: string[] = [];
  for (const item of content) {
    const record = asRecord(item);
    if (record?.type === "text") {
      const text = stringValueAllowEmpty(record.text);
      if (text) pieces.push(text);
    } else if (typeof item === "string") {
      pieces.push(item);
    }
  }
  return pieces.join("");
}

function nativeErrorMessage(value: unknown): string {
  const direct = stringValue(value);
  if (direct) return direct;
  const record = asRecord(value);
  return stringValue(record?.message) ?? "scheduled execution failed";
}

function asRecord(value: unknown): Record<string, unknown> | undefined {
  if (typeof value !== "object" || value === null || Array.isArray(value)) return undefined;
  return value as Record<string, unknown>;
}

function stringValue(value: unknown): string | undefined {
  return typeof value === "string" && value !== "" ? value : undefined;
}

function stringValueAllowEmpty(value: unknown): string | undefined {
  return typeof value === "string" ? value : undefined;
}

function nonNegativeInteger(value: unknown): number | undefined {
  return typeof value === "number" && Number.isSafeInteger(value) && value >= 0 ? value : undefined;
}

function positiveInteger(value: unknown): number | undefined {
  return typeof value === "number" && Number.isSafeInteger(value) && value > 0 ? value : undefined;
}
