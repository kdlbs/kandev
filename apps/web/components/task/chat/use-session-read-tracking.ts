"use client";

import {
  type Dispatch,
  type SetStateAction,
  useEffect,
  useState,
  useSyncExternalStore,
} from "react";
import { useAppStore, useAppStoreApi } from "@/components/state-provider";
import { useTaskRouteSessionHydrated } from "@/components/task/task-route-session-hydration";
import { markSessionRead } from "@/lib/api/domains/session-api";
import { createDebugLogger } from "@/lib/debug/log";
import { useFeature } from "@/hooks/domains/features/use-feature";

const readTrackingDebug = createDebugLogger("messages:read-tracking");

function subscribePageVisibility(onChange: () => void): () => void {
  document.addEventListener("visibilitychange", onChange);
  return () => document.removeEventListener("visibilitychange", onChange);
}

/** A background tab or minimized window is not reading its transcript. */
function usePageVisible(): boolean {
  return useSyncExternalStore(
    subscribePageVisibility,
    () => document.visibilityState === "visible",
    () => true,
  );
}

type Anchor = { sessionId: string; messageId: string | null };
type Visit = {
  sessionId: string;
  priorCursor: string | null;
  initialMessagesReady: boolean;
};

let nextMarkReadGeneration = 0;
// Freshness is session-scoped: another task's request cannot invalidate an
// in-flight response, and settled latest requests remove their map entry.
const latestMarkReadGenerationBySession = new Map<string, number>();

function beginMarkReadRequest(sessionId: string): number {
  const generation = ++nextMarkReadGeneration;
  latestMarkReadGenerationBySession.set(sessionId, generation);
  return generation;
}

function isLatestMarkReadRequest(sessionId: string, generation: number): boolean {
  return latestMarkReadGenerationBySession.get(sessionId) === generation;
}

function finishMarkReadRequest(sessionId: string, generation: number): void {
  if (isLatestMarkReadRequest(sessionId, generation)) {
    latestMarkReadGenerationBySession.delete(sessionId);
  }
}

function visitAnchor(
  sessionId: string,
  priorCursor: string | null,
  latestMessageId: string | null,
) {
  return latestMessageId !== null && priorCursor !== null && priorCursor !== latestMessageId
    ? { sessionId, messageId: priorCursor }
    : null;
}

function visibleAnchor(
  unreadDividerEnabled: boolean,
  isVisible: boolean,
  anchor: Anchor | null,
  sessionId: string | null,
): string | null {
  if (!unreadDividerEnabled || !isVisible || anchor?.sessionId !== sessionId) return null;
  return anchor.messageId;
}

function useReadTrackingEffects(params: {
  sessionId: string | null;
  isVisible: boolean;
  latestMessageId: string | null;
  readTrackingEnabled: boolean;
  visit: Visit | null;
  store: ReturnType<typeof useAppStoreApi>;
  updateSessionReadCursor: (sessionId: string, messageId: string) => void;
}): void {
  const {
    sessionId,
    isVisible,
    latestMessageId,
    readTrackingEnabled,
    visit,
    store,
    updateSessionReadCursor,
  } = params;

  useEffect(() => {
    if (visit === null) return;
    readTrackingDebug("visit captured", {
      sessionId: visit.sessionId,
      priorCursor: visit.priorCursor,
      initialMessagesReady: visit.initialMessagesReady,
    });
  }, [visit]);

  useEffect(() => {
    if (
      !readTrackingEnabled ||
      !sessionId ||
      !isVisible ||
      !latestMessageId ||
      visit?.sessionId !== sessionId ||
      !visit.initialMessagesReady
    )
      return;
    const currentCursor = store.getState().taskSessions.items[sessionId]?.last_read_message_id;
    if (currentCursor === latestMessageId) return;
    const generation = beginMarkReadRequest(sessionId);
    readTrackingDebug("request dispatched", { sessionId, generation, messageId: latestMessageId });
    void markSessionRead(sessionId, latestMessageId)
      .then((response) => {
        if (!isLatestMarkReadRequest(sessionId, generation)) {
          readTrackingDebug("response discarded", {
            sessionId,
            generation,
            reason: "superseded",
          });
          return;
        }
        const cachedCursor = store.getState().taskSessions.items[sessionId]?.last_read_message_id;
        if (cachedCursor !== currentCursor) {
          finishMarkReadRequest(sessionId, generation);
          readTrackingDebug("response discarded", {
            sessionId,
            generation,
            reason: "cached-cursor-changed",
            priorCursor: currentCursor,
            cachedCursor,
          });
          return;
        }
        finishMarkReadRequest(sessionId, generation);
        updateSessionReadCursor(response.session_id, response.last_read_message_id);
        readTrackingDebug("response applied", {
          sessionId,
          generation,
          messageId: response.last_read_message_id,
        });
      })
      .catch((err: unknown) => {
        finishMarkReadRequest(sessionId, generation);
        readTrackingDebug("request failed", {
          sessionId,
          generation,
          error: err instanceof Error ? err.message : String(err),
        });
        console.error("Failed to mark session read", err);
      });
  }, [
    sessionId,
    isVisible,
    visit,
    latestMessageId,
    store,
    readTrackingEnabled,
    updateSessionReadCursor,
  ]);
}

