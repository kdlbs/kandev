export type NavigationIntent = {
  proceed: () => void;
  cancel: () => void;
};

export type NavigationBlocker = (intent: NavigationIntent) => void;

const HISTORY_POSITION_KEY = "__kandevNavigationPosition";
const PHONE_OVERLAY_KEY = "__kandevPhoneOverlay";

type PhoneOverlay = { id: string; onBack: () => void };
const phoneOverlays = new Map<string, PhoneOverlay>();
let phoneOverlayClosePosition: number | null = null;

let activeBlocker: NavigationBlocker | null = null;
let currentPosition: number | null = null;
let popstateInstalled = false;
let historyMutationsTracked = false;
let allowedPop = false;
let restoringPop = false;
// Position of a blocked-pop restoration whose traversal is still in flight
// when the intent was cancelled. The delayed popstate for that position must
// be consumed without touching currentPosition, so a newer navigation (e.g. a
// push performed right after cancel) is not clobbered.
let canceledRestorationPosition: number | null = null;

type BlockedPop = {
  delta: number;
  restorePosition: number;
  restored: boolean;
  canceled: boolean;
  proceedRequested: boolean;
};

let blockedPop: BlockedPop | null = null;

type HistoryCommitListener = (fromHref: string, toHref: string) => void;
const historyCommitListeners = new Set<HistoryCommitListener>();

export function subscribeHistoryCommit(listener: HistoryCommitListener): () => void {
  ensureHistoryTracking();
  historyCommitListeners.add(listener);
  return () => {
    historyCommitListeners.delete(listener);
  };
}

function locationHref(): string {
  return window.location.pathname + window.location.search + window.location.hash;
}

function notifyHistoryCommit(fromHref: string): void {
  const toHref = locationHref();
  for (const listener of historyCommitListeners) listener(fromHref, toHref);
}

export function setNavigationBlocker(blocker: NavigationBlocker | null): () => void {
  ensureHistoryTracking();
  activeBlocker = blocker;
  return () => {
    if (activeBlocker === blocker) activeBlocker = null;
  };
}

export function requestNavigation(proceed: () => void): void {
  if (!activeBlocker) {
    proceed();
    return;
  }

  let settled = false;
  activeBlocker({
    proceed: () => {
      if (settled) return;
      settled = true;
      proceed();
    },
    cancel: () => {
      settled = true;
    },
  });
}

export function runWithNavigationBlockerBypassed(proceed: () => void): void {
  const blocker = activeBlocker;
  activeBlocker = null;
  try {
    proceed();
  } finally {
    activeBlocker = blocker;
  }
}

export function pushNavigationState(
  state: unknown,
  title: string,
  url?: string | URL | null,
  onNavigated?: () => void,
): void {
  ensureHistoryTracking();
  requestNavigation(() => {
    if (consumePhoneOverlayForNavigation(url)) {
      const position = overlayReplacementPosition();
      window.history.replaceState(withPosition(state, position), title, url);
      currentPosition = position;
      onNavigated?.();
      return;
    }
    const nextPosition = (currentPosition ?? 0) + 1;
    window.history.pushState(withPosition(state, nextPosition), title, url);
    currentPosition = nextPosition;
    onNavigated?.();
  });
}

export function replaceNavigationState(
  state: unknown,
  title: string,
  url?: string | URL | null,
  onNavigated?: () => void,
): void {
  ensureHistoryTracking();
  requestNavigation(() => {
    const position = consumePhoneOverlayForNavigation(url)
      ? overlayReplacementPosition()
      : (currentPosition ?? 0);
    window.history.replaceState(withPosition(state, position), title, url);
    onNavigated?.();
  });
}

/** Registers an open phone overlay on the current route's history entry. */
export function registerPhoneOverlayHistory(id: string, onBack: () => void): () => void {
  if (typeof window === "undefined") return () => undefined;
  ensureHistoryTracking();
  phoneOverlays.set(id, { id, onBack });
  // While a close traversal is pending the current entry is about to be left;
  // its popstate adds the entry for this overlay.
  if (phoneOverlayClosePosition === null && readPhoneOverlayId(window.history.state) === null) {
    pushPhoneOverlayEntry(id);
  }
  return () => releasePhoneOverlayHistory(id);
}

