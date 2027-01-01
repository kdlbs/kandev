import { CardDataWriteConflict, type CardDataWriteResult } from "./chat-card-api";

export type SavedWrite = (
  key: string,
  value: unknown,
  options: { signal: AbortSignal; baseRevision: number; requestId: string },
) => Promise<CardDataWriteResult>;

export type SavedWriteOptions = {
  revision?: number;
  update?: (previous: unknown) => unknown;
  scope?: { selection: number; changed: number; digest: string };
};

export type SavedWriteFlushOptions = { interrupt?: boolean };
export type SavedWriteQueue = ((
  key: string,
  value: unknown,
  options?: SavedWriteOptions,
) => Promise<CardDataWriteResult>) & {
  isIdle: (key?: string) => boolean;
  flush: (key?: string, options?: SavedWriteFlushOptions) => Promise<void>;
};

type SavedOperation = {
  apply: (previous: unknown) => unknown;
  replayable: boolean;
  replaces: boolean;
};
type Waiter = { resolve: (result: CardDataWriteResult) => void; reject: (error: unknown) => void };
type PendingWrite = {
  value: unknown;
  operations: SavedOperation[];
  waiters: Waiter[];
  timer: ReturnType<typeof setTimeout> | null;
  baseRevision: number;
  requestId: string;
};
type InFlightWrite = {
  batch: PendingWrite;
  promise: Promise<CardDataWriteResult>;
  controller: AbortController;
};
type KeyQueue = {
  pending?: PendingWrite;
  inFlight?: InFlightWrite;
  revision?: number;
  /** Another writer's change is saved that the card may not show yet. */
  diverged?: boolean;
};
type SendAttempt = {
  key: string;
  queue: KeyQueue;
  batch: PendingWrite;
  signal: AbortSignal;
  attempts: number;
  uncertainRetries: number;
};

const SAVE_DELAY_MS = 150;
const MAX_CONFLICT_ATTEMPTS = 3;
const MAX_UNCERTAIN_RETRIES = 2;
let requestSequence = 0;

function nextRequestId() {
  if (typeof crypto !== "undefined" && typeof crypto.randomUUID === "function") {
    return crypto.randomUUID();
  }
  requestSequence += 1;
  return `saved-${Date.now()}-${requestSequence}`;
}

function abortError(): DOMException {
  return new DOMException("Saved card write was interrupted", "AbortError");
}

function withAbort<T>(promise: Promise<T>, signal: AbortSignal): Promise<T> {
  if (signal.aborted) return Promise.reject(abortError());
  return new Promise<T>((resolve, reject) => {
    const onAbort = () => {
      signal.removeEventListener("abort", onAbort);
      reject(abortError());
    };
    signal.addEventListener("abort", onAbort, { once: true });
    promise.then(
      (value) => {
        signal.removeEventListener("abort", onAbort);
        resolve(value);
      },
      (error: unknown) => {
        signal.removeEventListener("abort", onAbort);
        reject(error);
      },
    );
  });
}

/** Coalesces writes per key and replays functional updates after a CAS conflict. */
export function createSavedWriteQueue(write: SavedWrite, delayMs = SAVE_DELAY_MS): SavedWriteQueue {
  return new SavedWriteCoordinator(write, delayMs).save;
}

class SavedWriteCoordinator {
  private readonly queues = new Map<string, KeyQueue>();
  readonly save: SavedWriteQueue;

  constructor(
    private readonly write: SavedWrite,
    private readonly delayMs: number,
  ) {
    const save = ((key: string, value: unknown, options?: SavedWriteOptions) =>
      this.enqueue(key, value, options)) as SavedWriteQueue;
    save.isIdle = (key) => this.isIdle(key);
    save.flush = (key, options) => this.flush(key, options);
    this.save = save;
  }

  private queueKey(key: string): KeyQueue {
    let queue = this.queues.get(key);
    if (!queue) {
      queue = {};
      this.queues.set(key, queue);
    }
    return queue;
  }

  private applyOperations(value: unknown, operations: SavedOperation[]) {
    return operations.reduce((current, operation) => operation.apply(current), value);
  }

  private rejectBatch(batch: PendingWrite, error: unknown) {
    batch.waiters.forEach((waiter) => waiter.reject(error));
    batch.waiters = [];
  }

  private async send(attempt: SendAttempt): Promise<CardDataWriteResult> {
    const { key, queue, batch, signal } = attempt;
    try {
      const result = await withAbort(
        this.write(key, batch.value, {
          signal,
          baseRevision: queue.revision ?? batch.baseRevision,
          requestId: batch.requestId,
        }),
        signal,
      );
      queue.revision = result.revision;
      this.rebasePending(attempt, result);
      batch.waiters.forEach((waiter) => waiter.resolve(result));
      batch.waiters = [];
      return result;
    } catch (error) {
      if (signal.aborted) {
        this.rejectBatch(batch, error);
        throw error;
      }
      if (error instanceof CardDataWriteConflict) {
        return this.retryConflict(attempt, error);
      }
      if (attempt.uncertainRetries < MAX_UNCERTAIN_RETRIES) {
        return this.send({ ...attempt, uncertainRetries: attempt.uncertainRetries + 1 });
      }
      this.rejectBatch(batch, error);
      throw error;
    }
  }

  /** Edits queued while a write was replayed do not know the other writer's change yet. */
  private rebasePending({ queue, batch, attempts }: SendAttempt, result: CardDataWriteResult) {
    const pending = queue.pending;
    const sameValue = JSON.stringify(result.value ?? null) === JSON.stringify(batch.value ?? null);
    if (attempts > 1 || !sameValue) queue.diverged = true;
    if (!pending || !queue.diverged) return;
    try {
      if (pending.operations.some((operation) => !operation.replayable)) {
        throw new CardDataWriteConflict(result.value, result.revision);
      }
      pending.value = this.applyOperations(result.value, pending.operations);
    } catch (error) {
      if (pending.timer !== null) clearTimeout(pending.timer);
      queue.pending = undefined;
      this.rejectBatch(pending, error);
    }
  }

