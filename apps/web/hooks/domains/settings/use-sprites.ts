"use client";

import { useCallback, useEffect } from "react";
import { getSpritesStatus, listSpritesInstances } from "@/lib/api/domains/sprites-api";
import { useAppStore } from "@/components/state-provider";

export function useSprites(secretId?: string) {
  const activeSecretId = useAppStore((state) => state.sprites.secretId);
  const storedStatus = useAppStore((state) => state.sprites.status);
  const storedInstances = useAppStore((state) => state.sprites.instances);
  const loaded = useAppStore((state) => state.sprites.loaded);
  const loading = useAppStore((state) => state.sprites.loading);
  const loadFailed = useAppStore((state) => state.sprites.loadFailed);
  const setSpritesSecretId = useAppStore((state) => state.setSpritesSecretId);
  const beginSpritesLoad = useAppStore((state) => state.beginSpritesLoad);
  const setSpritesSnapshot = useAppStore((state) => state.setSpritesSnapshot);
  const setSpritesLoadFailed = useAppStore((state) => state.setSpritesLoadFailed);
  const matchesSecret = activeSecretId === (secretId ?? null);

  const load = useCallback(
    async (retry: boolean) => {
      const generation = secretId ? beginSpritesLoad(secretId, retry) : null;
      if (!secretId || generation === null) return;
      const [status, instances] = await Promise.allSettled([
        getSpritesStatus(secretId, { cache: "no-store" }),
        listSpritesInstances(secretId, { cache: "no-store" }),
      ]);
      if (status.status === "fulfilled" && instances.status === "fulfilled") {
        setSpritesSnapshot(generation, status.value, instances.value ?? []);
      } else {
        setSpritesLoadFailed(generation, status.status === "fulfilled" ? status.value : null);
      }
    },
    [beginSpritesLoad, secretId, setSpritesLoadFailed, setSpritesSnapshot],
  );

  useEffect(() => {
    if (!secretId) return;
    if (activeSecretId !== secretId) {
      setSpritesSecretId(secretId);
      return;
    }
    if (!loaded && !loading) void load(false);
  }, [activeSecretId, load, loaded, loading, secretId, setSpritesSecretId]);

  const retry = useCallback(() => void load(true), [load]);

  return {
    status: matchesSecret ? storedStatus : null,
    instances: matchesSecret ? storedInstances : [],
    loaded: matchesSecret && loaded,
    loading: !matchesSecret || loading,
    loadFailed: matchesSecret && loadFailed,
    retry,
  };
}
