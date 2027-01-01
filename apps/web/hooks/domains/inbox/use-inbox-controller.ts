import { useCallback, useEffect, useLayoutEffect, useRef } from "react";
import { useAppStore, useAppStoreApi } from "@/components/state-provider";
import { useFeature } from "@/hooks/domains/features/use-feature";
import { useForegroundRefresh } from "@/hooks/use-foreground-refresh";
import { listInbox } from "@/lib/api/domains/inbox-api";
import { readBootPayload } from "@/src/boot-payload";
import type { BackendMessageMap, BackendMessageType } from "@/lib/types/backend";
import { NeedsYouInboxRefreshCoordinator } from "../needs-you-inbox/needs-you-inbox-refresh-coordinator";
import {
  INBOX_PERIODIC_REFRESH_MS,
  useInboxWsRefresh,
} from "../needs-you-inbox/use-inbox-ws-refresh";

const INBOX_WS_EVENTS: readonly BackendMessageType[] = [
  "session.pending_action_changed",
  "session.state_changed",
  "task.updated",
  "task.state_changed",
  "task.deleted",
];

function shouldRefreshInboxEvent(
  event: BackendMessageType,
  message: BackendMessageMap[BackendMessageType],
): boolean {
  if (event !== "session.state_changed") return true;
  const newState = (message?.payload as { new_state?: unknown } | undefined)?.new_state;
  return typeof newState === "string" && newState.length > 0;
}

function useInboxBootSeed(
  identity: string,
  enabled: boolean,
  workspaceId: string | null,
  store: ReturnType<typeof useAppStoreApi>,
) {
  const initialIdentity = useRef(identity);
  const seeded = useRef(false);
  useLayoutEffect(() => {
    if (initialIdentity.current !== identity) {
      initialIdentity.current = identity;
      seeded.current = true;
      store.getState().clearInbox();
      return;
    }
    if (!enabled || !workspaceId || seeded.current) return;
    seeded.current = true;
    const seed = readBootPayload().initialState?.inboxBoot;
    if (seed?.workspaceId === workspaceId) {
      store.getState().seedInboxBoot(workspaceId, {
        count: seed.count,
        hasMore: seed.hasMore,
      });
    }
  }, [enabled, identity, workspaceId, store]);
}

function useHiddenInboxRefresh(
  enabled: boolean,
  workspaceId: string | null,
  hiddenRefreshTick: number,
  scopeKey: string,
  store: ReturnType<typeof useAppStoreApi>,
) {
  const controllerRef = useRef<AbortController | null>(null);
  const refreshHidden = useCallback(
    async (targetWorkspaceId: string) => {
      if (!enabled || !workspaceId || targetWorkspaceId !== workspaceId) return;
      controllerRef.current?.abort();
      const controller = new AbortController();
      controllerRef.current = controller;
      const generation = store.getState().beginHiddenInboxRead(workspaceId);
      try {
        const page = await listInbox(workspaceId, "hidden", {
          init: { signal: controller.signal },
        });
        if (controller.signal.aborted || controllerRef.current !== controller) return;
        store.getState().setHiddenInboxPage(workspaceId, generation, {
          items: page.items,
          sources: page.sources,
          hiddenTotal: page.hidden_total,
          nextWakeAt: page.next_wake_at,
        });
      } catch {
        if (!controller.signal.aborted && controllerRef.current === controller) {
          store.getState().setHiddenInboxError(workspaceId, generation);
        }
      }
    },
    [enabled, workspaceId, store],
  );

  const lastRefreshTick = useRef(hiddenRefreshTick);
  useEffect(() => {
    if (lastRefreshTick.current === hiddenRefreshTick) return;
    lastRefreshTick.current = hiddenRefreshTick;
    if (workspaceId) void refreshHidden(workspaceId);
  }, [hiddenRefreshTick, refreshHidden, workspaceId]);

  const lastRefreshScope = useRef(scopeKey);
  useEffect(() => {
    if (lastRefreshScope.current === scopeKey) return;
    lastRefreshScope.current = scopeKey;
    if (enabled && workspaceId) void refreshHidden(workspaceId);
  }, [enabled, refreshHidden, scopeKey, workspaceId]);

  useEffect(
    () => () => {
      controllerRef.current?.abort();
      controllerRef.current = null;
    },
    [scopeKey],
  );
  return refreshHidden;
}

function usePeriodicInboxRefresh(
  enabled: boolean,
  workspaceId: string | null,
  refresh: (targetWorkspaceId: string) => Promise<void>,
) {
  useEffect(() => {
    if (!enabled || !workspaceId) return;
    const interval = window.setInterval(() => {
      if (document.visibilityState === "visible") void refresh(workspaceId);
    }, INBOX_PERIODIC_REFRESH_MS);
    return () => window.clearInterval(interval);
  }, [enabled, workspaceId, refresh]);
}

