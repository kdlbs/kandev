import { randomUUID } from "node:crypto";

import {
  SHELL_OUTCOMES_BEHAVIOR,
  RETRY_BUDGET_MS,
  RETRY_INITIAL_MS,
  RETRY_MAX_MS,
  ProtocolError,
  type BehaviorConfig,
  type BehaviorRef,
  type ConfigResponse,
  type HelloResponse,
  type Observation,
  type ObservationPayload,
} from "../protocol.js";
import { bootstrapOption, readBootstrapFile } from "./bootstrap.js";
import { BridgeClient } from "./client.js";
import { Outbox } from "./outbox.js";
import type { Behavior } from "../behaviors/types.js";

export interface OpenCodePluginEvent {
  readonly type: string;
  readonly data?: unknown;
}

export interface OpenCodePluginContext {
  readonly app: { readonly version: string };
  readonly location?: { readonly directory: string };
  readonly options: unknown;
  readonly event: {
    subscribe(options: {
      readonly types: string[];
      readonly signal: AbortSignal;
    }): AsyncIterable<OpenCodePluginEvent>;
  };
}

export type Cleanup = () => Promise<void>;

export interface CoreTiming {
  readonly now?: () => number;
  readonly sleep?: (ms: number, signal: AbortSignal) => Promise<void>;
  readonly random?: () => number;
}

/**
 * Installs the private bridge, waits for a real native subscription barrier,
 * negotiates behavior versions, starts the supported behaviors, and activates
 * the host before applying revisioned behavior config. An already-active host
 * leaves setup returning immediately while the subscription stays open for a
 * bounded background retry. Failures before activation leave the ordinary ACP
 * conversation untouched.
 */
