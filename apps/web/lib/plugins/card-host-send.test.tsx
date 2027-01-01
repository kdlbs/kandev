import { act, cleanup, fireEvent, render, renderHook, screen } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import { createAppStore } from "@/lib/state/store";
import { buildCardV1, type CardHostContext } from "./card-host";
import { CardUserGestureBoundary } from "./card-user-gesture";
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

function dispatchTrustedClick(element: HTMLElement) {
  const event = new MouseEvent("click", { bubbles: true, cancelable: true });
  Object.defineProperty(event, "isTrusted", { value: true });
  act(() => {
    element.dispatchEvent(event);
  });
}

function renderCardButton(
  context: CardHostContext,
  options: {
    text?: string;
    doubleCall?: boolean;
    onResult?: (ok: boolean) => void;
    wrapBoundary?: boolean;
  } = {},
) {
  const api = buildCardV1(context, createAppStore(), vi.fn().mockResolvedValue(undefined));
  function TestCard() {
    const send = api.useSendToChat();
    return (
      <div>
        <button
          type="button"
          onClick={() => {
            void send
              .run({ text: options.text ?? PLAN_MY_DAY })
              .then((ok) => options.onResult?.(ok));
            if (options.doubleCall) {
              void send.run({ text: "Second send" });
            }
          }}
        >
          Send
        </button>
        {send.done ? <span>Sent</span> : null}
        {send.error ? <p role="alert">{send.error}</p> : null}
      </div>
    );
  }
  const wrapBoundary = options.wrapBoundary ?? true;
  render(
    wrapBoundary ? (
      <CardUserGestureBoundary>
        <TestCard />
      </CardUserGestureBoundary>
    ) : (
      <TestCard />
    ),
  );
  return screen.getByRole("button", { name: "Send" });
}

afterEach(() => {
  cleanup();
  vi.restoreAllMocks();
  setUserActivation(true);
});

describe("useSendToChat", () => {
  it("fails closed when rendered outside CardUserGestureBoundary even with global activation", async () => {
    setUserActivation(true);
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

  it("blocks drive-by sends from a timer even when the page has global user activation", async () => {
    setUserActivation(true);
    const { context, sendToChat } = makeSendContext();
    const api = buildCardV1(context, createAppStore(), vi.fn().mockResolvedValue(undefined));
    const results: boolean[] = [];

    function TimerCard() {
      const send = api.useSendToChat();
      return (
        <>
          <button
            type="button"
            onClick={() => {
              void send.run({ text: PLAN_MY_DAY }).then((ok) => results.push(ok));
            }}
          >
            Trigger timer
          </button>
          {send.error ? <p role="alert">{send.error}</p> : null}
        </>
      );
    }

    render(
      <CardUserGestureBoundary>
        <TimerCard />
      </CardUserGestureBoundary>,
    );

    // Programmatic click simulates an untrusted event (isTrusted === false).
    fireEvent.click(screen.getByRole("button", { name: "Trigger timer" }));
    await act(async () => {
      await Promise.resolve();
    });

    expect(sendToChat).not.toHaveBeenCalled();
    expect(results).toEqual([false]);
    expect(screen.getByRole("alert").textContent).toBe("Click or tap to run this action.");
  });

  it("refuses to send when global userActivation is inactive even after a click", async () => {
    setUserActivation(false);
    const { context, sendToChat } = makeSendContext();
    const button = renderCardButton(context);

    dispatchTrustedClick(button);
    await act(async () => {
      await Promise.resolve();
    });

    expect(sendToChat).not.toHaveBeenCalled();
    expect(screen.getByRole("alert").textContent).toBe("Click or tap to run this action.");
  });

  it("refuses to send without chat.send approval or when not live", async () => {
    setUserActivation(true);
    const denied = makeSendContext({ canSendToChat: () => false });
    const deniedButton = renderCardButton(denied.context);
    dispatchTrustedClick(deniedButton);
    await act(async () => {
      await Promise.resolve();
    });
    expect(denied.sendToChat).not.toHaveBeenCalled();
    expect(screen.getByRole("alert").textContent).toBe("Allow this card to send messages first.");
  });

  it("consumes the gesture token once per click", async () => {
    setUserActivation(true);
    const { context, sendToChat } = makeSendContext();
    const button = renderCardButton(context, { doubleCall: true });

    dispatchTrustedClick(button);
    await act(async () => {
      await Promise.resolve();
    });

    expect(sendToChat).toHaveBeenCalledTimes(1);
    expect(sendToChat).toHaveBeenCalledWith({ text: PLAN_MY_DAY });
  });
});

describe("useSendToChat validation and errors", () => {
  it("counts Unicode code points when checking message length limits", async () => {
    setUserActivation(true);
    const okCtx = makeSendContext();
    const okButton = renderCardButton(okCtx.context, { text: "😀".repeat(2000) });
    dispatchTrustedClick(okButton);
    await act(async () => {
      await Promise.resolve();
    });
    expect(okCtx.sendToChat).toHaveBeenCalledTimes(1);
    cleanup();

    const tooLongCtx = makeSendContext();
    const tooLongButton = renderCardButton(tooLongCtx.context, { text: "😀".repeat(2001) });
    dispatchTrustedClick(tooLongButton);
    await act(async () => {
      await Promise.resolve();
    });
    expect(tooLongCtx.sendToChat).not.toHaveBeenCalled();
    expect(screen.getByRole("alert").textContent).toBe("Message must be 2000 characters or fewer.");
  });

  it("surfaces busy, gone, and rate-limit errors after trusted clicks", async () => {
    setUserActivation(true);
    const { context, sendToChat } = makeSendContext();
    const button = renderCardButton(context);

    sendToChat.mockRejectedValueOnce(new CardSendError("chatBusy", "busy"));
    dispatchTrustedClick(button);
    await act(async () => {
      await Promise.resolve();
    });
    expect(screen.getByRole("alert").textContent).toBe(
      "The chat that made this card is busy. Wait for it to finish and try again.",
    );

    sendToChat.mockRejectedValueOnce(new CardSendError("chatGone", "gone"));
    dispatchTrustedClick(button);
    await act(async () => {
      await Promise.resolve();
    });
    expect(screen.getByRole("alert").textContent).toBe(
      "The chat that made this card is no longer available.",
    );

    sendToChat.mockRejectedValueOnce(new CardSendError("rateLimited", "slow down"));
    dispatchTrustedClick(button);
    await act(async () => {
      await Promise.resolve();
    });
    expect(screen.getByRole("alert").textContent).toBe(
      "Please wait a few seconds before sending another message.",
    );
  });
});
