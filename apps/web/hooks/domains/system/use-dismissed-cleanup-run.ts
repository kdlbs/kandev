"use client";

import { useCallback, useEffect, useMemo, useState } from "react";
import { useOptionalAppStore } from "@/components/state-provider";
import { userDatabaseStorageKey } from "./use-database-size-warning";

export const DISMISSED_CLEANUP_RUN_STORAGE_PREFIX = "kandev:dismissed-cleanup-run:v1";

export function dismissedCleanupRunStorageKey(userScope: string, databaseIdentity: string): string {
  return userDatabaseStorageKey(DISMISSED_CLEANUP_RUN_STORAGE_PREFIX, userScope, databaseIdentity);
}

function readDismissedRunId(key: string | null): string | null {
  if (!key) return null;
  try {
    return window.localStorage.getItem(key) || null;
  } catch {
    return null;
  }
}

function writeDismissedRunId(key: string, runId: string): void {
  try {
    window.localStorage.setItem(key, runId);
  } catch {
    // Storage can be unavailable in private or locked-down contexts. The hidden
    // result then lasts until the page reloads.
  }
}

export function useDismissedCleanupRun(databaseIdentity: string | null) {
  const userScope = useOptionalAppStore(
    (state) => state.auth.user?.id ?? `mode:${state.auth.mode}`,
    "mode:disabled",
  );
  const key = useMemo(
    () => (databaseIdentity ? dismissedCleanupRunStorageKey(userScope, databaseIdentity) : null),
    [databaseIdentity, userScope],
  );
  const [dismissedRunId, setDismissedRunId] = useState<string | null>(() =>
    readDismissedRunId(key),
  );

  useEffect(() => {
    setDismissedRunId(readDismissedRunId(key));
  }, [key]);

  const dismiss = useCallback(
    (runId: string | undefined) => {
      if (!runId) return;
      if (key) writeDismissedRunId(key, runId);
      setDismissedRunId(runId);
    },
    [key],
  );

  const isDismissed = useCallback(
    (runId: string | undefined) => Boolean(runId && dismissedRunId === runId),
    [dismissedRunId],
  );

  return { key, dismissedRunId, isDismissed, dismiss };
}
