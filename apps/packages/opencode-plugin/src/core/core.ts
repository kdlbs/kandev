import {
  SHELL_OUTCOMES_BEHAVIOR,
  RETRY_INITIAL_MS,
  RETRY_MAX_MS,
  type BehaviorConfig,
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
  readonly options: unknown;
  readonly event: {
    subscribe(options: {
      readonly types: string[];
      readonly signal: AbortSignal;
    }): AsyncIterable<OpenCodePluginEvent>;
  };
}

export type Cleanup = () => Promise<void>;

/**
 * Installs the private bridge, waits for a real native subscription barrier,
 * negotiates behavior versions, starts the supported behaviors, and activates
 * the host before applying revisioned behavior config. Failures before
 * activation leave the ordinary ACP conversation untouched.
 */
export async function startCore(
  context: OpenCodePluginContext,
  requestedBehaviors: readonly Behavior[],
): Promise<Cleanup> {
  const bootstrap = await readBootstrapFile(bootstrapOption(context.options));
  const hosted = new Set(bootstrap.behaviors.map((behavior) => behavior.id));
  const hostedBehaviors = requestedBehaviors.filter((behavior) => hosted.has(behavior.id));
  const controller = new AbortController();
  const client = new BridgeClient({
    endpoint: bootstrap.endpoint,
    credential: bootstrap.credential,
    leaseId: bootstrap.leaseId,
    artifactHash: bootstrap.artifactHash,
    runtimeVersion: context.app?.version ?? "unknown",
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
  let sequence = 0;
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
  let negotiated: Behavior[] = [];
  try {
    await subscription.started;
    const hello = await withSubscription(
      client.hello(
        behaviors.map((behavior) => ({
          id: behavior.id,
          version: behavior.version,
          ...(behavior.commandWait ? { commandWait: true } : {}),
        })),
        controller.signal,
      ),
      subscription.failed,
    );
    if (!hello.ready) {
      log("host_not_ready");
      throw new Error("host_not_ready");
    }
    negotiated = negotiate(behaviors, hello, log);
    for (const behavior of behaviors) {
      if (negotiated.includes(behavior)) continue;
      held.delete(behavior);
      behavior.dispose?.();
    }
    if (negotiated.length === 0) {
      log("no_negotiated_behaviors");
      throw new Error("no_negotiated_behaviors");
    }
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
    await withSubscription(client.activate(controller.signal), subscription.failed);
  } catch (error) {
    controller.abort();
    await subscription.finished.catch(() => undefined);
    for (const behavior of held) behavior.dispose?.();
    await outbox.close();
    throw error;
  }

  const configLoop = runConfigLoop(client, negotiated, controller.signal, log);

  return async () => {
    controller.abort();
    await Promise.allSettled([subscription.finished, configLoop]);
    for (const behavior of startedBehaviors) behavior.dispose?.();
    await outbox.close();
  };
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
  signal: AbortSignal,
  log: (event: string, fields?: Record<string, unknown>) => void,
): Promise<void> {
  let revision = 0;
  let attempt = 0;
  while (!signal.aborted) {
    try {
      const response = await client.config(revision, signal);
      applyConfig(response, behaviors, log);
      const unchanged = response.revision === revision;
      revision = response.revision;
      attempt = 0;
      if (unchanged) await sleep(250, signal);
    } catch {
      if (signal.aborted) return;
      attempt += 1;
      const delay = Math.min(RETRY_MAX_MS, RETRY_INITIAL_MS * 2 ** (attempt - 1));
      await sleep(delay + Math.floor(delay * 0.25 * Math.random()), signal);
    }
  }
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
