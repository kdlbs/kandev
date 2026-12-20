import { act, cleanup, renderHook } from "@testing-library/react";
import { afterEach, expect, it, vi } from "vitest";
import { useChatScrollMotion } from "./use-chat-scroll-motion";
afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
});
it("animates allowed requests, settles on disable, and stops when hidden", () => {
  let id = 0;
  let time = 0;
  const frames = new Map<number, FrameRequestCallback>();
  vi.stubGlobal("requestAnimationFrame", (cb: FrameRequestCallback) => {
    frames.set(++id, cb);
    return id;
  });
  vi.stubGlobal("cancelAnimationFrame", (key: number) => frames.delete(key));
  const el = document.createElement("div");
  Object.defineProperties(el, { scrollHeight: { value: 1000 }, clientHeight: { value: 200 } });
  const options = {
    scrollRef: { current: el },
    motionEnabled: true,
    enabled: true,
    isVisible: true,
    sessionId: "s",
    isNearBottomRef: { current: true },
    isBlocked: () => false,
    instant: (element: HTMLElement) => {
      element.scrollTop = 800;
    },
  };
  const hook = renderHook(useChatScrollMotion, { initialProps: options });
  act(() => hook.result.current.followBottom());
  const step = () =>
    act(() => {
      time += 16;
      const pending = [...frames.values()];
      frames.clear();
      pending.forEach((cb) => cb(time));
    });
  step();
  step();
  expect(el.scrollTop).toBeGreaterThan(0);
  expect(el.scrollTop).toBeLessThan(800);
  hook.rerender({ ...options, motionEnabled: false });
  expect(el.scrollTop).toBe(800);
  expect(frames.size).toBe(0);
  el.scrollTop = 0;
  hook.rerender(options);
  act(() => hook.result.current.followBottom());
  step();
  act(() => hook.result.current.pauseForInspection());
  expect(frames.size).toBe(0);
  expect(el.scrollTop).toBe(0);
  act(() => hook.result.current.followBottom());
  step();
  hook.rerender({ ...options, isVisible: false });
  step();
  expect(frames.size).toBe(0);
  hook.unmount();
});

it("keeps a bottom-following transcript current after delayed content resize without motion", () => {
  let resize: ResizeObserverCallback | undefined;
  let observed: Element | undefined;
  let disconnected = false;
  class TestResizeObserver {
    constructor(callback: ResizeObserverCallback) {
      resize = callback;
    }
    observe(element: Element) {
      observed = element;
    }
    unobserve() {}
    disconnect() {
      disconnected = true;
    }
  }
  vi.stubGlobal("ResizeObserver", TestResizeObserver);

  const el = document.createElement("div");
  const content = document.createElement("div");
  content.dataset.chatContent = "";
  el.append(content);
  Object.defineProperties(el, {
    scrollHeight: { configurable: true, value: 1000 },
    clientHeight: { configurable: true, value: 200 },
  });
  const isNearBottomRef = { current: true };
  const instant = vi.fn((element: HTMLElement) => {
    element.scrollTop = 800;
  });
  const hook = renderHook(useChatScrollMotion, {
    initialProps: {
      scrollRef: { current: el },
      motionEnabled: false,
      enabled: true,
      isVisible: true,
      sessionId: "s",
      isNearBottomRef,
      isBlocked: () => false,
      instant,
    },
  });

  expect(observed).toBe(content);
  act(() => resize?.([], {} as ResizeObserver));

  expect(instant).toHaveBeenCalledWith(el);
  hook.unmount();
  expect(disconnected).toBe(true);
});