function releasePhoneOverlayHistory(id: string): void {
  const deleted = phoneOverlays.delete(id);
  if (!deleted) return;
  if (phoneOverlays.size !== 0 || typeof window === "undefined") return;
  queueMicrotask(() => {
    if (phoneOverlays.size === 0 && readPhoneOverlayId(window.history.state) !== null) {
      // The overlay entry shares the position of the route entry below it.
      phoneOverlayClosePosition = currentPosition ?? 0;
      window.history.back();
    }
  });
}

/** An overlay entry shares the position of the route entry below it. */
function pushPhoneOverlayEntry(id: string): void {
  window.history.pushState({ ...historyState(), [PHONE_OVERLAY_KEY]: id }, "");
}

/**
 * A destination that takes over an overlay entry sits one step past the route
 * below, so that Back from it is a traversal a blocker can see.
 */
function overlayReplacementPosition(): number {
  return (currentPosition ?? 0) + 1;
}

function consumePhoneOverlayForNavigation(url?: string | URL | null): boolean {
  if (phoneOverlays.size === 0 || !isRouteChange(url)) return false;
  const overlays = [...phoneOverlays.values()];
  phoneOverlays.clear();
  phoneOverlayClosePosition = null;
  for (const overlay of overlays) overlay.onBack();
  return true;
}

function isRouteChange(url?: string | URL | null): boolean {
  if (url == null || typeof window === "undefined") return false;
  return new URL(url, window.location.href).href !== window.location.href;
}

function historyState(): Record<string, unknown> {
  const state = window.history.state;
  return state && typeof state === "object" ? state : {};
}

function readPhoneOverlayId(state: unknown): string | null {
  if (!state || typeof state !== "object") return null;
  const id = (state as Record<string, unknown>)[PHONE_OVERLAY_KEY];
  return typeof id === "string" ? id : null;
}

export function clearNavigationBlockerForTests(): void {
  activeBlocker = null;
  phoneOverlays.clear();
  phoneOverlayClosePosition = null;
  currentPosition = null;
  allowedPop = false;
  restoringPop = false;
  blockedPop = null;
  canceledRestorationPosition = null;
}

function ensureHistoryTracking(): void {
  if (typeof window === "undefined") return;

  trackNativeHistoryMutations();

  const statePosition = readPosition(window.history.state);
  if (currentPosition === null) {
    currentPosition = statePosition ?? 0;
    if (statePosition === null) {
      window.history.replaceState(withPosition(window.history.state, currentPosition), "");
    }
  }

  if (!popstateInstalled) {
    window.addEventListener("popstate", handlePopState, true);
    popstateInstalled = true;
  }
}

function handlePopState(event: PopStateEvent): void {
  const targetPosition = readPosition(event.state);
  if (consumePhoneOverlayClose(event, targetPosition)) return;
  if (closeTopPhoneOverlay(event)) return;
  if (targetPosition === null) {
    if (allowedPop) {
      allowedPop = false;
      return;
    }
    if (activeBlocker && currentPosition !== null) {
      // Entries created before tracking was installed are behind the current,
      // tagged settings entry. Restore the current entry before prompting.
      blockPop(event, -1, currentPosition);
    }
    return;
  }

  if (targetPosition === canceledRestorationPosition) {
    // Popstate for a blocked-pop restoration whose intent was cancelled: a
    // newer navigation may have happened since, so consume it without
    // updating currentPosition.
    canceledRestorationPosition = null;
    return;
  }

  if (allowedPop) {
    allowedPop = false;
    currentPosition = targetPosition;
    return;
  }

  if (restoringPop) {
    if (targetPosition !== blockedPop?.restorePosition) {
      restoringPop = false;
    } else {
      restoringPop = false;
      currentPosition = targetPosition;
      finishPopRestoration();
      return;
    }
  }

  const fromPosition = currentPosition ?? targetPosition;
  const delta = targetPosition - fromPosition;
  if (!activeBlocker || delta === 0) {
    currentPosition = targetPosition;
    return;
  }

  blockPop(event, delta, fromPosition);
}

/** The pop caused by closing an overlay from the UI is not a navigation. */
function consumePhoneOverlayClose(event: PopStateEvent, targetPosition: number | null): boolean {
  if (targetPosition === null || targetPosition !== phoneOverlayClosePosition) return false;
  phoneOverlayClosePosition = null;
  currentPosition = targetPosition;
  const reopened = [...phoneOverlays.values()].at(-1);
  if (reopened) {
    event.stopImmediatePropagation();
    pushPhoneOverlayEntry(reopened.id);
  }
  return true;
}

