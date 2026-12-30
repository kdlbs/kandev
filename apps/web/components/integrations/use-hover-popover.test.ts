import { act, renderHook } from "@testing-library/react";
import { afterEach, beforeEach, expect, it, vi } from "vitest";
import { useHoverPopover } from "./use-hover-popover";

beforeEach(() => vi.useFakeTimers());
afterEach(() => vi.useRealTimers());

it("still opens a controlled popover that rerenders during the open delay", () => {
  const onOpenChange = vi.fn();
  const { result, rerender } = renderHook(() =>
    useHoverPopover({ openDelayMs: 200, closeDelayMs: 100, open: false, onOpenChange }),
  );

  act(() => result.current.onTriggerEnter());
  act(() => vi.advanceTimersByTime(100));
  rerender();
  act(() => vi.advanceTimersByTime(100));

  expect(onOpenChange).toHaveBeenCalledExactlyOnceWith(true);
});
