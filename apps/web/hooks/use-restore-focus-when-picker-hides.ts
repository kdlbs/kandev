"use client";

import { useLayoutEffect, useRef, type RefObject } from "react";
import { findAdjacentFocusable } from "@/lib/focus-adjacent-control";

/**
 * Remembers a stable adjacent control while a picker is visible, and focuses
 * it if clearing removes the picker while keyboard focus would otherwise be
 * lost. A user who already moved focus elsewhere keeps their new focus.
 */
export function useRestoreFocusWhenPickerHides(
  show: boolean,
  triggerRef: RefObject<HTMLButtonElement | null>,
): void {
  const adjacentFocusRef = useRef<HTMLElement | null>(null);
  const previousShowRef = useRef(false);

  useLayoutEffect(() => {
    const wasShown = previousShowRef.current;
    if (show) {
      const anchor = triggerRef.current;
      if (anchor) adjacentFocusRef.current = findAdjacentFocusable(anchor);
    } else if (wasShown) {
      const active = typeof document !== "undefined" ? document.activeElement : null;
      const focusLost = !active || active === document.body || !active.isConnected;
      const fallback = adjacentFocusRef.current;
      if (focusLost && fallback?.isConnected) {
        fallback.focus({ preventScroll: true });
      }
    }
    previousShowRef.current = show;
  }, [show, triggerRef]);
}
