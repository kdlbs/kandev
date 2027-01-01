"use client";

import { useEffect } from "react";
import { getSpritesStatus, listSpritesInstances } from "@/lib/api/domains/sprites-api";
import { useAppStore } from "@/components/state-provider";

export function useSprites(secretId?: string) {
  const activeSecretId = useAppStore((state) => state.sprites.secretId);
  const storedStatus = useAppStore((state) => state.sprites.status);
  const storedInstances = useAppStore((state) => state.sprites.instances);
  const loaded = useAppStore((state) => state.sprites.loaded);
  const loading = useAppStore((state) => state.sprites.loading);
  const setSpritesSecretId = useAppStore((state) => state.setSpritesSecretId);
  const beginSpritesLoad = useAppStore((state) => state.beginSpritesLoad);
  const setSpritesSnapshot = useAppStore((state) => state.setSpritesSnapshot);
  const setSpritesLoadFailed = useAppStore((state) => state.setSpritesLoadFailed);
  const matchesSecret = activeSecretId === (secretId ?? null);

  useEffect(() => {
    if (!secretId) return;
    if (activeSecretId !== secretId) {
      setSpritesSecretId(secretId);
      return;
    }
    if (loaded || loading || !beginSpritesLoad(secretId)) return;

    Promise.all([
      getSpritesStatus(secretId, { cache: "no-store" }),
      listSpritesInstances(secretId, { cache: "no-store" }),
    ])
      .then(([statusRes, instancesRes]) => {
        setSpritesSnapshot(secretId, statusRes, instancesRes ?? []);
      })
      .catch(() => {
        setSpritesLoadFailed(secretId);
      });
  }, [
    activeSecretId,
    beginSpritesLoad,
    loaded,
    loading,
    secretId,
    setSpritesLoadFailed,
    setSpritesSecretId,
    setSpritesSnapshot,
  ]);

  return {
    status: matchesSecret ? storedStatus : null,
    instances: matchesSecret ? storedInstances : [],
    loaded: matchesSecret && loaded,
    loading: !matchesSecret || loading,
  };
}
