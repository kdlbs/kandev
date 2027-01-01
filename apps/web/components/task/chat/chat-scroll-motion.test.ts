import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { createChatScrollMotion, listenForScrollIntent } from "./chat-scroll-motion";
let frames: Map<number, FrameRequestCallback>;
let now: number;
function advance(ms = 16) {
  now += ms;
  const pending = [...frames.values()];
  frames.clear();
  pending.forEach((cb) => cb(now));
}
function fixture() {
  const el = document.createElement("div");
  let height = 1000;
  let clientHeight = 200;
  Object.defineProperties(el, {
    scrollHeight: { configurable: true, get: () => height },
    clientHeight: { configurable: true, get: () => clientHeight },
  });
  return {
    el,
    grow: (next: number) => {
      height = next;
    },
    setClientHeight: (next: number) => {
      clientHeight = next;
    },
  };
}
function scrollbarPointer(type: string, y: number): PointerEvent {
  const event = new MouseEvent(type, { bubbles: true, clientX: 215, clientY: y });
  Object.defineProperty(event, "pointerId", { value: 1 });
  return event as PointerEvent;
}
beforeEach(() => {
  frames = new Map();
  now = 0;
  let id = 0;
  vi.stubGlobal("requestAnimationFrame", (cb: FrameRequestCallback) => {
    frames.set(++id, cb);
    return id;
  });
  vi.stubGlobal("cancelAnimationFrame", (id: number) => frames.delete(id));
});
afterEach(() => vi.unstubAllGlobals());
// @covers AC-UI-CHAT-MOTION-003.1, AC-UI-CHAT-MOTION-003.2, AC-UI-CHAT-MOTION-003.4
describe("interruptible chat following", () => {
  it("defers geometry reads and coalesces requests into a single moving target", () => {
    const { el, grow } = fixture();
    const read = vi.spyOn(el, "scrollHeight", "get");
    const motion = createChatScrollMotion(el, () => true, vi.fn());
    motion.request();
    motion.request();
    expect(read).not.toHaveBeenCalled();
    expect(frames.size).toBe(1);
    advance();
    advance();
    expect(el.scrollTop).toBeGreaterThan(0);
    expect(el.scrollTop).toBeLessThan(800);
    grow(1400);
    motion.request();
    expect(frames.size).toBe(1);
    for (let i = 0; i < 20; i++) advance();
    expect(el.scrollTop).toBe(1200);
    expect(frames.size).toBe(0);
    expect(motion.isRunning()).toBe(false);
    motion.dispose();
  });
});
describe("continuous growth and content interactions", () => {
  it("keeps moving when content grows on every frame", () => {
    const { el, grow } = fixture();
    const motion = createChatScrollMotion(el, () => true, vi.fn());
    motion.request();
    advance();
    for (let i = 1; i <= 30; i++) {
      const previous = el.scrollTop;
      grow(1000 + i * 10);
      motion.request();
      advance();
      expect(el.scrollTop).toBeGreaterThan(previous);
      expect(frames.size).toBe(1);
    }
    advance(180);
    expect(el.scrollTop).toBe(1100);
    expect(frames.size).toBe(0);
    motion.dispose();
  });
  it("keeps following after ordinary content clicks", () => {
    const { el } = fixture();
    const button = document.createElement("button");
    el.append(button);
    const interrupt = vi.fn();
    const motion = createChatScrollMotion(el, () => true, interrupt);
    motion.request();
    button.dispatchEvent(new MouseEvent("pointerdown", { bubbles: true }));
    el.dispatchEvent(new MouseEvent("pointerdown"));
    expect(interrupt).not.toHaveBeenCalled();
    advance();
    advance();
    expect(el.scrollTop).toBeGreaterThan(0);
    motion.dispose();
  });
  it("yields to upward scrollbar navigation but preserves a downward drag", () => {
    const { el } = fixture();
    Object.defineProperties(el, {
      clientWidth: { value: 200 },
      offsetWidth: { value: 216 },
      scrollTop: { configurable: true, value: 300 },
    });
    vi.spyOn(el, "getBoundingClientRect").mockReturnValue({
      left: 10,
      right: 226,
      top: 20,
      bottom: 220,
    } as DOMRect);
    const interrupt = vi.fn();
    const motion = createChatScrollMotion(el, () => true, interrupt);
    motion.request();
    el.dispatchEvent(scrollbarPointer("pointerdown", 60));
    expect(interrupt).toHaveBeenCalledOnce();
    expect(frames.size).toBe(0);

    el.dispatchEvent(scrollbarPointer("pointerdown", 140));
    expect(interrupt).toHaveBeenCalledOnce();

    el.dispatchEvent(scrollbarPointer("pointerdown", 100));
    el.dispatchEvent(scrollbarPointer("pointermove", 110));
    expect(interrupt).toHaveBeenCalledOnce();
    el.dispatchEvent(scrollbarPointer("pointerup", 110));

    el.dispatchEvent(scrollbarPointer("pointerdown", 100));
    el.dispatchEvent(scrollbarPointer("pointermove", 90));
    expect(interrupt).toHaveBeenCalledTimes(2);
    motion.dispose();
    el.dispatchEvent(scrollbarPointer("pointerdown", 60));
    expect(interrupt).toHaveBeenCalledTimes(2);
  });
});
// @covers AC-UI-CHAT-MOTION-003.1
describe("bounded scroll settlement", () => {
  it.each([-0.75, 0.75])(
    "settles when the browser returns a fractional position %s px from the target",
    (offset) => {
      const { el } = fixture();
      let top = 0;
      Object.defineProperty(el, "scrollTop", {
        configurable: true,
        get: () => top,
        set: (value: number) => {
          top = value >= 800 ? 800 + offset : value;
        },
      });
      const read = vi.spyOn(el, "scrollHeight", "get");
      const motion = createChatScrollMotion(el, () => true, vi.fn());
      motion.request();
      for (let i = 0; i < 20; i++) advance();

      expect(Math.abs(el.scrollTop - 800)).toBeLessThan(1);
      expect(frames.size).toBe(0);
      expect(motion.isRunning()).toBe(false);
      const readsAfterSettlement = read.mock.calls.length;
      for (let i = 0; i < 10; i++) advance();
      expect(read).toHaveBeenCalledTimes(readsAfterSettlement);
      motion.dispose();
    },
  );

  it("stops after the interpolation deadline when the browser clamps the target", () => {
    const { el } = fixture();
    let top = 0;
    Object.defineProperty(el, "scrollTop", {
      configurable: true,
      get: () => top,
      set: (value: number) => {
        top = Math.min(value, 650);
      },
    });
    const read = vi.spyOn(el, "scrollHeight", "get");
    const motion = createChatScrollMotion(el, () => true, vi.fn());
    motion.request();
    advance();
    advance(180);

    expect(el.scrollTop).toBe(650);
    expect(frames.size).toBe(0);
    expect(motion.isRunning()).toBe(false);
    const readsAfterSettlement = read.mock.calls.length;
    for (let i = 0; i < 10; i++) advance();
    expect(read).toHaveBeenCalledTimes(readsAfterSettlement);
    motion.dispose();
  });

  it("restarts following after rounded settlement when content grows", () => {
    const { el, grow } = fixture();
    let top = 0;
    Object.defineProperty(el, "scrollTop", {
      configurable: true,
      get: () => top,
      set: (value: number) => {
        top = value === 800 ? 800.75 : value;
      },
    });
    const motion = createChatScrollMotion(el, () => true, vi.fn());
    motion.request();
    advance();
    advance(180);

    expect(el.scrollTop).toBe(800.75);
    expect(frames.size).toBe(0);
    grow(1200);
    motion.request();
    expect(frames.size).toBe(1);
    advance();
    advance(180);

    expect(el.scrollTop).toBe(1000);
    expect(frames.size).toBe(0);
    motion.dispose();
  });
});
describe("scroll ownership", () => {
  it.each(["wheel", "keydown"])("yields to %s and removes listeners on disposal", (type) => {
    const { el } = fixture();
    const interrupt = vi.fn();
    const motion = createChatScrollMotion(el, () => true, interrupt);
    motion.request();
    advance();
    advance();
    const top = el.scrollTop;
    el.dispatchEvent(
      type === "keydown"
        ? new KeyboardEvent(type, { key: "PageUp" })
        : new WheelEvent(type, { deltaY: -80 }),
    );
    advance();
    expect(el.scrollTop).toBe(top);
    expect(frames.size).toBe(0);
    expect(interrupt).toHaveBeenCalledTimes(1);
    motion.dispose();
    el.dispatchEvent(new Event("wheel"));
    expect(interrupt).toHaveBeenCalledTimes(1);
  });
  it("does not treat typing as a scroll gesture", () => {
    const { el } = fixture();
    const interrupt = vi.fn();
    const motion = createChatScrollMotion(el, () => true, interrupt);
    motion.request();
    el.dispatchEvent(new KeyboardEvent("keydown", { key: "a" }));
    expect(interrupt).not.toHaveBeenCalled();
    expect(frames.size).toBe(1);
    motion.dispose();
  });
  it("cancels before writing when ownership changes", () => {
    const { el } = fixture();
    let allowed = true;
    const motion = createChatScrollMotion(el, () => allowed, vi.fn());
    motion.request();
    advance();
    allowed = false;
    const top = el.scrollTop;
    advance();
    expect(el.scrollTop).toBe(top);
    expect(frames.size).toBe(0);
    motion.dispose();
  });
});