function closeTopPhoneOverlay(event: PopStateEvent): boolean {
  const overlays = [...phoneOverlays.values()];
  const top = overlays.at(-1);
  if (!top) return false;
  event.stopImmediatePropagation();
  phoneOverlays.delete(top.id);
  const targetPosition = readPosition(event.state);
  if (targetPosition !== null) currentPosition = targetPosition;
  top.onBack();

  const remaining = [...phoneOverlays.values()].at(-1);
  phoneOverlayClosePosition = null;
  if (remaining) {
    pushPhoneOverlayEntry(remaining.id);
  }
  return true;
}

function blockPop(event: PopStateEvent, delta: number, restorePosition: number): void {
  const blocker = activeBlocker;
  if (!blocker) return;
  event.stopImmediatePropagation();
  const pending: BlockedPop = {
    delta,
    restorePosition,
    restored: false,
    canceled: false,
    proceedRequested: false,
  };
  blockedPop = pending;
  restoringPop = true;
  canceledRestorationPosition = null; // a new block supersedes any stale one
  window.history.go(-delta);

  blocker({
    proceed: () => proceedBlockedPop(pending),
    cancel: () => cancelBlockedPop(pending),
  });
}

function trackNativeHistoryMutations(): void {
  if (historyMutationsTracked) return;
  historyMutationsTracked = true;
  const pushState = window.history.pushState.bind(window.history);
  const replaceState = window.history.replaceState.bind(window.history);
  window.history.pushState = (state, title, url) => {
    const fromHref = locationHref();
    if (phoneOverlays.size > 0 && isRouteChange(url)) {
      consumePhoneOverlayForNavigation(url);
      const position = overlayReplacementPosition();
      replaceState(withPosition(state, position), title, url);
      currentPosition = position;
      notifyHistoryCommit(fromHref);
      return;
    }
    const position = readPosition(state) ?? (currentPosition ?? 0) + 1;
    pushState(withPosition(state, position), title, url);
    currentPosition = position;
    // A new navigation supersedes any blocked-pop traversal still in flight;
    // without this the cancelled restoration position could eat a later
    // legitimate popstate to the same position.
    canceledRestorationPosition = null;
    phoneOverlayClosePosition = null;
    notifyHistoryCommit(fromHref);
  };
  window.history.replaceState = (state, title, url) => {
    const fromHref = locationHref();
    const position = consumePhoneOverlayForNavigation(url)
      ? overlayReplacementPosition()
      : (readPosition(state) ?? currentPosition ?? 0);
    replaceState(withPosition(state, position), title, url);
    currentPosition = position;
    canceledRestorationPosition = null;
    phoneOverlayClosePosition = null;
    notifyHistoryCommit(fromHref);
  };
}

function proceedBlockedPop(pending: BlockedPop): void {
  if (pending.canceled || blockedPop !== pending) return;
  if (!pending.restored) {
    pending.proceedRequested = true;
    return;
  }
  blockedPop = null;
  allowedPop = true;
  window.history.go(pending.delta);
}

function cancelBlockedPop(pending: BlockedPop): void {
  if (blockedPop !== pending) return;
  pending.canceled = true;
  if (!pending.restored) {
    // The history.go(-delta) restoration is still in flight. Its popstate
    // must not overwrite a newer currentPosition (e.g. a push performed
    // right after cancel), so consume that exact position when it arrives.
    canceledRestorationPosition = pending.restorePosition;
    restoringPop = false;
  }
  blockedPop = null;
}

function finishPopRestoration(): void {
  const pending = blockedPop;
  if (!pending) return;
  pending.restored = true;
  if (pending.canceled) {
    blockedPop = null;
  } else if (pending.proceedRequested) {
    proceedBlockedPop(pending);
  }
}

function readPosition(state: unknown): number | null {
  if (!state || typeof state !== "object") return null;
  const position = (state as Record<string, unknown>)[HISTORY_POSITION_KEY];
  return typeof position === "number" ? position : null;
}

function withPosition(state: unknown, position: number): Record<string, unknown> {
  const source = state && typeof state === "object" ? state : {};
  return { ...source, [HISTORY_POSITION_KEY]: position };
}

// client-router imports this module before subscribing to popstate, so eager
// installation lets the guard stop blocked traversals before route subscribers run.
if (typeof window !== "undefined") ensureHistoryTracking();
