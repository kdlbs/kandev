"use client";

import { useCallback, useEffect, useMemo, useState } from "react";
import { useGitHubStatus } from "@/hooks/domains/github/use-github-status";
import { useGitLabStatus } from "@/hooks/domains/gitlab/use-gitlab-status";
import { useGitHubEnabled } from "@/hooks/domains/github/use-github-enabled";
import { useGitLabEnabled } from "@/hooks/domains/gitlab/use-gitlab-enabled";
import { subscribeIntegrationAvailability } from "@/lib/integrations/integration-availability-events";
import { INTEGRATION_STATUS_REFRESH_MS } from "./use-integration-availability";
import { useBuiltInRepositorySource, usePluginRepositorySource } from "./remote-repository-sources";
import {
  useBuiltInRepositorySearch,
  type RepositorySearchState,
} from "./remote-repository-search-source";
import { remoteRepositorySelectionIdentity } from "@/components/task-create-dialog-remote-repo-identity";
import { usePluginRepositoryAvailability } from "./remote-repository-provider-readiness";
import type { PluginIcon } from "@/lib/plugins/types";
import {
  usePluginRegistry,
  type PluginRepositoryProviderRegistration,
} from "@/lib/plugins/registry";
import { repositoryProviderMatchesURL } from "@/lib/plugins/repository-provider-url-resolution";
import { parseGitHubAnyUrl } from "@/hooks/domains/github/use-pr-info-by-url";
import { looksLikeSupportedRemoteURL } from "@/components/workspace-source-picker/remote-url";
import { configuredGitLabOrigin, matchGitLabProjectURL } from "@/lib/utils/gitlab-repo-url";

export const REMOTE_REPOSITORY_PROVIDERS = ["github", "gitlab"] as const;

export type RemoteRepositoryProvider = (typeof REMOTE_REPOSITORY_PROVIDERS)[number] | (string & {});

export type RemoteRepositoryProviderReadiness = "loading" | "ready" | "unavailable" | "failed";

export type RemoteRepositoryProviderCatalogEntry = {
  provider: RemoteRepositoryProvider;
  label?: string;
  icon?: PluginIcon;
  readiness: RemoteRepositoryProviderReadiness;
  error?: Error;
};

export type RemoteRepository = {
  provider: RemoteRepositoryProvider;
  id: string;
  owner: string;
  name: string;
  fullName: string;
  /** Human-readable project name when it differs from the path, such as GitLab's. */
  displayName?: string;
  url: string;
  providerHost?: string;
  providerScope?: string;
  activityAt?: string;
  defaultBranch: string;
  private: boolean;
};

export type UseRemoteRepositoriesResult = {
  repos: RemoteRepository[];
  allRepos?: RemoteRepository[];
  availableProviders: RemoteRepositoryProvider[];
  providerCatalog?: RemoteRepositoryProviderCatalogEntry[];
  loading: boolean;
  error: Error | null;
  sourceErrors?: RemoteRepositorySourceError[];
  unavailable: boolean;
  search: (query: string) => void;
  refresh?: () => void;
  matchesURL?: (url: string) => boolean;
  /** The workspace's GitHub host, for parsing typed repository URLs. */
  githubHost?: string;
  /** The workspace's GitLab origin, for recognizing pasted project URLs. */
  gitlabHost?: string;
};

export type RemoteRepositorySourceError = {
  provider: RemoteRepositoryProvider;
  error: Error;
};

export type BuiltInRepositoryEligibility = {
  providers: ReadonlySet<RemoteRepositoryProvider>;
  loading: boolean;
};

type ProviderConnectionStatus = {
  authenticated?: boolean;
  token_configured?: boolean;
};

type BuiltInRepositoryAccess = {
  eligibility: BuiltInRepositoryEligibility;
  providerCatalog: RemoteRepositoryProviderCatalogEntry[];
  refresh: () => void;
  githubHost?: string;
  gitlabHost?: string;
};

export type GitHubRepositorySource = "workspace" | "scope-editor";

function hasProviderConnection(status: ProviderConnectionStatus | null | undefined) {
  return Boolean(status?.authenticated || status?.token_configured);
}

