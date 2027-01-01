"use client";

import { useCallback, useEffect, useMemo, useState } from "react";
import { useOptionalAppStore } from "@/components/state-provider";

export const SIZE_WARNING_STORAGE_PREFIX = "kandev:database-size-warning:v1";
const GIB = 1024 ** 3;

function hashIdentity(identity: string): string {
  let hash = 0x811c9dc5;
  for (let index = 0; index < identity.length; index += 1) {
    hash ^= identity.charCodeAt(index);
    hash = Math.imul(hash, 0x01000193);
  }
  return (hash >>> 0).toString(16).padStart(8, "0");
}

export function userDatabaseStorageKey(
  prefix: string,
  userScope: string,
  databaseIdentity: string,
): string {
  return `${prefix}:${encodeURIComponent(userScope)}:${hashIdentity(databaseIdentity)}`;
}

export function sizeWarningStorageKey(userScope: string, databaseIdentity: string): string {
  return userDatabaseStorageKey(SIZE_WARNING_STORAGE_PREFIX, userScope, databaseIdentity);
}

function readThreshold(key: string): number | null {
  try {
    const raw = window.localStorage.getItem(key);
    if (!raw) return null;
    const parsed = Number(raw);
    return Number.isFinite(parsed) && parsed > 0 ? parsed : null;
  } catch {
    return null;
  }
}

function writeThreshold(key: string, value: number | null): void {
  try {
    if (value === null) window.localStorage.removeItem(key);
    else window.localStorage.setItem(key, String(value));
  } catch {
    // Storage can be unavailable in private or locked-down contexts.
  }
}

export function useDatabaseSizeWarning(databaseIdentity: string | null) {
  const userScope = useOptionalAppStore(
    (state) => state.auth.user?.id ?? `mode:${state.auth.mode}`,
    "mode:disabled",
  );
  const key = useMemo(
    () => (databaseIdentity ? sizeWarningStorageKey(userScope, databaseIdentity) : null),
    [databaseIdentity, userScope],
  );
  const [thresholdGiB, setThresholdGiB] = useState<number | null>(() =>
    key && typeof window !== "undefined" ? readThreshold(key) : null,
  );

  useEffect(() => {
    setThresholdGiB(key ? readThreshold(key) : null);
  }, [key]);

  const saveThreshold = useCallback(
    (value: number | null) => {
      if (!key) return;
      if (value !== null && (!Number.isFinite(value) || value <= 0)) return;
      writeThreshold(key, value);
      setThresholdGiB(value);
    },
    [key],
  );

  const clearThreshold = useCallback(() => {
    if (!key) return;
    writeThreshold(key, null);
    setThresholdGiB(null);
  }, [key]);

  return {
    key,
    thresholdGiB,
    thresholdBytes: thresholdGiB === null ? null : thresholdGiB * GIB,
    setThreshold: saveThreshold,
    clearThreshold,
  };
}