function useInboxControllerTriggers({
  enabled,
  workspaceId,
  connectionStatus,
  scopeKey,
  refreshTick,
  retryTick,
  nextWakeAt,
  refresh,
  refreshHidden,
  store,
}: {
  enabled: boolean;
  workspaceId: string | null;
  connectionStatus: string;
  scopeKey: string;
  refreshTick: number;
  retryTick: number;
  nextWakeAt: string | null;
  refresh: (targetWorkspaceId: string, manual?: boolean) => Promise<void>;
  refreshHidden: (targetWorkspaceId: string) => Promise<void>;
  store: ReturnType<typeof useAppStoreApi>;
}) {
  const onInboxEvent = useCallback(() => store.getState().bumpInboxRefreshTick(), [store]);

  useInboxWsRefresh({
    enabled,
    workspaceId,
    connectionStatus,
    scopeKey,
    events: INBOX_WS_EVENTS,
    onEvent: onInboxEvent,
    onReconnect: (targetWorkspaceId) => void refresh(targetWorkspaceId),
    triggerOnInitialConnect: true,
    shouldRefresh: shouldRefreshInboxEvent,
  });

  const lastRefreshTicks = useRef({ refreshTick, retryTick });
  useEffect(() => {
    const manual = lastRefreshTicks.current.retryTick !== retryTick;
    const changed = manual || lastRefreshTicks.current.refreshTick !== refreshTick;
    lastRefreshTicks.current = { refreshTick, retryTick };
    if (!changed || !workspaceId) return;
    void refresh(workspaceId, manual);
  }, [refreshTick, retryTick, refresh, workspaceId]);

  useForegroundRefresh(
    () => {
      if (workspaceId) void refresh(workspaceId);
    },
    enabled && Boolean(workspaceId),
    scopeKey,
  );

  usePeriodicInboxRefresh(enabled, workspaceId, refresh);

  useEffect(() => {
    if (!enabled || !workspaceId || !nextWakeAt) return;
    const delay = Math.max(Date.parse(nextWakeAt) - Date.now() + 1_000, 5_000);
    const timeout = window.setTimeout(() => {
      void refresh(workspaceId);
      void refreshHidden(workspaceId);
    }, delay);
    return () => window.clearTimeout(timeout);
  }, [enabled, workspaceId, nextWakeAt, refresh, refreshHidden, scopeKey]);
}

export function useInboxController() {
  const enabled = useFeature("needsYouInbox");
  const workspaceId = useAppStore((state) => state.workspaces.activeId);
  const connectionStatus = useAppStore((state) => state.connection.status);
  const identity = useAppStore(
    (state) => `${state.auth.mode}|${state.auth.authenticated}|${state.auth.user?.id ?? ""}`,
  );
  const refreshTick = useAppStore((state) => state.inbox.refreshTick);
  const retryTick = useAppStore((state) => state.inbox.retryTick);
  const hiddenRefreshTick = useAppStore((state) => state.inbox.hiddenRefreshTick);
  const nextWakeAt = useAppStore((state) => {
    const activeId = state.workspaces.activeId;
    return activeId ? (state.inbox.byWorkspaceId[activeId]?.nextWakeAt ?? null) : null;
  });
  const store = useAppStoreApi();
  const scopeKey = `${enabled}|${workspaceId ?? ""}|${identity}`;
  const coordinatorRef = useRef<NeedsYouInboxRefreshCoordinator | null>(null);

  useInboxBootSeed(identity, enabled, workspaceId, store);
  const refreshHidden = useHiddenInboxRefresh(
    enabled,
    workspaceId,
    hiddenRefreshTick,
    scopeKey,
    store,
  );

  useEffect(() => {
    if (!enabled || !workspaceId) {
      coordinatorRef.current?.dispose();
      coordinatorRef.current = null;
      return;
    }

    let generation = 0;
    const owner = new NeedsYouInboxRefreshCoordinator(
      scopeKey,
      async (signal) => {
        generation = store.getState().beginInboxRead(workspaceId);
        const page = await listInbox(workspaceId, "needs-you", { init: { signal } });
        if (signal.aborted || coordinatorRef.current !== owner) return;
        store.getState().setInboxPage(workspaceId, generation, {
          items: page.items,
          sources: page.sources,
          hiddenTotal: page.hidden_total,
          nextWakeAt: page.next_wake_at,
        });
      },
      () => {
        if (coordinatorRef.current === owner)
          store.getState().setInboxError(workspaceId, generation);
      },
    );
    coordinatorRef.current = owner;
    void owner.refresh();
    return () => {
      owner.dispose();
      if (coordinatorRef.current === owner) coordinatorRef.current = null;
    };
  }, [enabled, workspaceId, scopeKey, store]);

  const refresh = useCallback(
    (targetWorkspaceId: string, manual = false) => {
      if (!enabled || !workspaceId || targetWorkspaceId !== workspaceId) return Promise.resolve();
      const owner = coordinatorRef.current;
      if (!owner || owner.scopeKey !== scopeKey) return Promise.resolve();
      return owner.refresh(manual);
    },
    [enabled, workspaceId, scopeKey],
  );

  useInboxControllerTriggers({
    enabled,
    workspaceId,
    connectionStatus,
    scopeKey,
    refreshTick,
    retryTick,
    nextWakeAt,
    refresh,
    refreshHidden,
    store,
  });
}
