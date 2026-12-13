import { useCallback, useEffect, useLayoutEffect, useRef } from "react";
import { useAppStore, useAppStoreApi } from "@/components/state-provider";
import { useFeature } from "@/hooks/domains/features/use-feature";
import { useForegroundRefresh } from "@/hooks/use-foreground-refresh";
import type { BackendMessageMap, BackendMessageType } from "@/lib/types/backend";
import { listClarificationInbox } from "@/lib/api/domains/clarification-inbox-api";
import { selectNeedsYouInboxNextSnoozeExpiry } from "@/lib/state/slices/needs-you-inbox/selectors";
import { readBootPayload } from "@/src/boot-payload";
import { NeedsYouInboxRefreshCoordinator } from "./needs-you-inbox-refresh-coordinator";
import { INBOX_PERIODIC_REFRESH_MS, useInboxWsRefresh } from "./use-inbox-ws-refresh";

const NEEDS_YOU_WS_EVENTS: readonly BackendMessageType[] = [
  "session.pending_action_changed",
  "session.state_changed",
];

// `session.state_changed` also carries metadata-only updates (context window,
// compaction counters) where `new_state` is absent. Those cannot change the
// answerable inbox, so only a real state transition refreshes it.
function shouldRefreshNeedsYouInboxEvent(
  event: BackendMessageType,
  message: BackendMessageMap[BackendMessageType],
): boolean {
  if (event !== "session.state_changed") return true;
  const newState = (message?.payload as { new_state?: unknown } | undefined)?.new_state;
  return typeof newState === "string" && newState.length > 0;
}
// A skewed client clock asking early must not spin; floor the reschedule.
const MIN_SNOOZE_RESCHEDULE_MS = 5_000;
// `next_snooze_expiry` is serialized at whole-second RFC3339 precision while
// the stored expiry can carry subsecond precision, so firing exactly at the
// reported instant can land up to a second before the row is actually
// eligible: the re-read then reports the same (still-future) expiry string,
// and an unchanged effect dependency never rearms the timeout. Firing a
// second late instead guarantees the read crosses the real boundary.
const SNOOZE_RESCHEDULE_BUFFER_MS = 1_000;

type NeedsYouInboxRefresh = (targetWorkspaceId: string, manual?: boolean) => Promise<void>;

// Applies the boot-hydration producer (needs-you-inbox
// design-01#Data-and-contracts) via seedNeedsYouInboxBoot, so the badge
// carries a value before the live read below ever resolves. A
// useLayoutEffect, not useEffect, so it always runs before this hook's own
// refresh-trigger effects in the same commit -- seedNeedsYouInboxBoot's own
// generation-0 guard makes the ordering a belt-and-suspenders correctness
// property rather than the only thing preventing a stale overwrite, but boot
// data seeding after the first live read started would otherwise waste the
// one chance it has to avoid the pre-read flash.
function useNeedsYouInboxBootSeed(
  enabled: boolean,
  workspaceId: string | null,
  storeApi: ReturnType<typeof useAppStoreApi>,
) {
  const seededRef = useRef(false);
  useLayoutEffect(() => {
    if (!enabled || !workspaceId || seededRef.current) return;
    seededRef.current = true;
    const boot = readBootPayload().initialState?.needsYouInboxBoot;
    if (!boot || boot.workspaceId !== workspaceId) return;
    storeApi.getState().seedNeedsYouInboxBoot(workspaceId, {
      count: boot.count,
      hasMore: boot.hasMore,
      nextSnoozeExpiry: boot.nextSnoozeExpiry,
    });
  }, [enabled, workspaceId, storeApi]);
}

// Trigger: WS action-based (session.pending_action_changed,
// session.state_changed) and edge-detected WS (re)connect. Both live in one
// hook keyed on connectionStatus so a client created after this hook mounts
// is picked up the moment status first changes.
function useNeedsYouInboxWsRefresh(
  enabled: boolean,
  workspaceId: string | null,
  refresh: (targetWorkspaceId: string) => Promise<void>,
  storeApi: ReturnType<typeof useAppStoreApi>,
  scope: { connectionStatus: string; key: string },
) {
  const onEvent = useCallback(() => {
    storeApi.getState().bumpNeedsYouInboxRefreshTick();
  }, [storeApi]);
  const onReconnect = useCallback(
    (targetWorkspaceId: string) => {
      void refresh(targetWorkspaceId);
    },
    [refresh],
  );
  useInboxWsRefresh({
    enabled,
    workspaceId,
    connectionStatus: scope.connectionStatus,
    scopeKey: scope.key,
    events: NEEDS_YOU_WS_EVENTS,
    onEvent,
    onReconnect,
    triggerOnInitialConnect: true,
    shouldRefresh: shouldRefreshNeedsYouInboxEvent,
  });
}

function useNeedsYouInboxTickRefresh(
  refreshTick: number,
  manualRetryTick: number,
  enabled: boolean,
  workspaceId: string | null,
  refresh: NeedsYouInboxRefresh,
) {
  const lastTickRef = useRef(refreshTick);
  useEffect(() => {
    if (lastTickRef.current === refreshTick) return;
    lastTickRef.current = refreshTick;
    if (enabled && workspaceId) void refresh(workspaceId);
  }, [refreshTick, enabled, workspaceId, refresh]);

  const lastManualRetryTickRef = useRef(manualRetryTick);
  useEffect(() => {
    if (lastManualRetryTickRef.current === manualRetryTick) return;
    lastManualRetryTickRef.current = manualRetryTick;
    if (enabled && workspaceId) void refresh(workspaceId, true);
  }, [manualRetryTick, enabled, workspaceId, refresh]);
}

