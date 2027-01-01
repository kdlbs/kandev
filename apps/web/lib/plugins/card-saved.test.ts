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
const MILK = "milk";
const TODO_KEY = "todo.items";
const NOTES_KEY = "notes.text";
const LATEST_NOTES = "latest typing wins";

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
          { id: MILK, done: false },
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
    TODO_KEY,
    [
      { id: "bread", done: false },
      { id: "eggs", done: true },
    ],
    {
      revision: 0,
      update: toggleEggs,
    },
  );
  await save.flush(TODO_KEY);
  const result = await edit;

  expect(write).toHaveBeenCalledTimes(2);
  expect(write).toHaveBeenNthCalledWith(
    2,
    TODO_KEY,
    [
      { id: "bread", done: false },
      { id: "eggs", done: true },
      { id: MILK, done: false },
    ],
    expect.objectContaining({ baseRevision: 1 }),
  );
  expect(result.value).toEqual([
    { id: "bread", done: false },
    { id: "eggs", done: true },
    { id: MILK, done: false },
  ]);
  expect(result.revision).toBe(2);
});

it("replays every queued functional add in order after a chat add", async () => {
  const write = vi
    .fn()
    .mockRejectedValueOnce(
      new CardDataWriteConflict({ items: [{ id: "2", text: "eggs" }], nextId: 3 }, 1),
    )
    .mockImplementationOnce(
      async (_key: string, value: unknown, options: { baseRevision: number }) =>
        saved(value, options.baseRevision + 1),
    );
  const save = createSavedWriteQueue(write);
  const add = (text: string) => (previous: unknown) => {
    const todo = previous as { items: { id: string; text: string }[]; nextId: number };
    return {
      items: [...todo.items, { id: String(todo.nextId), text }],
      nextId: todo.nextId + 1,
    };
  };
  const first = save(
    TODO_KEY,
    { items: [{ id: "1", text: MILK }], nextId: 2 },
    { revision: 0, update: add(MILK) },
  );
  const second = save(
    TODO_KEY,
    {
      items: [
        { id: "1", text: MILK },
        { id: "2", text: "oats" },
      ],
      nextId: 3,
    },
    { revision: 0, update: add("oats") },
  );
  await save.flush(TODO_KEY);
  const [firstResult, secondResult] = await Promise.all([first, second]);

  const expected = {
    items: [
      { id: "2", text: "eggs" },
      { id: "3", text: MILK },
      { id: "4", text: "oats" },
    ],
    nextId: 5,
  };
  expect(firstResult.value).toEqual(expected);
  expect(secondResult.value).toEqual(expected);
  expect(write).toHaveBeenNthCalledWith(
    2,
    TODO_KEY,
    expected,
    expect.objectContaining({ baseRevision: 1 }),
  );
});