function readBuiltInReadiness(
  enabled: { loaded: boolean; enabled: boolean },
  loading: boolean,
  status: ProviderConnectionStatus | null,
): RemoteRepositoryProviderReadiness {
  if (!enabled.loaded || (!status && loading)) return "loading";
  return enabled.enabled && status?.authenticated === true ? "ready" : "unavailable";
}

function useBuiltInRepositoryAccess(
  workspaceId: string,
  allowed: ReadonlySet<string> | null,
  requireReadiness: boolean,
): BuiltInRepositoryAccess {
  const wantsGitHub = !allowed || allowed.has("github");
  const wantsGitLab = !allowed || allowed.has("gitlab");
  const githubStatus = useGitHubStatus(wantsGitHub ? workspaceId : "");
  const gitlabStatus = useGitLabStatus(wantsGitLab ? workspaceId : "");
  const githubEnabled = useGitHubEnabled(workspaceId);
  const gitlabEnabled = useGitLabEnabled(workspaceId);
  const githubReadiness = readBuiltInReadiness(
    githubEnabled,
    githubStatus.loading || !githubStatus.loaded,
    githubStatus.status,
  );
  const gitlabReadiness = readBuiltInReadiness(
    gitlabEnabled,
    gitlabStatus.loading,
    gitlabStatus.status,
  );
  const providerCatalog = useMemo<RemoteRepositoryProviderCatalogEntry[]>(
    () => [
      ...(wantsGitHub ? [{ provider: "github", readiness: githubReadiness }] : []),
      ...(wantsGitLab ? [{ provider: "gitlab", readiness: gitlabReadiness }] : []),
    ],
    [githubReadiness, gitlabReadiness, wantsGitHub, wantsGitLab],
  );

  const hasGitHubConnection = hasProviderConnection(githubStatus.status);
  const hasGitLabConnection = hasProviderConnection(gitlabStatus.status);
  const statusLoading =
    (wantsGitHub && (githubStatus.loading || !githubStatus.loaded)) ||
    (wantsGitLab && gitlabStatus.loading);
  const eligibility = useMemo(() => {
    const providers = new Set<RemoteRepositoryProvider>();
    if (requireReadiness) {
      for (const entry of providerCatalog) {
        if (entry.readiness === "ready") providers.add(entry.provider);
      }
    } else {
      if (wantsGitHub && hasGitHubConnection) providers.add("github");
      if (wantsGitLab && hasGitLabConnection) providers.add("gitlab");
    }
    return {
      providers,
      loading:
        Boolean(workspaceId) &&
        (requireReadiness
          ? providerCatalog.some((entry) => entry.readiness === "loading")
          : statusLoading),
    };
  }, [
    hasGitHubConnection,
    hasGitLabConnection,
    providerCatalog,
    requireReadiness,
    statusLoading,
    wantsGitHub,
    wantsGitLab,
    workspaceId,
  ]);
  const refresh = useCallback(() => {
    if (wantsGitHub) githubStatus.refresh();
    if (wantsGitLab) void gitlabStatus.refresh();
  }, [githubStatus.refresh, gitlabStatus.refresh, wantsGitHub, wantsGitLab]);
  return {
    eligibility,
    providerCatalog,
    refresh,
    githubHost: githubStatus.status?.automation?.github_host,
    gitlabHost: wantsGitLab ? configuredGitLabOrigin(gitlabStatus.status) : undefined,
  };
}

export type UseRemoteRepositoriesOptions = {
  /** Restricts listing to these providers. Omitted means every connected provider. */
  providers?: readonly RemoteRepositoryProvider[];
  /** Selects the scope-editing discovery route for GitHub repositories. */
  githubRepositorySource?: GitHubRepositorySource;
  /** The mixed task picker requires a positive workspace connection check. */
  requireProviderReadiness?: boolean;
};

function useProviderRestriction(providers: readonly RemoteRepositoryProvider[] | undefined) {
  const key = providers ? providers.join("\u0000") : null;
  return useMemo(() => (key === null ? null : new Set(key.split("\u0000"))), [key]);
}

