"use client";

import { useEffect, useRef, useState } from "react";
import { listSecrets } from "@/lib/api/domains/secrets-api";
import { useOrgSecretOptions } from "./use-org-secret-options";
import { ApiError } from "@/lib/api/client";
import { useAppStore, useAppStoreApi } from "@/components/state-provider";
import type { SecretListItem, SecretScope } from "@/lib/types/http-secrets";

export function filterGlobalSecrets(items: SecretListItem[]): SecretListItem[] {
  return items.filter((item) => item.scope !== "workspace" && item.owner_kind !== "org");
}

function selectSecretItems(
  scope: SecretScope,
  scopedCurrent: boolean,
  globalItems: SecretListItem[],
  scopedItems: SecretListItem[],
): SecretListItem[] {
  if (scope === "global") return filterGlobalSecrets(globalItems);
  return scopedCurrent ? scopedItems : [];
}

function failureItems(
  error: unknown,
  initialItems: SecretListItem[],
  currentItems: SecretListItem[],
): SecretListItem[] {
  return error instanceof ApiError &&
    error.status >= 500 &&
    error.status < 600 &&
    currentItems !== initialItems
    ? currentItems
    : [];
}

type GlobalSecretsLoadOptions = {
  enabled: boolean;
  store: ReturnType<typeof useAppStoreApi>;
  setSecrets: (items: SecretListItem[]) => void;
  setSecretsLoading: (loading: boolean) => void;
  setError: (error: boolean) => void;
};

/** Loads the shared global inventory once and retains it on recoverable failures. */
function useGlobalSecretsLoad({
  enabled,
  store,
  setSecrets,
  setSecretsLoading,
  setError,
}: GlobalSecretsLoadOptions) {
  useEffect(() => {
    if (!enabled) return;
    const currentState = store.getState().secrets;
    if (currentState.loaded || currentState.loading) return;
    const initialItems = currentState.items;
    setError(false);
    setSecretsLoading(true);
    listSecrets({ cache: "no-store" })
      .then((response) => {
        const currentItems = store.getState().secrets.items;
        setSecrets(currentItems === initialItems ? (response ?? []) : currentItems);
      })
      .catch((err) => {
        setError(true);
        setSecrets(failureItems(err, initialItems, store.getState().secrets.items));
      })
      .finally(() => setSecretsLoading(false));
  }, [enabled, setError, setSecrets, setSecretsLoading, store]);
}

function useScopedSecretItems(
  scope: SecretScope,
  workspaceId: string | undefined,
  initialItems: SecretListItem[] | undefined,
) {
  const [items, setItems] = useState<SecretListItem[]>(initialItems ?? []);
  const [loaded, setLoaded] = useState(initialItems !== undefined);
  const [loading, setLoading] = useState(false);
  const [error, setError] = useState(false);
  const key = `${scope}:${workspaceId ?? ""}`;
  const [loadedKey, setLoadedKey] = useState(key);
  const mutationGeneration = useRef(0);

  useEffect(() => {
    if (scope === "global") return;

    const controller = new AbortController();
    let cancelled = false;
    setItems(initialItems ?? []);
    setLoadedKey(key);
    setLoaded(initialItems !== undefined);
    setError(false);
    setLoading(initialItems === undefined && Boolean(workspaceId));

    if (!workspaceId || initialItems !== undefined) {
      setLoading(false);
      return () => controller.abort();
    }

    const requestGeneration = mutationGeneration.current;
    listSecrets({ scope, workspaceId, cache: "no-store", init: { signal: controller.signal } })
      .then((response) => {
        if (cancelled) return;
        if (mutationGeneration.current === requestGeneration) setItems(response ?? []);
        setLoaded(true);
      })
      .catch(() => {
        if (cancelled) return;
        setItems([]);
        setLoaded(true);
        setError(true);
      })
      .finally(() => {
        if (!cancelled) setLoading(false);
      });

    return () => {
      cancelled = true;
      controller.abort();
    };
  }, [initialItems, scope, key, workspaceId]);

  return { items, setItems, loaded, loading, error, key, loadedKey, mutationGeneration };
}

function usePersonalSecrets(
  scope: SecretScope = "global",
  workspaceId?: string,
  initialItems?: SecretListItem[],
) {
  const store = useAppStoreApi();
  const globalItems = useAppStore((state) => state.secrets.items);
  const globalLoaded = useAppStore((state) => state.secrets.loaded);
  const globalLoading = useAppStore((state) => state.secrets.loading);
  const setSecrets = useAppStore((state) => state.setSecrets);
  const setSecretsLoading = useAppStore((state) => state.setSecretsLoading);
  const addGlobalSecret = useAppStore((state) => state.addSecret);
  const updateGlobalSecret = useAppStore((state) => state.updateSecret);
  const removeGlobalSecret = useAppStore((state) => state.removeSecret);
  const [globalError, setGlobalError] = useState(false);
  const scoped = useScopedSecretItems(scope, workspaceId, initialItems);

  useGlobalSecretsLoad({
    enabled: scope === "global" && !globalLoaded && !globalLoading,
    store,
    setSecrets,
    setSecretsLoading,
    setError: setGlobalError,
  });

  const scopedCurrent = scoped.loadedKey === scoped.key;
  const items = selectSecretItems(scope, scopedCurrent, globalItems, scoped.items);
  const loaded = scope === "global" ? globalLoaded : scopedCurrent && scoped.loaded;
  const loading =
    scope === "global" ? globalLoading : Boolean(workspaceId) && (!scopedCurrent || scoped.loading);
  const error =
    scope === "global"
      ? globalError && items.length === 0
      : scopedCurrent && scoped.error && items.length === 0;

  const addSecret = (item: SecretListItem) => {
    if (scope === "global") {
      addGlobalSecret(item);
      return;
    }
    scoped.mutationGeneration.current += 1;
    scoped.setItems((current) => [...current, item]);
  };

  const updateSecret = (item: SecretListItem) => {
    if (scope === "global") {
      updateGlobalSecret(item);
      return;
    }
    scoped.mutationGeneration.current += 1;
    scoped.setItems((current) =>
      current.map((value) => (value.id === item.id ? { ...value, ...item } : value)),
    );
  };

  const removeSecret = (id: string) => {
    if (scope === "global") {
      removeGlobalSecret(id);
      return;
    }
    scoped.mutationGeneration.current += 1;
    scoped.setItems((current) => current.filter((item) => item.id !== id));
  };

  return { items, loaded, loading, error, addSecret, updateSecret, removeSecret };
}

export function useSecrets(
  scope: SecretScope = "global",
  workspaceId?: string,
  initialItems?: SecretListItem[],
  includeOrg = false,
) {
  const personal = usePersonalSecrets(scope, workspaceId, initialItems);
  const org = useOrgSecretOptions(includeOrg && scope === "global");
  return {
    items: includeOrg ? [...personal.items, ...org.items] : personal.items,
    loaded: personal.loaded && org.loaded,
    loading: personal.loading || !org.loaded,
    failed: personal.error || org.failed,
    error: personal.error || org.failed,
    addSecret: (item: SecretListItem) =>
      item.owner_kind === "org"
        ? org.setItems((items) => [...items, item])
        : personal.addSecret(item),
    updateSecret: (item: SecretListItem) =>
      item.owner_kind === "org"
        ? org.setItems((items) => items.map((value) => (value.id === item.id ? item : value)))
        : personal.updateSecret(item),
    removeSecret: (id: string) => {
      if (org.items.some((item) => item.id === id)) {
        org.setItems((items) => items.filter((item) => item.id !== id));
      } else {
        personal.removeSecret(id);
      }
    },
  };
}