describe("touch scroll intent", () => {
  it("ignores taps and small finger jitter but yields to a drag", () => {
    const { el } = fixture();
    const interrupt = vi.fn();
    const motion = createChatScrollMotion(el, () => true, interrupt);
    const touch = (type: string, y: number) =>
      el.dispatchEvent(new TouchEvent(type, { touches: [{ clientY: y } as Touch] }));
    motion.request();
    touch("touchstart", 100);
    touch("touchmove", 102);
    el.dispatchEvent(new TouchEvent("touchend"));
    expect(interrupt).not.toHaveBeenCalled();
    expect(frames.size).toBe(1);
    touch("touchstart", 100);
    touch("touchmove", 112);
    expect(interrupt).toHaveBeenCalledOnce();
    expect(frames.size).toBe(0);
    touch("touchmove", 130);
    expect(interrupt).toHaveBeenCalledOnce();
    motion.dispose();
    touch("touchstart", 100);
    touch("touchmove", 130);
    expect(interrupt).toHaveBeenCalledOnce();
  });
});

describe("keyboard control ownership", () => {
  it.each(["button", "input", "select", "textarea", "a", "editable", "role-button"])(
    "keeps following when a %s handles a scroll key",
    (kind) => {
      const { el } = fixture();
      const control = document.createElement(
        kind === "editable" || kind === "role-button" ? "div" : kind,
      );
      if (kind === "editable") control.setAttribute("contenteditable", "true");
      if (kind === "role-button") control.setAttribute("role", "button");
      if (kind === "a") control.setAttribute("href", "#target");
      const target = document.createElement("span");
      control.append(target);
      el.append(control);
      const interrupt = vi.fn();
      const motion = createChatScrollMotion(el, () => true, interrupt);
      motion.request();
      target.dispatchEvent(new KeyboardEvent("keydown", { key: " ", bubbles: true }));
      expect(interrupt).not.toHaveBeenCalled();
      expect(motion.isRunning()).toBe(true);
      el.dispatchEvent(new KeyboardEvent("keydown", { key: "PageUp" }));
      expect(interrupt).toHaveBeenCalledOnce();
      motion.dispose();
    },
  );
});

