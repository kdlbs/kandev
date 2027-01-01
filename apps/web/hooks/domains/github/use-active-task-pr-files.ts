"use client";

import { useEffect, useMemo, useRef, useState } from "react";
import { useAppStore } from "@/components/state-provider";
import { useWebSocketClient } from "@/lib/ws/connection";
import {
  prFilesAuthorityScope,
  prFilesTransportScope,
  requestPRFilesFlight,
} from "@/lib/ws/pr-files-flight";
import type { PRDiffFile, TaskPR } from "@/lib/types/github";

type PRFilesByKey = Record<string, PRDiffFile[]>;
type ScopedPRFiles = {
  authority: string;
  workspaceId: string | null;
  taskId: string | null;
  files: PRFilesByKey;
};
type PRFilesScope = Omit<ScopedPRFiles, "files">;
type RequestScope = {
  workspaceId: string | null;
  taskId: string | null;
  flightScope: string;
  desiredKeyByIdentity: Map<string, string>;
};
type PRFileCacheGCOptions = {
  setFileCache: (updater: (previous: ScopedPRFiles) => ScopedPRFiles) => void;
  inFlightRef: { current: Set<string> };
  fetchedRef: { current: Set<string> };
  authority: string;
  workspaceId: string | null;
  taskId: string | null;
  desiredIdentities: string[];
  desiredTrackingKeys: string[];
};

// Stable empty array so the Zustand selector returns the same reference
// for tasks with zero PRs. A fresh `[]` per render would re-trigger the
// selector subscriber and cascade through every effect that depends on
// `prs`.
const EMPTY_PRS: TaskPR[] = [];
const EMPTY_FILES: PRFilesByKey = {};

/**
 * Cache key for an in-flight fetch — host/owner/repo/PR + the last_synced_at
 * hint from the TaskPR row. The host is part of the resource identity so a
 * host-only switch cannot reuse another account's cached patches, and a
 * server-side sync invalidates the cache and triggers a refetch automatically.
 */
function fetchKey(pr: TaskPR): string {
  return `${pr.github_host ?? ""}/${pr.owner}/${pr.repo}/${pr.pr_number}/${pr.last_synced_at ?? ""}`;
}

function prIdentityKey(pr: TaskPR): string {
  return `${pr.github_host ?? ""}/${pr.owner}/${pr.repo}/${pr.pr_number}`;
}

function fetchKeyIdentity(key: string): string {
  return key.slice(0, key.lastIndexOf("/"));
}

function prTrackingKey(
  flightScope: string,
  workspaceId: string | null,
  taskId: string | null,
  key: string,
): string {
  return `${flightScope}/${workspaceId ?? ""}/${taskId ?? ""}/${key}`;
}

function isCurrentScope(
  scope: RequestScope,
  workspaceId: string,
  taskId: string | null,
  key: string,
  flightScope: string,
): boolean {
  return (
    scope.workspaceId === workspaceId &&
    scope.taskId === taskId &&
    scope.flightScope === flightScope &&
    scope.desiredKeyByIdentity.get(fetchKeyIdentity(key)) === key
  );
}

function requestScope(
  workspaceId: string | null,
  taskId: string | null,
  prs: TaskPR[],
  flightScope: string,
): RequestScope {
  return {
    workspaceId,
    taskId,
    flightScope,
    desiredKeyByIdentity: new Map(prs.map((pr) => [prIdentityKey(pr), fetchKey(pr)])),
  };
}

/**
 * Returns one diff array per task PR, keyed by
 * `${host}/${owner}/${repo}/${prNumber}/${last_synced_at}`.
 * Internally fans out one WS request per PR and tracks them in local state —
 * we can't use `usePRDiff` directly because hooks can't be called in a loop.
 *
 * Designed for the changes panel's PR Changes section, which needs to render
 * one row per file across every per-repo PR (multi-repo tasks now have one
 * PR per repo, not just one for the whole task).
 */
