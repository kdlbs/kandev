import { act, renderHook } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import type { StoreApi } from "zustand";
import { ApiError, fetchJson } from "@/lib/api/client";
import type { AppState } from "@/lib/state/store";
import {
  retryChatCard,
  setChatCardConnected,
  startChatCard,
  stopChatCard,
  useChatCard,
} from "./chat-card";
import type { ChatCardSnapshot, ChatCardState } from "./chat-card-types";

vi.mock("@/lib/api/client", async (importOriginal) => {
  const actual = await importOriginal<typeof import("@/lib/api/client")>();
  return { ...actual, fetchJson: vi.fn(), fetchResponse: vi.fn() };
});
vi.mock("./host", async (importOriginal) => {
  const actual = await importOriginal<typeof import("./host")>();
  return { ...actual, loadReviewedPlugin: vi.fn() };
});
vi.mock("./host-api", () => ({ buildHostApi: vi.fn(() => ({})) }));

const TEMPORARY_ERROR = new ApiError("temporary failure", 503, { code: "unavailable" });
const EMPTY_STATE = { revision: 1, canUndo: false } satisfies ChatCardState;
let hook: { result: { current: ChatCardSnapshot }; unmount: () => void };

function start(workspaceId = "ws-1") {
  startChatCard({ workspaceId, store: {} as StoreApi<AppState>, client: null });
  setChatCardConnected(true);
}

async function flush(ms = 0) {
  await act(async () => vi.advanceTimersByTimeAsync(ms));
}

beforeEach(() => {
  stopChatCard();
  hook = renderHook(() => useChatCard());
  vi.clearAllMocks();
});

afterEach(() => {
  hook.unmount();
  stopChatCard();
  vi.useRealTimers();
});

describe("failed chat card state read retry", () => {
  it("backs off after failures, then stops after success", async () => {
    vi.useFakeTimers();
    let reads = 0;
    vi.mocked(fetchJson).mockImplementation(async () => {
      reads += 1;
      if (reads < 4) throw TEMPORARY_ERROR;
      return { value: EMPTY_STATE };
    });

    await flush();
    start();
    await flush();
    expect(reads).toBe(1);
    expect(hook.result.current.loadFailed).toBe(true);

    await flush(1_000);
    expect(reads).toBe(2);
    await flush(1_999);
    expect(reads).toBe(2);
    await flush(1);
    expect(reads).toBe(3);
    await flush(4_999);
    expect(reads).toBe(3);
    await flush(1);
    expect(reads).toBe(4);
    expect(hook.result.current.loadFailed).toBe(false);

    await flush(60_000);
    expect(reads).toBe(4);
  });

  it("serializes a timed retry with a manual refresh", async () => {
    vi.useFakeTimers();
    let reads = 0;
    let activeReads = 0;
    let maxActiveReads = 0;
    const secondRead = Promise.withResolvers<void>();
    vi.mocked(fetchJson).mockImplementation(async () => {
      reads += 1;
      activeReads += 1;
      maxActiveReads = Math.max(maxActiveReads, activeReads);
      try {
        if (reads === 1) throw TEMPORARY_ERROR;
        if (reads === 2) await secondRead.promise;
        return { value: EMPTY_STATE };
      } finally {
        activeReads -= 1;
      }
    });

    start();
    await flush();
    await flush(1_000);
    expect(reads).toBe(2);
    retryChatCard();
    expect(maxActiveReads).toBe(1);
    secondRead.resolve();
    await flush();
    expect(reads).toBe(3);
    expect(maxActiveReads).toBe(1);
  });

  it("stops retrying on disconnect and workspace replacement", async () => {
    vi.useFakeTimers();
    let firstWorkspaceReads = 0;
    let secondWorkspaceReads = 0;
    vi.mocked(fetchJson).mockImplementation(async (url) => {
      if (String(url).includes("workspace_id=ws-1")) {
        firstWorkspaceReads += 1;
        throw TEMPORARY_ERROR;
      }
      secondWorkspaceReads += 1;
      return { value: EMPTY_STATE };
    });

    start("ws-1");
    await flush();
    setChatCardConnected(false);
    await flush(60_000);
    expect(firstWorkspaceReads).toBe(1);

    startChatCard({ workspaceId: "ws-2", store: {} as StoreApi<AppState>, client: null });
    setChatCardConnected(true);
    await flush();
    await flush(60_000);
    expect(firstWorkspaceReads).toBe(1);
    expect(secondWorkspaceReads).toBe(1);
    expect(hook.result.current.workspaceId).toBe("ws-2");
  });

  it("stops retrying after the server refuses access", async () => {
    vi.useFakeTimers();
    let reads = 0;
    vi.mocked(fetchJson).mockImplementation(async () => {
      reads += 1;
      throw new ApiError("denied", 403, { code: "denied" });
    });

    start();
    await flush();
    expect(hook.result.current.accessRefused).toBe(true);
    await flush(60_000);
    expect(reads).toBe(1);
  });
});
