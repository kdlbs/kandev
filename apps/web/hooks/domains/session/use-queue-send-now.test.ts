import { act, cleanup, renderHook, waitFor } from "@testing-library/react";
import { afterEach, beforeEach, expect, it, vi } from "vitest";
import {
  QueueEntryNotFoundError,
  QueueFullError,
  QueueSendNowError,
} from "@/lib/api/domains/queue-api";
import type { QueuedMessage } from "@/lib/state/slices/session/types";
import { useQueue } from "./use-queue";

const api = vi.hoisted(() => ({
  queueMessage: vi.fn(),
  sendQueuedNow: vi.fn(),
  getQueueStatus: vi.fn(),
}));
const toastErrorMock = vi.hoisted(() => vi.fn());
const store = vi.hoisted(() => ({ current: {} as Record<string, unknown> }));

vi.mock("@/lib/api/domains/queue-api", async (importOriginal) => ({
  ...(await importOriginal<typeof import("@/lib/api/domains/queue-api")>()),
  ...api,
}));
vi.mock("@/lib/toast/sonner", () => ({ toast: { error: toastErrorMock } }));
vi.mock("@/components/state-provider", () => ({
  useAppStoreApi: () => ({ getState: () => store.current }),
  useAppStore: (selector: (state: unknown) => unknown) => selector(store.current),
}));

const IDENTITY = {
  task_id: "task-1",
  session_id: "session-1",
  session_incarnation_id: "incarnation-1",
};
const HELD: QueuedMessage = {
  id: "older-entry",
  session_id: IDENTITY.session_id,
  task_id: IDENTITY.task_id,
  content: "earlier\n\nchange course",
  plan_mode: false,
  queued_at: "2026-12-31T00:00:00Z",
  queued_by: "user",
};

let entries: Record<string, QueuedMessage[]>;

beforeEach(() => {
  entries = {};
  store.current = {
    queue: { bySessionId: entries, metaBySessionId: {}, activeOperationBySessionId: {} },
    connection: { status: "connected" },
    taskSessions: {
      items: {
        [IDENTITY.session_id]: {
          task_id: IDENTITY.task_id,
          queue_incarnation_id: IDENTITY.session_incarnation_id,
        },
      },
    },
    setQueueEntries: (sessionId: string, next: QueuedMessage[]) => {
      entries[sessionId] = next;
    },
    beginQueueOperation: () => ({
      sessionIncarnationId: IDENTITY.session_incarnation_id,
      generation: 1,
    }),
    finishQueueOperation: vi.fn(),
  };
  api.queueMessage.mockResolvedValue(HELD);
  api.sendQueuedNow.mockResolvedValue({ dispatched: true });
  queueHolds([]);
  vi.spyOn(console, "error").mockImplementation(() => {});
});

afterEach(() => {
  cleanup();
  vi.restoreAllMocks();
  vi.clearAllMocks();
});

function queueHolds(held: QueuedMessage[]) {
  api.getQueueStatus.mockResolvedValue({
    ...IDENTITY,
    entries: held,
    count: held.length,
    max: 10,
  });
}

async function admit(sendNow?: boolean, expectedTurnId?: string) {
  const { result } = renderHook(() => useQueue(IDENTITY.session_id));
  await waitFor(() => expect(api.getQueueStatus).toHaveBeenCalled());
  let accepted: unknown;
  await act(async () => {
    accepted = await result.current.queue({
      taskId: IDENTITY.task_id,
      content: "change course",
      clientQueueId: "client-1",
      sendNow,
      expectedTurnId,
    });
  });
  return accepted;
}

// @covers AC-UI-COMPOSER-SEND-NOW-001.3, AC-UI-COMPOSER-SEND-NOW-001.5
it("sends the entry that holds the message once the queue accepted it", async () => {
  expect(await admit(true, "turn-1")).toBe(true);

  expect(api.sendQueuedNow).toHaveBeenCalledExactlyOnceWith({
    ...IDENTITY,
    scope: "entry",
    entry_id: HELD.id,
    expected_turn_id: "turn-1",
  });
  expect(api.queueMessage.mock.invocationCallOrder[0]).toBeLessThan(
    api.sendQueuedNow.mock.invocationCallOrder[0],
  );
  expect(api.queueMessage.mock.calls[0][0]).not.toHaveProperty("sendNow");
  expect(toastErrorMock).not.toHaveBeenCalled();
});

it("keeps the entry queued when the observed turn is unavailable", async () => {
  expect(await admit(true)).toBe(true);
  expect(api.sendQueuedNow).not.toHaveBeenCalled();
});

it("leaves an ordinary admission in the queue", async () => {
  expect(await admit()).toBe(true);

  expect(api.sendQueuedNow).not.toHaveBeenCalled();
});

it("accepts the draft and says that the message is still queued when the turn cannot be replaced", async () => {
  api.sendQueuedNow.mockRejectedValue(new QueueSendNowError("send_now_conflict"));
  queueHolds([HELD]);

  expect(await admit(true, "turn-1")).toBe(true);

  await waitFor(() =>
    expect(toastErrorMock).toHaveBeenCalledExactlyOnceWith(
      "Not sent now. The message is still in the queue.",
      { description: "Another cancellation or Send Now operation is in progress." },
    ),
  );
  expect(entries[IDENTITY.session_id]).toEqual([HELD]);
});

it("stays quiet when ordinary delivery sent the message first", async () => {
  api.sendQueuedNow.mockRejectedValue(new QueueEntryNotFoundError());

  expect(await admit(true, "turn-1")).toBe(true);

  await waitFor(() => expect(api.getQueueStatus.mock.calls.length).toBeGreaterThan(2));
  expect(toastErrorMock).not.toHaveBeenCalled();
});

it("stays quiet when the queue no longer holds the message after another error", async () => {
  api.sendQueuedNow.mockRejectedValue(new QueueSendNowError("turn_changed"));

  expect(await admit(true, "turn-1")).toBe(true);

  await waitFor(() => expect(api.getQueueStatus.mock.calls.length).toBeGreaterThan(3));
  expect(toastErrorMock).not.toHaveBeenCalled();
});

it("still warns when the queue cannot be read after a failed replacement", async () => {
  api.sendQueuedNow.mockImplementation(() => {
    api.getQueueStatus.mockRejectedValue(new Error("connection lost"));
    return Promise.reject(new Error("connection lost"));
  });

  expect(await admit(true, "turn-1")).toBe(true);

  await waitFor(() => expect(toastErrorMock).toHaveBeenCalledOnce());
  expect(toastErrorMock.mock.calls[0][0]).toBe("Not sent now. The message is still in the queue.");
});

it("does not touch the running turn when the queue refuses the message", async () => {
  api.queueMessage.mockRejectedValue(new QueueFullError(10, 10));

  await expect(admit(true, "turn-1")).rejects.toBeInstanceOf(QueueFullError);

  expect(api.sendQueuedNow).not.toHaveBeenCalled();
});