export function useActiveTaskPRsWithFiles(scopedPRs?: TaskPR[]): {
  prs: TaskPR[];
  filesByPRKey: PRFilesByKey;
} {
  const workspaceId = useAppStore((s) => s.workspaces.activeId);
  const activeTaskId = useAppStore((s) => s.tasks.activeTaskId);
  const authority = useAppStore((s) => prFilesAuthorityScope(s));
  const transport = useAppStore((s) => prFilesTransportScope(s));
  const flightScope = `${authority}\u0000${transport}`;
  const connected = useAppStore((s) => s.connection.status === "connected");
  const client = useWebSocketClient();
  const taskPRs = useAppStore((s) => {
    const taskId = s.tasks.activeTaskId;
    if (!taskId) return EMPTY_PRS;
    return s.taskPRs.byTaskId[taskId] ?? EMPTY_PRS;
  });
  const prs = scopedPRs ?? taskPRs;

  const [fileCache, setFileCache] = useState<ScopedPRFiles>({
    authority,
    workspaceId,
    taskId: activeTaskId,
    files: EMPTY_FILES,
  });
  // Refs so we can synchronously skip duplicate fetches without extra
  // state updates (the lint rule rightly objects to setState-in-effect).
  // Reset whenever the desired key set changes — a new last_synced_at
  // counts as a brand-new fetch.
  const inFlightRef = useRef<Set<string>>(new Set());
  const fetchedRef = useRef<Set<string>>(new Set());
  const scopeRef = useRef(requestScope(workspaceId, activeTaskId, prs, flightScope));
  scopeRef.current = requestScope(workspaceId, activeTaskId, prs, flightScope);

  // The set of keys we *want* to have results for. Drives the diff between
  // current state and what needs fetching, and lets us GC stale entries
  // (e.g. when a PR is deleted upstream or last_synced_at advances).
  const desiredKeys = useMemo(() => prs.map(fetchKey), [prs]);
  const desiredIdentities = useMemo(() => prs.map(prIdentityKey), [prs]);
  const desiredTrackingKeys = useMemo(
    () => desiredKeys.map((key) => prTrackingKey(flightScope, workspaceId, activeTaskId, key)),
    [activeTaskId, desiredKeys, flightScope, workspaceId],
  );

  usePRFileCacheGC({
    setFileCache,
    inFlightRef,
    fetchedRef,
    authority,
    workspaceId,
    taskId: activeTaskId,
    desiredIdentities,
    desiredTrackingKeys,
  });

  usePRFileFetch({
    client,
    workspaceId,
    taskId: activeTaskId,
    authority,
    flightScope,
    prs,
    inFlightRef,
    fetchedRef,
    scopeRef,
    setFileCache,
    connected,
  });

  const filesByPRKey = useProjectedPRFiles(
    fileCache,
    { authority, workspaceId, taskId: activeTaskId },
    prs,
  );

  return {
    prs,
    filesByPRKey,
  };
}

function pruneByIdentitySet<V>(
  prev: Record<string, V>,
  desiredIdentitySet: Set<string>,
): Record<string, V> {
  let changed = false;
  const next: Record<string, V> = {};
  for (const k of Object.keys(prev)) {
    if (desiredIdentitySet.has(fetchKeyIdentity(k))) {
      next[k] = prev[k];
    } else {
      changed = true;
    }
  }
  return changed ? next : prev;
}

type PRFileFetchOptions = {
  client: ReturnType<typeof useWebSocketClient>;
  workspaceId: string | null;
  taskId: string | null;
  authority: string;
  flightScope: string;
  prs: TaskPR[];
  inFlightRef: { current: Set<string> };
  fetchedRef: { current: Set<string> };
  scopeRef: { current: RequestScope };
  setFileCache: (updater: (previous: ScopedPRFiles) => ScopedPRFiles) => void;
  connected: boolean;
};

function usePRFileFetch({
  client,
  workspaceId,
  taskId,
  authority,
  flightScope,
  prs,
  inFlightRef,
  fetchedRef,
  scopeRef,
  setFileCache,
  connected,
}: PRFileFetchOptions) {
  useEffect(() => {
    if (!client || !workspaceId || !connected) return;
    for (const pr of prs) {
      const key = fetchKey(pr);
      const trackingKey = prTrackingKey(flightScope, workspaceId, taskId, key);
      if (fetchedRef.current.has(trackingKey) || inFlightRef.current.has(trackingKey)) continue;
      inFlightRef.current.add(trackingKey);
      const scope = { authority, workspaceId, taskId };
      void requestPRFilesFlight(client, flightScope, {
        workspaceId,
        expectedHost: pr.github_host,
        owner: pr.owner,
        repo: pr.repo,
        prNumber: pr.pr_number,
        revision: pr.last_synced_at ?? null,
      })
        .then((response) => {
          inFlightRef.current.delete(trackingKey);
          if (!isCurrentScope(scopeRef.current, workspaceId, taskId, key, flightScope)) return;
          fetchedRef.current.add(trackingKey);
          setFileCache((prev) => replacePRFiles(prev, scope, key, response?.files ?? []));
        })
        .catch(() => {
          inFlightRef.current.delete(trackingKey);
          if (!isCurrentScope(scopeRef.current, workspaceId, taskId, key, flightScope)) return;
          fetchedRef.current.add(trackingKey);
          setFileCache((prev) => retainOrSetEmptyPRFiles(prev, scope, key));
        });
    }
    // No cleanup-time cancellation: the per-key dedup via inFlightRef +
    // fetchedRef already prevents duplicate requests, and the response
    // handlers use functional setState so they're safe to land after the
    // effect re-runs.
  }, [
    authority,
    client,
    connected,
    fetchedRef,
    flightScope,
    inFlightRef,
    prs,
    scopeRef,
    setFileCache,
    taskId,
    workspaceId,
  ]);
}

