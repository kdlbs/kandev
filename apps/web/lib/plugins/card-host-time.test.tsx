import { useState } from "react";
import { act, cleanup, renderHook } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { createAppStore } from "@/lib/state/store";
import { buildCardV1, type CardHostContext } from "./card-host";

function makeContext(overrides: Partial<CardHostContext> = {}) {
  let token = JSON.stringify([true, false]);
  const keyedTokens = new Map<string, string>();
  const listeners = new Set<() => void>();
  const context: CardHostContext = {
    workspaceId: "workspace-1",
    cardId: "card-1",
    data: "",
    isLive: () => true,
    canReadTasks: () => false,
    canWriteTasks: () => false,
    canSendToChat: () => false,
    sendToChat: vi.fn().mockRejectedValue(new Error("unused")),
    getSavedSnapshot: (key) => keyedTokens.get(key) ?? token,
    subscribeSaved: (listener) => {
      listeners.add(listener);
      return () => listeners.delete(listener);
    },
    writeSaved: vi.fn(async (_key, value, options) => ({
      value,
      revision: (options?.revision ?? 0) + 1,
    })),
    flushSaved: vi.fn().mockResolvedValue(undefined),
    ...overrides,
  };
  return {
    context,
    publishSaved(value: unknown, key?: string, revision = 1) {
      const next = JSON.stringify([true, true, value, revision, 0, 0, ""]);
      if (key) keyedTokens.set(key, next);
      else token = next;
      for (const listener of listeners) listener();
    },
  };
}

const initialVisibility = Object.getOwnPropertyDescriptor(document, "visibilityState");

function setVisibility(state: DocumentVisibilityState) {
  Object.defineProperty(document, "visibilityState", {
    configurable: true,
    value: state,
  });
  document.dispatchEvent(new Event("visibilitychange"));
}

function setupFakeClock() {
  vi.useFakeTimers();
  vi.setSystemTime(new Date("2027-01-01T12:00:00.000Z"));
  setVisibility("visible");
}

function teardownFakeClock() {
  cleanup();
  vi.useRealTimers();
  if (initialVisibility) {
    Object.defineProperty(document, "visibilityState", initialVisibility);
  } else {
    Reflect.deleteProperty(document, "visibilityState");
  }
}

describe("card useNow", () => {
  beforeEach(setupFakeClock);
  afterEach(teardownFakeClock);

  it("useNow updates at intervalMs, defaults to 60s, clamps to 1s, pauses when hidden, and stops on unmount", () => {
    const start = Date.now();
    const card = buildCardV1(makeContext().context, createAppStore(), vi.fn());

    const defaultHook = renderHook(() => card.useNow());
    expect(defaultHook.result.current).toBe(start);
    act(() => vi.advanceTimersByTime(59_999));
    expect(defaultHook.result.current).toBe(start);
    act(() => vi.advanceTimersByTime(1));
    expect(defaultHook.result.current).toBe(start + 60_000);
    defaultHook.unmount();

    const fastBase = Date.now();
    const clampedHook = renderHook(() => card.useNow(50));
    expect(clampedHook.result.current).toBe(fastBase);
    act(() => vi.advanceTimersByTime(999));
    expect(clampedHook.result.current).toBe(fastBase);
    act(() => vi.advanceTimersByTime(1));
    expect(clampedHook.result.current).toBe(fastBase + 1_000);

    act(() => setVisibility("hidden"));
    act(() => vi.advanceTimersByTime(5_000));
    expect(clampedHook.result.current).toBe(fastBase + 1_000);

    act(() => setVisibility("visible"));
    expect(clampedHook.result.current).toBe(fastBase + 6_000);

    clampedHook.unmount();
    expect(vi.getTimerCount()).toBe(0);
  });

  it("useNow does not start a timer when the card is not live", () => {
    const card = buildCardV1(
      makeContext({ isLive: () => false }).context,
      createAppStore(),
      vi.fn(),
    );
    const { result } = renderHook(() => card.useNow(1_000));
    const start = result.current;
    act(() => vi.advanceTimersByTime(10_000));
    expect(result.current).toBe(start);
    expect(vi.getTimerCount()).toBe(0);
  });
});

describe("card useInterval", () => {
  beforeEach(setupFakeClock);
  afterEach(teardownFakeClock);

  it("useInterval clamps delay to 1s, pauses on null, avoids stale callbacks, and stops on unmount", () => {
    const calls: number[] = [];
    const card = buildCardV1(makeContext().context, createAppStore(), vi.fn());
    const { rerender, unmount } = renderHook(
      ({ delay, value }: { delay: number | null; value: number }) =>
        card.useInterval(() => calls.push(value), delay),
      { initialProps: { delay: 100 as number | null, value: 1 } },
    );

    act(() => vi.advanceTimersByTime(999));
    expect(calls).toEqual([]);
    rerender({ delay: 100, value: 2 });
    act(() => vi.advanceTimersByTime(1));
    expect(calls).toEqual([2]);

    rerender({ delay: null, value: 3 });
    act(() => vi.advanceTimersByTime(5_000));
    expect(calls).toEqual([2]);

    rerender({ delay: 1_000, value: 4 });
    unmount();
    act(() => vi.advanceTimersByTime(5_000));
    expect(calls).toEqual([2]);
    expect(vi.getTimerCount()).toBe(0);
  });

  it("useInterval does not fire when the card is not live", () => {
    const cb = vi.fn();
    const card = buildCardV1(
      makeContext({ isLive: () => false }).context,
      createAppStore(),
      vi.fn(),
    );
    renderHook(() => card.useInterval(cb, 1_000));
    act(() => vi.advanceTimersByTime(5_000));
    expect(cb).not.toHaveBeenCalled();
    expect(vi.getTimerCount()).toBe(0);
  });

  it("supports a focus timer counting down and counting a finished session", () => {
    const saved = makeContext();
    saved.publishSaved(0, "focus.sessions", 1);
    const card = buildCardV1(saved.context, createAppStore(), vi.fn());

    const { result, unmount } = renderHook(() => {
      const [running, setRunning] = useState(true);
      const [secondsLeft, setSecondsLeft] = useState(3);
      const [sessions, setSessions] = card.useSaved<number>("focus.sessions", 0);
      card.useInterval(
        () => {
          setSecondsLeft((previous) => {
            if (previous <= 1) {
              setRunning(false);
              setSessions((count) => count + 1);
              return 3;
            }
            return previous - 1;
          });
        },
        running ? 1_000 : null,
      );
      return { running, secondsLeft, sessions };
    });

    expect(result.current).toEqual({ running: true, secondsLeft: 3, sessions: 0 });
    act(() => vi.advanceTimersByTime(2_000));
    expect(result.current).toEqual({ running: true, secondsLeft: 1, sessions: 0 });
    act(() => vi.advanceTimersByTime(1_000));
    expect(result.current).toEqual({ running: false, secondsLeft: 3, sessions: 1 });
    act(() => vi.advanceTimersByTime(5_000));
    expect(result.current).toEqual({ running: false, secondsLeft: 3, sessions: 1 });
    unmount();
    expect(vi.getTimerCount()).toBe(0);
  });
});
