export type SavedWrite = (key: string, value: unknown) => Promise<void>;

export type SavedWriteQueue = SavedWrite & {
  flush: (key?: string) => Promise<void>;
};

type Waiter = { resolve: () => void; reject: (error: unknown) => void };
type PendingWrite = {
  value: unknown;
  waiters: Waiter[];
  timer: ReturnType<typeof setTimeout> | null;
};
type KeyQueue = { pending?: PendingWrite; inFlight?: Promise<void> };

const SAVE_DELAY_MS = 150;

/** Coalesces quick writes per key and serializes the remaining writes. */
export function createSavedWriteQueue(write: SavedWrite, delayMs = SAVE_DELAY_MS): SavedWriteQueue {
  const queues = new Map<string, KeyQueue>();

  const queueKey = (key: string): KeyQueue => {
    let queue = queues.get(key);
    if (!queue) {
      queue = {};
      queues.set(key, queue);
    }
    return queue;
  };

  const dispatch = (key: string): Promise<void> => {
    const queue = queues.get(key);
    if (!queue) return Promise.resolve();
    const pending = queue.pending;
    if (!pending) return queue.inFlight ?? Promise.resolve();
    if (pending.timer !== null) clearTimeout(pending.timer);
    pending.timer = null;
    queue.pending = undefined;

    const previous = queue.inFlight ?? Promise.resolve();
    const request = previous.catch(() => undefined).then(() => write(key, pending.value));
    queue.inFlight = request;
    void request
      .then(
        () => pending.waiters.forEach((waiter) => waiter.resolve()),
        (error: unknown) => pending.waiters.forEach((waiter) => waiter.reject(error)),
      )
      .finally(() => {
        if (queue.inFlight === request) queue.inFlight = undefined;
        if (!queue.pending && !queue.inFlight) queues.delete(key);
      });
    return request;
  };

  const drain = async (key: string): Promise<void> => {
    while (queues.has(key)) {
      await dispatch(key);
      const queue = queues.get(key);
      if (!queue || (!queue.pending && !queue.inFlight)) return;
    }
  };

  const save = ((key: string, value: unknown) => {
    const queue = queueKey(key);
    let pending = queue.pending;
    if (!pending) {
      pending = { value, waiters: [], timer: null };
      queue.pending = pending;
    }
    pending.value = value;
    const saved = new Promise<void>((resolve, reject) => {
      pending!.waiters.push({ resolve, reject });
    });
    if (pending.timer !== null) clearTimeout(pending.timer);
    pending.timer = setTimeout(() => {
      void dispatch(key).catch(() => undefined);
    }, delayMs);
    return saved;
  }) as SavedWriteQueue;

  save.flush = async (key?: string) => {
    const keys = key === undefined ? [...queues.keys()] : [key];
    await Promise.all(keys.map(drain));
  };

  return save;
}