it("only pauses following for input that moves toward earlier transcript content", () => {
  const el = document.createElement("div");
  Object.defineProperties(el, {
    scrollHeight: { configurable: true, value: 1000 },
    clientHeight: { configurable: true, value: 200 },
    scrollTop: { configurable: true, value: 800 },
  });
  const isNearBottomRef = { current: true };
  const { unmount } = renderHook(useChatScrollMotion, {
    initialProps: {
      scrollRef: { current: el },
      motionEnabled: false,
      enabled: true,
      isVisible: true,
      sessionId: "s",
      isNearBottomRef,
      isBlocked: () => false,
      instant: vi.fn(),
    },
  });

  el.dispatchEvent(new WheelEvent("wheel", { deltaY: 120 }));
  el.dispatchEvent(new WheelEvent("wheel", { deltaY: 0 }));
  const zoomWheel = new WheelEvent("wheel", { deltaY: -120, ctrlKey: true });
  Object.defineProperty(zoomWheel, "ctrlKey", { value: true });
  el.dispatchEvent(zoomWheel);
  el.dispatchEvent(new KeyboardEvent("keydown", { key: "End", bubbles: true }));
  el.dispatchEvent(new KeyboardEvent("keydown", { key: "PageDown", bubbles: true }));
  expect(isNearBottomRef.current).toBe(true);
  const touchStart = new Event("touchstart");
  Object.defineProperty(touchStart, "touches", { value: [{ clientY: 100 }] });
  el.dispatchEvent(touchStart);
  const touchMoveDown = new Event("touchmove");
  Object.defineProperty(touchMoveDown, "touches", { value: [{ clientY: 80 }] });
  el.dispatchEvent(touchMoveDown);

  expect(isNearBottomRef.current).toBe(true);

  const touchEnd = new Event("touchend");
  Object.defineProperty(touchEnd, "touches", { value: [] });
  el.dispatchEvent(touchEnd);
  const touchStartAgain = new Event("touchstart");
  Object.defineProperty(touchStartAgain, "touches", { value: [{ clientY: 100 }] });
  el.dispatchEvent(touchStartAgain);
  const touchMoveUp = new Event("touchmove");
  Object.defineProperty(touchMoveUp, "touches", { value: [{ clientY: 112 }] });
  el.dispatchEvent(touchMoveUp);

  expect(isNearBottomRef.current).toBe(false);
  unmount();
});

function createResizeFixture(
  initial: {
    blocked?: boolean;
    nearBottom?: boolean;
    preserveLatestResponseOnResize?: boolean;
  } = {},
) {
  const el = document.createElement("div");
  const content = document.createElement("div");
  content.dataset.chatContent = "";
  el.append(content);
  Object.defineProperties(el, {
    scrollHeight: { configurable: true, value: 1000 },
    clientHeight: { configurable: true, value: 200 },
  });
  const isNearBottomRef = { current: initial.nearBottom ?? true };
  let blocked = initial.blocked ?? false;
  const instant = vi.fn((element: HTMLElement) => {
    element.scrollTop = 800;
  });
  const scrollRef = { current: el };
  const options = {
    scrollRef,
    motionEnabled: false,
    enabled: true,
    isVisible: true,
    sessionId: "s",
    isNearBottomRef,
    preserveLatestResponseOnResize: initial.preserveLatestResponseOnResize ?? false,
    isBlocked: () => blocked,
    instant,
  };
  return {
    el,
    isNearBottomRef,
    instant,
    options,
    setBlocked: (next: boolean) => {
      blocked = next;
    },
  };
}

it("drops a queued resize follow when the reader pauses before returning to the bottom", () => {
  const fixture = createResizeFixture({ nearBottom: false });
  const hook = renderHook(useChatScrollMotion, { initialProps: fixture.options });
  act(() => hook.result.current.requestResizeFollow());
  expect(fixture.instant).not.toHaveBeenCalled();
  fixture.isNearBottomRef.current = true;
  hook.rerender(fixture.options);
  expect(fixture.instant).not.toHaveBeenCalled();
  act(() => hook.result.current.requestResizeFollow());
  expect(fixture.instant).toHaveBeenCalledTimes(1);
  hook.unmount();
});

