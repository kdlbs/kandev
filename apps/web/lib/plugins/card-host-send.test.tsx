import { act, renderHook } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import { createAppStore } from "@/lib/state/store";
import { buildCardV1, type CardHostContext } from "./card-host";
import { CardSendError } from "./chat-card-api";

const PLAN_MY_DAY = "Plan my day";

function makeSendContext(overrides: Partial<CardHostContext> = {}) {
  const sendToChat = vi
    .fn<CardHostContext["sendToChat"]>()
    .mockResolvedValue({ taskId: "task-1", sessionId: "session-1", status: "sent" });
  const context: CardHostContext = {
    workspaceId: "ws-1",
    cardId: "card-1",
    data: "chat.send",
    isLive: () => true,
    canReadTasks: () => false,
    canWriteTasks: () => false,
    canSendToChat: () => true,
    sendToChat,
    getSavedSnapshot: () => JSON.stringify([true, false]),
    subscribeSaved: () => () => {},
    writeSaved: vi.fn(),
    flushSaved: vi.fn().mockResolvedValue(undefined),
    ...overrides,
  };
  return { context, sendToChat };
}

function setUserActivation(isActive: boolean) {
  Object.defineProperty(navigator, "userActivation", {
    configurable: true,
    value: { isActive },
  });
}

afterEach(() => {
  vi.restoreAllMocks();
  setUserActivation(true);
});

describe("useSendToChat", () => {
  it("refuses to send without a real user click", async () => {
    setUserActivation(false);
    const { context, sendToChat } = makeSendContext();
    const api = buildCardV1(context, createAppStore(), vi.fn().mockResolvedValue(undefined));
    const { result } = renderHook(() => api.useSendToChat());

    let ok = true;
    await act(async () => {
      ok = await result.current.run({ text: PLAN_MY_DAY });
    });

    expect(ok).toBe(false);
    expect(sendToChat).not.toHaveBeenCalled();
    expect(result.current.error).toBe("Click or tap to run this action.");
  });

  it("refuses to send without chat.send approval", async () => {
    setUserActivation(true);
    const { context, sendToChat } = makeSendContext({ canSendToChat: () => false });
    const api = buildCardV1(context, createAppStore(), vi.fn().mockResolvedValue(undefined));
    const { result } = renderHook(() => api.useSendToChat());

    let ok = true;
    await act(async () => {
      ok = await result.current.run({ text: PLAN_MY_DAY });
    });

    expect(ok).toBe(false);
    expect(sendToChat).not.toHaveBeenCalled();
    expect(result.current.error).toBe("Allow this card to send messages first.");
  });

  it("refuses to send when card is not live", async () => {
    setUserActivation(true);
    const { context, sendToChat } = makeSendContext({ isLive: () => false });
    const api = buildCardV1(context, createAppStore(), vi.fn().mockResolvedValue(undefined));
    const { result } = renderHook(() => api.useSendToChat());

    let ok = true;
    await act(async () => {
      ok = await result.current.run({ text: PLAN_MY_DAY });
    });

    expect(ok).toBe(false);
    expect(sendToChat).not.toHaveBeenCalled();
    expect(result.current.error).toBe("This action is available when the card is live.");
  });

  it("enforces message length limits before sending", async () => {
    setUserActivation(true);
    const { context, sendToChat } = makeSendContext();
    const api = buildCardV1(context, createAppStore(), vi.fn().mockResolvedValue(undefined));
    const { result } = renderHook(() => api.useSendToChat());

    let ok = true;
    await act(async () => {
      ok = await result.current.run({ text: "   " });
    });
    expect(ok).toBe(false);
    expect(result.current.error).toBe("Enter a message to send.");

    await act(async () => {
      ok = await result.current.run({ text: "a".repeat(2001) });
    });
    expect(ok).toBe(false);
    expect(result.current.error).toBe("Message must be 2000 characters or fewer.");
    expect(sendToChat).not.toHaveBeenCalled();
  });

  it("sends once per click and surfaces busy/gone/rate-limit errors", async () => {
    setUserActivation(true);
    const { context, sendToChat } = makeSendContext();
    const api = buildCardV1(context, createAppStore(), vi.fn().mockResolvedValue(undefined));
    const { result } = renderHook(() => api.useSendToChat());

    let ok = false;
    await act(async () => {
      ok = await result.current.run({ text: PLAN_MY_DAY });
    });
    expect(ok).toBe(true);
    expect(result.current.done).toBe(true);
    expect(sendToChat).toHaveBeenCalledWith({ text: PLAN_MY_DAY });

    sendToChat.mockRejectedValueOnce(new CardSendError("chatBusy", "busy"));
    await act(async () => {
      ok = await result.current.run({ text: PLAN_MY_DAY });
    });
    expect(ok).toBe(false);
    expect(result.current.error).toBe(
      "The chat that made this card is busy. Wait for it to finish and try again.",
    );

    sendToChat.mockRejectedValueOnce(new CardSendError("chatGone", "gone"));
    await act(async () => {
      ok = await result.current.run({ text: PLAN_MY_DAY });
    });
    expect(ok).toBe(false);
    expect(result.current.error).toBe("The chat that made this card is no longer available.");

    sendToChat.mockRejectedValueOnce(new CardSendError("rateLimited", "slow down"));
    await act(async () => {
      ok = await result.current.run({ text: PLAN_MY_DAY });
    });
    expect(ok).toBe(false);
    expect(result.current.error).toBe("Please wait a few seconds before sending another message.");
  });
});
