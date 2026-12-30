import { useEffect, useLayoutEffect, useRef } from "react";

/** Return focus to the composer when a focused recovery surface unmounts. */
export function useRecoveryFocus(
  ref: { current: HTMLDivElement | null },
  recoveryPending: boolean,
  sessionId: string,
) {
  const focusOwnedRef = useRef(false);
  const recoveryActionActivatedRef = useRef(false);
  const recoveryPendingRef = useRef(recoveryPending);

  useLayoutEffect(() => {
    recoveryPendingRef.current = recoveryPending;
  }, [recoveryPending]);

  useEffect(() => {
    const node = ref.current;
    if (!node) return;
    const trackFocus = (event: FocusEvent) => {
      if (event.type === "focusout") {
        const next = event.relatedTarget;
        if (next instanceof Node && node.contains(next)) return;
        if ((!next || next === document.body) && recoveryPendingRef.current) return;
        focusOwnedRef.current = false;
        return;
      }
      const target = event.target;
      if (target instanceof Node && node.contains(target)) {
        focusOwnedRef.current = true;
      } else if (target !== document.body || !recoveryPendingRef.current) {
        focusOwnedRef.current = false;
      }
    };
    node.addEventListener("focusin", trackFocus);
    node.addEventListener("focusout", trackFocus);
    document.addEventListener("focusin", trackFocus, true);
    return () => {
      node.removeEventListener("focusin", trackFocus);
      node.removeEventListener("focusout", trackFocus);
      document.removeEventListener("focusin", trackFocus, true);
    };
  }, [ref]);

  useLayoutEffect(() => {
    const node = ref.current;
    return () => {
      if (
        !node ||
        (!focusOwnedRef.current &&
          !recoveryActionActivatedRef.current &&
          !node.contains(document.activeElement))
      ) {
        return;
      }
      requestAnimationFrame(() => {
        const panel = Array.from(
          document.querySelectorAll<HTMLElement>('[data-testid="session-chat"]'),
        ).find((candidate) => candidate.dataset.sessionId === sessionId);
        panel?.querySelector<HTMLElement>('[contenteditable="true"]')?.focus();
      });
    };
  }, [sessionId]);

  return (target: EventTarget | null) => {
    if (target instanceof Element && target.closest('[data-testid^="recovery-"]')) {
      recoveryActionActivatedRef.current = true;
    }
  };
}
