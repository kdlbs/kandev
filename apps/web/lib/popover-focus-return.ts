import { useRef, type RefObject } from "react";

/**
 * Builds Radix popover close-focus handlers that restore focus to the trigger
 * after keyboard or selection dismissal, but leave focus where the user moved
 * it after an outside interaction.
 */
export function usePopoverFocusReturn(triggerRef: RefObject<HTMLElement | null>) {
  const interactedOutsideRef = useRef(false);
  return {
    reset() {
      interactedOutsideRef.current = false;
    },
    onInteractOutside(event: Event) {
      const target = event.target;
      if (event.defaultPrevented) return;
      if (target instanceof Node && triggerRef.current?.contains(target)) return;
      interactedOutsideRef.current = true;
    },
    onCloseAutoFocus(event: Event) {
      if (interactedOutsideRef.current) {
        interactedOutsideRef.current = false;
        return;
      }
      event.preventDefault();
      triggerRef.current?.focus();
    },
  };
}
