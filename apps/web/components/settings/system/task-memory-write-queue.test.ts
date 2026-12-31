import { describe, expect, it } from "vitest";
import { createSerialQueue } from "./task-memory-write-queue";

function flush(): Promise<void> {
  return new Promise((resolve) => setTimeout(resolve, 0));
}

function deferred<T>() {
  let resolve!: (value: T) => void;
  const promise = new Promise<T>((done) => {
    resolve = done;
  });
  return { promise, resolve };
}

describe("createSerialQueue", () => {
  it("starts each write only after the previous write settles", async () => {
    const enqueue = createSerialQueue();
    const events: string[] = [];
    const first = deferred<string>();
    const a = enqueue(() => {
      events.push("start-a");
      return first.promise;
    });
    const b = enqueue(() => {
      events.push("start-b");
      return Promise.resolve("b");
    });
    await flush();
    expect(events).toEqual(["start-a"]);
    first.resolve("a");
    await expect(a).resolves.toBe("a");
    await expect(b).resolves.toBe("b");
    expect(events).toEqual(["start-a", "start-b"]);
  });

  it("runs later writes after an earlier write fails", async () => {
    const enqueue = createSerialQueue();
    const failed = enqueue(() => Promise.reject(new Error("boom")));
    const next = enqueue(() => Promise.resolve(2));
    await expect(failed).rejects.toThrow("boom");
    await expect(next).resolves.toBe(2);
  });
});