export async function startCore(
  context: OpenCodePluginContext,
  requestedBehaviors: readonly Behavior[],
  timing: CoreTiming = {},
): Promise<Cleanup> {
  const bootstrap = await readBootstrapFile(bootstrapOption(context.options));
  const hosted = new Set(bootstrap.behaviors.map((behavior) => behavior.id));
  const hostedBehaviors = requestedBehaviors.filter((behavior) => hosted.has(behavior.id));
  const controller = new AbortController();
  const instanceId = randomUUID();
  const client = new BridgeClient({
    endpoint: bootstrap.endpoint,
    credential: bootstrap.credential,
    leaseId: bootstrap.leaseId,
    artifactHash: bootstrap.artifactHash,
    runtimeVersion: context.app?.version ?? "unknown",
    instanceId,
    processId: process.pid,
    directory: context.location?.directory ?? "",
  });
  const log = (event: string, fields?: Record<string, unknown>) => {
    const details = fields ? ` ${JSON.stringify(fields)}` : "";
    console.warn(`[kandev-opencode-plugin] ${event}${details}`);
  };
  const behaviors = await prepareBehaviors(hostedBehaviors, log);
  // Behaviors that may hold registrations and have not been disposed.
  const held = new Set(behaviors);
  if (behaviors.length === 0) {
    log("no_negotiated_behaviors");
    throw new Error("no_negotiated_behaviors");
  }
  const behaviorRefsFor = (items: readonly Behavior[]): readonly BehaviorRef[] =>
    items.map((behavior) => ({
      id: behavior.id,
      version: behavior.version,
      ...(behavior.commandWait ? { commandWait: true } : {}),
    }));
  const requestBehaviors = () => behaviorRefsFor(behaviors);
  const now = timing.now ?? Date.now;
  const retrySleep = timing.sleep ?? sleep;
  let negotiatedBehaviors: readonly Behavior[] = [];
  let sequence = 0;
  const updateSequence = (lastSequence: number) => {
    if (lastSequence > sequence) sequence = lastSequence;
  };
  const startedBehaviors: Behavior[] = [];
  const reportDeliveryGap = (observation: Observation, reason: string) => {
    if (
      observation.behaviorId === SHELL_OUTCOMES_BEHAVIOR &&
      isShellCoverageGap(observation.payload)
    ) {
      // Configuration polls renew the host lease. Stop them once the
      // native lifecycle is no longer represented faithfully at the host.
      controller.abort();
    }
    const behavior = startedBehaviors.find(
      (candidate) =>
        candidate.id === observation.behaviorId &&
        candidate.version === observation.behaviorVersion,
    );
    if (!behavior?.handleDeliveryGap) return;
    try {
      behavior.handleDeliveryGap(observation, reason);
    } catch {
      log("behavior_gap_handler_failed", { behavior: observation.behaviorId });
    }
  };
  const reportDeliveryAccepted = (observation: Observation) => {
    const behavior = startedBehaviors.find(
      (candidate) =>
        candidate.id === observation.behaviorId &&
        candidate.version === observation.behaviorVersion,
    );
    if (!behavior?.handleDeliveryAccepted) return;
    try {
      behavior.handleDeliveryAccepted(observation);
    } catch {
      log("behavior_accept_handler_failed", { behaviorId: observation.behaviorId });
    }
  };
  const outbox = new Outbox({
    signal: controller.signal,
    log,
    onGap: reportDeliveryGap,
    onAccepted: reportDeliveryAccepted,
    send: (events) => client.events(events, controller.signal),
    now,
    sleep: retrySleep,
    random: timing.random ?? Math.random,
  });

  const emit = (
    behavior: Behavior,
    payload: ObservationPayload,
    nativeSessionId: string,
    nativeGeneration: number,
  ) => {
    if (!nativeSessionId || nativeGeneration <= 0) {
      log("observation_unattributed", { behavior: behavior.id });
      return;
    }
    sequence += 1;
    const key = behavior.observationKey(payload, nativeSessionId, nativeGeneration);
    if (!key) {
      log("observation_unkeyed", { behavior: behavior.id });
      return;
    }
    const observation: Observation = {
      eventId: eventID(bootstrap.leaseId, behavior, key),
      behaviorId: behavior.id,
      behaviorVersion: behavior.version,
      sequence,
      nativeSessionId,
      nativeGeneration,
      payload,
    };
    outbox.enqueue(observation);
  };

  const subscription = runSubscription(context, behaviors, controller.signal, log);
  subscription.finished.catch(() => undefined);
  subscription.failed.catch(() => {
    if (!controller.signal.aborted) controller.abort();
  });
  let configLoop: Promise<void> | undefined;
  let retryTask: Promise<void> | undefined;
  let activated = false;
  let disposed = false;
  let teardownPromise: Promise<void> | undefined;
  const disposeHeld = () => {
    if (disposed) return;
    disposed = true;
    for (const behavior of held) behavior.dispose?.();
    held.clear();
  };
  const teardown = (): Promise<void> => {
    if (!teardownPromise) {
      teardownPromise = (async () => {
        controller.abort();
        const pending: Promise<unknown>[] = [subscription.finished];
        if (configLoop) pending.push(configLoop);
        await Promise.allSettled(pending);
        disposeHeld();
        await outbox.close();
      })();
    }
    return teardownPromise;
  };
  const negotiateAndStart = async (hello: HelloResponse): Promise<void> => {
    if (!hello.ready) {
      log("host_not_ready");
      throw new Error("host_not_ready");
    }
    updateSequence(hello.lastSequence);
    const negotiated = negotiate(behaviors, hello, log);
    for (const behavior of behaviors) {
      if (negotiated.includes(behavior)) continue;
      held.delete(behavior);
      behavior.dispose?.();
    }
    if (negotiated.length === 0) {
      log("no_negotiated_behaviors");
      throw new Error("no_negotiated_behaviors");
    }
    negotiatedBehaviors = negotiated;
    for (const behavior of negotiated) {
      startedBehaviors.push(behavior);
      await withSubscription(
        Promise.resolve(
          behavior.start({
            signal: controller.signal,
            emit: (payload, sessionID, generation) =>
              emit(behavior, payload, sessionID, generation),
            log,
          }),
        ),
        subscription.failed,
      );
    }
    if (subscription.isTerminated()) {
      throw new Error("native subscription closed during startup");
    }
  };
  const sendActivate = async (): Promise<void> => {
    const response = await withSubscription(
      client.activate(controller.signal),
      subscription.failed,
    );
    updateSequence(response.lastSequence);
  };
  const activate = async (): Promise<void> => {
    try {
      await sendActivate();
    } catch (error) {
      if (controller.signal.aborted || !retryableReconnectError(error)) throw error;
      // The host may have committed an activation whose reply was lost. It then
      // rejects another hello, and the config loop verifies this instance.
      try {
        const hello = await withSubscription(
          client.hello(requestBehaviors(), controller.signal),
          subscription.failed,
        );
        updateSequence(hello.lastSequence);
      } catch (helloError) {
        if (helloError instanceof ProtocolError && helloError.code === "already_active") return;
        throw helloError;
      }
      await sendActivate();
    }
  };
  const startConfigLoop = () => {
    const loop = runConfigLoop(
      client,
      negotiatedBehaviors,
      () => behaviorRefsFor(negotiatedBehaviors),
      controller.signal,
      log,
      retrySleep,
      (hello) => updateSequence(hello.lastSequence),
    );
    configLoop = loop
      .then((fatal) => {
        if (!fatal) return;
        activated = false;
        controller.abort();
        void teardown();
      })
      .catch(() => {
        activated = false;
        controller.abort();
        void teardown();
      });
  };
  const runAlreadyActiveRetry = async (): Promise<void> => {
    const startedAt = now();
    let delay = RETRY_INITIAL_MS;
    while (!controller.signal.aborted) {
      const remaining = RETRY_BUDGET_MS - (now() - startedAt);
      if (remaining <= 0) break;
      await retrySleep(Math.min(delay, remaining), controller.signal);
      if (controller.signal.aborted) break;
      if (now() - startedAt >= RETRY_BUDGET_MS) break;
      let hello: HelloResponse;
      try {
        hello = await withSubscription(
          client.hello(requestBehaviors(), controller.signal),
          subscription.failed,
        );
      } catch (error) {
        if (controller.signal.aborted) break;
        if (error instanceof ProtocolError && error.code === "already_active") {
          delay = Math.min(RETRY_MAX_MS, delay * 2);
          continue;
        }
        log("retry_stopped", {
          code: error instanceof ProtocolError ? error.code : "request_failed",
        });
        break;
      }
      try {
        await negotiateAndStart(hello);
        await activate();
      } catch (error) {
        if (!controller.signal.aborted) {
          log("retry_stopped", {
            code: error instanceof ProtocolError ? error.code : "host_not_ready",
          });
        }
        break;
      }
      activated = true;
      startConfigLoop();
      return;
    }
    await teardown();
  };
  let cleanupPromise: Promise<void> | undefined;
  const cleanup = (): Promise<void> => {
    if (!cleanupPromise) {
      cleanupPromise = (async () => {
        controller.abort();
        if (retryTask) await retryTask.catch(() => undefined);
        await teardown();
        if (activated) {
          activated = false;
          try {
            await client.release();
          } catch {
            // Release is best effort, bounded by its own request timeout.
          }
        }
      })();
    }
    return cleanupPromise;
  };

  let initialHello: HelloResponse;
  try {
    await subscription.started;
    initialHello = await withSubscription(
      client.hello(requestBehaviors(), controller.signal),
      subscription.failed,
    );
  } catch (error) {
    if (
      error instanceof ProtocolError &&
      error.code === "already_active" &&
      !controller.signal.aborted
    ) {
      retryTask = runAlreadyActiveRetry().catch(() => teardown());
      return cleanup;
    }
    await teardown();
    throw error;
  }
  try {
    await negotiateAndStart(initialHello);
    await activate();
    activated = true;
    startConfigLoop();
  } catch (error) {
    await teardown();
    throw error;
  }
  return cleanup;
}

