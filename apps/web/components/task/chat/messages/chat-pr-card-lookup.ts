"use client";

import { useEffect, useRef, useState } from "react";
import { fetchPRInfo } from "@/lib/api/domains/github-api";
import { normalizeGitHubHost, PUBLIC_GITHUB_HOST } from "@/lib/github/host";
import { stateReadScopeIdentity } from "@/lib/state/shared-resource-reads";
import type { AppState } from "@/lib/state/store";
import type { Repository } from "@/lib/types/http";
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
const inFlightLookups = new Map<string, Promise<ChatPRProviderMetadata | null>>();

function lookupCacheKey(
  scopeIdentity: string,
  workspaceId: string,
  accessKey: string,
  identity: string,
): string {
  return `${scopeIdentity}\u0000${workspaceId}\u0000${accessKey}\u0000${identity}`;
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
  if (inFlightLookups.size < MAX_LOOKUP_ENTRIES) return;
  const oldestKey = inFlightLookups.keys().next().value;
  if (oldestKey !== undefined) inFlightLookups.delete(oldestKey);
}

/** Deduplicates concurrent workspace-scoped provider metadata lookups. */
export function ensureChatPRProviderMetadata(args: {
  workspaceId: string;
  scopeIdentity: string;
  accessKey: string;
  target: ChatPRLookupTarget;
}): Promise<ChatPRProviderMetadata | null> {
  const { workspaceId, scopeIdentity, accessKey, target } = args;
  const key = lookupCacheKey(scopeIdentity, workspaceId, accessKey, target.identity);
  const existing = inFlightLookups.get(key);
  if (existing) return existing;
  const lookup = fetchPRInfo(workspaceId, target.owner, target.repo, target.number, {
    expectedHost: PUBLIC_GITHUB_HOST,
    cache: "no-store",
  })
    .then((pr) => normalizedProviderMetadata(pr))
    .catch(() => null)
    .finally(() => {
      if (inFlightLookups.get(key) === lookup) inFlightLookups.delete(key);
    });
  inFlightLookups.set(key, lookup);
  trimLookupCache();
  return lookup;
}

function isPublicGitHubRepositoryHost(repository: Repository): boolean {
  const configuredHost = repository.provider_host?.trim();
  return !configuredHost || normalizeGitHubHost(configuredHost) === PUBLIC_GITHUB_HOST;
}

export function publicGitHubRepositoryAccessKey(
  repositories: readonly Repository[] | undefined,
): string {
  if (!repositories?.length) return "";
  const entries: string[] = [];
  for (const repository of repositories) {
    if (repository.provider !== "github" || !isPublicGitHubRepositoryHost(repository)) continue;
    entries.push(
      `${repository.id}\u0001${repository.provider_owner.toLowerCase()}\u0001${repository.provider_name.toLowerCase()}`,
    );
  }
  return entries.sort().join("\u0002");
}

export function isKnownPublicGitHubRepository(
  repositories: readonly Repository[] | undefined,
  owner: string,
  repo: string,
): boolean {
  if (!repositories?.length) return false;
  const ownerKey = owner.toLowerCase();
  const repoKey = repo.toLowerCase();
  return repositories.some((repository) => {
    if (repository.provider !== "github" || !isPublicGitHubRepositoryHost(repository)) {
      return false;
    }
    return (
      repository.provider_owner.toLowerCase() === ownerKey &&
      repository.provider_name.toLowerCase() === repoKey
    );
  });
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
  accessKey: string;
  targets: readonly ChatPRLookupTarget[];
}): Record<string, ChatPRProviderMetadata> {
  const { workspaceId, taskId, scopeIdentity, requireActiveWorkspace, accessKey, targets } = args;
  const store = useAppStoreApi();
  const scopeKey = `${taskId ?? ""}\u0000${workspaceId ?? ""}\u0000${scopeIdentity}\u0000${accessKey}`;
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
      void ensureChatPRProviderMetadata({ workspaceId, scopeIdentity, accessKey, target }).then(
        (metadata) => {
          if (cancelled || !metadata) return;
          const currentState = store.getState();
          if (!isChatPRLookupScopeCurrent(currentState, scope)) return;
          const currentRepositories = currentState.repositories.itemsByWorkspaceId[workspaceId];
          if (publicGitHubRepositoryAccessKey(currentRepositories) !== accessKey) return;
          if (!isKnownPublicGitHubRepository(currentRepositories, target.owner, target.repo)) {
            return;
          }
          setState((previous) => ({
            scopeKey,
            metadataByIdentity: {
              ...(previous.scopeKey === scopeKey ? previous.metadataByIdentity : {}),
              [target.identity]: metadata,
            },
          }));
        },
      );
    }
    return () => {
      cancelled = true;
    };
  }, [
    accessKey,
    requireActiveWorkspace,
    scopeIdentity,
    scopeKey,
    store,
    targets,
    taskId,
    workspaceId,
  ]);

  return state.scopeKey === scopeKey ? state.metadataByIdentity : EMPTY_METADATA;
}

/** Test-only cache reset so provider failure cases stay independent. */
export function __resetChatPRProviderMetadataCache(): void {
  inFlightLookups.clear();
}
