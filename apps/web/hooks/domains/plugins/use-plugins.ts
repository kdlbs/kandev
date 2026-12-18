"use client";

import { useEffect, useRef } from "react";
import { listPlugins } from "@/lib/api/domains/plugins-api";
import { t } from "@/lib/i18n";
import { useAppStore, useAppStoreApi } from "@/components/state-provider";
import type { StoreApi } from "zustand";
import type { AppState } from "@/lib/state/store";

const inFlightLoads = new WeakMap<StoreApi<AppState>, Promise<void>>();
const loadGenerations = new WeakMap<StoreApi<AppState>, number>();

/**
 * One shared plugin-list load per store. Settings search and the Settings menu
 * counts both mount `usePlugins`; deduping here prevents duplicate GETs and
 * keeps a slow response from overwriting a newer list.
 */
function ensurePluginsLoaded(store: StoreApi<AppState>, force = false): Promise<void> {
  const state = store.getState();
  // A read started before an install or removal cannot confirm its outcome.
  if (!force) {
    const existing = inFlightLoads.get(store);
    if (existing) return existing;
    if (state.plugins.loading) return Promise.resolve();
  }

  const generation = (loadGenerations.get(store) ?? 0) + 1;
  loadGenerations.set(store, generation);
  state.setPluginsLoading(true);

  const request = listPlugins({ cache: "no-store" })
    .then((response) => {
      if (loadGenerations.get(store) !== generation) return;
      store.getState().setPlugins(response);
    })
    .catch((err) => {
      if (loadGenerations.get(store) !== generation) return;
      store
        .getState()
        .setPluginsError(err instanceof Error ? err.message : t("plugins:failedToLoadPlugins"));
    })
    .finally(() => {
      if (loadGenerations.get(store) !== generation) return;
      inFlightLoads.delete(store);
      store.getState().setPluginsLoading(false);
    });

  inFlightLoads.set(store, request);
  return request;
}

/**
 * Loads the plugin registry into the store on mount. Mirrors
 * hooks/domains/settings/use-secrets.ts: the slice only holds
 * setPlugins/setPluginsLoading/setPluginsError — the fetch + dispatch lives
 * here, per the "Never fetch data directly in components" data-flow rule.
 */
export function usePlugins() {
  const store = useAppStoreApi();
  const storeRef = useRef(store);
  storeRef.current = store;
  const items = useAppStore((state) => state.plugins.items);
  const loaded = useAppStore((state) => state.plugins.loaded);
  const loading = useAppStore((state) => state.plugins.loading);
  const error = useAppStore((state) => state.plugins.error);

  useEffect(() => {
    void ensurePluginsLoaded(storeRef.current);
  }, []);

  return {
    items,
    loaded,
    loading,
    error,
    reload: () => ensurePluginsLoaded(storeRef.current, true),
  };
}