function useAllowedRepositoryProviders(providers: UseRemoteRepositoriesOptions["providers"]) {
  const allowedProviders = useProviderRestriction(providers);
  const registry = usePluginRegistry();
  const registryVersion = registry.getVersion();
  const pluginProviders = useMemo(
    () =>
      registry
        .getRepositoryProviders()
        .filter((provider) => !allowedProviders || allowedProviders.has(provider.id)),
    [allowedProviders, registry, registryVersion],
  );
  return { allowedProviders, pluginProviders };
}

export function builtInRepositoryProviderForURL(
  value: string,
  gitlabHost?: string,
): "github" | "gitlab" | "azure_devops" | undefined {
  const scp = value.trim().match(/^git@([^:]+):/i);
  const host = scp?.[1]?.toLowerCase() ?? parseHost(value);
  if (host === "github.com" || host === "www.github.com") return "github";
  if (host === "gitlab.com" || matchGitLabProjectURL(value, gitlabHost)) {
    return "gitlab";
  }
  if (host === "dev.azure.com" || host === "ssh.dev.azure.com") return "azure_devops";
  return undefined;
}

function parseHost(value: string): string | undefined {
  try {
    const candidate = /^[a-z][a-z\d+.-]*:\/\//i.test(value) ? value : `https://${value}`;
    return new URL(candidate).host.toLowerCase();
  } catch {
    return undefined;
  }
}

export function useRemoteRepositories(
  workspaceId: string,
  options?: UseRemoteRepositoriesOptions,
): UseRemoteRepositoriesResult {
  const [query, setQuery] = useState("");
  const debouncedQuery = useDebouncedValue(query, 250);
  const [refreshVersion, setRefreshVersion] = useState(0);
  const requireReadiness = options?.requireProviderReadiness === true;
  const { allowedProviders, pluginProviders } = useAllowedRepositoryProviders(options?.providers);
  const {
    eligibility,
    providerCatalog: builtInCatalog,
    refresh: refreshBuiltIns,
    githubHost,
    gitlabHost,
  } = useBuiltInRepositoryAccess(workspaceId, allowedProviders, requireReadiness);
  const matchesURL = useRepositoryURLMatcher(githubHost, gitlabHost, pluginProviders);
  const { readinessVersion, invalidate } = useRepositoryReadinessRefresh(
    requireReadiness ? workspaceId : "",
    refreshBuiltIns,
  );
  const pluginAvailability = usePluginRepositoryAvailability(
    requireReadiness ? workspaceId : "",
    pluginProviders,
    readinessVersion,
  );
  const githubRepositorySource = options?.githubRepositorySource ?? "workspace";
  const builtInSource = useBuiltInRepositorySource(
    workspaceId,
    refreshVersion,
    eligibility,
    githubRepositorySource,
  );
  const pluginSource = usePluginRepositorySource(
    workspaceId,
    requireReadiness ? pluginAvailability.readyProviders : pluginProviders,
    debouncedQuery,
    refreshVersion,
  );
  const { repositorySearch, searchPending } = useRepositorySearchResults({
    workspaceId,
    query,
    debouncedQuery,
    githubHost,
    gitlabHost,
    refreshVersion,
    eligibility,
    githubRepositorySource,
  });

  const providerCatalog = useMemo(
    () => (requireReadiness ? [...builtInCatalog, ...pluginAvailability.catalog] : undefined),
    [builtInCatalog, pluginAvailability.catalog, requireReadiness],
  );
  const { allRepos, repos, availableProviders, loading, sourceErrors, error } =
    useMergedRepositorySources({
      builtInSource,
      pluginSource,
      pluginAvailability,
      repositorySearch,
      searchPending,
      query,
      providerCatalog,
    });
  const search = useCallback((value: string) => setQuery(value), []);
  const refresh = useCallback(() => {
    refreshBuiltIns();
    setRefreshVersion((version) => version + 1);
    invalidate();
  }, [invalidate, refreshBuiltIns]);
  return {
    repos,
    allRepos,
    availableProviders,
    providerCatalog,
    loading,
    error,
    sourceErrors,
    unavailable: !loading && availableProviders.length === 0,
    search,
    refresh,
    matchesURL,
    githubHost,
    gitlabHost,
  };
}