async function prepareBehaviors(
  behaviors: readonly Behavior[],
  log: (event: string, fields?: Record<string, unknown>) => void,
): Promise<Behavior[]> {
  const result: Behavior[] = [];
  for (const behavior of behaviors) {
    if (!behavior.prepare || (await behavior.prepare(log))) result.push(behavior);
  }
  return result;
}

function negotiate(
  behaviors: readonly Behavior[],
  hello: HelloResponse,
  log: (event: string, fields?: Record<string, unknown>) => void,
): Behavior[] {
  const enabled = new Map(hello.behaviors.map((behavior) => [behavior.id, behavior.version]));
  const result: Behavior[] = [];
  for (const behavior of behaviors) {
    if (enabled.get(behavior.id) === behavior.version) {
      result.push(behavior);
    } else if (enabled.has(behavior.id)) {
      log("behavior_version_mismatch", { behavior: behavior.id });
    }
  }
  return result;
}

async function withSubscription<T>(work: Promise<T>, failed: Promise<never>): Promise<T> {
  return Promise.race([work, failed]);
}

interface SubscriptionRun {
  readonly started: Promise<void>;
  readonly finished: Promise<void>;
  readonly failed: Promise<never>;
  isTerminated(): boolean;
}

type SubscriptionStart =
  | { readonly kind: "pending" }
  | { readonly kind: "event"; readonly result: IteratorResult<OpenCodePluginEvent> }
  | { readonly kind: "closed" }
  | { readonly kind: "failed"; readonly error: unknown };

