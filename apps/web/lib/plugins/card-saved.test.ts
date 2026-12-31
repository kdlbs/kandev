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

async function flushMicrotasks() {
  await Promise.resolve();
  await Promise.resolve();
}

describe("saved card writes", () => {
  it("sends writes for one key in order even when the first request is slow", async () => {
    const first = deferred<void>();
    const write = vi.fn().mockReturnValueOnce(first.promise).mockResolvedValue(undefined);
    const save = createSavedWriteQueue(write);

    const firstSave = save("items", ["first"]);
    const secondSave = save("items", ["first", "second"]);
    await flushMicrotasks();
    expect(write).toHaveBeenCalledTimes(1);
    expect(write).toHaveBeenNthCalledWith(1, "items", ["first"]);

    first.resolve();
    await Promise.all([firstSave, secondSave]);

    expect(write).toHaveBeenNthCalledWith(2, "items", ["first", "second"]);
  });

  it("continues the key queue after a failed write and lets other keys proceed", async () => {
    const first = deferred<void>();
    const otherKey = deferred<void>();
    const write = vi
      .fn()
      .mockReturnValueOnce(first.promise)
      .mockReturnValueOnce(otherKey.promise)
      .mockResolvedValue(undefined);
    const save = createSavedWriteQueue(write);

    const failed = save("items", ["first"]);
    const afterFailure = save("items", ["second"]);
    const independent = save("notes", "text");
    await flushMicrotasks();
    expect(write).toHaveBeenCalledTimes(2);

    first.reject(new Error("offline"));
    await expect(failed).rejects.toThrow("offline");
    await flushMicrotasks();
    expect(write).toHaveBeenCalledTimes(3);

    otherKey.resolve();
    await Promise.all([afterFailure, independent]);
    expect(write).toHaveBeenNthCalledWith(3, "items", ["second"]);
  });
});
