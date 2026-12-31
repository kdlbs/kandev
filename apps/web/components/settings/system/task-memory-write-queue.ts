/** Runs writes one at a time, in submission order. */
export type EnqueueWrite = <T>(task: () => Promise<T>) => Promise<T>;

/**
 * Writes run one at a time, so each response is applied before the next write starts
 * and the last applied snapshot is the latest server state.
 */
export function createSerialQueue(): EnqueueWrite {
  let tail: Promise<unknown> = Promise.resolve();
  return function enqueue<T>(task: () => Promise<T>): Promise<T> {
    const run = tail.then(task);
    tail = run.catch(() => undefined);
    return run;
  };
}
