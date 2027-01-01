"use client";

import { useCallback, useLayoutEffect, useRef, useState } from "react";

/** Enough free identity width to restore the overflow actions without flicker. */
const EXPAND_RESERVE_PX = 96;

/**
 * The width the title row needs before optional header actions take space:
 * each shrinkable control's minimum plus the fixed controls and gaps. The
 * picker and repository may truncate, so their allocated width in a roomy
 * header is not their required width.
 */
export function topBarIdentityRequiredWidth(identity: HTMLElement): number {
  const gap = Number.parseFloat(getComputedStyle(identity).columnGap || "0") || 0;
  const children = Array.from(identity.children) as HTMLElement[];
  let total = 0;
  children.forEach((child, index) => {
    if (index > 0) total += gap;
    const minWidth = getComputedStyle(child).minWidth;
    const parsedMin = Number.parseFloat(minWidth);
    const hasExplicitMin = minWidth !== "auto" && Number.isFinite(parsedMin) && parsedMin > 0;
    total += hasExplicitMin ? parsedMin : child.getBoundingClientRect().width;
  });
  return total;
}

/** The identity controls no longer fit in the width the action row leaves them. */
export function topBarIdentityOverflows(requiredWidth: number, allocatedWidth: number): boolean {
  return requiredWidth > allocatedWidth + 1;
}

/** The identity controls leave room for the optional actions to return inline. */
export function topBarIdentityCanExpand(requiredWidth: number, allocatedWidth: number): boolean {
  return allocatedWidth - requiredWidth >= EXPAND_RESERVE_PX;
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
    const required = topBarIdentityRequiredWidth(identity);
    if (!compactRef.current && topBarIdentityOverflows(required, identity.clientWidth)) {
      setCompact(true);
      return;
    }
    if (compactRef.current && topBarIdentityCanExpand(required, identity.clientWidth)) {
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
