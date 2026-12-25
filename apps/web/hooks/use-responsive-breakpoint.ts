import * as React from "react";

const MOBILE_BREAKPOINT = 768;
const DESKTOP_BREAKPOINT = 1024;

export type Breakpoint = "mobile" | "tablet" | "compactDesktop" | "desktop";

export type ResponsiveBreakpoint = {
  breakpoint: Breakpoint;
  isMobile: boolean;
  isTablet: boolean;
  isDesktop: boolean;
  isCompactDesktop: boolean;
  isFullDesktop: boolean;
  isFinePointer: boolean;
  usesDesktopWorkbench: boolean;
};

function getBreakpoint(width: number, isFinePointer: boolean): Breakpoint {
  if (width < MOBILE_BREAKPOINT) {
    return "mobile";
  }
  if (width < DESKTOP_BREAKPOINT && isFinePointer) {
    return "compactDesktop";
  }
  if (width < DESKTOP_BREAKPOINT) {
    return "tablet";
  }
  return "desktop";
}

function buildResponsiveBreakpoint(width: number, isFinePointer: boolean): ResponsiveBreakpoint {
  const breakpoint = getBreakpoint(width, isFinePointer);
  const usesDesktopWorkbench = breakpoint === "compactDesktop" || breakpoint === "desktop";
  return {
    breakpoint,
    isMobile: breakpoint === "mobile",
    isTablet: breakpoint === "tablet",
    isDesktop: usesDesktopWorkbench,
    isCompactDesktop: breakpoint === "compactDesktop",
    isFullDesktop: breakpoint === "desktop",
    isFinePointer,
    usesDesktopWorkbench,
  };
}

function getPointerMode(): boolean {
  if (typeof window === "undefined" || typeof window.matchMedia !== "function") {
    return true;
  }
  return window.matchMedia("(pointer: fine)").matches;
}

export function getCurrentResponsiveBreakpoint(): ResponsiveBreakpoint {
  if (typeof window === "undefined") {
    return buildResponsiveBreakpoint(DESKTOP_BREAKPOINT, true);
  }
  return buildResponsiveBreakpoint(window.innerWidth, getPointerMode());
}

const SERVER_SNAPSHOT = buildResponsiveBreakpoint(DESKTOP_BREAKPOINT, true);

// Render-time reads use the shared snapshot. Only browser change events read
// viewport geometry, so mounting/rerendering consumers cannot force layout.
let cachedClientSnapshot: ResponsiveBreakpoint | null = null;
const breakpointListeners = new Set<() => void>();
let unsubscribeMediaQueries: (() => void) | null = null;

function breakpointsEqual(a: ResponsiveBreakpoint, b: ResponsiveBreakpoint): boolean {
  // breakpoint + isFinePointer fully determine every other field (see
  // buildResponsiveBreakpoint), so equality on those two is sufficient.
  return a.breakpoint === b.breakpoint && a.isFinePointer === b.isFinePointer;
}

function getClientSnapshot(): ResponsiveBreakpoint {
  cachedClientSnapshot ??= getCurrentResponsiveBreakpoint();
  return cachedClientSnapshot;
}

function updateClientSnapshot(): void {
  const fresh = getCurrentResponsiveBreakpoint();
  if (cachedClientSnapshot !== null && breakpointsEqual(cachedClientSnapshot, fresh)) {
    return;
  }
  cachedClientSnapshot = fresh;
  for (const listener of breakpointListeners) listener();
}

function subscribeMediaQueries(): () => void {
  const mediaQueries = [
    `(max-width: ${MOBILE_BREAKPOINT - 1}px)`,
    `(min-width: ${MOBILE_BREAKPOINT}px) and (max-width: ${DESKTOP_BREAKPOINT - 1}px)`,
    `(min-width: ${DESKTOP_BREAKPOINT}px)`,
    "(pointer: fine)",
  ];
  const mediaQueryLists = mediaQueries.map((query) => window.matchMedia(query));
  mediaQueryLists.forEach((mql) => mql.addEventListener("change", updateClientSnapshot));
  return () => {
    mediaQueryLists.forEach((mql) => mql.removeEventListener("change", updateClientSnapshot));
  };
}

function subscribeBreakpoint(callback: () => void): () => void {
  if (typeof window === "undefined" || typeof window.matchMedia !== "function") {
    return () => {};
  }
  breakpointListeners.add(callback);
  if (!unsubscribeMediaQueries) {
    unsubscribeMediaQueries = subscribeMediaQueries();
    // Close the gap between the first render and installing browser listeners.
    updateClientSnapshot();
  }
  return () => {
    breakpointListeners.delete(callback);
    if (breakpointListeners.size > 0) return;
    unsubscribeMediaQueries?.();
    unsubscribeMediaQueries = null;
    cachedClientSnapshot = null;
  };
}

// useSyncExternalStore is React 19's canonical pattern for hooks that
// expose browser-only state. It reads the real viewport on the first
// client render — no useEffect lag, no desktop→tablet flash, no race
// where heavyweight desktop-only components mount on narrow viewports
// before the layout switches. SSR keeps the desktop default via the
// third arg, matching the prior behavior for hydration.
export function useResponsiveBreakpoint(): ResponsiveBreakpoint {
  return React.useSyncExternalStore(subscribeBreakpoint, getClientSnapshot, () => SERVER_SNAPSHOT);
}

/**
 * One-shot check for code that cannot subscribe to the hook — a global keydown
 * dispatcher reads it inside the event handler rather than at render.
 *
 * Answers "is the AppSidebar rendered?": it uses the same `md`/768px boundary
 * as `isMobile` and as the sidebar's own `hidden md:block`, so a shortcut that
 * targets a sidebar-only surface can bail where that surface is `display:none`.
 * Defaults to true without `matchMedia`, matching the desktop server snapshot.
 */
export function isAppSidebarViewport(): boolean {
  if (typeof window === "undefined" || typeof window.matchMedia !== "function") {
    return true;
  }
  return window.matchMedia(`(min-width: ${MOBILE_BREAKPOINT}px)`).matches;
}
