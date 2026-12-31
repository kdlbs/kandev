"use client";

import { useCallback, useEffect, useState } from "react";
import { type QueryClient, useQuery, useQueryClient } from "@tanstack/react-query";
import { useOptionalAppStore } from "@/components/state-provider";
import { useSystemInfoBootId } from "@/components/system-info-query-provider";
import { useReconnectRefresh } from "@/hooks/use-reconnect-refresh";
import { fetchMaintenanceProgress } from "@/lib/api/domains/system-api";
import { subscribeSystemDatabaseMaintenanceUpdated } from "@/lib/system-database-maintenance";
import type { MaintenanceOperation, MaintenanceShrink } from "@/lib/types/system";
import {
  MAINTENANCE_PROGRESS_QUERY_KEY_PREFIX,
  createMaintenanceProgressQueryKey,
  useSystemInfoQueryIdentity,
} from "./system-info-query";

const ACTIVE_REFRESH_INTERVAL_MS = 5_000;
const DISMISSAL_STORAGE_PREFIX = "kandev:maintenance-notice-dismissed:v1";
const SHRINK_DISMISSAL_STORAGE_PREFIX = "kandev:maintenance-shrink-dismissed:v1";

/** Polls every 5 seconds while any operation is not idle or after an error, never while idle. */
export function maintenanceRefreshDelay(
  operations: MaintenanceOperation[] | undefined,
  error: unknown,
): number | false {
  if (error) return ACTIVE_REFRESH_INTERVAL_MS;
  if (!operations) return false;
  return operations.some((operation) => operation.state !== "idle")
    ? ACTIVE_REFRESH_INTERVAL_MS
    : false;
}

type InvalidationState = { repeated: boolean; refetching: boolean; promise: Promise<void> };
const pendingInvalidations = new WeakMap<QueryClient, InvalidationState>();

/**
 * Invalidates every maintenance-progress query identity, refetching active keys.
 * A signal that arrives before the refetch starts is covered by that refetch, so
 * only a signal during the refetch schedules one follow-up pass.
 */
export function invalidateMaintenanceProgressQueries(queryClient: QueryClient): Promise<void> {
  const existing = pendingInvalidations.get(queryClient);
  if (existing) {
    if (existing.refetching) existing.repeated = true;
    return existing.promise;
  }
  const state: InvalidationState = {
    repeated: false,
    refetching: false,
    promise: Promise.resolve(),
  };
  // Registered before the pass starts, so the pass always finds its own entry to clear.
  pendingInvalidations.set(queryClient, state);
  state.promise = (async () => {
    try {
      do {
        state.repeated = false;
        await queryClient.cancelQueries({ queryKey: MAINTENANCE_PROGRESS_QUERY_KEY_PREFIX });
        state.refetching = true;
        await queryClient.invalidateQueries({
          queryKey: MAINTENANCE_PROGRESS_QUERY_KEY_PREFIX,
          refetchType: "active",
        });
        state.refetching = false;
      } while (state.repeated);
    } finally {
      // Removed in the same synchronous step that ends the last pass.
      if (pendingInvalidations.get(queryClient) === state) pendingInvalidations.delete(queryClient);
    }
  })();
  return state.promise;
}

export type MaintenanceProgressQuery = {
  operations: MaintenanceOperation[];
  shrink: MaintenanceShrink | null;
  error: boolean;
};

/**
 * Reads the progress of every database maintenance operation and the shrink
 * suggestion. A read error returns neither, because the connection notice covers
 * an unreachable backend.
 */
export function useMaintenanceProgress(): MaintenanceProgressQuery {
  const bootId = useSystemInfoBootId();
  const identity = useSystemInfoQueryIdentity(bootId);
  const queryClient = useQueryClient();
  useEffect(
    () =>
      subscribeSystemDatabaseMaintenanceUpdated(() => {
        void invalidateMaintenanceProgressQueries(queryClient);
      }),
    [queryClient],
  );
  useReconnectRefresh(() => invalidateMaintenanceProgressQueries(queryClient));
  const query = useQuery({
    queryKey: createMaintenanceProgressQueryKey(identity),
    queryFn: ({ signal }) =>
      fetchMaintenanceProgress({
        baseUrl: identity.apiBaseUrl,
        cache: "no-store",
        init: { signal },
      }),
    refetchIntervalInBackground: false,
    refetchInterval: (current) =>
      maintenanceRefreshDelay(current.state.data?.operations, current.state.error),
    retry: false,
  });
  if (query.isError) return { operations: [], shrink: null, error: true };
  return {
    operations: query.data?.operations ?? [],
    shrink: query.data?.shrink ?? null,
    error: false,
  };
}