it("leaves a prevented scroll key with its existing handler", () => {
  const { el } = fixture();
  const interrupt = vi.fn();
  const motion = createChatScrollMotion(el, () => true, interrupt);
  motion.request();
  const event = new KeyboardEvent("keydown", { key: "PageUp", cancelable: true });
  event.preventDefault();
  el.dispatchEvent(event);
  expect(interrupt).not.toHaveBeenCalled();
  expect(motion.isRunning()).toBe(true);
  motion.dispose();
});

function nestedScrollFixture(options: { motionEnabled: boolean; transcriptScrollTop?: number }) {
  const { el, setClientHeight } = fixture();
  el.scrollTop = options.transcriptScrollTop ?? 0;
  document.body.append(el);
  const inner = document.createElement("div");
  const content = document.createElement("span");
  inner.append(content);
  el.append(inner);
  const state = {
    scrollTop: 120,
    scrollHeight: 600,
    clientHeight: 200,
    overscroll: "auto",
  };
  inner.style.overflowY = "auto";
  Object.defineProperties(inner, {
    scrollTop: {
      configurable: true,
      get: () => state.scrollTop,
      set: (value: number) => {
        state.scrollTop = Math.max(0, Math.min(value, state.scrollHeight - state.clientHeight));
      },
    },
    scrollHeight: { configurable: true, get: () => state.scrollHeight },
    clientHeight: { configurable: true, get: () => state.clientHeight },
  });
  const interrupt = vi.fn();
  if (options.motionEnabled) {
    const motion = createChatScrollMotion(el, () => true, interrupt);
    motion.request();
    return {
      el,
      inner,
      content,
      state,
      interrupt,
      setClientHeight,
      isFollowing: () => motion.isRunning(),
      dispose: () => {
        motion.dispose();
        el.remove();
      },
    };
  }
  const removeListeners = listenForScrollIntent(el, interrupt);
  return {
    el,
    inner,
    content,
    state,
    interrupt,
    setClientHeight,
    isFollowing: () => interrupt.mock.calls.length === 0,
    dispose: () => {
      removeListeners();
      el.remove();
    },
  };
}