  private retryConflict(
    attempt: SendAttempt,
    conflict: CardDataWriteConflict,
  ): Promise<CardDataWriteResult> {
    const { queue, batch, attempts } = attempt;
    if (!conflict.canReplay) {
      const pending = queue.pending;
      if (pending?.timer !== null && pending?.timer !== undefined) clearTimeout(pending.timer);
      if (pending) {
        batch.waiters.push(...pending.waiters);
        queue.pending = undefined;
      }
      this.rejectBatch(batch, conflict);
      return Promise.reject(conflict);
    }
    const pending = queue.pending;
    if (pending?.timer !== null && pending?.timer !== undefined) clearTimeout(pending.timer);
    if (pending) {
      batch.operations.push(...pending.operations);
      batch.waiters.push(...pending.waiters);
      batch.value = pending.value;
      queue.pending = undefined;
    }
    if (attempts >= MAX_CONFLICT_ATTEMPTS) {
      this.rejectBatch(batch, conflict);
      return Promise.reject(conflict);
    }
    if (batch.operations.some((operation) => !operation.replayable)) {
      this.rejectBatch(batch, conflict);
      return Promise.reject(conflict);
    }
    try {
      batch.value = this.applyOperations(conflict.currentValue, batch.operations);
    } catch (error) {
      this.rejectBatch(batch, error);
      return Promise.reject(error);
    }
    queue.revision = conflict.revision;
    return this.send({ ...attempt, attempts: attempts + 1 });
  }

  private dispatch(key: string, interrupt = false): Promise<CardDataWriteResult | undefined> {
    const queue = this.queues.get(key);
    if (!queue) return Promise.resolve(undefined);
    const previous = queue.inFlight;
    if (previous) {
      if (interrupt && queue.pending?.operations[0]?.replaces) {
        previous.controller.abort();
        queue.inFlight = undefined;
        return this.dispatch(key);
      }
      if (!queue.pending) return previous.promise;
      if (queue.pending.timer !== null) clearTimeout(queue.pending.timer);
      queue.pending.timer = null;
      return previous.promise
        .catch(() => undefined)
        .then(() => {
          if (queue.inFlight === previous) queue.inFlight = undefined;
          return queue.pending ? this.dispatch(key) : undefined;
        });
    }
    if (!queue.pending) return Promise.resolve(undefined);
    const batch = this.takePendingBatch(queue);
    if (!batch) return Promise.resolve(undefined);

    const controller = new AbortController();
    const request = this.send({
      key,
      queue,
      batch,
      signal: controller.signal,
      attempts: 1,
      uncertainRetries: 0,
    });
    const inFlight: InFlightWrite = { batch, promise: request, controller };
    queue.inFlight = inFlight;
    void request.finally(() => this.finishDispatch(key, queue, inFlight)).catch(() => undefined);
    return request;
  }

  private takePendingBatch(queue: KeyQueue) {
    const batch = queue.pending;
    if (batch?.timer !== null && batch?.timer !== undefined) clearTimeout(batch.timer);
    queue.pending = undefined;
    return batch;
  }

  private finishDispatch(key: string, queue: KeyQueue, inFlight: InFlightWrite) {
    if (queue.inFlight === inFlight) queue.inFlight = undefined;
    if (!queue.pending && !queue.inFlight) this.queues.delete(key);
  }

  private enqueue(
    key: string,
    value: unknown,
    options?: SavedWriteOptions,
  ): Promise<CardDataWriteResult> {
    const queue = this.queueKey(key);
    const update = options?.update;
    const operation: SavedOperation = update
      ? { apply: update, replayable: true, replaces: false }
      : { apply: () => value, replayable: typeof value === "string", replaces: true };
    let pending = queue.pending;
    let nextValue = value;
    if (pending && queue.diverged) {
      if (!operation.replayable) {
        return Promise.reject(new CardDataWriteConflict(pending.value, queue.revision ?? 0));
      }
      try {
        nextValue = operation.apply(pending.value);
      } catch (error) {
        return Promise.reject(error);
      }
    }
    if (!pending) {
      pending = {
        value,
        operations: [operation],
        waiters: [],
        timer: null,
        baseRevision: options?.revision ?? queue.revision ?? 0,
        requestId: nextRequestId(),
      };
      queue.pending = pending;
    } else {
      if (update) pending.operations.push(operation);
      else pending.operations = [operation];
      pending.value = nextValue;
    }
    const saved = new Promise<CardDataWriteResult>((resolve, reject) =>
      pending!.waiters.push({ resolve, reject }),
    );
    if (pending.timer !== null) clearTimeout(pending.timer);
    pending.timer = setTimeout(() => {
      void this.dispatch(key).catch(() => undefined);
    }, this.delayMs);
    return saved;
  }

  private isIdle(key?: string) {
    return key === undefined ? this.queues.size === 0 : !this.queues.has(key);
  }

  private async flush(key?: string, options?: SavedWriteFlushOptions) {
    const keys = key === undefined ? [...this.queues.keys()] : [key];
    await Promise.all(
      keys.map(async (queuedKey) => {
        while (this.queues.has(queuedKey)) {
          await this.dispatch(queuedKey, options?.interrupt);
          const queue = this.queues.get(queuedKey);
          if (!queue || (!queue.pending && !queue.inFlight)) return;
        }
      }),
    );
  }
}
