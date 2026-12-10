"use client";

import { useCallback, useLayoutEffect, useRef, useState } from "react";

/** Enough free identity width to restore the overflow actions without flicker. */
const EXPAND_RESERVE_PX = 96;

export type TopBarIdentityWidth = Pick<HTMLElement, "clientWidth" | "scrollWidth">;

/** The identity controls no longer fit in the width the action row leaves them. */
export function topBarIdentityOverflows(identity: TopBarIdentityWidth): boolean {
  return identity.scrollWidth > identity.clientWidth + 1;
}

/** The identity controls leave room for the optional actions to return inline. */
export function topBarIdentityCanExpand(identity: TopBarIdentityWidth): boolean {
  return identity.clientWidth - identity.scrollWidth >= EXPAND_RESERVE_PX;
}

/**
 * Detects when the phone task header's title controls are squeezed by the
 * action row. The caller moves optional actions (the MR control and the port
 * forwarding shortcut) into the app navigation while compact, so the back
 * button, repository link, and task picker keep their own hit areas. The
 * expand reserve prevents a compact/expanded render loop at the boundary.
 */
export function useMobileTopBarOverflow() {
  const identityRef = useRef<HTMLDivElement>(null);
  const [compact, setCompact] = useState(false);
  const compactRef = useRef(compact);
  compactRef.current = compact;

  const measure = useCallback(() => {
    const identity = identityRef.current;
    if (!identity) return;
    if (!compactRef.current && topBarIdentityOverflows(identity)) {
      setCompact(true);
      return;
    }
    if (compactRef.current && topBarIdentityCanExpand(identity)) {
      setCompact(false);
    }
  }, []);

  // Measure after every render so a changed title or repository re-evaluates,
  // and observe the element for pure layout changes without a React render.
  useLayoutEffect(measure);
  useLayoutEffect(() => {
    const identity = identityRef.current;
    if (!identity || typeof ResizeObserver === "undefined") return;
    const observer = new ResizeObserver(measure);
    observer.observe(identity);
    return () => observer.disconnect();
  }, [measure]);

  return { identityRef, compact };
}