/**
 * Tracks a session's Slack-style read cursor and derives the frozen
 * unread-divider anchor for the current "visit".
 *
 * - While the session is the visible chat panel, the cursor advances to
 *   latestMessageId immediately (no debounce) whenever it changes — mirrors
 *   Slack's continuous mark-as-read-while-open behavior, so a quick
 *   navigate-away-and-back still sees the correct boundary next time.
 * - A visible visit captures its persisted cursor synchronously, but decides
 *   divider eligibility only once the initial message load settles. If that
 *   cursor is already the initial transcript tail, the visit is permanently
 *   divider-ineligible: later live messages cannot create a "New" boundary.
 *   A genuine initial unread boundary remains frozen until the next
 *   visibility transition (leaving and coming back, or switching sessions).
 * - The visit state is captured during render (via the React "adjust state
 *   while rendering" pattern), not inside a useEffect. It retains the cursor
 *   from before live mark-read can overwrite it, while avoiding a divider
 *   decision from a partial transcript.
 * - The capture is additionally gated on the session record already
 *   existing in the store (a reactive selector, not store.getState()). This
 *   prevents a host where isVisible is true from its first render (such as
 *   mobile) from treating an unloaded session as a real empty cursor.
 *
 * Read tracking runs while either visible unread setting or the Inbox feature
 * is on, because all three share the same persisted cursor.
 *
 * Returns the render-item key (see hooks/use-processed-messages.ts's
 * findUnreadDividerItemId) the "New" divider should render immediately
 * before, or null when the divider is off or there's nothing to mark.
 */
export function useSessionReadTracking(
  sessionId: string | null,
  isVisible: boolean,
  latestMessageId: string | null,
  initialMessagesLoading = false,
): string | null {
  const store = useAppStoreApi();
  const routeSessionHydrated = useTaskRouteSessionHydrated();
  const pageVisible = usePageVisible();
  const trackedVisible = isVisible && routeSessionHydrated && pageVisible;
  const updateSessionReadCursor = useAppStore((state) => state.updateSessionReadCursor);
  const unreadDividerEnabled = useAppStore((state) => state.userSettings.unreadDivider);
  const inboxEnabled = useFeature("needsYouInbox");
  const readTrackingEnabled = useAppStore(
    (state) => state.userSettings.unreadDivider || state.userSettings.unreadTaskDot,
  );
  const shouldTrackRead = readTrackingEnabled || inboxEnabled;
  // Reactive (not store.getState()) so a session that hasn't loaded into the
  // store yet at mount — e.g. mobile, where isVisible defaults to true from
  // the very first render (see TaskChatPanelProps), unlike the dockview host
  // path where usePanelActive's async lag incidentally gives the session
  // fetch a head start — triggers a re-render once it does, instead of the
  // capture below racing ahead of it and locking in undefined?.last_read_
  // message_id ?? null as if that were a real "no prior cursor" answer.
  const sessionLoaded = useAppStore(
    (state) => sessionId !== null && sessionId in state.taskSessions.items,
  );
  const [anchor, setAnchor] = useState<Anchor | null>(null);
  // A visit starts at a visibility transition but only becomes eligible for
  // a divider after its initial message load settles. Its prior cursor stays
  // immutable so live messages cannot create a new boundary mid-visit.
  const [visit, setVisit] = useState<Visit | null>(null);

  if (shouldTrackRead && trackedVisible && sessionId && sessionLoaded) {
    captureVisibleVisit({
      sessionId,
      visit,
      initialMessagesLoading,
      latestMessageId,
      store,
      setVisit,
      setAnchor,
    });
  }

  // The *hide* transition is debounced rather than immediate: Dockview
  // briefly disposes and re-registers a panel's underlying api during a
  // layout-driven remount (see PanelPortalManager's class doc and
  // usePanelActive), which can make isVisible read false for a render or
  // two even though the user never actually left.
  useEffect(() => {
    if (visit === null) return;
    if (!shouldTrackRead) {
      setVisit(null);
      setAnchor(null);
      return;
    }
    if (trackedVisible) return;
    const timer = setTimeout(() => {
      setVisit(null);
      setAnchor(null);
    }, 300);
    return () => clearTimeout(timer);
  }, [trackedVisible, shouldTrackRead, visit]);

  useReadTrackingEffects({
    sessionId,
    isVisible: trackedVisible,
    latestMessageId,
    readTrackingEnabled: shouldTrackRead,
    visit,
    store,
    updateSessionReadCursor,
  });

  return visibleAnchor(unreadDividerEnabled, trackedVisible, anchor, sessionId);
}

function captureVisibleVisit({
  sessionId,
  visit,
  initialMessagesLoading,
  latestMessageId,
  store,
  setVisit,
  setAnchor,
}: {
  sessionId: string;
  visit: Visit | null;
  initialMessagesLoading: boolean;
  latestMessageId: string | null;
  store: ReturnType<typeof useAppStoreApi>;
  setVisit: Dispatch<SetStateAction<Visit | null>>;
  setAnchor: Dispatch<SetStateAction<Anchor | null>>;
}) {
  if (visit?.sessionId !== sessionId) {
    const priorCursor =
      store.getState().taskSessions.items[sessionId]?.last_read_message_id ?? null;
    const initialMessagesReady = !initialMessagesLoading;
    setVisit({ sessionId, priorCursor, initialMessagesReady });
    setAnchor(initialMessagesReady ? visitAnchor(sessionId, priorCursor, latestMessageId) : null);
    return;
  }
  if (visit.initialMessagesReady || initialMessagesLoading) return;
  setVisit({ ...visit, initialMessagesReady: true });
  setAnchor(visitAnchor(sessionId, visit.priorCursor, latestMessageId));
}
