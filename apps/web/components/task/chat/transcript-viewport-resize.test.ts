import { act, cleanup, renderHook } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { useTranscriptViewportResize } from "./transcript-viewport-resize";

const LATEST_RESPONSE_SELECTOR = "[data-message-id='latest']";
const VISUAL_VIEWPORT_PROPERTY = "visualViewport";
const SCROLL_EVENT = "scroll";
const observers = new Set<() => void>();
let visualViewportDescriptor: PropertyDescriptor | undefined;
beforeEach(() => {
  visualViewportDescriptor = Object.getOwnPropertyDescriptor(window, VISUAL_VIEWPORT_PROPERTY);
  vi.stubGlobal(
    "ResizeObserver",
    class {
      constructor(private callback: () => void) {}
      observe() {
        observers.add(this.callback);
      }
      disconnect() {
        observers.delete(this.callback);
      }
    },
  );
});
afterEach(() => {
  cleanup();
  vi.restoreAllMocks();
  vi.unstubAllGlobals();
  if (visualViewportDescriptor) {
    Object.defineProperty(window, VISUAL_VIEWPORT_PROPERTY, visualViewportDescriptor);
  } else {
    Reflect.deleteProperty(window, VISUAL_VIEWPORT_PROPERTY);
  }
  observers.clear();
});

function setup(
  options: {
    enabled?: boolean;
    pending?: boolean;
    locked?: boolean;
    visible?: boolean;
    requestFollow?: () => void;
    preserveLatestResponseOnResize?: boolean;
    latestResponse?: boolean;
  } = {},
) {
  const element = document.createElement("div");
  const size = {
    width: 360,
    height: 500,
    content: 2000,
    latestResponseContentTop: 1960,
    latestResponseHeight: 20,
  };
  Object.defineProperties(element, {
    clientHeight: { get: () => size.height },
    clientWidth: { get: () => size.width },
    scrollHeight: { get: () => size.content },
  });
  element.getBoundingClientRect = () => new DOMRect(0, 100, size.width, size.height);
  element.scrollTop = 1500;
  if (options.latestResponse) {
    const response = document.createElement("div");
    response.dataset.agentMessageBody = "";
    response.dataset.messageId = "latest";
    response.getBoundingClientRect = () =>
      new DOMRect(
        0,
        100 + size.latestResponseContentTop - element.scrollTop,
        size.width,
        size.latestResponseHeight,
      );
    element.appendChild(response);
  }
  const hook = renderHook(
    (props) =>
      useTranscriptViewportResize({
        scrollRef: { current: element },
        sessionId: "a",
        enabled: props.enabled ?? true,
        isVisible: props.visible ?? true,
        initialPlacementPending: props.pending ?? false,
        isProgrammaticScrollLocked: () => props.locked ?? false,
        requestFollow: props.requestFollow,
        preserveLatestResponseOnResize: props.preserveLatestResponseOnResize,
      }),
    { initialProps: options },
  );
  return {
    ...hook,
    element,
    size,
    resize: () => act(() => observers.forEach((publish) => publish())),
  };
}

describe("native transcript viewport allocation", () => {
  // @covers AC-UI-THREADS-DECK-005.6
  it("follows the bottom when composer disclosure shrinks the viewport", () => {
    const { element, size, resize } = setup();
    size.height = 300;
    resize();
    expect(element.scrollTop).toBe(1700);
  });

  it("keeps the prior bottom snapshot across a resize-generated scroll event", () => {
    const { element, size, resize } = setup();
    size.height = 300;
    element.dispatchEvent(new Event(SCROLL_EVENT));
    resize();
    expect(element.scrollTop).toBe(1700);
  });

  it("preserves the reader after a real scroll into history", () => {
    const { element, size, resize } = setup();
    element.scrollTop = 600;
    element.dispatchEvent(new Event(SCROLL_EVENT));
    size.height = 300;
    resize();
    expect(element.scrollTop).toBe(600);
    size.height = 500;
    resize();
    expect(element.scrollTop).toBe(600);
  });

  it.each([{ enabled: false }, { pending: true }, { locked: true }, { visible: false }])(
    "respects frozen, initial placement, programmatic navigation, and hidden ownership: %j",
    (options) => {
      const { element, size, resize } = setup(options);
      size.height = 300;
      resize();
      expect(element.scrollTop).toBe(1500);
    },
  );

  it("requests follow on a height change observed at the bottom", () => {
    const requestFollow = vi.fn();
    const { size, resize } = setup({ requestFollow });
    size.height = 300;
    resize();
    expect(requestFollow).toHaveBeenCalledOnce();
  });

  it("keeps response reading position when mobile keyboard space resizes the transcript", () => {
    const requestFollow = vi.fn();
    const { element, size, resize } = setup({
      requestFollow,
      preserveLatestResponseOnResize: true,
    });
    size.height = 300;
    resize();
    expect(requestFollow).not.toHaveBeenCalled();
    expect(element.scrollTop).toBe(1500);
  });
});

