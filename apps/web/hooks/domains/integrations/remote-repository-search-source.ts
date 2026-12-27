"use client";

import { useEffect, useRef, useState } from "react";
import { fetchAccessibleRepos, fetchGitHubScopeEditorRepos } from "@/lib/api/domains/github-api";
import { searchProjects } from "@/lib/api/domains/gitlab-api";
import {
  settleRepositoryRequests,
  toGitHubRemoteRepository,
  toGitLabRemoteRepository,
  toError,
} from "./remote-repository-sources";
import type {
  BuiltInRepositoryEligibility,
  GitHubRepositorySource,
  RemoteRepository,
  RemoteRepositoryProvider,
  RemoteRepositorySourceError,
} from "./use-remote-repositories";

export type RepositorySearchState = {
  repos: RemoteRepository[];
  availableProviders: RemoteRepositoryProvider[];
  sourceErrors: RemoteRepositorySourceError[];
  loading: boolean;
};

/** Size of each provider's search result, matching the recent list. */
const SEARCH_RESULT_LIMIT = 100;
const PROVIDER_SEPARATOR = "\u0000";

type BuiltInSearchRequest = {
  workspaceId: string;
  providers: readonly RemoteRepositoryProvider[];
  query: string;
  bypassCache: boolean;
  githubRepositorySource: GitHubRepositorySource;
  signal: AbortSignal;
};

async function searchBuiltInRepositories({
  workspaceId,
  providers,
  query,
  bypassCache,
  githubRepositorySource,
  signal,
}: BuiltInSearchRequest) {
  const requests: { provider: RemoteRepositoryProvider; load: Promise<RemoteRepository[]> }[] = [];
  if (providers.includes("github")) {
    const fetchRepos =
      githubRepositorySource === "scope-editor"
        ? fetchGitHubScopeEditorRepos
        : fetchAccessibleRepos;
    requests.push({
      provider: "github",
      load: Promise.resolve()
        .then(() =>
          fetchRepos({
            workspaceId,
            q: query,
            limit: SEARCH_RESULT_LIMIT,
            refresh: bypassCache,
            signal,
          }),
        )
        .then((repos) => repos.map(toGitHubRemoteRepository)),
    });
  }
  if (providers.includes("gitlab")) {
    requests.push({
      provider: "gitlab",
      load: Promise.resolve()
        .then(() => searchProjects(workspaceId, query, { init: { signal } }))
        .then(({ projects = [] }) => projects.map(toGitLabRemoteRepository)),
    });
  }
  return settleRepositoryRequests(requests);
}

/** A stable primitive form of the eligible provider set, so identity changes do not restart searches. */
function providerKeyOf(providers: ReadonlySet<RemoteRepositoryProvider>): string {
  return [...providers].sort().join(PROVIDER_SEPARATOR);
}

function providersOfKey(key: string): RemoteRepositoryProvider[] {
  return key === "" ? [] : key.split(PROVIDER_SEPARATOR);
}

type SettledSearch = {
  requestKey: string;
  scopeKey: string;
  repos: RemoteRepository[];
  availableProviders: RemoteRepositoryProvider[];
  sourceErrors: RemoteRepositorySourceError[];
};

type InflightSearch = { key: string; controller: AbortController };

/**
 * Searches GitHub and GitLab for the debounced text. An empty text means no
 * search, and the hook then reports no repositories. A new request aborts the
 * previous one, so a late response never replaces the current results. Results
 * of another workspace or provider set are never returned; earlier text of the
 * same workspace and providers may stay while its successor loads. A refresh
 * repeats the active search and bypasses the server cache once.
 */
export function useBuiltInRepositorySearch(
  workspaceId: string,
  searchText: string,
  refreshVersion: number,
  eligibility: BuiltInRepositoryEligibility,
  githubRepositorySource: GitHubRepositorySource,
): RepositorySearchState {
  const providerKey = providerKeyOf(eligibility.providers);
  const scopeKey = JSON.stringify([workspaceId, providerKey, githubRepositorySource]);
  const requestKey = JSON.stringify([scopeKey, searchText, refreshVersion]);
  const active = Boolean(workspaceId && searchText);
  const ready = active && !eligibility.loading;
  const [settled, setSettled] = useState<SettledSearch | null>(null);
  const settledKeyRef = useRef<string | null>(null);
  const inflightRef = useRef<InflightSearch | null>(null);
  // The refresh version most recently dispatched; a newer version bypasses server caches once.
  const dispatchedRefreshRef = useRef(refreshVersion);

  // Aborts the in-flight search when its request key changes or the hook unmounts.
  useEffect(
    () => () => {
      inflightRef.current?.controller.abort();
      inflightRef.current = null;
    },
    [requestKey],
  );

  useEffect(() => {
    if (!active) {
      settledKeyRef.current = null;
      setSettled((prev) => (prev === null ? prev : null));
      return;
    }
    if (!ready || settledKeyRef.current === requestKey) return;
    if (inflightRef.current?.key === requestKey) return;
    const controller = new AbortController();
    inflightRef.current = { key: requestKey, controller };
    const bypassCache = dispatchedRefreshRef.current !== refreshVersion;
    dispatchedRefreshRef.current = refreshVersion;
    const settle = (next: Omit<SettledSearch, "requestKey" | "scopeKey">) => {
      settledKeyRef.current = requestKey;
      setSettled({ ...next, requestKey, scopeKey });
    };
    searchBuiltInRepositories({
      workspaceId,
      providers: providersOfKey(providerKey),
      query: searchText,
      bypassCache,
      githubRepositorySource,
      signal: controller.signal,
    })
      .then((result) => {
        if (!controller.signal.aborted) settle(result);
      })
      .catch((cause: unknown) => {
        if (!controller.signal.aborted) {
          settle({
            repos: [],
            availableProviders: [],
            sourceErrors: [{ provider: "built-in", error: toError(cause) }],
          });
        }
      })
      .finally(() => {
        if (inflightRef.current?.controller === controller) inflightRef.current = null;
      });
  }, [
    active,
    githubRepositorySource,
    providerKey,
    ready,
    refreshVersion,
    requestKey,
    scopeKey,
    searchText,
    workspaceId,
  ]);

  // Derived in this render, so no render can report settled and empty before the search starts.
  // Errors are tied to the exact request key so an earlier failure never outlasts its query.
  return projectSearchState(active, eligibility.loading, scopeKey, requestKey, settled);
}

function projectSearchState(
  active: boolean,
  eligibilityLoading: boolean,
  scopeKey: string,
  requestKey: string,
  settled: SettledSearch | null,
): RepositorySearchState {
  if (!active) return { repos: [], availableProviders: [], sourceErrors: [], loading: false };
  const current = settled?.scopeKey === scopeKey ? settled : null;
  const currentExact = settled?.requestKey === requestKey ? settled : null;
  return {
    repos: current ? current.repos : [],
    availableProviders: current ? current.availableProviders : [],
    sourceErrors: currentExact ? currentExact.sourceErrors : [],
    loading: eligibilityLoading || settled?.requestKey !== requestKey,
  };
}
