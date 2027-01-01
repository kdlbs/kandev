import { useCallback, useEffect, useLayoutEffect, useRef } from "react";
import { useAppStore, useAppStoreApi } from "@/components/state-provider";
import { useFeature } from "@/hooks/domains/features/use-feature";
import { useForegroundRefresh } from "@/hooks/use-foreground-refresh";
import { listPRAttention } from "@/lib/api/domains/pr-attention-api";
import type { BackendMessageType } from "@/lib/types/backend";
import { readBootPayload } from "@/src/boot-payload";
import { NeedsYouInboxRefreshCoordinator } from "./needs-you-inbox-refresh-coordinator";
import { loadMorePRAttention, requestPRAttentionRefresh } from "./pr-attention-requests";
import { INBOX_PERIODIC_REFRESH_MS, useInboxWsRefresh } from "./use-inbox-ws-refresh";

const PR_ATTENTION_WS_EVENTS: readonly BackendMessageType[] = [
  "github.task_pr.updated",
  "github.task_pr.deleted",
  "task.updated",
  "task.state_changed",
  "task.deleted",
  "session.state_changed",
];

function usePRAttentionBootSeed(
  identity: string,
  enabled: boolean,
  workspaceId: string | null,
  store: ReturnType<typeof useAppStoreApi>,
) {
  const initialIdentity = useRef(identity);
  const seeded = useRef(false);
  const bootEligible = useRef(true);

  useLayoutEffect(() => {
    if (initialIdentity.current !== identity) {
      initialIdentity.current = identity;
      bootEligible.current = false;
      store.getState().clearPRAttention();
    }
    if (seeded.current || !bootEligible.current || !enabled || !workspaceId) return;
    seeded.current = true;
    const seed = readBootPayload().initialState?.prAttentionBoot;
    if (seed?.workspaceId === workspaceId) store.getState().seedPRAttentionBoot(seed);
  }, [identity, enabled, workspaceId, store]);
}

/** Independent request owner with its own WS, foreground, and periodic triggers. */
export function usePRAttentionController() {
  const enabled = useFeature("needsYouInbox");
  const workspaceId = useAppStore((s) => s.workspaces.activeId);
  const connectionStatus = useAppStore((s) => s.connection.status);
  const identity = useAppStore(
    (s) => `${s.auth.mode}|${s.auth.authenticated}|${s.auth.user?.id ?? ""}`,
  );
  const refreshTick = useAppStore((s) => s.prAttention.refreshTick);
  const retryTick = useAppStore((s) => s.prAttention.retryTick);
  const loadMoreTick = useAppStore((s) => s.prAttention.loadMoreTick);
  const store = useAppStoreApi();
  const coordinator = useRef<NeedsYouInboxRefreshCoordinator | null>(null);
  const manualRequested = useRef(false);
  const scope = `${enabled}|${workspaceId}|${identity}`;

  usePRAttentionBootSeed(identity, enabled, workspaceId, store);

  useEffect(() => {
    if (!enabled || !workspaceId) return;
    let generation = 0;
    const owner = new NeedsYouInboxRefreshCoordinator(
      scope,
      async (signal) => {
        generation = store.getState().beginPRAttentionRead(workspaceId);
        if (manualRequested.current) {
          manualRequested.current = false;
          await requestPRAttentionRefresh(store, workspaceId, signal);
        }
        const page = await listPRAttention(workspaceId, undefined, { init: { signal } });
        if (!signal.aborted && coordinator.current === owner) {
          store.getState().setPRAttentionPage(workspaceId, generation, page);
        }
      },
      () => {
        if (coordinator.current === owner)
          store.getState().setPRAttentionError(workspaceId, generation);
      },
    );
    coordinator.current = owner;
    void owner.refresh();
    return () => {
      owner.dispose();
      manualRequested.current = false;
      if (coordinator.current === owner) coordinator.current = null;
    };
  }, [enabled, workspaceId, scope, store]);

  const refreshFromTrigger = useCallback(() => {
    if (!enabled || !workspaceId) return Promise.resolve();
    const owner = coordinator.current;
    if (!owner || owner.scopeKey !== scope) return Promise.resolve();
    return owner.refresh();
  }, [enabled, workspaceId, scope]);

  const onWsEvent = useCallback(() => {
    store.getState().bumpPRAttentionRefreshTick();
  }, [store]);

  const onWsReconnect = useCallback(() => {
    void refreshFromTrigger();
  }, [refreshFromTrigger]);

  useInboxWsRefresh({
    enabled,
    workspaceId,
    connectionStatus,
    scopeKey: scope,
    events: PR_ATTENTION_WS_EVENTS,
    onEvent: onWsEvent,
    onReconnect: onWsReconnect,
  });

  useForegroundRefresh(refreshFromTrigger, enabled && !!workspaceId, scope);

  useEffect(() => {
    if (!enabled || !workspaceId) return;
    const interval = window.setInterval(() => {
      if (document.visibilityState === "visible") void refreshFromTrigger();
    }, INBOX_PERIODIC_REFRESH_MS);
    return () => window.clearInterval(interval);
  }, [enabled, workspaceId, refreshFromTrigger]);

  const lastTicks = useRef({ refreshTick, retryTick });
  useEffect(() => {
    const manual = lastTicks.current.retryTick !== retryTick;
    const changed = manual || lastTicks.current.refreshTick !== refreshTick;
    lastTicks.current = { refreshTick, retryTick };
    if (!changed || coordinator.current?.scopeKey !== scope) return;
    if (
      manual &&
      workspaceId &&
      store.getState().prAttention.byWorkspaceId[workspaceId]?.status === "loading"
    )
      return;
    if (manual) manualRequested.current = true;
    void coordinator.current.refresh(manual);
  }, [refreshTick, retryTick, scope, workspaceId, store]);

  const lastMore = useRef(loadMoreTick);
  useEffect(() => {
    if (lastMore.current === loadMoreTick || !enabled || !workspaceId) return;
    lastMore.current = loadMoreTick;
    const abort = new AbortController();
    void loadMorePRAttention(store, workspaceId, abort.signal);
    return () => abort.abort();
  }, [loadMoreTick, enabled, workspaceId, scope, store]);
}
