import { useEffect, useLayoutEffect, useRef } from "react";
import { useAppStore, useAppStoreApi } from "@/components/state-provider";
import { useFeature } from "@/hooks/domains/features/use-feature";
import { listPRAttention } from "@/lib/api/domains/pr-attention-api";
import { readBootPayload } from "@/src/boot-payload";
import { NeedsYouInboxRefreshCoordinator } from "./needs-you-inbox-refresh-coordinator";
import { loadMorePRAttention, requestPRAttentionRefresh } from "./pr-attention-requests";

/** Independent request owner, driven by the existing app-wide Inbox refresh triggers. */
export function usePRAttentionController() {
  const enabled = useFeature("needsYouInbox");
  const workspaceId = useAppStore((s) => s.workspaces.activeId);
  const identity = useAppStore(
    (s) => `${s.auth.mode}|${s.auth.authenticated}|${s.auth.user?.id ?? ""}`,
  );
  const refreshTick = useAppStore((s) => s.prAttention.refreshTick);
  const retryTick = useAppStore((s) => s.prAttention.retryTick);
  const loadMoreTick = useAppStore((s) => s.prAttention.loadMoreTick);
  const store = useAppStoreApi();
  const coordinator = useRef<NeedsYouInboxRefreshCoordinator | null>(null);
  const manualRequested = useRef(false);
  const initialIdentity = useRef(identity);
  const seeded = useRef(false);
  const bootEligible = useRef(true);
  const scope = `${enabled}|${workspaceId}|${identity}`;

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