function runSubscription(
  context: OpenCodePluginContext,
  behaviors: readonly Behavior[],
  signal: AbortSignal,
  log: (event: string, fields?: Record<string, unknown>) => void,
): SubscriptionRun {
  const types = [...new Set(behaviors.flatMap((behavior) => [...behavior.eventTypes]))];
  const handlers = new Map<string, Behavior[]>();
  for (const behavior of behaviors) {
    for (const type of behavior.eventTypes) {
      const list = handlers.get(type) ?? [];
      list.push(behavior);
      handlers.set(type, list);
    }
  }
  const started = deferred<void>();
  const failed = deferred<never>();
  let terminated = false;
  const finished = (async () => {
    try {
      const stream = context.event.subscribe({ types, signal });
      const iterator = stream[Symbol.asyncIterator]();
      // Calling next() installs the native subscription. Readiness waits for
      // the first read to stay pending, deliver an event, or fail closed.
      const firstRead = Promise.resolve(iterator.next());
      const start = await awaitSubscriptionStart(firstRead);
      if (start.kind === "failed") throw start.error;
      if (start.kind === "closed") throw new Error("native subscription closed during startup");
      started.resolve();
      let next = start.kind === "event" ? Promise.resolve(start.result) : firstRead;
      for (;;) {
        const result = await next;
        if (result.done) {
          if (signal.aborted) return;
          throw new Error("native subscription closed");
        }
        const event = result.value;
        for (const behavior of handlers.get(event.type) ?? []) {
          try {
            behavior.handleEvent?.(event);
          } catch {
            log("behavior_event_failed", { behavior: behavior.id, type: event.type });
          }
        }
        next = iterator.next();
      }
    } catch (error) {
      terminated = true;
      started.reject(error);
      if (!signal.aborted) {
        log("subscription_failed");
        failed.reject(error);
      }
    }
  })();
  return {
    started: started.promise,
    finished,
    failed: failed.promise,
    isTerminated: () => terminated,
  };
}

async function awaitSubscriptionStart(
  firstRead: Promise<IteratorResult<OpenCodePluginEvent>>,
): Promise<SubscriptionStart> {
  const first = firstRead.then(
    (result): SubscriptionStart => (result.done ? { kind: "closed" } : { kind: "event", result }),
    (error): SubscriptionStart => ({ kind: "failed", error }),
  );
  // OpenCode's in-process subscription has no connection event. Calling next()
  // attaches the native listener synchronously; a read still pending after one
  // event-loop turn is the available installation signal. The turn exists only
  // to let an immediate rejection or closure settle before readiness.
  return new Promise((resolve) => {
    const timer = setTimeout(() => resolve({ kind: "pending" }), 0);
    first.then((start) => {
      clearTimeout(timer);
      resolve(start);
    });
  });
}