function useProjectedPRFiles(
  fileCache: ScopedPRFiles,
  scope: PRFilesScope,
  prs: TaskPR[],
): PRFilesByKey {
  return useMemo(() => {
    if (!samePRFileScope(fileCache, scope)) return EMPTY_FILES;
    const projected: PRFilesByKey = {};
    for (const pr of prs) {
      const key = fetchKey(pr);
      const files =
        fileCache.files[key] ??
        Object.entries(fileCache.files).find(
          ([cachedKey]) => fetchKeyIdentity(cachedKey) === prIdentityKey(pr),
        )?.[1];
      if (files) projected[key] = files;
    }
    return Object.keys(projected).length > 0 ? projected : EMPTY_FILES;
  }, [fileCache, prs, scope.authority, scope.taskId, scope.workspaceId]);
}

function replacePRFiles(
  prev: ScopedPRFiles,
  scope: PRFilesScope,
  key: string,
  files: PRDiffFile[],
): ScopedPRFiles {
  const previousFiles = samePRFileScope(prev, scope) ? prev.files : EMPTY_FILES;
  const identity = fetchKeyIdentity(key);
  const next = Object.fromEntries(
    Object.entries(previousFiles).filter(([cachedKey]) => fetchKeyIdentity(cachedKey) !== identity),
  );
  next[key] = files;
  return { ...scope, files: next };
}

function retainOrSetEmptyPRFiles(
  prev: ScopedPRFiles,
  scope: PRFilesScope,
  key: string,
): ScopedPRFiles {
  if (samePRFileScope(prev, scope)) {
    const identity = fetchKeyIdentity(key);
    if (Object.keys(prev.files).some((cachedKey) => fetchKeyIdentity(cachedKey) === identity)) {
      return prev;
    }
  }
  return replacePRFiles(prev, scope, key, []);
}

function samePRFileScope(prev: ScopedPRFiles, scope: PRFilesScope) {
  return (
    prev.authority === scope.authority &&
    prev.workspaceId === scope.workspaceId &&
    prev.taskId === scope.taskId
  );
}

// Drop cached results / tracking refs whose PR identity is no longer desired.
// Without this, switching tasks would leak stale PR file lists forever.
function usePRFileCacheGC({
  setFileCache,
  inFlightRef,
  fetchedRef,
  authority,
  workspaceId,
  taskId,
  desiredIdentities,
  desiredTrackingKeys,
}: PRFileCacheGCOptions) {
  useEffect(() => {
    const desiredIdentitySet = new Set(desiredIdentities);
    const desiredTrackingSet = new Set(desiredTrackingKeys);
    for (const key of inFlightRef.current) {
      if (!desiredTrackingSet.has(key)) inFlightRef.current.delete(key);
    }
    for (const key of fetchedRef.current) {
      if (!desiredTrackingSet.has(key)) fetchedRef.current.delete(key);
    }
    // eslint-disable-next-line react-hooks/set-state-in-effect -- GC for external store change; no-op when nothing was pruned.
    setFileCache((prev) => {
      if (!samePRFileScope(prev, { authority, workspaceId, taskId })) {
        return { authority, workspaceId, taskId, files: EMPTY_FILES };
      }
      const files = pruneByIdentitySet(prev.files, desiredIdentitySet);
      return files === prev.files ? prev : { authority, workspaceId, taskId, files };
    });
  }, [
    authority,
    desiredIdentities,
    desiredTrackingKeys,
    fetchedRef,
    inFlightRef,
    setFileCache,
    taskId,
    workspaceId,
  ]);
}

export { fetchKey as prFetchKey };