/**
 * Owns every Needs-you Inbox refresh trigger (design-02#Control-flow) and the
 * snooze-expiry timer. Mounted once, unconditionally of route, so the badge
 * stays right whether or not the Inbox is open. The Inbox route component
 * subscribes to the same slice and adds no triggers of its
 * own -- it may call `refresh` again on mount, which is a harmless extra
 * bounded read.
 */
export function useNeedsYouInboxController() {
  const enabled = useFeature("needsYouInbox");
  const workspaceId = useAppStore((s) => s.workspaces.activeId);
  const authUserId = useAppStore((s) => s.auth.user?.id ?? null);
  const authenticated = useAppStore((s) => s.auth.authenticated);
  const authMode = useAppStore((s) => s.auth.mode);
  const connectionStatus = useAppStore((s) => s.connection.status);
  const nextSnoozeExpiry = useAppStore(selectNeedsYouInboxNextSnoozeExpiry);
  const refreshTick = useAppStore((s) => s.needsYouInbox.refreshTick);
  const manualRetryTick = useAppStore((s) => s.needsYouInbox.manualRetryTick);
  const storeApi = useAppStoreApi();
  const scopeKey = `${enabled ? 1 : 0}|${workspaceId ?? ""}|${authenticated ? 1 : 0}|${authMode}|${authUserId ?? ""}`;
  const coordinatorRef = useRef<NeedsYouInboxRefreshCoordinator | null>(null);

  useNeedsYouInboxBootSeed(enabled, workspaceId, storeApi);

  useEffect(() => {
    if (!enabled || !workspaceId) {
      coordinatorRef.current?.dispose();
      coordinatorRef.current = null;
      return;
    }

    let readGeneration = 0;
    const coordinator: NeedsYouInboxRefreshCoordinator = new NeedsYouInboxRefreshCoordinator(
      scopeKey,
      async (signal) => {
        const { beginNeedsYouInboxRead, setNeedsYouInboxPage } = storeApi.getState();
        const generation = beginNeedsYouInboxRead(workspaceId);
        readGeneration = generation;
        const page = await listClarificationInbox(workspaceId, { init: { signal } });
        if (signal.aborted || coordinatorRef.current !== coordinator) return;
        setNeedsYouInboxPage(workspaceId, generation, {
          bundles: page.bundles,
          count: page.count,
          hiddenCount: page.hidden_count,
          nextSnoozeExpiry: page.next_snooze_expiry,
          hasMore: page.next_cursor !== undefined,
        });
      },
      () => {
        if (coordinatorRef.current !== coordinator) return;
        storeApi.getState().setNeedsYouInboxError(workspaceId, readGeneration);
      },
    );
    coordinatorRef.current = coordinator;
    return () => {
      coordinator.dispose();
      if (coordinatorRef.current === coordinator) coordinatorRef.current = null;
    };
  }, [enabled, workspaceId, scopeKey, storeApi]);

  const refresh = useCallback(
    (targetWorkspaceId: string, manual = false) => {
      if (!enabled || !workspaceId || targetWorkspaceId !== workspaceId) return Promise.resolve();
      const coordinator = coordinatorRef.current;
      if (!coordinator || coordinator.scopeKey !== scopeKey) return Promise.resolve();
      return coordinator.refresh(manual);
    },
    [enabled, workspaceId, scopeKey],
  );

  // Trigger: route mount / workspace change is handled by whichever component
  // reads the active workspace first landing here too, since this hook itself
  // re-reads the moment `workspaceId` changes.
  useEffect(() => {
    if (!enabled || !workspaceId) return;
    void refresh(workspaceId);
  }, [enabled, workspaceId, refresh]);

  useNeedsYouInboxWsRefresh(enabled, workspaceId, refresh, storeApi, {
    connectionStatus,
    key: scopeKey,
  });

  // Applies WS-triggered and explicit retry ticks bumped above.
  useNeedsYouInboxTickRefresh(refreshTick, manualRetryTick, enabled, workspaceId, refresh);

  // Trigger: tab visibility regained (coalesced with focus/pageshow/online).
  useForegroundRefresh(
    () => {
      if (workspaceId) return refresh(workspaceId);
      return Promise.resolve();
    },
    enabled && !!workspaceId,
    scopeKey,
  );

  // Trigger: bounded periodic re-read, only while the tab is visible.
  useEffect(() => {
    if (!enabled || !workspaceId) return;
    const interval = window.setInterval(() => {
      if (document.visibilityState === "visible") void refresh(workspaceId);
    }, INBOX_PERIODIC_REFRESH_MS);
    return () => window.clearInterval(interval);
  }, [enabled, workspaceId, refresh, scopeKey]);

  // Snooze-expiry timer: cancelled and re-armed whenever the workspace or the
  // carried expiry changes, so it never fires for a workspace the operator
  // has left.
  useEffect(() => {
    if (!enabled || !workspaceId || !nextSnoozeExpiry) return;
    const delay = Math.max(
      new Date(nextSnoozeExpiry).getTime() - Date.now() + SNOOZE_RESCHEDULE_BUFFER_MS,
      MIN_SNOOZE_RESCHEDULE_MS,
    );
    const timeout = window.setTimeout(() => void refresh(workspaceId), delay);
    return () => window.clearTimeout(timeout);
  }, [enabled, workspaceId, nextSnoozeExpiry, refresh, scopeKey]);

  return refresh;
}
