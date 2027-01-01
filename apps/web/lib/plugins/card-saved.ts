import { CardDataWriteConflict, type CardDataWriteResult } from "./chat-card-api";

export type SavedWrite = (
  key: string,
  value: unknown,
  options: { signal: AbortSignal; baseRevision: number },
) => Promise<CardDataWriteResult>;

export type SavedWriteOptions = {
  revision?: number;
  update?: (previous: unknown) => unknown;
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

type SavedOperation = { apply: (previous: unknown) => unknown };
type Waiter = { resolve: (result: CardDataWriteResult) => void; reject: (error: unknown) => void };
type PendingWrite = {
  value: unknown;
  operations: SavedOperation[];
  waiters: Waiter[];
  timer: ReturnType<typeof setTimeout> | null;
  baseRevision: number;
};
type InFlightWrite = {
  batch: PendingWrite;
  promise: Promise<CardDataWriteResult>;
  controller: AbortController;
};
type KeyQueue = { pending?: PendingWrite; inFlight?: InFlightWrite; revision?: number };
type SendAttempt = {
  key: string;
  queue: KeyQueue;
  batch: PendingWrite;
  signal: AbortSignal;
  attempts: number;
};

const SAVE_DELAY_MS = 150;
const MAX_CONFLICT_ATTEMPTS = 3;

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
      const result = await this.write(key, batch.value, {
        signal,
        baseRevision: queue.revision ?? batch.baseRevision,
      });
      queue.revision = result.revision;
      batch.waiters.forEach((waiter) => waiter.resolve(result));
      batch.waiters = [];
      return result;
    } catch (error) {
      if (signal.aborted) {
        this.rejectBatch(batch, error);
        throw error;
      }
      if (!(error instanceof CardDataWriteConflict)) {
        this.rejectBatch(batch, error);
        throw error;
      }
      return this.retryConflict(attempt, error);
    }
  }

  private retryConflict(
    attempt: SendAttempt,
    conflict: CardDataWriteConflict,
  ): Promise<CardDataWriteResult> {
    const { queue, batch, attempts } = attempt;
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
    batch.value = this.applyOperations(conflict.currentValue, batch.operations);
    queue.revision = conflict.revision;
    return this.send({ ...attempt, attempts: attempts + 1 });
  }

  private dispatch(key: string, interrupt = false): Promise<CardDataWriteResult | undefined> {
    const queue = this.queues.get(key);
    if (!queue) return Promise.resolve(undefined);
    const previous = queue.inFlight;
    if (previous && !interrupt) {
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
    if (!queue.pending && (!interrupt || !previous))
      return previous?.promise ?? Promise.resolve(undefined);
    const batch = this.takePendingBatch(queue, previous, interrupt);
    if (!batch) return previous?.promise ?? Promise.resolve(undefined);

    const controller = new AbortController();
    const request = this.send({ key, queue, batch, signal: controller.signal, attempts: 1 });
    const inFlight: InFlightWrite = { batch, promise: request, controller };
    queue.inFlight = inFlight;
    void request.finally(() => this.finishDispatch(key, queue, inFlight)).catch(() => undefined);
    return request;
  }

  private takePendingBatch(
    queue: KeyQueue,
    previous: InFlightWrite | undefined,
    interrupt: boolean,
  ) {
    let batch = queue.pending;
    if (batch?.timer !== null && batch?.timer !== undefined) clearTimeout(batch.timer);
    if (interrupt && previous) {
      batch = this.interruptBatch(batch, previous);
      queue.inFlight = undefined;
    }
    queue.pending = undefined;
    return batch;
  }

  private interruptBatch(batch: PendingWrite | undefined, previous: InFlightWrite): PendingWrite {
    previous.controller.abort();
    if (!batch) {
      batch = {
        ...previous.batch,
        operations: [...previous.batch.operations],
        waiters: [...previous.batch.waiters],
        timer: null,
      };
      previous.batch.waiters = [];
      return batch;
    }
    batch.operations = [...previous.batch.operations, ...batch.operations];
    batch.waiters = [...previous.batch.waiters, ...batch.waiters];
    previous.batch.waiters = [];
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
    const operation: SavedOperation = update ? { apply: update } : { apply: () => value };
    let pending = queue.pending;
    if (!pending) {
      pending = {
        value,
        operations: [operation],
        waiters: [],
        timer: null,
        baseRevision: options?.revision ?? queue.revision ?? 0,
      };
      queue.pending = pending;
    } else {
      if (update) pending.operations.push(operation);
      else pending.operations = [operation];
      pending.value = value;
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
