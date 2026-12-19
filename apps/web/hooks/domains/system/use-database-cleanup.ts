"use client";

import { useCallback, useEffect, useState } from "react";
import { useMutation, useQuery, keepPreviousData } from "@tanstack/react-query";
import { useSystemInfoBootId } from "@/components/system-info-query-provider";
import * as systemApi from "@/lib/api/domains/system-api";
import type {
  CleanupRunRequest,
  CleanupScheduleUpdate,
  CleanupScheduleView,
  CleanupSelection,
  DatabaseCleanupStatus,
} from "@/lib/types/database-cleanup";
import {
  normalizeSystemInfoApiBaseUrl,
  useSystemInfoQueryIdentity,
  type SystemInfoQueryIdentity,
} from "./system-info-query";

export const DATABASE_CLEANUP_QUERY_KEY_PREFIX = ["system", "database-cleanup"] as const;
const POLL_INTERVAL_MS = 1_000;

export type CleanupAcceptedKind = "analysis" | "run" | "shrink";

function errorMessage(error: unknown): string {
  return error instanceof Error ? error.message : String(error);
}

export function trackedCleanupSettled(
  status: DatabaseCleanupStatus | undefined,
  trackedId: string | null,
  trackedKind: CleanupAcceptedKind | null,
): boolean {
  if (!trackedId || !status) return false;
  if (trackedKind === "analysis") {
    if (status.active?.id === trackedId && status.active.kind === "analysis") {
      return status.active.state !== "running";
    }
    if (status.last?.id === trackedId) return status.last.state !== "running";
    return false;
  }
  if (status.run?.id === trackedId) return status.run.state !== "running";
  if (status.active?.id === trackedId) return status.active.state !== "running";
  return false;
}

export function nextCleanupPollDelay(
  status: DatabaseCleanupStatus | undefined,
  trackedId: string | null,
  trackedKind: CleanupAcceptedKind | null,
): number | false {
  if (status?.active?.state === "running" || status?.run?.state === "running") {
    return POLL_INTERVAL_MS;
  }
  if (trackedId && !trackedCleanupSettled(status, trackedId, trackedKind)) return POLL_INTERVAL_MS;
  return false;
}

export function createDatabaseCleanupQueryKey(
  identity: SystemInfoQueryIdentity,
  trackedId: string | null = null,
) {
  return [
    ...DATABASE_CLEANUP_QUERY_KEY_PREFIX,
    normalizeSystemInfoApiBaseUrl(identity.apiBaseUrl),
    identity.bootId ?? null,
    identity.authMode,
    identity.authenticated,
    identity.userId,
    trackedId,
  ] as const;
}

export type DatabaseCleanupController = {
  status: DatabaseCleanupStatus | null;
  isLoading: boolean;
  isRefreshing: boolean;
  error: string | null;
  actionError: unknown;
  pending: boolean;
  acceptedOperationId: string | null;
  acceptedKind: CleanupAcceptedKind | null;
  refresh: () => Promise<void>;
  analyze: (selection: CleanupSelection) => Promise<string>;
  run: (request: CleanupRunRequest) => Promise<string>;
  cancel: (operationId: string) => Promise<void>;
  shrink: (operationId: string) => Promise<void>;
  saveSchedule: (update: CleanupScheduleUpdate) => Promise<CleanupScheduleView>;
  clearActionError: () => void;
};

function useCleanupQuery(
  identity: SystemInfoQueryIdentity,
  identityKey: string,
  acceptedOperationId: string | null,
  acceptedKind: CleanupAcceptedKind | null,
) {
  const query = useQuery({
    queryKey: createDatabaseCleanupQueryKey(identity, acceptedOperationId),
    queryFn: ({ signal }) =>
      systemApi.fetchDatabaseCleanup({
        baseUrl: identity.apiBaseUrl,
        cache: "no-store",
        init: { signal },
      }),
    placeholderData: keepPreviousData,
    staleTime: 0,
    gcTime: 60_000,
    refetchOnMount: "always",
    refetchOnWindowFocus: false,
    refetchOnReconnect: true,
    refetchIntervalInBackground: false,
    refetchInterval: (currentQuery) =>
      nextCleanupPollDelay(currentQuery.state.data, acceptedOperationId, acceptedKind),
    networkMode: "always",
    retry: false,
  });
  useEffect(() => {
    if (!acceptedOperationId) return;
    void query.refetch({ throwOnError: false });
  }, [acceptedOperationId, identityKey, query.refetch]);
  return query;
}