function setOverscrollBehavior(element: HTMLElement, value: string) {
  element.style.setProperty("overscroll-behavior-y", value);
  Object.defineProperty(element, "overscrollBehaviorY", { configurable: true, value });
  const original = window.getComputedStyle.bind(window);
  const spy = vi.spyOn(window, "getComputedStyle").mockImplementation((target, pseudo) => {
    const style = original(target, pseudo);
    if (target === element) {
      return new Proxy(style, {
        get: (object, property) => {
          if (property === "overscrollBehaviorY" || property === "overscrollBehavior") {
            return value;
          }
          return Reflect.get(object, property);
        },
      });
    }
    return style;
  });
  return () => spy.mockRestore();
}

describe("nested transcript wheel input — inner-input", () => {
  it.each([true, false])(
    "keeps follow state while a nested scrollable consumes upward wheel input (motion=%s)",
    (motionEnabled) => {
      const fixture = nestedScrollFixture({ motionEnabled, transcriptScrollTop: 800 });
      try {
        fixture.content.dispatchEvent(
          new WheelEvent("wheel", { deltaY: -80, bubbles: true, cancelable: true }),
        );
        expect(fixture.interrupt).not.toHaveBeenCalled();
        expect(fixture.isFollowing()).toBe(true);

        fixture.state.scrollTop = 0;
        fixture.content.dispatchEvent(new WheelEvent("wheel", { deltaY: -80, bubbles: true }));
        expect(fixture.interrupt).not.toHaveBeenCalled();
        fixture.el.scrollTop = 720;
        fixture.content.dispatchEvent(new WheelEvent("wheel", { deltaY: -80, bubbles: true }));
        expect(fixture.interrupt).toHaveBeenCalledOnce();
        expect(fixture.isFollowing()).toBe(false);
      } finally {
        fixture.dispose();
      }
    },
  );

  it.each([true, false])(
    "preserves follow when a passive wheel observes the nested surface at its top after consuming the final step (motion=%s)",
    async (motionEnabled) => {
      const fixture = nestedScrollFixture({ motionEnabled, transcriptScrollTop: 700 });
      try {
        fixture.state.scrollTop = 0;
        fixture.inner.dispatchEvent(new Event("scroll"));
        fixture.content.dispatchEvent(
          new WheelEvent("wheel", { deltaY: -60, bubbles: true, cancelable: true }),
        );
        expect(fixture.interrupt).not.toHaveBeenCalled();
        advance();
        advance();
        expect(fixture.interrupt).not.toHaveBeenCalled();
        await new Promise((resolve) => setTimeout(resolve, 150));
        expect(fixture.interrupt).not.toHaveBeenCalled();
        expect(fixture.isFollowing()).toBe(true);
      } finally {
        fixture.dispose();
      }
    },
  );

  it.each([true, false])(
    "pauses when the chained transcript scroll arrives after an edge wheel (motion=%s)",
    (motionEnabled) => {
      const fixture = nestedScrollFixture({ motionEnabled, transcriptScrollTop: 800 });
      try {
        fixture.state.scrollTop = 0;
        fixture.content.dispatchEvent(new WheelEvent("wheel", { deltaY: -80, bubbles: true }));
        expect(fixture.interrupt).not.toHaveBeenCalled();
        fixture.el.scrollTop = 720;
        fixture.el.dispatchEvent(new Event("scroll"));
        expect(fixture.interrupt).toHaveBeenCalledOnce();
        expect(fixture.isFollowing()).toBe(false);
      } finally {
        fixture.dispose();
      }
    },
  );

  it("respects contained overscroll at the nested boundary", () => {
    const fixture = nestedScrollFixture({ motionEnabled: false });
    const restore = setOverscrollBehavior(fixture.inner, "contain");
    try {
      fixture.state.scrollTop = 0;
      fixture.content.dispatchEvent(new WheelEvent("wheel", { deltaY: -80, bubbles: true }));
      expect(fixture.interrupt).not.toHaveBeenCalled();
      expect(fixture.isFollowing()).toBe(true);
    } finally {
      restore();
      fixture.dispose();
    }
  });
});