async function runConfigLoop(
  client: BridgeClient,
  behaviors: readonly Behavior[],
  requestBehaviors: () => readonly BehaviorRef[],
  signal: AbortSignal,
  log: (event: string, fields?: Record<string, unknown>) => void,
  retrySleep: (ms: number, signal: AbortSignal) => Promise<void>,
  onHello: (hello: HelloResponse) => void,
): Promise<boolean> {
  let revision = 0;
  let attempt = 0;
  while (!signal.aborted) {
    try {
      const response = await client.config(revision, signal);
      applyConfig(response, behaviors, log);
      const unchanged = response.revision === revision;
      revision = response.revision;
      attempt = 0;
      if (unchanged) await retrySleep(250, signal);
    } catch (error) {
      if (signal.aborted) return false;
      if (error instanceof ProtocolError && error.code === "instance_superseded") {
        const reconnected = await reconnectAfterSuperseded(
          client,
          requestBehaviors,
          signal,
          log,
          retrySleep,
          onHello,
        );
        if (reconnected === "aborted") return false;
        if (reconnected === "rejected") return true;
        revision = 0;
        attempt = 0;
        continue;
      }
      attempt += 1;
      const delay = Math.min(RETRY_MAX_MS, RETRY_INITIAL_MS * 2 ** (attempt - 1));
      await retrySleep(delay + Math.floor(delay * 0.25 * Math.random()), signal);
    }
  }
  return false;
}

function retryableReconnectError(error: unknown): boolean {
  return (
    error instanceof ProtocolError &&
    (error.code === "request_failed" || error.code === "request_aborted")
  );
}

async function reconnectAfterSuperseded(
  client: BridgeClient,
  requestBehaviors: () => readonly BehaviorRef[],
  signal: AbortSignal,
  log: (event: string, fields?: Record<string, unknown>) => void,
  retrySleep: (ms: number, signal: AbortSignal) => Promise<void>,
  onHello: (hello: HelloResponse) => void,
): Promise<"accepted" | "rejected" | "aborted"> {
  let delay = RETRY_INITIAL_MS;
  let activationSent = false;
  while (!signal.aborted) {
    try {
      const hello = await client.hello(requestBehaviors(), signal);
      if (!hello.ready) {
        log("host_not_ready");
        return "rejected";
      }
      onHello(hello);
      activationSent = true;
      await client.activate(signal);
      return "accepted";
    } catch (error) {
      if (signal.aborted) return "aborted";
      // The host may have committed an activation whose reply was lost. The next
      // config poll confirms it, or reports this instance as superseded.
      if (activationSent && error instanceof ProtocolError && error.code === "already_active") {
        return "accepted";
      }
      if (retryableReconnectError(error)) {
        await retrySleep(delay, signal);
        delay = Math.min(RETRY_MAX_MS, delay * 2);
        continue;
      }
      log("reconnect_failed", {
        code: error instanceof ProtocolError ? error.code : "request_failed",
      });
      return "rejected";
    }
  }
  return "aborted";
}

function applyConfig(
  response: ConfigResponse,
  behaviors: readonly Behavior[],
  log: (event: string, fields?: Record<string, unknown>) => void,
): void {
  for (const behavior of behaviors) {
    const config = response.behaviors[behavior.id];
    if (config && config.version !== behavior.version) {
      log("config_version_mismatch", { behavior: behavior.id });
      continue;
    }
    const applied: BehaviorConfig = config ?? { version: behavior.version };
    try {
      behavior.configure(applied);
    } catch {
      log("behavior_config_failed", { behavior: behavior.id });
    }
  }
}

function eventID(leaseId: string, behavior: Behavior, key: string): string {
  if (behavior.stableEventIdentity) {
    return `${behavior.id}:${behavior.version}:${key}`;
  }
  return `${leaseId}:${behavior.id}:${behavior.version}:${key}`;
}

function deferred<T>(): {
  promise: Promise<T>;
  resolve: (value: T) => void;
  reject: (error: unknown) => void;
} {
  let resolve!: (value: T) => void;
  let reject!: (error: unknown) => void;
  const promise = new Promise<T>((res, rej) => {
    resolve = res;
    reject = rej;
  });
  return { promise, resolve, reject };
}

function sleep(ms: number, signal: AbortSignal): Promise<void> {
  return new Promise((resolve) => {
    const timer = setTimeout(finish, ms);
    const onAbort = () => finish();
    function finish() {
      clearTimeout(timer);
      signal.removeEventListener("abort", onAbort);
      resolve();
    }
    signal.addEventListener("abort", onAbort, { once: true });
  });
}

function isShellCoverageGap(payload: unknown): boolean {
  if (typeof payload !== "object" || payload === null || !("wait" in payload)) return false;
  return (
    payload.wait === "exited" ||
    payload.wait === "consumed" ||
    payload.wait === "cancelled" ||
    payload.wait === "lost"
  );
}
