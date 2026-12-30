import { afterEach, describe, expect, it } from "vitest";
import { createDocumentInteractionTracker } from "./document-interaction";

const trackers: Array<ReturnType<typeof createDocumentInteractionTracker>> = [];

function createTracker() {
  const tracker = createDocumentInteractionTracker(window);
  trackers.push(tracker);
  return tracker;
}

afterEach(() => {
  trackers.splice(0).forEach((tracker) => tracker.dispose());
  document.body.replaceChildren();
});

describe("document interaction tracker", () => {
  it.each(["pointerdown", "keydown", "click", "input", "paste", "drop"])(
    "latches after %s even when the target stops propagation",
    (type) => {
      const tracker = createTracker();
      const input = document.createElement("input");
      input.addEventListener(type, (event) => event.stopPropagation());
      document.body.append(input);
      expect(tracker.isTouched()).toBe(false);

      input.dispatchEvent(new Event(type, { bubbles: true }));

      expect(tracker.isTouched()).toBe(true);
    },
  );

  it("latches when focus moves into an embedded frame", () => {
    const tracker = createTracker();
    window.dispatchEvent(new Event("blur"));
    expect(tracker.isTouched()).toBe(false);

    const frame = document.createElement("iframe");
    document.body.append(frame);
    frame.focus();
    window.dispatchEvent(new Event("blur"));

    expect(tracker.isTouched()).toBe(true);
  });

  it("ignores passive events", () => {
    const tracker = createTracker();
    window.dispatchEvent(new Event("wheel"));
    window.dispatchEvent(new Event("pointermove"));
    expect(tracker.isTouched()).toBe(false);
  });
});
