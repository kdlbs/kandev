import { cleanup, renderHook } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import { usePopoverFocusReturn } from "./popover-focus-return";

function interactionEvent(target: EventTarget, prevented = false) {
  const event = new Event("interactOutside", { cancelable: true });
  Object.defineProperty(event, "target", { value: target });
  if (prevented) event.preventDefault();
  return event;
}

function closeEvent() {
  return new Event("closeAutoFocus", { cancelable: true });
}

function renderFocusReturn() {
  const trigger = document.createElement("button");
  const outside = document.createElement("textarea");
  document.body.append(trigger, outside);
  const focus = vi.spyOn(trigger, "focus");
  const { result } = renderHook(() => usePopoverFocusReturn({ current: trigger }));
  return { trigger, outside, focus, result };
}

afterEach(() => {
  cleanup();
  document.body.replaceChildren();
});

describe("usePopoverFocusReturn", () => {
  it("restores trigger focus after keyboard or selection dismissal", () => {
    const { focus, result } = renderFocusReturn();
    const event = closeEvent();

    result.current.onCloseAutoFocus(event);

    expect(event.defaultPrevented).toBe(true);
    expect(focus).toHaveBeenCalledTimes(1);
  });

  it("leaves focus outside after an outside interaction and resets for the next close", () => {
    const { outside, focus, result } = renderFocusReturn();

    result.current.onInteractOutside(interactionEvent(outside));
    const firstClose = closeEvent();
    result.current.onCloseAutoFocus(firstClose);
    expect(firstClose.defaultPrevented).toBe(false);
    expect(focus).not.toHaveBeenCalled();

    const nextClose = closeEvent();
    result.current.onCloseAutoFocus(nextClose);
    expect(nextClose.defaultPrevented).toBe(true);
    expect(focus).toHaveBeenCalledTimes(1);
  });

  it("ignores prevented or trigger interactions and resets when reopened", () => {
    const { trigger, outside, focus, result } = renderFocusReturn();

    result.current.onInteractOutside(interactionEvent(outside, true));
    result.current.onInteractOutside(interactionEvent(trigger));
    result.current.onInteractOutside(interactionEvent(outside));
    result.current.reset();
    const close = closeEvent();
    result.current.onCloseAutoFocus(close);

    expect(close.defaultPrevented).toBe(true);
    expect(focus).toHaveBeenCalledTimes(1);
  });
});
