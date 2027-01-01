import { describe, expect, it, vi } from "vitest";
import { CardDataWriteConflict } from "./chat-card-api";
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

const saved = (value: unknown, revision: number) => ({ value, revision });
const NOTES_KEY = "notes.text";
const LATEST_NOTES = "latest typing wins";

describe("saved card writes", () => {
  it("coalesces quick writes for one key into the last value", async () => {
    const write = vi.fn(async (_key: string, value: unknown, options: { baseRevision: number }) =>
      saved(value, options.baseRevision + 1),
    );
    const save = createSavedWriteQueue(write);

    const first = save("items", ["first"], { revision: 0 });
    const second = save("items", ["first", "second"], { revision: 0 });
    const latest = save("items", ["first", "second", "latest"], { revision: 0 });
    await save.flush("items");
    await Promise.all([first, second, latest]);

    expect(write).toHaveBeenCalledTimes(1);
    expect(write).toHaveBeenCalledWith(
      "items",
      ["first", "second", "latest"],
      expect.objectContaining({ baseRevision: 0, signal: expect.any(AbortSignal) }),
    );
  });

  it("replays a functional update on the current value after a chat change", async () => {
    const write = vi
      .fn()
      .mockRejectedValueOnce(
        new CardDataWriteConflict(
          [
            { id: "bread", done: false },
            { id: "eggs", done: false },
            { id: "milk", done: false },
          ],
          1,
        ),
      )
      .mockImplementationOnce(
        async (_key: string, value: unknown, options: { baseRevision: number }) =>
          saved(value, options.baseRevision + 1),
      );
    const save = createSavedWriteQueue(write);
    const toggleEggs = (previous: unknown) => {
      const items = previous as { id: string; done: boolean }[];
      return items.map((item) => (item.id === "eggs" ? { ...item, done: !item.done } : item));
    };

    const edit = save(
      "todo.items",
      [
        { id: "bread", done: false },
        { id: "eggs", done: true },
      ],
      {
        revision: 0,
        update: toggleEggs,
      },
    );
    await save.flush("todo.items");
    const result = await edit;

    expect(write).toHaveBeenCalledTimes(2);
    expect(write).toHaveBeenNthCalledWith(
      2,
      "todo.items",
      [
        { id: "bread", done: false },
        { id: "eggs", done: true },
        { id: "milk", done: false },
      ],
      expect.objectContaining({ baseRevision: 1 }),
    );
    expect(result.value).toEqual([
      { id: "bread", done: false },
      { id: "eggs", done: true },
      { id: "milk", done: false },
    ]);
    expect(result.revision).toBe(2);
  });

  it("keeps the newest notes text when a stale write conflicts", async () => {
    const write = vi
      .fn()
      .mockRejectedValueOnce(new CardDataWriteConflict("other tab", 3))
      .mockImplementationOnce(
        async (_key: string, value: unknown, options: { baseRevision: number }) =>
          saved(value, options.baseRevision + 1),
      );
    const save = createSavedWriteQueue(write);
    const edit = save(NOTES_KEY, "newest typing wins", { revision: 2 });
    await save.flush(NOTES_KEY);
    await edit;

    expect(write).toHaveBeenNthCalledWith(
      2,
      NOTES_KEY,
      "newest typing wins",
      expect.objectContaining({ baseRevision: 3 }),
    );
  });
});

describe("queued note conflicts", () => {
  it("retries a conflict with newer notes text that queued behind the first request", async () => {
    const first = deferred<{ value: unknown; revision: number }>();
    const write = vi.fn((_key: string, value: unknown, options: { baseRevision: number }) =>
      write.mock.calls.length === 1
        ? first.promise
        : Promise.resolve(saved(value, options.baseRevision + 1)),
    );
    const save = createSavedWriteQueue(write, 60_000);

    const older = save(NOTES_KEY, "first draft", { revision: 0 });
    const olderFlush = save.flush(NOTES_KEY);
    await vi.waitFor(() => expect(write).toHaveBeenCalledTimes(1));
    const newest = save(NOTES_KEY, LATEST_NOTES, { revision: 0 });
    const newestFlush = save.flush(NOTES_KEY);

    first.reject(new CardDataWriteConflict("chat draft", 1));
    const [olderResult, newestResult] = await Promise.all([older, newest]);
    await Promise.all([olderFlush, newestFlush]);

    expect(write).toHaveBeenCalledTimes(2);
    expect(write).toHaveBeenNthCalledWith(
      2,
      NOTES_KEY,
      LATEST_NOTES,
      expect.objectContaining({ baseRevision: 1 }),
    );
    expect(olderResult.value).toBe(LATEST_NOTES);
    expect(newestResult.value).toBe(LATEST_NOTES);
  });
});

describe("urgent saved card writes", () => {
  it("aborts an older in-flight write and sends the newest value immediately on urgent flush", async () => {
    const first = deferred<{ value: unknown; revision: number }>();
    const stored: { value?: string } = {};
    const signals: AbortSignal[] = [];
    const write = vi.fn(
      (key: string, value: unknown, options: { signal: AbortSignal; baseRevision: number }) => {
        signals.push(options.signal);
        if (value === "old") {
          return new Promise<{ value: unknown; revision: number }>((_resolve, reject) => {
            options.signal.addEventListener("abort", () =>
              reject(new DOMException("Aborted", "AbortError")),
            );
            if (options.signal.aborted) reject(new DOMException("Aborted", "AbortError"));
            void first.promise;
          });
        }
        stored.value = `${key}:${String(value)}`;
        return Promise.resolve(saved(value, options.baseRevision + 1));
      },
    );
    const save = createSavedWriteQueue(write, 60_000);

    const oldSave = save("notes", "old", { revision: 0 });
    const oldFlush = save.flush("notes");
    void oldSave.catch(() => undefined);
    void oldFlush.catch(() => undefined);
    await vi.waitFor(() => expect(write).toHaveBeenCalledTimes(1));

    const latestSave = save("notes", "newest", { revision: 0 });
    const urgentFlush = save.flush("notes", { interrupt: true });
    await vi.waitFor(() => expect(write).toHaveBeenCalledTimes(2));
    expect(signals[0]?.aborted).toBe(true);

    await Promise.all([latestSave, urgentFlush]);
    expect(stored.value).toBe("notes:newest");
  });

  it("does not replay an aborted older value after the newest request succeeds", async () => {
    let rejectOlder!: (error: unknown) => void;
    const olderResponse = new Promise<{ value: unknown; revision: number }>((_resolve, reject) => {
      rejectOlder = reject;
    });
    const stored: { value?: string } = {};
    const write = vi.fn((key: string, value: unknown) => {
      if (value === "old") return olderResponse;
      stored.value = `${key}:${String(value)}`;
      return Promise.resolve(saved(value, 2));
    });
    const save = createSavedWriteQueue(write, 60_000);

    const oldSave = save("notes", "old", { revision: 0 });
    const oldFlush = save.flush("notes");
    void oldSave.catch(() => undefined);
    void oldFlush.catch(() => undefined);
    await vi.waitFor(() => expect(write).toHaveBeenCalledTimes(1));
    const newestSave = save("notes", "newest", { revision: 0 });
    await save.flush("notes", { interrupt: true });
    await newestSave;

    rejectOlder(new CardDataWriteConflict("newest", 2));
    await vi.waitFor(() => expect(save.isIdle("notes")).toBe(true));
    expect(write).toHaveBeenCalledTimes(2);
    expect(stored.value).toBe("notes:newest");
  });
});
