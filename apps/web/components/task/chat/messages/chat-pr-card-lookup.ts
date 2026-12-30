"use client";

import { useEffect, useRef, useState } from "react";
import { fetchPRInfo } from "@/lib/api/domains/github-api";
import { PUBLIC_GITHUB_HOST } from "@/lib/github/host";
import { stateReadScopeIdentity } from "@/lib/state/shared-resource-reads";
import type { AppState } from "@/lib/state/store";
import { useAppStoreApi } from "@/components/state-provider";

export type ChatPRProviderMetadata = {
  title?: string;
  state?: string;
  draft?: boolean;
};

export type ChatPRLookupTarget = {
  identity: string;
  owner: string;
  repo: string;
  number: number;
};

export type ChatPRLookupScope = {
  workspaceId: string;
  taskId: string;
  scopeIdentity: string;
  requireActiveWorkspace: boolean;
};

const EMPTY_METADATA: Record<string, ChatPRProviderMetadata> = {};
const MAX_LOOKUP_ENTRIES = 256;
const MAX_CONCURRENT_LOOKUPS = 6;
const LOOKUP_REUSE_MS = 60_000;

type LookupEntry = {
  expiresAt: number;
  result: Promise<ChatPRProviderMetadata | null>;
};

const lookups = new Map<string, LookupEntry>();
let queuedLookups: Array<() => void> = [];
let activeLookups = 0;
let queueGeneration = 0;

function lookupCacheKey(scopeIdentity: string, workspaceId: string, identity: string): string {
  return `${scopeIdentity}\u0000${workspaceId}\u0000${identity}`;
}

function normalizedProviderMetadata(
  pr: Awaited<ReturnType<typeof fetchPRInfo>>,
): ChatPRProviderMetadata {
  const title = typeof pr?.title === "string" ? pr.title.trim() : "";
  const state = typeof pr?.state === "string" ? pr.state.trim().toLowerCase() : "";
  return {
    ...(title ? { title } : {}),
    ...(state ? { state } : {}),
    ...(pr?.draft ? { draft: true } : {}),
  };
}

function trimLookupCache(): void {
  if (lookups.size <= MAX_LOOKUP_ENTRIES) return;
  const oldestKey = lookups.keys().next().value;
  if (oldestKey !== undefined) lookups.delete(oldestKey);
}

function startQueuedLookups(): void {
  while (activeLookups < MAX_CONCURRENT_LOOKUPS) {
    const start = queuedLookups.shift();
    if (!start) return;
    activeLookups += 1;
    start();
  }
}

/** Runs a provider read once one of the shared lookup slots is free. */
function withLookupSlot<T>(read: () => Promise<T>): Promise<T> {
  return new Promise<T>((resolve, reject) => {
    const generation = queueGeneration;
    queuedLookups.push(() => {
      read()
        .then(resolve, reject)
        .finally(() => {
          if (generation !== queueGeneration) return;
          activeLookups -= 1;
          startQueuedLookups();
        });
    });
    startQueuedLookups();
  });
}

/** Shares workspace-scoped provider lookups and briefly reuses successful results. */
export function ensureChatPRProviderMetadata(args: {
  workspaceId: string;
  scopeIdentity: string;
  target: ChatPRLookupTarget;
}): Promise<ChatPRProviderMetadata | null> {
  const { workspaceId, scopeIdentity, target } = args;
  const key = lookupCacheKey(scopeIdentity, workspaceId, target.identity);
  const existing = lookups.get(key);
  if (existing && existing.expiresAt > Date.now()) return existing.result;
  const entry: LookupEntry = {
    expiresAt: Number.POSITIVE_INFINITY,
    result: withLookupSlot(() =>
      fetchPRInfo(workspaceId, target.owner, target.repo, target.number, {
        expectedHost: PUBLIC_GITHUB_HOST,
        cache: "no-store",
      }),
    ).then(
      (pr) => {
        entry.expiresAt = Date.now() + LOOKUP_REUSE_MS;
        return normalizedProviderMetadata(pr);
      },
      () => {
        if (lookups.get(key) === entry) lookups.delete(key);
        return null;
      },
    ),
  };
  lookups.delete(key);
  lookups.set(key, entry);
  trimLookupCache();
  return entry.result;
}

export function isChatPRLookupScopeCurrent(state: AppState, scope: ChatPRLookupScope): boolean {
  if (stateReadScopeIdentity(state) !== scope.scopeIdentity) return false;
  if (scope.requireActiveWorkspace && state.workspaces.activeId !== scope.workspaceId) {
    return false;
  }
  return true;
}

export function useChatPRProviderMetadata(args: {
  workspaceId: string | null;
  taskId: string | null;
  scopeIdentity: string;
  requireActiveWorkspace: boolean;
  targets: readonly ChatPRLookupTarget[];
}): Record<string, ChatPRProviderMetadata> {
  const { workspaceId, taskId, scopeIdentity, requireActiveWorkspace, targets } = args;
  const store = useAppStoreApi();
  const scopeKey = `${taskId ?? ""}\u0000${workspaceId ?? ""}\u0000${scopeIdentity}`;
  const [state, setState] = useState<{
    scopeKey: string;
    metadataByIdentity: Record<string, ChatPRProviderMetadata>;
  }>({ scopeKey: "", metadataByIdentity: EMPTY_METADATA });
  const stateRef = useRef(state);
  stateRef.current = state;

  useEffect(() => {
    const currentTargets = new Set(targets.map((target) => target.identity));
    const loadedMetadata =
      stateRef.current.scopeKey === scopeKey ? stateRef.current.metadataByIdentity : EMPTY_METADATA;
    setState((previous) => {
      if (previous.scopeKey !== scopeKey) {
        return { scopeKey, metadataByIdentity: EMPTY_METADATA };
      }
      let stale = false;
      const next: Record<string, ChatPRProviderMetadata> = {};
      for (const [identity, metadata] of Object.entries(previous.metadataByIdentity)) {
        if (currentTargets.has(identity)) next[identity] = metadata;
        else stale = true;
      }
      return stale ? { scopeKey, metadataByIdentity: next } : previous;
    });
    if (!workspaceId || !taskId || targets.length === 0) return;
    const pendingTargets = targets.filter((target) => !(target.identity in loadedMetadata));
    if (pendingTargets.length === 0) return;
    const scope: ChatPRLookupScope = {
      workspaceId,
      taskId,
      scopeIdentity,
      requireActiveWorkspace,
    };
    let cancelled = false;
    for (const target of pendingTargets) {
      void ensureChatPRProviderMetadata({ workspaceId, scopeIdentity, target }).then((metadata) => {
        if (cancelled) return;
        if (!isChatPRLookupScopeCurrent(store.getState(), scope)) return;
        setState((previous) => ({
          scopeKey,
          metadataByIdentity: {
            ...(previous.scopeKey === scopeKey ? previous.metadataByIdentity : {}),
            [target.identity]: metadata ?? {},
          },
        }));
      });
    }
    return () => {
      cancelled = true;
    };
  }, [requireActiveWorkspace, scopeIdentity, scopeKey, store, targets, taskId, workspaceId]);

  return state.scopeKey === scopeKey ? state.metadataByIdentity : EMPTY_METADATA;
}

/** Test-only cache reset so provider failure cases stay independent. */
export function __resetChatPRProviderMetadataCache(): void {
  lookups.clear();
  queuedLookups = [];
  activeLookups = 0;
  queueGeneration += 1;
}