it("replays a failed add with a fresh id after another tab used and removed its id", async () => {
  const initial = {
    items: [{ id: "1", text: "bread", done: false }],
    nextId: 2,
  };
  const afterOtherTabAddAndRemove = {
    items: [{ id: "1", text: "bread", done: false }],
    nextId: 3,
  };
  const write = vi
    .fn()
    .mockRejectedValueOnce(new CardDataWriteConflict(afterOtherTabAddAndRemove, 3))
    .mockImplementationOnce(
      async (_key: string, value: unknown, options: { baseRevision: number }) =>
        saved(value, options.baseRevision + 1),
    );
  const save = createSavedWriteQueue(write, 60_000);
  const addMilk = (previous: unknown) => {
    const todo = previous as typeof initial;
    return {
      items: [...todo.items, { id: String(todo.nextId), text: MILK, done: false }],
      nextId: todo.nextId + 1,
    };
  };

  const added = save(
    TODO_KEY,
    { items: [...initial.items, { id: "2", text: MILK, done: false }], nextId: 3 },
    { revision: 1, update: addMilk },
  );
  await save.flush(TODO_KEY);
  const result = await added;

  expect(result.value).toEqual({
    items: [
      { id: "1", text: "bread", done: false },
      { id: "3", text: MILK, done: false },
    ],
    nextId: 4,
  });
  expect(write).toHaveBeenNthCalledWith(
    2,
    TODO_KEY,
    result.value,
    expect.objectContaining({ baseRevision: 3 }),
  );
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

it("refuses to replay a stale whole-list literal over a chat edit", async () => {
  const write = vi.fn().mockRejectedValue(new CardDataWriteConflict([{ id: MILK }], 2));
  const save = createSavedWriteQueue(write);
  const list = save(TODO_KEY, [{ id: "eggs" }], { revision: 1 });

  await expect(save.flush(TODO_KEY)).rejects.toBeInstanceOf(CardDataWriteConflict);
  await expect(list).rejects.toBeInstanceOf(CardDataWriteConflict);
  expect(write).toHaveBeenCalledTimes(1);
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
  it("aborts a slow old write and sends the newest value immediately on urgent flush", async () => {
    const stored: { value?: string; revision: number } = { revision: 0 };
    const signals: AbortSignal[] = [];
    const write = vi.fn(
      (key: string, value: unknown, options: { signal: AbortSignal; baseRevision: number }) => {
        signals.push(options.signal);
        if (value === "old") {
          stored.value = "old";
          stored.revision += 1;
          return new Promise<{ value: unknown; revision: number }>(() => undefined);
        }
        if (options.baseRevision !== stored.revision) {
          return Promise.reject(new CardDataWriteConflict(stored.value, stored.revision));
        }
        stored.value = `${key}:${String(value)}`;
        stored.revision += 1;
        return Promise.resolve(saved(value, stored.revision));
      },
    );
    const save = createSavedWriteQueue(write, 60_000);

    const oldSave = save("notes", "old", { revision: 0 });
    const oldFlush = save.flush("notes");
    await vi.waitFor(() => expect(write).toHaveBeenCalledTimes(1));

    const latestSave = save("notes", "newest", { revision: 0 });
    const urgentFlush = save.flush("notes", { interrupt: true });
    await expect(oldSave).rejects.toMatchObject({ name: "AbortError" });
    await Promise.all([latestSave, urgentFlush]);
    await expect(oldFlush).rejects.toMatchObject({ name: "AbortError" });
    expect(write).toHaveBeenCalledTimes(3);
    expect(signals[0]?.aborted).toBe(true);
    expect(signals[1]?.aborted).toBe(false);
    expect(write).toHaveBeenNthCalledWith(
      2,
      "notes",
      "newest",
      expect.objectContaining({ baseRevision: 0 }),
    );
    expect(write).toHaveBeenNthCalledWith(
      3,
      "notes",
      "newest",
      expect.objectContaining({ baseRevision: 1 }),
    );
    expect(stored.value).toBe("notes:newest");
  });

  it("retries an uncertain transport outcome with the same request id and value", async () => {
    const write = vi
      .fn()
      .mockRejectedValueOnce(new TypeError("connection closed after request"))
      .mockImplementationOnce(
        async (_key: string, value: unknown, options: { baseRevision: number }) =>
          saved(value, options.baseRevision + 1),
      );
    const save = createSavedWriteQueue(write, 60_000);

    const result = save(TODO_KEY, [{ id: MILK }], { revision: 0 });
    await save.flush(TODO_KEY);
    await result;

    expect(write).toHaveBeenCalledTimes(2);
    expect(write.mock.calls[0]?.[2].requestId).toBe(write.mock.calls[1]?.[2].requestId);
    expect(write.mock.calls[0]?.[1]).toEqual(write.mock.calls[1]?.[1]);
  });
});

describe("edits around a replayed write", () => {
  const append = (item: string) => (previous: unknown) => [...(previous as string[]), item];

  function replayedWrite() {
    let finishReplay = () => {};
    const write = vi
      .fn()
      .mockRejectedValueOnce(new CardDataWriteConflict(["chat"], 1))
      .mockImplementationOnce(
        (_key: string, value: unknown) =>
          new Promise((resolve) => {
            finishReplay = () => resolve(saved(value, 2));
          }),
      )
      .mockImplementation(async (_key: string, value: unknown) => saved(value, 3));
    return { write, finish: () => finishReplay() };
  }

  it("keeps the chat's item when another item is added during the replay", async () => {
    const { write, finish } = replayedWrite();
    const save = createSavedWriteQueue(write, 0);
    const first = save("items", ["one"], { revision: 0, update: append("one") });
    await vi.waitFor(() => expect(write).toHaveBeenCalledTimes(2));
    const second = save("items", ["one", "two"], { revision: 0, update: append("two") });
    finish();
    await first;
    expect((await second).value).toEqual(["chat", "one", "two"]);
  });

  it("keeps the chat's item through edits made before the card shows it", async () => {
    const { write, finish } = replayedWrite();
    const save = createSavedWriteQueue(write, 20);
    const first = save("items", ["one"], { revision: 0, update: append("one") });
    await vi.waitFor(() => expect(write).toHaveBeenCalledTimes(2));
    const second = save("items", ["one", "two"], { revision: 0, update: append("two") });
    finish();
    await first;
    const third = save("items", ["one", "two", "three"], { revision: 0, update: append("three") });
    await vi.waitFor(() => expect(write).toHaveBeenCalledTimes(3));
    expect((await second).value).toEqual(["chat", "one", "two", "three"]);
    expect((await third).value).toEqual(["chat", "one", "two", "three"]);
  });

  it("sends added items in order when the page is hidden", async () => {
    const write = vi.fn(
      (_key: string, value: unknown, options: { baseRevision: number; signal: AbortSignal }) =>
        new Promise<{ value: unknown; revision: number }>((resolve) =>
          setTimeout(() => resolve(saved(value, options.baseRevision + 1)), 5),
        ),
    );
    const save = createSavedWriteQueue(write, 0);
    const first = save("items", ["one"], { revision: 0, update: append("one") });
    await vi.waitFor(() => expect(write).toHaveBeenCalledTimes(1));
    const second = save("items", ["one", "two"], { revision: 0, update: append("two") });
    await save.flush("items", { interrupt: true });
    expect(write.mock.calls[0]?.[2].signal.aborted).toBe(false);
    expect((await first).value).toEqual(["one"]);
    expect((await second).value).toEqual(["one", "two"]);
  });

  it("refuses a whole list queued during the replay", async () => {
    const { write, finish } = replayedWrite();
    const save = createSavedWriteQueue(write, 0);
    const first = save("items", ["one"], { revision: 0, update: append("one") });
    await vi.waitFor(() => expect(write).toHaveBeenCalledTimes(2));
    const second = save("items", ["one", "two"], { revision: 0 });
    const refused = expect(second).rejects.toBeInstanceOf(CardDataWriteConflict);
    finish();
    await first;
    await refused;
    expect(write).toHaveBeenCalledTimes(2);
    await vi.waitFor(() => expect(save.isIdle()).toBe(true));
  });

  it("reports an updater that fails on the current value", async () => {
    const write = vi.fn().mockRejectedValueOnce(new CardDataWriteConflict(null, 1));
    const save = createSavedWriteQueue(write, 0);
    await expect(
      save("items", ["one"], { revision: 0, update: append("one") }),
    ).rejects.toBeInstanceOf(TypeError);
    await vi.waitFor(() => expect(save.isIdle()).toBe(true));
  });
});
