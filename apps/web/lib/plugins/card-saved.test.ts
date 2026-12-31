import { describe, expect, it, vi } from "vitest";
import { createSavedWriteQueue } from "./card-saved";

function deferred<T>() {
  let resolve!: (value: T) => void;
  let reject!: (reason?: unknown) => void;
  const promise = new Promise<T>((accept, fail) => {
    resolve = accept;
    reject = fail;
  });
  return { promise, resolve, reject };
}

describe("saved card writes", () => {
  it("coalesces quick writes for one key into the last value", async () => {
    const write = vi.fn().mockResolvedValue(undefined);
    const save = createSavedWriteQueue(write);

    const first = save("items", ["first"]);
    const second = save("items", ["first", "second"]);
    const latest = save("items", ["first", "second", "latest"]);
    await save.flush("items");
    await Promise.all([first, second, latest]);

    expect(write).toHaveBeenCalledTimes(1);
    expect(write).toHaveBeenCalledWith(
      "items",
      ["first", "second", "latest"],
      expect.objectContaining({ signal: expect.any(AbortSignal) }),
    );
  });

  it("keeps in-flight writes ordered and coalesces the next burst", async () => {
    const first = deferred<void>();
    const write = vi.fn().mockReturnValueOnce(first.promise).mockResolvedValue(undefined);
    const save = createSavedWriteQueue(write);

    const firstSave = save("items", ["first"]);
    const firstFlush = save.flush("items");
    await vi.waitFor(() => expect(write).toHaveBeenCalledTimes(1));
    expect(write).toHaveBeenNthCalledWith(
      1,
      "items",
      ["first"],
      expect.objectContaining({ signal: expect.any(AbortSignal) }),
    );

    const secondSave = save("items", ["first", "second"]);
    const latestSave = save("items", ["first", "second", "latest"]);
    const secondFlush = save.flush("items");
    expect(write).toHaveBeenCalledTimes(1);

    first.resolve();
    await Promise.all([firstSave, firstFlush, secondSave, latestSave, secondFlush]);

    expect(write).toHaveBeenNthCalledWith(
      2,
      "items",
      ["first", "second", "latest"],
      expect.objectContaining({ signal: expect.any(AbortSignal) }),
    );
  });

  it("continues after a failed write and lets other keys proceed", async () => {
    const first = deferred<void>();
    const write = vi.fn().mockReturnValueOnce(first.promise).mockResolvedValue(undefined);
    const save = createSavedWriteQueue(write);

    const failed = save("items", ["first"]);
    const failedFlush = save.flush("items");
    const independent = save("notes", "text");
    const independentFlush = save.flush("notes");
    await vi.waitFor(() => expect(write).toHaveBeenCalledTimes(2));

    first.reject(new Error("offline"));
    await expect(failed).rejects.toThrow("offline");
    await expect(failedFlush).rejects.toThrow("offline");
    await Promise.all([independent, independentFlush]);

    const afterFailure = save("items", ["second"]);
    await save.flush("items");
    await afterFailure;
    expect(write).toHaveBeenNthCalledWith(
      3,
      "items",
      ["second"],
      expect.objectContaining({ signal: expect.any(AbortSignal) }),
    );
  });

  it("interrupts an older request and sends the newest value immediately on urgent flush", async () => {
    const newest = deferred<void>();
    const stored: { value?: string } = {};
    const signals: AbortSignal[] = [];
    const write = vi.fn((key: string, value: unknown, options?: { signal: AbortSignal }) => {
      const signal = options?.signal;
      if (signal) signals.push(signal);
      if (value === "old") {
        return new Promise<void>((_resolve, reject) => {
          signal?.addEventListener("abort", () =>
            reject(new DOMException("Aborted", "AbortError")),
          );
          if (signal?.aborted) reject(new DOMException("Aborted", "AbortError"));
        });
      }
      return newest.promise.then(() => {
        stored.value = `${key}:${String(value)}`;
      });
    });
    const save = createSavedWriteQueue(write, 60_000);

    const oldSave = save("notes", "old");
    const oldFlush = save.flush("notes");
    void oldSave.catch(() => undefined);
    void oldFlush.catch(() => undefined);
    await vi.waitFor(() => expect(write).toHaveBeenCalledTimes(1));

    const latestSave = save("notes", "newest");
    const urgentFlush = save.flush("notes", { interrupt: true });
    await vi.waitFor(() => expect(write).toHaveBeenCalledTimes(2));
    expect(signals[0]?.aborted).toBe(true);

    newest.resolve();
    await Promise.all([latestSave, urgentFlush]);
    expect(stored.value).toBe("notes:newest");
  });
});
