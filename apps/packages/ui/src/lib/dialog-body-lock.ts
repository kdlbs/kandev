import * as React from "react";

/**
 * Recovery for a stuck modal body lock.
 *
 * Radix sets `pointer-events: none` on <body> while a modal dialog is open and
 * releases it when the content unmounts. Presence defers that unmount until the
 * exit animation fires `animationend` — so anything that stops that event from
 * arriving leaves every control on the page dead, with no visible dialog to
 * close. Two ways in, both observed:
 *
 *   - the dialog unmounts mid-close (onOpenChange(false) then router.push), so
 *     Radix's own cleanup never runs;
 *   - the document is not being rendered when the dialog closes, which freezes
 *     CSS animation timelines. `document.timeline.currentTime` stays at 0 and a
 *     100ms exit animation reports playState "running" indefinitely.
 *
 * Recovery finishes only closing dialog animations. The resulting
 * `animationend` event lets Radix Presence unmount the closing owner and release
 * its own pointer and scroll-lock bookkeeping.
 */

/** Grace period after a close before sweeping. Must exceed the exit duration. */
export const DIALOG_CLOSE_RECOVERY_MS = 400;

const CLOSING_DIALOG_PARTS = [
  '[data-state="closed"][data-slot="dialog-content"]',
  '[data-state="closed"][data-slot="dialog-overlay"]',
  '[data-state="closed"][data-slot="alert-dialog-content"]',
  '[data-state="closed"][data-slot="alert-dialog-overlay"]',
].join(",");

/** Open layers that own a Radix modal body lock. */
const OPEN_LAYER_PARTS = [
  '[data-state="open"][data-slot="dialog-content"]',
  '[data-state="open"][data-slot="alert-dialog-content"]',
  '[data-state="open"][data-slot="sheet-content"]',
  '[data-state="open"][data-slot="drawer-content"]',
  '[data-state="open"][data-slot="dropdown-menu-content"]',
  '[data-state="open"][data-slot="context-menu-content"]',
  '[data-state="open"][data-slot="menubar-content"]',
  '[data-state="open"][data-slot="popover-content"]',
  '[data-state="open"][data-slot="select-content"]',
].join(",");

type VisibilitySubscription = {
  subscribers: number;
  onVisibilityChange: () => void;
};

const visibilitySubscriptions = new WeakMap<Document, VisibilitySubscription>();

/**
 * Ask Radix Presence to finish closing dialog owners through its normal
 * `animationend` path. Returns true when at least one animation was finished.
 */
export function finishClosingDialogAnimations(doc: Document): boolean {
  let finished = false;
  for (const element of doc.querySelectorAll<HTMLElement>(CLOSING_DIALOG_PARTS)) {
    for (const animation of element.getAnimations()) {
      animation.finish();
      finished = true;
    }
  }
  return finished;
}

/**
 * Release a pointer lock whose modal owner unmounted before Radix's
 * DismissableLayer cleanup ran. A closing or open layer still owns the lock, so
 * their presence suppresses the fallback.
 */
export function releaseOrphanedDialogBodyLock(doc: Document): boolean {
  if (doc.body.style.pointerEvents !== "none") return false;
  if (doc.querySelector(CLOSING_DIALOG_PARTS)) return false;
  if (doc.querySelector(OPEN_LAYER_PARTS)) return false;
  doc.body.style.removeProperty("pointer-events");
  return true;
}

/** Share one document-level foreground recovery listener across dialog roots. */
export function subscribeDialogCloseRecovery(doc: Document): () => void {
  let subscription = visibilitySubscriptions.get(doc);
  if (!subscription) {
    const onVisibilityChange = () => {
      if (doc.visibilityState !== "visible") return;
      finishClosingDialogAnimations(doc);
      releaseOrphanedDialogBodyLock(doc);
    };
    subscription = { subscribers: 0, onVisibilityChange };
    visibilitySubscriptions.set(doc, subscription);
    doc.addEventListener("visibilitychange", onVisibilityChange);
  }
  subscription.subscribers += 1;

  let subscribed = true;
  return () => {
    if (!subscribed) return;
    subscribed = false;
    subscription.subscribers -= 1;
    if (subscription.subscribers > 0) return;
    doc.removeEventListener("visibilitychange", subscription.onVisibilityChange);
    visibilitySubscriptions.delete(doc);
  };
}

/** Recover shared Radix body locks after Dialog and AlertDialog roots close. */
export function useDialogBodyLockRecovery(
  open: boolean | undefined,
  onOpenChange?: (open: boolean) => void,
) {
  const finishClosingAnimations = React.useCallback(() => {
    finishClosingDialogAnimations(document);
    releaseOrphanedDialogBodyLock(document);
  }, []);
  const scheduleCloseRecovery = React.useCallback(
    () => window.setTimeout(finishClosingAnimations, DIALOG_CLOSE_RECOVERY_MS),
    [finishClosingAnimations],
  );

  React.useEffect(
    () => () => {
      finishClosingAnimations();
    },
    [finishClosingAnimations],
  );
  React.useEffect(() => subscribeDialogCloseRecovery(document), []);

  const previousOpen = React.useRef(open);
  React.useEffect(() => {
    const closedByOwner = previousOpen.current === true && open === false;
    previousOpen.current = open;
    if (closedByOwner) scheduleCloseRecovery();
  }, [open, scheduleCloseRecovery]);

  return React.useCallback(
    (nextOpen: boolean) => {
      onOpenChange?.(nextOpen);
      if (!nextOpen && open === undefined) scheduleCloseRecovery();
    },
    [onOpenChange, open, scheduleCloseRecovery],
  );
}