function useCleanupActionRunner() {
  const [actionError, setActionError] = useState<unknown>(null);
  const mutation = useMutation({
    mutationFn: async (action: () => Promise<unknown>) => action(),
    networkMode: "always",
    retry: false,
  });
  const runAction = useCallback(
    async <T>(action: () => Promise<T>): Promise<T> => {
      setActionError(null);
      try {
        return (await mutation.mutateAsync(action)) as T;
      } catch (error) {
        setActionError(error);
        throw error;
      }
    },
    [mutation.mutateAsync],
  );
  const clearActionError = useCallback(() => setActionError(null), []);
  return { actionError, clearActionError, pending: mutation.isPending, runAction };
}

type CleanupActionsOptions = {
  apiBaseUrl: string;
  runAction: ReturnType<typeof useCleanupActionRunner>["runAction"];
  acceptOperation: (id: string, kind: CleanupAcceptedKind) => void;
  refetch: () => Promise<unknown>;
};

function useCleanupActions({
  apiBaseUrl,
  runAction,
  acceptOperation,
  refetch,
}: CleanupActionsOptions) {
  const analyze = useCallback(
    async (selection: CleanupSelection) => {
      const result = await runAction(() =>
        systemApi.analyzeDatabaseCleanup(selection, { baseUrl: apiBaseUrl, cache: "no-store" }),
      );
      acceptOperation(result.operation_id, "analysis");
      return result.operation_id;
    },
    [acceptOperation, apiBaseUrl, runAction],
  );
  const run = useCallback(
    async (request: CleanupRunRequest) => {
      const result = await runAction(() =>
        systemApi.runDatabaseCleanup(request, { baseUrl: apiBaseUrl, cache: "no-store" }),
      );
      acceptOperation(result.run_id ?? result.operation_id, "run");
      return result.operation_id;
    },
    [acceptOperation, apiBaseUrl, runAction],
  );
  const cancel = useCallback(
    async (operationId: string) => {
      await runAction(() =>
        systemApi.cancelDatabaseCleanup(operationId, { baseUrl: apiBaseUrl, cache: "no-store" }),
      );
      await refetch();
    },
    [apiBaseUrl, refetch, runAction],
  );
  const shrink = useCallback(
    async (operationId: string) => {
      const result = await runAction(() =>
        systemApi.shrinkDatabaseCleanup(operationId, { baseUrl: apiBaseUrl, cache: "no-store" }),
      );
      acceptOperation(result.run_id ?? result.operation_id, "shrink");
      await refetch();
    },
    [acceptOperation, apiBaseUrl, refetch, runAction],
  );
  const saveSchedule = useCallback(
    async (update: CleanupScheduleUpdate) => {
      const saved = await runAction(() =>
        systemApi.saveDatabaseCleanupSchedule(update, { baseUrl: apiBaseUrl, cache: "no-store" }),
      );
      await refetch();
      return saved;
    },
    [apiBaseUrl, refetch, runAction],
  );
  return { analyze, run, cancel, shrink, saveSchedule };
}

export function useDatabaseCleanup(): DatabaseCleanupController {
  const bootId = useSystemInfoBootId();
  const identity = useSystemInfoQueryIdentity(bootId);
  const [acceptedOperationId, setAcceptedOperationId] = useState<string | null>(null);
  const [acceptedKind, setAcceptedKind] = useState<CleanupAcceptedKind | null>(null);
  const identityKey = JSON.stringify(identity);
  const runner = useCleanupActionRunner();
  const query = useCleanupQuery(identity, identityKey, acceptedOperationId, acceptedKind);
  const refresh = useCallback(async () => {
    await query.refetch({ throwOnError: false });
  }, [query.refetch]);
  const acceptOperation = useCallback((id: string, kind: CleanupAcceptedKind) => {
    setAcceptedKind(kind);
    setAcceptedOperationId(id);
  }, []);
  const actions = useCleanupActions({
    apiBaseUrl: identity.apiBaseUrl,
    runAction: runner.runAction,
    acceptOperation,
    refetch: refresh,
  });
  useEffect(() => {
    setAcceptedOperationId(null);
    setAcceptedKind(null);
    runner.clearActionError();
  }, [identityKey, runner.clearActionError]);
  return {
    status: query.data ?? null,
    isLoading: query.isPending,
    isRefreshing: query.isFetching && !query.isPending,
    error: query.error ? errorMessage(query.error) : null,
    actionError: runner.actionError,
    pending: runner.pending,
    acceptedOperationId,
    acceptedKind,
    refresh,
    ...actions,
    clearActionError: runner.clearActionError,
  };
}