function useMergedRepositorySources({
  builtInSource,
  pluginSource,
  pluginAvailability,
  repositorySearch,
  searchPending,
  query,
  providerCatalog,
}: {
  builtInSource: {
    repos: RemoteRepository[];
    availableProviders: RemoteRepositoryProvider[];
    sourceErrors: RemoteRepositorySourceError[];
    loading: boolean;
  };
  pluginSource: {
    repos: RemoteRepository[];
    availableProviders: RemoteRepositoryProvider[];
    sourceErrors: RemoteRepositorySourceError[];
    loading: boolean;
  };
  pluginAvailability: { sourceErrors: RemoteRepositorySourceError[]; loading: boolean };
  repositorySearch: RepositorySearchState;
  searchPending: boolean;
  query: string;
  providerCatalog: RemoteRepositoryProviderCatalogEntry[] | undefined;
}) {
  const allRepos = useMemo(
    () =>
      dedupeRepositories([
        ...repositorySearch.repos,
        ...builtInSource.repos,
        ...pluginSource.repos,
      ]),
    [builtInSource.repos, pluginSource.repos, repositorySearch.repos],
  );
  const repos = useMemo(() => filterRepositoryResults(allRepos, query), [allRepos, query]);
  const availableProviders = availableProvidersFor(
    providerCatalog,
    builtInSource,
    repositorySearch,
    pluginSource,
  );
  const loading = anySourceLoading(
    builtInSource,
    pluginSource,
    pluginAvailability,
    repositorySearch,
    searchPending,
  );
  const sourceErrors = mergeSourceErrors(repositorySearch.sourceErrors, [
    ...builtInSource.sourceErrors,
    ...pluginAvailability.sourceErrors,
    ...pluginSource.sourceErrors,
  ]);
  return {
    allRepos,
    repos,
    availableProviders,
    loading,
    sourceErrors,
    error: sourceErrors[0]?.error ?? null,
  };
}

function anySourceLoading(
  builtInSource: { loading: boolean },
  pluginSource: { loading: boolean },
  pluginAvailability: { loading: boolean },
  repositorySearch: { loading: boolean },
  searchPending: boolean,
): boolean {
  return (
    builtInSource.loading ||
    pluginSource.loading ||
    pluginAvailability.loading ||
    repositorySearch.loading ||
    searchPending
  );
}

function availableProvidersFor(
  providerCatalog: RemoteRepositoryProviderCatalogEntry[] | undefined,
  builtInSource: { availableProviders: RemoteRepositoryProvider[] },
  repositorySearch: { availableProviders: RemoteRepositoryProvider[] },
  pluginSource: { availableProviders: RemoteRepositoryProvider[] },
): RemoteRepositoryProvider[] {
  if (!providerCatalog) {
    return [
      ...new Set([
        ...builtInSource.availableProviders,
        ...repositorySearch.availableProviders,
        ...pluginSource.availableProviders,
      ]),
    ];
  }
  return providerCatalog
    .filter((entry) => entry.readiness === "ready")
    .map((entry) => entry.provider);
}

function useRepositoryURLMatcher(
  githubHost: string | undefined,
  gitlabHost: string | undefined,
  pluginProviders: PluginRepositoryProviderRegistration[],
) {
  return useCallback(
    (url: string) =>
      Boolean(parseGitHubAnyUrl(url, githubHost)) ||
      looksLikeSupportedRemoteURL(url) ||
      Boolean(matchGitLabProjectURL(url, gitlabHost)) ||
      pluginProviders.some((provider) => repositoryProviderMatchesURL(provider, url)),
    [githubHost, gitlabHost, pluginProviders],
  );
}

const EXPLICIT_REMOTE_URL_RE = /^(?:[a-z][a-z\d+.-]*:\/\/\S+|git@[^:\s]+:\S+)$/i;

function isRepositorySearchURL(
  value: string,
  githubHost: string | undefined,
  gitlabHost: string | undefined,
): boolean {
  return (
    Boolean(parseGitHubAnyUrl(value, githubHost)) ||
    looksLikeSupportedRemoteURL(value) ||
    Boolean(matchGitLabProjectURL(value, gitlabHost)) ||
    EXPLICIT_REMOTE_URL_RE.test(value)
  );
}

