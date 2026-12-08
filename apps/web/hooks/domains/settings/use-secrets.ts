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

  const [scopedItems, setScopedItems] = useState<SecretListItem[]>(initialItems ?? []);
  const [scopedLoaded, setScopedLoaded] = useState(initialItems !== undefined);
  const [scopedLoading, setScopedLoading] = useState(false);
  const scopedKey = `${scope}:${workspaceId ?? ""}`;
  const [loadedScopedKey, setLoadedScopedKey] = useState(scopedKey);
  const scopedMutationGeneration = useRef(0);

  useEffect(() => {
    if (scope !== "global" || globalLoaded || globalLoading) return;
    const currentState = store.getState().secrets;
    if (currentState.loaded || currentState.loading) return;
    const initialItems = currentState.items;
    setSecretsLoading(true);
    listSecrets({ cache: "no-store" })
      .then((response) => {
        const currentItems = store.getState().secrets.items;
        setSecrets(currentItems === initialItems ? (response ?? []) : currentItems);
      })
      .catch((err) => setSecrets(failureItems(err, initialItems, store.getState().secrets.items)))
      .finally(() => setSecretsLoading(false));
  }, [scope, globalLoaded, globalLoading, setSecrets, setSecretsLoading, store]);

  useEffect(() => {
    if (scope === "global") return;

    const controller = new AbortController();
    let cancelled = false;
    setScopedItems(initialItems ?? []);
    setLoadedScopedKey(scopedKey);
    setScopedLoaded(initialItems !== undefined);
    setScopedLoading(initialItems === undefined && Boolean(workspaceId));

    if (!workspaceId || initialItems !== undefined) {
      setScopedLoading(false);
      return () => controller.abort();
    }

    const mutationGeneration = scopedMutationGeneration.current;
    listSecrets({ scope, workspaceId, cache: "no-store", init: { signal: controller.signal } })
      .then((response) => {
        if (cancelled) return;
        if (scopedMutationGeneration.current === mutationGeneration) {
          setScopedItems(response ?? []);
        }
        setScopedLoaded(true);
      })
      .catch(() => {
        if (cancelled) return;
        setScopedItems([]);
        setScopedLoaded(true);
      })
      .finally(() => {
        if (!cancelled) setScopedLoading(false);
      });

    return () => {
      cancelled = true;
      controller.abort();
    };
  }, [initialItems, scope, scopedKey, workspaceId]);

  const scopedCurrent = loadedScopedKey === scopedKey;
  const items = selectSecretItems(scope, scopedCurrent, globalItems, scopedItems);
  const loaded = scope === "global" ? globalLoaded : scopedCurrent && scopedLoaded;
  const loading = scope === "global" ? globalLoading : scopedCurrent && scopedLoading;

  const addSecret = (item: SecretListItem) => {
    if (scope === "global") {
      addGlobalSecret(item);
      return;
    }
    scopedMutationGeneration.current += 1;
    setScopedItems((current) => [...current, item]);
  };

  const updateSecret = (item: SecretListItem) => {
    if (scope === "global") {
      updateGlobalSecret(item);
      return;
    }
    scopedMutationGeneration.current += 1;
    setScopedItems((current) =>
      current.map((value) => (value.id === item.id ? { ...value, ...item } : value)),
    );
  };

  const removeSecret = (id: string) => {
    if (scope === "global") {
      removeGlobalSecret(id);
      return;
    }
    scopedMutationGeneration.current += 1;
    setScopedItems((current) => current.filter((item) => item.id !== id));
  };

  return { items, loaded, loading, addSecret, updateSecret, removeSecret };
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
    failed: org.failed,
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
