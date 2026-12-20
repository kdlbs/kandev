import { describe, it, expect, beforeEach, afterEach } from "vitest";
import { renderHook, act } from "@testing-library/react";
import {
  isVisualViewportKeyboardOpen,
  resolveVisualViewportPosition,
  useVisualViewportOffset,
} from "./use-visual-viewport-offset";

class MockVisualViewport extends EventTarget {
  height = 800;
  width = 400;
  offsetTop = 0;
  offsetLeft = 0;
  pageLeft = 0;
  pageTop = 0;
  scale = 1;
}

function setInnerHeight(h: number) {
  Object.defineProperty(window, "innerHeight", { configurable: true, value: h, writable: true });
}

function installViewport(height: number) {
  const originalVV = window.visualViewport ?? undefined;
  const viewport = new MockVisualViewport();
  Object.defineProperty(window, "visualViewport", {
    configurable: true,
    value: viewport,
    writable: true,
  });
  setInnerHeight(height);
  return {
    viewport,
    restore: () =>
      Object.defineProperty(window, "visualViewport", {
        configurable: true,
        value: originalVV,
        writable: true,
      }),
  };
}

describe("useVisualViewportOffset geometry", () => {
  let vv: MockVisualViewport;
  let restoreViewport = () => {};

  beforeEach(() => {
    const mock = installViewport(800);
    vv = mock.viewport;
    restoreViewport = mock.restore;
  });

  afterEach(() => restoreViewport());

  it("identifies a keyboard overlay using the same zoom-aware threshold as the layout hook", () => {
    expect(isVisualViewportKeyboardOpen(727, 415, 1)).toBe(true);
    expect(isVisualViewportKeyboardOpen(800, 400, 2)).toBe(false);
    expect(isVisualViewportKeyboardOpen(800, 720, 1)).toBe(false);
  });

  it("returns zero offset when no keyboard is open", () => {
    const { result } = renderHook(() => useVisualViewportOffset());
    expect(result.current.bottomOffset).toBe(0);
    expect(result.current.keyboardOpen).toBe(false);
    expect(result.current.viewportBottom).toBe(800);
    expect(result.current.viewportTop).toBe(0);
    expect(result.current.viewportHeight).toBe(800);
  });

  it("reports keyboard offset when visualViewport shrinks", () => {
    const { result } = renderHook(() => useVisualViewportOffset());

    act(() => {
      vv.height = 500;
      vv.dispatchEvent(new Event("resize"));
    });

    expect(result.current.bottomOffset).toBe(300);
    expect(result.current.keyboardOpen).toBe(true);
    expect(result.current.viewportBottom).toBe(500);
    expect(result.current.viewportTop).toBe(0);
    expect(result.current.viewportHeight).toBe(500);
  });

  it("viewportBottom tracks offsetTop + height for top-anchored positioning", () => {
    const { result } = renderHook(() => useVisualViewportOffset());
    act(() => {
      vv.height = 600;
      vv.offsetTop = 50;
      vv.dispatchEvent(new Event("resize"));
    });
    expect(result.current.viewportBottom).toBe(650);
    expect(result.current.viewportTop).toBe(50);
    expect(result.current.viewportHeight).toBe(600);
  });

  it("accounts for offsetTop", () => {
    const { result } = renderHook(() => useVisualViewportOffset());

    act(() => {
      vv.height = 600;
      vv.offsetTop = 50;
      vv.dispatchEvent(new Event("resize"));
    });

    // 800 - 600 - 50 = 150
    expect(result.current.bottomOffset).toBe(150);
    expect(result.current.keyboardOpen).toBe(true);
  });

  it("stays below the keyboard-open threshold for small offsets", () => {
    const { result } = renderHook(() => useVisualViewportOffset());

    act(() => {
      vv.height = 750; // 50px offset, under 80 threshold
      vv.dispatchEvent(new Event("resize"));
    });

    expect(result.current.bottomOffset).toBe(50);
    expect(result.current.keyboardOpen).toBe(false);
  });
});

describe("useVisualViewportOffset lifecycle", () => {
  let vv: MockVisualViewport;
  let restoreViewport = () => {};

  beforeEach(() => {
    const mock = installViewport(800);
    vv = mock.viewport;
    restoreViewport = mock.restore;
  });

  afterEach(() => restoreViewport());

  it("does not treat pinch zoom as an open keyboard", () => {
    const { result } = renderHook(() => useVisualViewportOffset());

    act(() => {
      vv.scale = 2;
      vv.height = 400;
      vv.dispatchEvent(new Event("resize"));
    });

    expect(result.current.keyboardOpen).toBe(false);
  });

  it("stops updating after unmount", () => {
    const { result, unmount } = renderHook(() => useVisualViewportOffset());
    unmount();

    act(() => {
      vv.height = 400;
      vv.dispatchEvent(new Event("resize"));
    });

    expect(result.current.bottomOffset).toBe(0);
  });

  it("returns zeros when visualViewport is unavailable", () => {
    Object.defineProperty(window, "visualViewport", {
      configurable: true,
      value: undefined,
      writable: true,
    });
    const { result } = renderHook(() => useVisualViewportOffset());
    expect(result.current.bottomOffset).toBe(0);
    expect(result.current.keyboardOpen).toBe(false);
    expect(result.current.viewportBottom).toBe(0);
    expect(result.current.viewportTop).toBe(0);
    expect(result.current.viewportHeight).toBe(0);
  });
});

describe("visual viewport panning", () => {
  let vv: MockVisualViewport;
  let restoreViewport = () => {};

  beforeEach(() => {
    const mock = installViewport(740);
    vv = mock.viewport;
    restoreViewport = mock.restore;
  });

  afterEach(() => restoreViewport());

  it("keeps keyboard state when the viewport is panned above the layout viewport", () => {
    const { result } = renderHook(() => useVisualViewportOffset());
    act(() => {
      vv.height = 330;
      vv.offsetTop = 380;
      vv.dispatchEvent(new Event("resize"));
    });
    expect(result.current.bottomOffset).toBe(30);
    expect(result.current.keyboardOpen).toBe(true);
    expect(result.current.viewportTop).toBe(380);
    expect(result.current.viewportBottom).toBe(710);
  });
});

describe("resolveVisualViewportPosition", () => {
  it("anchors a bar above the visual viewport when the keyboard is open", () => {
    expect(
      resolveVisualViewportPosition({
        keyboardOpen: true,
        viewportBottom: 650,
        barHeight: 56,
        baseBottomOffset: "3.25rem",
      }),
    ).toEqual({ top: "594px", bottom: "auto" });
  });

  it("uses the safe-area-aware base offset when the keyboard is closed", () => {
    expect(
      resolveVisualViewportPosition({
        keyboardOpen: false,
        viewportBottom: 650,
        barHeight: 56,
        baseBottomOffset: "3.25rem",
      }),
    ).toEqual({ bottom: "calc(3.25rem + env(safe-area-inset-bottom, 0px))" });
  });
});