describe("latest response viewport preservation", () => {
  it("keeps the pre-keyboard reading snapshot when the first frame precedes transcript reflow", () => {
    const frames: FrameRequestCallback[] = [];
    vi.spyOn(window, "requestAnimationFrame").mockImplementation((callback) => {
      frames.push(callback);
      return frames.length;
    });
    const viewport = new EventTarget() as VisualViewport;
    Object.defineProperties(viewport, {
      height: { configurable: true, writable: true, value: window.innerHeight },
      offsetTop: { configurable: true, writable: true, value: 0 },
      scale: { configurable: true, writable: true, value: 1 },
    });
    Object.defineProperty(window, VISUAL_VIEWPORT_PROPERTY, {
      configurable: true,
      value: viewport,
    });
    const { element, size, resize, rerender } = setup({ latestResponse: true });
    size.latestResponseContentTop = 1990;
    element.scrollTop = 1520;
    const response = element.querySelector<HTMLElement>(LATEST_RESPONSE_SELECTOR)!;
    expect(response.getBoundingClientRect().top).toBeGreaterThanOrEqual(
      element.getBoundingClientRect().top,
    );

    Object.defineProperty(viewport, "height", { configurable: true, value: 350 });
    act(() => viewport.dispatchEvent(new Event("resize")));
    act(() => frames.shift()?.(0));

    size.height = 300;
    element.scrollTop = 1700;
    rerender({ latestResponse: true, preserveLatestResponseOnResize: true });
    resize();

    expect(element.scrollTop).toBe(1710);
    expect(response.getBoundingClientRect().bottom).toBeLessThanOrEqual(
      element.getBoundingClientRect().bottom,
    );
  });

  it("keeps a visible latest response inside the transcript as the keyboard changes its height", () => {
    const { element, size, resize } = setup({
      preserveLatestResponseOnResize: true,
      latestResponse: true,
    });
    const response = element.querySelector<HTMLElement>(LATEST_RESPONSE_SELECTOR)!;

    size.height = 300;
    resize();
    expect(element.scrollTop).toBe(1680);
    expect(response.getBoundingClientRect().bottom).toBeLessThanOrEqual(
      element.getBoundingClientRect().bottom,
    );

    size.height = 500;
    resize();
    expect(response.getBoundingClientRect().top).toBeGreaterThanOrEqual(
      element.getBoundingClientRect().top,
    );
    expect(response.getBoundingClientRect().bottom).toBeLessThanOrEqual(
      element.getBoundingClientRect().bottom,
    );
  });
});

describe("latest response viewport ownership", () => {
  it("preserves a visible latest response when auto-scroll is disabled", () => {
    const { element, size, resize } = setup({
      enabled: false,
      preserveLatestResponseOnResize: true,
      latestResponse: true,
    });
    const response = element.querySelector<HTMLElement>(LATEST_RESPONSE_SELECTOR)!;

    size.height = 300;
    resize();

    expect(element.scrollTop).toBe(1680);
    expect(response.getBoundingClientRect().bottom).toBeLessThanOrEqual(
      element.getBoundingClientRect().bottom,
    );
  });

  it("keeps the visibility snapshot when keyboard docking activates after the reader reaches latest", () => {
    const { element, size, resize, rerender } = setup({ latestResponse: true });
    rerender({ latestResponse: true, preserveLatestResponseOnResize: true });

    size.height = 300;
    resize();
    expect(element.scrollTop).toBe(1680);
  });

  it("keeps the reader in older history when the latest response is outside the viewport", () => {
    const { element, size, resize } = setup({
      preserveLatestResponseOnResize: true,
      latestResponse: true,
    });
    element.scrollTop = 600;
    element.dispatchEvent(new Event(SCROLL_EVENT));

    size.height = 300;
    resize();
    expect(element.scrollTop).toBe(600);
  });
});

describe("oversized latest response viewport preservation", () => {
  it("pins the response top when the keyboard shrinks the transcript below its height", () => {
    const { element, size, resize } = setup({
      preserveLatestResponseOnResize: true,
      latestResponse: true,
    });
    size.latestResponseContentTop = 1550;
    size.latestResponseHeight = 350;
    element.scrollTop = 1500;
    const response = element.querySelector<HTMLElement>(LATEST_RESPONSE_SELECTOR)!;
    expect(response.getBoundingClientRect().top).toBe(150);
    expect(response.getBoundingClientRect().bottom).toBe(500);

    size.height = 300;
    resize();

    expect(element.scrollTop).toBe(1550);
    expect(response.getBoundingClientRect().top).toBe(100);
    expect(response.getBoundingClientRect().bottom).toBe(450);
  });
});

describe("other transcript viewport ownership", () => {
  it("does not request follow after a prompt jump left the reader above the bottom", () => {
    const requestFollow = vi.fn();
    const { element, size, resize } = setup({ requestFollow });
    element.scrollTop = 1440;
    element.dispatchEvent(new Event(SCROLL_EVENT));
    size.height = 400;
    resize();
    expect(requestFollow).not.toHaveBeenCalled();
    expect(element.scrollTop).toBe(1440);
  });

  it("leaves width reflow to existing message placement and releases observation", () => {
    const { element, size, resize, unmount } = setup();
    size.width = 500;
    size.height = 300;
    resize();
    expect(element.scrollTop).toBe(1500);
    unmount();
    expect(observers.size).toBe(0);
  });
});