export function maintenanceDismissalStorageKey(userScope: string): string {
  return `${DISMISSAL_STORAGE_PREFIX}:${encodeURIComponent(userScope)}`;
}

function shrinkDismissalStorageKey(userScope: string): string {
  return `${SHRINK_DISMISSAL_STORAGE_PREFIX}:${encodeURIComponent(userScope)}`;
}

function readDismissed(key: string): string[] {
  try {
    const raw = window.localStorage.getItem(key);
    const parsed: unknown = raw ? JSON.parse(raw) : [];
    if (!Array.isArray(parsed)) return [];
    return parsed.filter((kind): kind is string => typeof kind === "string");
  } catch {
    return [];
  }
}

function writeDismissed(key: string, kinds: string[]): void {
  try {
    if (kinds.length === 0) window.localStorage.removeItem(key);
    else window.localStorage.setItem(key, JSON.stringify(kinds));
  } catch {
    // Storage can be unavailable in private or locked-down contexts. The close
    // then lasts until the page reloads.
  }
}

function readClosedFinish(key: string): string | null {
  try {
    return window.localStorage.getItem(key);
  } catch {
    return null;
  }
}

function writeClosedFinish(key: string, finishedAt: string): void {
  try {
    window.localStorage.setItem(key, finishedAt);
  } catch {
    // Same as the operation close: it lasts until the page reloads.
  }
}

/** The scope that keys stored close states: the signed-in user, or else the auth mode. */
function useMaintenanceUserScope(): string {
  return useOptionalAppStore(
    (state) => state.auth.user?.id ?? `mode:${state.auth.mode}`,
    "mode:disabled",
  );
}

/**
 * Remembers which operation notices this user closed. A closed kind stays
 * hidden through checking and running, and is forgotten once that operation idles.
 */
export function useMaintenanceDismissal(operations: MaintenanceOperation[]) {
  const userScope = useMaintenanceUserScope();
  const key = maintenanceDismissalStorageKey(userScope);
  const [closed, setClosed] = useState<string[]>(() => readDismissed(key));

  useEffect(() => {
    setClosed(readDismissed(key));
  }, [key]);

  useEffect(() => {
    const idle = new Set(
      operations
        .filter((operation) => operation.state === "idle")
        .map((operation) => operation.kind),
    );
    const remaining = closed.filter((kind) => !idle.has(kind));
    if (remaining.length === closed.length) return;
    writeDismissed(key, remaining);
    setClosed(remaining);
  }, [operations, closed, key]);

  const close = useCallback(
    (kind: string) => {
      if (closed.includes(kind)) return;
      const next = [...closed, kind];
      writeDismissed(key, next);
      setClosed(next);
    },
    [closed, key],
  );

  const isClosed = useCallback((kind: string) => closed.includes(kind), [closed]);

  return { isClosed, close };
}

/**
 * Remembers the finish time of the shrink suggestion this user closed. A later
 * long run finishes at a new time, so it is suggested again.
 */
export function useShrinkDismissal(shrink: MaintenanceShrink | null) {
  const userScope = useMaintenanceUserScope();
  const key = shrinkDismissalStorageKey(userScope);
  const [closedAt, setClosedAt] = useState<string | null>(() => readClosedFinish(key));

  useEffect(() => {
    setClosedAt(readClosedFinish(key));
  }, [key]);

  const close = useCallback(() => {
    if (!shrink) return;
    writeClosedFinish(key, shrink.finished_at);
    setClosedAt(shrink.finished_at);
  }, [key, shrink]);

  const isClosed = shrink !== null && closedAt === shrink.finished_at;
  return { isClosed, close };
}
