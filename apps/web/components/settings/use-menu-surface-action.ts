"use client";

import { useCallback, useRef } from "react";

/**
 * Defers a surface-opening action until its dropdown menu closes, so the menu
 * focus scope releases before a dialog, drawer or shell takes focus.
 */
export function useMenuSurfaceAction() {
  const pending = useRef<(() => void) | null>(null);

  const schedule = useCallback((action: () => void) => {
    pending.current = action;
  }, []);

  const onCloseAutoFocus = useCallback((event: Event) => {
    const action = pending.current;
    if (!action) return;
    pending.current = null;
    event.preventDefault();
    action();
  }, []);

  return { schedule, onCloseAutoFocus };
}