/**
 * Searches GitHub and GitLab for the debounced text. A search is pending from
 * the first keystroke until its text settles; pasted repository URLs never search.
 */
function useRepositorySearchResults({
  workspaceId,
  query,
  debouncedQuery,
  githubHost,
  gitlabHost,
  refreshVersion,
  eligibility,
  githubRepositorySource,
}: {
  workspaceId: string;
  query: string;
  debouncedQuery: string;
  githubHost: string | undefined;
  gitlabHost: string | undefined;
  refreshVersion: number;
  eligibility: BuiltInRepositoryEligibility;
  githubRepositorySource: GitHubRepositorySource;
}) {
  const isURL = useCallback(
    (value: string) => isRepositorySearchURL(value, githubHost, gitlabHost),
    [githubHost, gitlabHost],
  );
  const liveSearchText = normalizedSearchText(query, isURL);
  const searchText = liveSearchText === "" ? "" : normalizedSearchText(debouncedQuery, isURL);
  const search = useBuiltInRepositorySearch(
    workspaceId,
    searchText,
    refreshVersion,
    eligibility,
    githubRepositorySource,
  );
  const searchPending = liveSearchText !== "" && liveSearchText !== searchText;
  // A cleared input drops search rows, errors and loading immediately; a new
  // pending query hides the previous query's errors during the debounce window.
  return {
    repositorySearch: resolveSearchState(liveSearchText, searchPending, search),
    searchPending,
  };
}

function resolveSearchState(
  liveSearchText: string,
  searchPending: boolean,
  search: RepositorySearchState,
): RepositorySearchState {
  if (liveSearchText === "") {
    return { repos: [], availableProviders: [], sourceErrors: [], loading: false };
  }
  if (searchPending) return { ...search, sourceErrors: [], loading: true };
  return search;
}

function filterRepositoryResults(repositories: RemoteRepository[], query: string) {
  const needle = query.trim().toLowerCase();
  if (!needle) return repositories;
  return repositories.filter((repo) =>
    [repo.fullName, repo.displayName, repo.providerHost, repo.url].some((value) =>
      value?.toLowerCase().includes(needle),
    ),
  );
}

function normalizedSearchText(value: string, matchesURL: (url: string) => boolean): string {
  const trimmed = value.trim();
  return trimmed && !matchesURL(trimmed) ? trimmed : "";
}

function dedupeRepositories(repositories: RemoteRepository[]): RemoteRepository[] {
  const seen = new Set<string>();
  return repositories.filter((repo) => {
    const identity = remoteRepositorySelectionIdentity(repo);
    if (seen.has(identity)) return false;
    seen.add(identity);
    return true;
  });
}

// One error per provider. A search error takes precedence over a recent-list error.
function mergeSourceErrors(
  preferred: RemoteRepositorySourceError[],
  fallback: RemoteRepositorySourceError[],
): RemoteRepositorySourceError[] {
  const byProvider = new Map<RemoteRepositoryProvider, RemoteRepositorySourceError>();
  for (const entry of fallback) {
    if (!byProvider.has(entry.provider)) byProvider.set(entry.provider, entry);
  }
  for (const entry of preferred) byProvider.set(entry.provider, entry);
  return [...byProvider.values()];
}

function useRepositoryReadinessRefresh(workspaceId: string, refreshBuiltIns: () => void) {
  const [readinessVersion, setReadinessVersion] = useState(0);
  const invalidate = useCallback(() => setReadinessVersion((version) => version + 1), []);
  useEffect(() => {
    if (!workspaceId) return;
    const unsubscribe = subscribeIntegrationAvailability(invalidate);
    const interval = window.setInterval(() => {
      refreshBuiltIns();
      invalidate();
    }, INTEGRATION_STATUS_REFRESH_MS);
    return () => {
      unsubscribe();
      window.clearInterval(interval);
    };
  }, [invalidate, refreshBuiltIns, workspaceId]);
  return { readinessVersion, invalidate };
}

function useDebouncedValue<T>(value: T, delay: number): T {
  const [debounced, setDebounced] = useState(value);
  useEffect(() => {
    const timer = window.setTimeout(() => setDebounced(value), delay);
    return () => window.clearTimeout(timer);
  }, [delay, value]);
  return debounced;
}
