import { useCallback, useRef } from "react";

export function flagFallbackSelector(inline: boolean) {
  return inline ? '[data-testid="app-nav-trigger"]' : '[data-testid="mobile-task-picker-trigger"]';
}

export function useFlagDrawerHandoff(
  setPickerOpen: (open: boolean) => void,
  onCloseAutoFocus?: (event: Event) => void,
) {
  const handoffActive = useRef(false);
  const onHandoff = useCallback(
    (active: boolean) => {
      handoffActive.current = active;
      if (active) setPickerOpen(false);
    },
    [setPickerOpen],
  );
  return {
    onHandoff,
    onPickerCloseAutoFocus: (event: Event) => {
      if (handoffActive.current) event.preventDefault();
      else onCloseAutoFocus?.(event);
    },
  };
}
