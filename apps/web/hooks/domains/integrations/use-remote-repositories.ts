"use client";

import { useCallback, useEffect, useMemo, useRef, useState } from "react";
import { fetchAccessibleRepos, fetchGitHubScopeEditorRepos } from "@/lib/api/domains/github-api";
import { listUserProjects } from "@/lib/api/domains/gitlab-api";
import { useGitHubStatus } from "@/hooks/domains/github/use-github-status";
import { useGitLabStatus } from "@/hooks/domains/gitlab/use-gitlab-status";
import { usePluginRegistry } from "@/lib/plugins/registry";
import type { PluginRepositoryProviderRegistration } from "@/lib/plugins/registry";
import { repositoryProviderMatchesURL } from "@/lib/plugins/repository-provider-url-resolution";
import { parseGitHubAnyUrl } from "@/hooks/domains/github/use-pr-info-by-url";
import { looksLikeSupportedRemoteURL } from "@/components/workspace-source-picker/remote-url";
import { configuredGitLabOrigin, matchGitLabProjectURL } from "@/lib/utils/gitlab-repo-url";

export const REMOTE_REPOSITORY_PROVIDERS = ["github", "gitlab"] as const;

export type RemoteRepositoryProvider = (typeof REMOTE_REPOSITORY_PROVIDERS)[number] | (string & {});

export type RemoteRepository = {
  provider: RemoteRepositoryProvider;
  id: string;
  owner: string;
  name: string;
  fullName: string;
  url: string;
  providerHost?: string;
  providerScope?: string;
  defaultBranch: string;
  private: boolean;
};

