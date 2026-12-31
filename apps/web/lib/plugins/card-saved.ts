export type SavedWrite = (key: string, value: unknown) => Promise<void>;

/** Serializes writes per key while allowing unrelated card keys to save independently. */
export function createSavedWriteQueue(write: SavedWrite): SavedWrite {
  const queues = new Map<string, Promise<void>>();

  return (key, value) => {
    const previous = queues.get(key) ?? Promise.resolve();
    const request = previous.catch(() => undefined).then(() => write(key, value));
    const settled = request.then(
      () => undefined,
      () => undefined,
    );
    queues.set(key, settled);
    void settled.then(() => {
      if (queues.get(key) === settled) queues.delete(key);
    });
    return request;
  };
}