describe("nested transcript edge movement — inner-input", () => {
  it("pauses when a follow frame moves the transcript before an upward chained scroll", () => {
    const fixture = nestedScrollFixture({ motionEnabled: true, transcriptScrollTop: 700 });
    try {
      fixture.state.scrollTop = 0;
      fixture.content.dispatchEvent(new WheelEvent("wheel", { deltaY: -60, bubbles: true }));
      expect(fixture.interrupt).not.toHaveBeenCalled();
      advance();
      advance();
      const followedTop = fixture.el.scrollTop;
      expect(followedTop).toBeGreaterThan(700);
      fixture.el.scrollTop = 700 + (followedTop - 700) / 2;
      fixture.el.dispatchEvent(new Event("scroll"));
      expect(fixture.interrupt).toHaveBeenCalledOnce();
      expect(fixture.isFollowing()).toBe(false);
    } finally {
      fixture.dispose();
    }
  });

  it("ignores a layout clamp at the nested edge until the transcript actually moves up", async () => {
    const fixture = nestedScrollFixture({ motionEnabled: false, transcriptScrollTop: 800 });
    try {
      fixture.state.scrollTop = 0;
      fixture.content.dispatchEvent(new WheelEvent("wheel", { deltaY: -60, bubbles: true }));
      expect(fixture.interrupt).not.toHaveBeenCalled();
      fixture.setClientHeight(250);
      fixture.el.scrollTop = 750;
      fixture.el.dispatchEvent(new Event("scroll"));
      expect(fixture.interrupt).not.toHaveBeenCalled();
      await new Promise((resolve) => setTimeout(resolve, 150));
      expect(fixture.interrupt).not.toHaveBeenCalled();
    } finally {
      fixture.dispose();
    }
  });
});

describe("nested transcript touch input — inner-input", () => {
  it.each([true, false])(
    "re-evaluates each touch move and pauses once the chained transcript moves at the nested edge (motion=%s)",
    (motionEnabled) => {
      const fixture = nestedScrollFixture({ motionEnabled, transcriptScrollTop: 800 });
      try {
        const touch = (type: "touchstart" | "touchmove" | "touchend", y: number) => {
          const event = new Event(type, { bubbles: true }) as TouchEvent;
          Object.defineProperty(event, "touches", {
            value: type === "touchend" ? [] : [{ clientY: y, target: fixture.content }],
          });
          fixture.content.dispatchEvent(event);
        };
        touch("touchstart", 100);
        touch("touchmove", 120);
        expect(fixture.interrupt).not.toHaveBeenCalled();
        fixture.state.scrollTop = 0;
        touch("touchmove", 140);
        expect(fixture.interrupt).not.toHaveBeenCalled();
        fixture.el.scrollTop = 740;
        fixture.el.dispatchEvent(new Event("scroll"));
        expect(fixture.interrupt).toHaveBeenCalledOnce();
        expect(fixture.isFollowing()).toBe(false);
      } finally {
        fixture.dispose();
      }
    },
  );

  it("keeps follow while a containing nested boundary blocks chained touch input", () => {
    const fixture = nestedScrollFixture({ motionEnabled: false });
    const restore = setOverscrollBehavior(fixture.inner, "contain");
    try {
      fixture.state.scrollTop = 0;
      const touch = (type: "touchstart" | "touchmove", y: number) => {
        const event = new Event(type, { bubbles: true }) as TouchEvent;
        Object.defineProperty(event, "touches", { value: [{ clientY: y }] });
        fixture.content.dispatchEvent(event);
      };
      touch("touchstart", 100);
      touch("touchmove", 130);
      touch("touchmove", 200);
      expect(fixture.interrupt).not.toHaveBeenCalled();
      expect(fixture.isFollowing()).toBe(true);
    } finally {
      restore();
      fixture.dispose();
    }
  });

  it("ignores non-scrollable descendants and targets the transcript normally", () => {
    const fixture = nestedScrollFixture({ motionEnabled: false });
    try {
      const plain = document.createElement("span");
      fixture.el.append(plain);
      plain.dispatchEvent(new WheelEvent("wheel", { deltaY: -80, bubbles: true }));
      expect(fixture.interrupt).toHaveBeenCalledOnce();
    } finally {
      fixture.dispose();
    }
  });
});