it("retains a resize follow while loading blocks following and applies it on release", () => {
  const fixture = createResizeFixture({ blocked: true });
  const hook = renderHook(useChatScrollMotion, { initialProps: fixture.options });
  act(() => hook.result.current.requestResizeFollow());
  expect(fixture.instant).not.toHaveBeenCalled();
  fixture.setBlocked(false);
  hook.rerender(fixture.options);
  expect(fixture.instant).toHaveBeenCalledTimes(1);
  hook.unmount();
});

it("keeps response position instead of following the bottom during a mobile keyboard resize", () => {
  const fixture = createResizeFixture({ preserveLatestResponseOnResize: true });
  const hook = renderHook(useChatScrollMotion, { initialProps: fixture.options });
  act(() => hook.result.current.requestResizeFollow());
  expect(fixture.instant).not.toHaveBeenCalled();
  hook.unmount();
});

it("inspection interrupts queued resize follow and releases anchoring at the bottom", () => {
  const fixture = createResizeFixture({ blocked: true });
  const hook = renderHook(useChatScrollMotion, { initialProps: fixture.options });
  act(() => hook.result.current.requestResizeFollow());
  act(() => hook.result.current.pauseForInspection());
  expect(fixture.el.style.overflowAnchor).toBe("none");
  expect(fixture.isNearBottomRef.current).toBe(false);
  fixture.setBlocked(false);
  hook.rerender(fixture.options);
  act(() => hook.result.current.requestResizeFollow());
  expect(fixture.instant).not.toHaveBeenCalled();
  hook.rerender({ ...fixture.options, enabled: false });
  hook.rerender(fixture.options);
  act(() => hook.result.current.requestResizeFollow());
  expect(fixture.instant).not.toHaveBeenCalled();
  expect(fixture.isNearBottomRef.current).toBe(false);
  fixture.el.scrollTop = 800;
  act(() => fixture.el.dispatchEvent(new Event("scroll")));
  expect(fixture.el.style.getPropertyValue("overflow-anchor")).toBe("");
  expect(fixture.isNearBottomRef.current).toBe(true);
  act(() => hook.result.current.pauseForInspection());
  hook.rerender({ ...fixture.options, sessionId: "replacement" });
  expect(fixture.el.style.getPropertyValue("overflow-anchor")).toBe("");
  expect(hook.result.current.userReading.current).toBe(false);
});

it("does not release inspection on a fitting placeholder before the first output arrives", () => {
  let resize!: ResizeObserverCallback;
  vi.stubGlobal(
    "ResizeObserver",
    class {
      constructor(cb: ResizeObserverCallback) {
        resize = cb;
      }
      observe() {}
      disconnect() {}
    },
  );
  const fixture = createResizeFixture();
  const hook = renderHook(useChatScrollMotion, { initialProps: fixture.options });
  const placeholder = document.createElement("div");
  placeholder.dataset.pendingActivityOutput = "";
  fixture.el.append(placeholder);
  fixture.el.scrollTop = 800;
  act(() => hook.result.current.pauseForInspection());
  act(() => resize([], {} as ResizeObserver));
  placeholder.remove();
  Object.defineProperty(fixture.el, "scrollHeight", { value: 1500 });
  act(() => resize([], {} as ResizeObserver));
  expect(fixture.instant).not.toHaveBeenCalled();
  expect(fixture.isNearBottomRef.current).toBe(false);
});

it("resumes following when the first output replaces a same-height placeholder", async () => {
  const fixture = createResizeFixture();
  const hook = renderHook(useChatScrollMotion, { initialProps: fixture.options });
  const placeholder = document.createElement("div");
  placeholder.dataset.pendingActivityOutput = "";
  fixture.el.append(placeholder);
  fixture.el.scrollTop = 800;
  act(() => hook.result.current.pauseForInspection());
  await act(async () => {
    delete placeholder.dataset.pendingActivityOutput;
  });
  expect(fixture.isNearBottomRef.current).toBe(true);
});
