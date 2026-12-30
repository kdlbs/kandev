export type DocumentInteractionTracker = {
  isTouched: () => boolean;
  dispose: () => void;
};

const TOUCH_EVENTS = ["pointerdown", "keydown", "click", "input", "paste", "drop"] as const;

/**
 * Latches once the user could have changed anything in this document. Events
 * inside an embedded frame never reach this window, so moving focus into a
 * frame also counts.
 */
export function createDocumentInteractionTracker(target: Window): DocumentInteractionTracker {
  let touched = false;

  const dispose = () => {
    TOUCH_EVENTS.forEach((type) => target.removeEventListener(type, latch, true));
    target.removeEventListener("blur", latchFrameFocus);
  };
  const latch = () => {
    touched = true;
    dispose();
  };
  const latchFrameFocus = () => {
    if (target.document.activeElement?.tagName === "IFRAME") latch();
  };

  TOUCH_EVENTS.forEach((type) =>
    target.addEventListener(type, latch, { capture: true, passive: true }),
  );
  target.addEventListener("blur", latchFrameFocus);

  return { isTouched: () => touched, dispose };
}

let documentTracker: DocumentInteractionTracker | null = null;

export function installDocumentInteractionTracker(): void {
  documentTracker ??= createDocumentInteractionTracker(window);
}

/** An unobserved document counts as touched, so a missing tracker cannot lose work. */
export function isDocumentTouched(): boolean {
  return documentTracker?.isTouched() ?? true;
}
