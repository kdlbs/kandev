import { act, cleanup, renderHook } from "@testing-library/react";
import { afterEach, expect, it, vi } from "vitest";
import { useAgentClock } from "./agent-row-status";

afterEach(() => {
  cleanup();
  vi.useRealTimers();
});

it("re-renders only rows with an active clock", () => {
  vi.useFakeTimers();
  let settledRenders = 0;
  let activeRenders = 0;
  renderHook(() => {
    settledRenders += 1;
    return useAgentClock(false);
  });
  renderHook(() => {
    activeRenders += 1;
    return useAgentClock(true);
  });
  const settledBefore = settledRenders;
  const activeBefore = activeRenders;
  act(() => vi.advanceTimersByTime(3000));
  expect(settledRenders).toBe(settledBefore);
  expect(activeRenders).toBeGreaterThan(activeBefore);
});