export type UseRemoteRepositoriesResult = {
  repos: RemoteRepository[];
  availableProviders: RemoteRepositoryProvider[];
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

type RemoteRepositoryLoad = {
  repos: RemoteRepository[];
  availableProviders: RemoteRepositoryProvider[];
  sourceErrors: RemoteRepositorySourceError[];
};

export type RemoteRepositorySourceError = {
  provider: RemoteRepositoryProvider;
  error: Error;
};

type RepositoryRequest = {
  provider: RemoteRepositoryProvider;
  load: Promise<RemoteRepository[]>;
};

type BuiltInRepositoryEligibility = {
  providers: ReadonlySet<RemoteRepositoryProvider>;
  loading: boolean;
};

type ProviderConnectionStatus = {
  authenticated?: boolean;
  token_configured?: boolean;
};

type BuiltInRepositoryAccess = {
  eligibility: BuiltInRepositoryEligibility;
  refresh: () => void;
  githubHost?: string;
  gitlabHost?: string;
};

export type GitHubRepositorySource = "workspace" | "scope-editor";

function hasProviderConnection(status: ProviderConnectionStatus | null | undefined) {
  return Boolean(status?.authenticated || status?.token_configured);
}

function useBuiltInRepositoryAccess(
  workspaceId: string,
  allowed: ReadonlySet<string> | null,
): BuiltInRepositoryAccess {
  const wantsGitLab = !allowed || allowed.has("gitlab");
  const githubStatus = useGitHubStatus(workspaceId);
  // An empty workspace disables a status load that the caller did not request.
  const gitlabStatus = useGitLabStatus(wantsGitLab ? workspaceId : "");
  const providers = useMemo(() => {
    const eligible = new Set<RemoteRepositoryProvider>();
    if (hasProviderConnection(githubStatus.status)) eligible.add("github");
    if (hasProviderConnection(gitlabStatus.status)) eligible.add("gitlab");
    return eligible;
  }, [
    githubStatus.status?.authenticated,
    githubStatus.status?.token_configured,
    gitlabStatus.status?.authenticated,
    gitlabStatus.status?.token_configured,
  ]);
  const eligibility = useMemo(
    () => ({
      providers,
      loading:
        Boolean(workspaceId) &&
        (githubStatus.loading || !githubStatus.loaded || (wantsGitLab && gitlabStatus.loading)),
    }),
    [
      gitlabStatus.loading,
      githubStatus.loaded,
      githubStatus.loading,
      providers,
      wantsGitLab,
      workspaceId,
    ],
  );
  const refresh = useCallback(() => {
    void githubStatus.refresh();
    if (wantsGitLab) void gitlabStatus.refresh();
  }, [githubStatus.refresh, gitlabStatus.refresh, wantsGitLab]);
  return {
    eligibility,
    refresh,
    githubHost: githubStatus.status?.automation?.github_host,
    gitlabHost: configuredGitLabOrigin(gitlabStatus.status),
  };
}

async function loadBuiltInRepositories(
  workspaceId: string,
  eligibleProviders: ReadonlySet<RemoteRepositoryProvider>,
  bypassCache: boolean,
  githubRepositorySource: GitHubRepositorySource,
): Promise<RemoteRepositoryLoad> {
  if (!workspaceId) return { repos: [], availableProviders: [], sourceErrors: [] };
  const requests: RepositoryRequest[] = [];
  if (eligibleProviders.has("github")) {
    const request = bypassCache
      ? { workspaceId, limit: 100, refresh: true }
      : { workspaceId, limit: 100 };
    const fetchRepos =
      githubRepositorySource === "scope-editor"
        ? fetchGitHubScopeEditorRepos
        : fetchAccessibleRepos;
    requests.push({
      provider: "github",
      load: fetchRepos(request).then((repos) =>
        repos.map((repo) => ({
          provider: "github" as const,
          id: `${repo.github_host ?? "github.com"}/${repo.full_name}`,
          providerHost: `https://${repo.github_host ?? "github.com"}`,
          owner: repo.owner,
          name: repo.name,
          fullName: repo.full_name,
          url:
            repo.html_url ||
            `https://${repo.github_host ?? "github.com"}/${repo.owner}/${repo.name}`,
          defaultBranch: repo.default_branch,
          private: repo.private,
        })),
      ),
    });
  }
  if (eligibleProviders.has("gitlab")) {
    requests.push({
      provider: "gitlab",
      load: listUserProjects(workspaceId).then(({ projects = [] }) =>
        projects.map((project) => ({
          provider: "gitlab" as const,
          id: String(project.id),
          owner: project.namespace,
          name: project.path,
          fullName: project.path_with_namespace,
          url: project.web_url || `https://gitlab.com/${project.path_with_namespace}.git`,
          defaultBranch: project.default_branch || "main",
          private: project.visibility === "private",
        })),
      ),
    });
  }
  return settleRepositoryRequests(requests);
}

async function loadPluginRepositories(
  workspaceId: string,
  pluginProviders: PluginRepositoryProviderRegistration[],
  query: string,
  signal: AbortSignal,
): Promise<RemoteRepositoryLoad> {
  if (!workspaceId) return { repos: [], availableProviders: [], sourceErrors: [] };
  return settleRepositoryRequests(
    pluginProviders.map((provider) => ({
      provider: provider.id,
      load: listAllPluginRepositories(provider, workspaceId, query, signal),
    })),
  );
}

async function settleRepositoryRequests(
  requests: RepositoryRequest[],
): Promise<RemoteRepositoryLoad> {
  const results = await Promise.allSettled(requests.map((request) => request.load));
  const availableProviders = results.flatMap((result, index) =>
    result.status === "fulfilled" ? [requests[index]!.provider] : [],
  );
  const sourceErrors = results.flatMap((result, index) =>
    result.status === "rejected"
      ? [{ provider: requests[index]!.provider, error: toError(result.reason) }]
      : [],
  );
  return {
    repos: results.flatMap((result) => (result.status === "fulfilled" ? result.value : [])),
    availableProviders,
    sourceErrors,
  };
}

async function listAllPluginRepositories(
  provider: PluginRepositoryProviderRegistration,
  workspaceId: string,
  query: string,
  signal: AbortSignal,
): Promise<RemoteRepository[]> {
  const repositories: RemoteRepository[] = [];
  const seenCursors = new Set<string>();
  let cursor: string | undefined;
  do {
    const result = await provider.listRepositories({
      workspaceId,
      query,
      cursor,
      limit: 100,
      signal,
    });
    const page = Array.isArray(result) ? { repositories: result } : result;
    repositories.push(
      ...page.repositories.flatMap((repository) => toRemoteRepository(provider.id, repository)),
    );
    cursor = page.nextCursor;
    if (cursor) {
      if (seenCursors.has(cursor))
        throw new Error("Repository provider pagination did not advance");
      seenCursors.add(cursor);
    }
  } while (cursor);
  return repositories;
}

function toRemoteRepository(provider: string, value: unknown): RemoteRepository[] {
  if (!value || typeof value !== "object") return [];
  const repository = value as Record<string, unknown>;
  const repositoryId = readString(repository.repositoryId) ?? readString(repository.id);
  const owner = readString(repository.ownerOrProject) ?? readString(repository.owner);
  const name = readString(repository.repositoryName) ?? readString(repository.name);
  const url = readString(repository.cloneUrl) ?? readString(repository.url);
  if (!repositoryId || !owner || !name || !url) return [];
  return [
    {
      provider,
      id: repositoryId,
      owner,
      name,
      fullName: readString(repository.fullName) ?? `${owner}/${name}`,
      url,
      providerHost: readString(repository.providerHost),
      providerScope: readString(repository.providerScope),
      defaultBranch: readString(repository.defaultBranch) ?? "",
      private: repository.private === true,
    },
  ];
}

function readString(value: unknown): string | undefined {
  return typeof value === "string" && value ? value : undefined;
}

function toError(cause: unknown): Error {
  return cause instanceof Error ? cause : new Error(String(cause));
}

type RepositorySourceState = {
  repos: RemoteRepository[];
  availableProviders: RemoteRepositoryProvider[];
  sourceErrors: RemoteRepositorySourceError[];
  loading: boolean;
};

function useBuiltInRepositorySource(
  workspaceId: string,
  refreshVersion: number,
  eligibility: BuiltInRepositoryEligibility,
  githubRepositorySource: GitHubRepositorySource,
): RepositorySourceState {
  const [repos, setRepos] = useState<RemoteRepository[]>([]);
  const [loading, setLoading] = useState(true);
  const [sourceErrors, setSourceErrors] = useState<RemoteRepositorySourceError[]>([]);
  const [availableProviders, setAvailableProviders] = useState<RemoteRepositoryProvider[]>([]);
  const workspaceRef = useRef(workspaceId);
  // The refresh version whose load has completed; a newer version bypasses server caches.
  const loadedRefreshRef = useRef(refreshVersion);

  useEffect(() => {
    let cancelled = false;
    const sameWorkspace = workspaceRef.current === workspaceId;
    workspaceRef.current = workspaceId;
    setRepos([]);
    setAvailableProviders((current) =>
      sameWorkspace ? current.filter((provider) => eligibility.providers.has(provider)) : [],
    );
    setSourceErrors([]);
    setLoading(true);
    if (eligibility.loading) {
      return () => {
        cancelled = true;
      };
    }
    const bypassCache = loadedRefreshRef.current !== refreshVersion;
    loadBuiltInRepositories(workspaceId, eligibility.providers, bypassCache, githubRepositorySource)
      .then((result) => {
        if (cancelled) return;
        loadedRefreshRef.current = refreshVersion;
        setRepos(result.repos);
        setAvailableProviders(result.availableProviders);
        setSourceErrors(result.sourceErrors);
      })
      .catch((cause) => {
        if (!cancelled) setSourceErrors([{ provider: "built-in", error: toError(cause) }]);
      })
      .finally(() => {
        if (!cancelled) setLoading(false);
      });
    return () => {
      cancelled = true;
    };
  }, [
    eligibility.loading,
    eligibility.providers,
    githubRepositorySource,
    refreshVersion,
    workspaceId,
  ]);

  return { repos, availableProviders, sourceErrors, loading };
}

function usePluginRepositorySource(
  workspaceId: string,
  pluginProviders: PluginRepositoryProviderRegistration[],
  debouncedQuery: string,
  refreshVersion: number,
): RepositorySourceState {
  const [repos, setRepos] = useState<RemoteRepository[]>([]);
  const [loading, setLoading] = useState(true);
  const [sourceErrors, setSourceErrors] = useState<RemoteRepositorySourceError[]>([]);
  const [availableProviders, setAvailableProviders] = useState<RemoteRepositoryProvider[]>([]);
  const generationRef = useRef(0);

  useEffect(() => {
    setRepos([]);
    setAvailableProviders([]);
    setSourceErrors([]);
  }, [workspaceId, pluginProviders]);

  useEffect(() => {
    const generation = ++generationRef.current;
    const controller = new AbortController();
    setSourceErrors([]);
    setLoading(true);
    loadPluginRepositories(workspaceId, pluginProviders, debouncedQuery, controller.signal)
      .then((result) => {
        if (generation !== generationRef.current) return;
        setRepos(result.repos);
        setAvailableProviders(result.availableProviders);
        setSourceErrors(result.sourceErrors);
      })
      .catch((cause) => {
        if (generation !== generationRef.current || controller.signal.aborted) return;
        setSourceErrors([{ provider: "plugin", error: toError(cause) }]);
      })
      .finally(() => {
        if (generation === generationRef.current) setLoading(false);
      });
    return () => controller.abort();
  }, [debouncedQuery, pluginProviders, refreshVersion, workspaceId]);

  return { repos, availableProviders, sourceErrors, loading };
}

export type UseRemoteRepositoriesOptions = {
  /** Restricts listing to these providers. Omitted means every connected provider. */
  providers?: readonly RemoteRepositoryProvider[];
  /** Selects the scope-editing discovery route for GitHub repositories. */
  githubRepositorySource?: GitHubRepositorySource;
};

function useProviderRestriction(providers: readonly RemoteRepositoryProvider[] | undefined) {
  const key = providers ? providers.join("\u0000") : null;
  return useMemo(() => (key === null ? null : new Set(key.split("\u0000"))), [key]);
}

function useRestrictedEligibility(
  eligibility: BuiltInRepositoryEligibility,
  allowed: ReadonlySet<string> | null,
): BuiltInRepositoryEligibility {
  return useMemo(() => {
    if (!allowed) return eligibility;
    const providers = new Set([...eligibility.providers].filter((p) => allowed.has(p)));
    return { providers, loading: eligibility.loading };
  }, [allowed, eligibility]);
}

export function useRemoteRepositories(
  workspaceId: string,
  options?: UseRemoteRepositoriesOptions,
): UseRemoteRepositoriesResult {
  const [query, setQuery] = useState("");
  const debouncedQuery = useDebouncedValue(query, 250);
  const [refreshVersion, setRefreshVersion] = useState(0);
  const allowedProviders = useProviderRestriction(options?.providers);
  const registry = usePluginRegistry();
  const registryVersion = registry.getVersion();
  const pluginProviders = useMemo(
    () =>
      registry
        .getRepositoryProviders()
        .filter((provider) => !allowedProviders || allowedProviders.has(provider.id)),
    [allowedProviders, registry, registryVersion],
  );
  const {
    eligibility: connectedEligibility,
    refresh: refreshBuiltIns,
    githubHost,
    gitlabHost: connectedGitLabHost,
  } = useBuiltInRepositoryAccess(workspaceId, allowedProviders);
  const gitlabHost =
    allowedProviders && !allowedProviders.has("gitlab") ? undefined : connectedGitLabHost;
  const eligibility = useRestrictedEligibility(connectedEligibility, allowedProviders);
  const builtInSource = useBuiltInRepositorySource(
    workspaceId,
    refreshVersion,
    eligibility,
    options?.githubRepositorySource ?? "workspace",
  );
  const pluginSource = usePluginRepositorySource(
    workspaceId,
    pluginProviders,
    debouncedQuery,
    refreshVersion,
  );

  const repos = useMemo(() => {
    const needle = query.trim().toLowerCase();
    const allRepos = [...builtInSource.repos, ...pluginSource.repos];
    if (!needle) return allRepos;
    return allRepos.filter((repo) =>
      [repo.fullName, repo.providerHost, repo.url].some((value) =>
        value?.toLowerCase().includes(needle),
      ),
    );
  }, [builtInSource.repos, pluginSource.repos, query]);
  const availableProviders = useMemo(
    () => [...builtInSource.availableProviders, ...pluginSource.availableProviders],
    [builtInSource.availableProviders, pluginSource.availableProviders],
  );
  const loading = builtInSource.loading || pluginSource.loading;
  const sourceErrors = useMemo(
    () => [...builtInSource.sourceErrors, ...pluginSource.sourceErrors],
    [builtInSource.sourceErrors, pluginSource.sourceErrors],
  );
  const error = sourceErrors[0]?.error ?? null;
  const search = useCallback((value: string) => setQuery(value), []);
  const refresh = useCallback(() => {
    refreshBuiltIns();
    setRefreshVersion((version) => version + 1);
  }, [refreshBuiltIns]);
  const matchesURL = useCallback(
    (url: string) =>
      Boolean(parseGitHubAnyUrl(url, githubHost)) ||
      looksLikeSupportedRemoteURL(url) ||
      Boolean(matchGitLabProjectURL(url, gitlabHost)) ||
      pluginProviders.some((provider) => repositoryProviderMatchesURL(provider, url)),
    [githubHost, gitlabHost, pluginProviders],
  );
  return {
    repos,
    availableProviders,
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

function useDebouncedValue<T>(value: T, delay: number): T {
  const [debounced, setDebounced] = useState(value);
  useEffect(() => {
    const timer = window.setTimeout(() => setDebounced(value), delay);
    return () => window.clearTimeout(timer);
  }, [delay, value]);
  return debounced;
}
