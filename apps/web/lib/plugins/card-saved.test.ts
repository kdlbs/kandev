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
    expect(write).toHaveBeenCalledWith("items", ["first", "second", "latest"]);
  });

  it("keeps in-flight writes ordered and coalesces the next burst", async () => {
    const first = deferred<void>();
    const write = vi.fn().mockReturnValueOnce(first.promise).mockResolvedValue(undefined);
    const save = createSavedWriteQueue(write);

    const firstSave = save("items", ["first"]);
    const firstFlush = save.flush("items");
    await vi.waitFor(() => expect(write).toHaveBeenCalledTimes(1));
    expect(write).toHaveBeenNthCalledWith(1, "items", ["first"]);

    const secondSave = save("items", ["first", "second"]);
    const latestSave = save("items", ["first", "second", "latest"]);
    const secondFlush = save.flush("items");
    expect(write).toHaveBeenCalledTimes(1);

    first.resolve();
    await Promise.all([firstSave, firstFlush, secondSave, latestSave, secondFlush]);

    expect(write).toHaveBeenNthCalledWith(2, "items", ["first", "second", "latest"]);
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
    expect(write).toHaveBeenNthCalledWith(3, "items", ["second"]);
  });
});
