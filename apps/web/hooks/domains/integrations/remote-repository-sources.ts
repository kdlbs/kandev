"use client";

import { useEffect, useRef, useState } from "react";
import { fetchAccessibleRepos, fetchGitHubScopeEditorRepos } from "@/lib/api/domains/github-api";
import { listUserProjects } from "@/lib/api/domains/gitlab-api";
import type { AccessibleRepo } from "@/lib/api/domains/github-api";
import type { GitLabProject } from "@/lib/types/gitlab";
import type { PluginRepositoryProviderRegistration } from "@/lib/plugins/registry";
import type {
  BuiltInRepositoryEligibility,
  GitHubRepositorySource,
  RemoteRepository,
  RemoteRepositoryProvider,
  RemoteRepositorySourceError,
} from "./use-remote-repositories";

type RemoteRepositoryLoad = {
  repos: RemoteRepository[];
  availableProviders: RemoteRepositoryProvider[];
  sourceErrors: RemoteRepositorySourceError[];
};

type RepositoryRequest = {
  provider: RemoteRepositoryProvider;
  load: Promise<RemoteRepository[]>;
};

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
      load: fetchRepos(request).then((repos) => repos.map(toGitHubRemoteRepository)),
    });
  }
  if (eligibleProviders.has("gitlab")) {
    requests.push({
      provider: "gitlab",
      load: listUserProjects(workspaceId).then(({ projects = [] }) =>
        projects.map(toGitLabRemoteRepository),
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

export async function settleRepositoryRequests(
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
      ...page.repositories.flatMap((repository) =>
        toPluginRemoteRepositories(provider.id, repository),
      ),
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

export function toGitHubRemoteRepository(repository: AccessibleRepo): RemoteRepository {
  const host = repository.github_host ?? "github.com";
  return {
    provider: "github",
    id: `${host}/${repository.full_name}`,
    providerHost: `https://${host}`,
    owner: repository.owner,
    name: repository.name,
    fullName: repository.full_name,
    url: repository.html_url || `https://${host}/${repository.owner}/${repository.name}`,
    activityAt: repository.pushed_at,
    defaultBranch: repository.default_branch,
    private: repository.private,
  };
}

export function toGitLabRemoteRepository(project: GitLabProject): RemoteRepository {
  return {
    provider: "gitlab",
    id: String(project.id),
    owner: project.namespace,
    name: project.path,
    fullName: project.path_with_namespace,
    url: project.web_url || `https://gitlab.com/${project.path_with_namespace}.git`,
    displayName: project.name,
    activityAt: project.last_activity_at,
    defaultBranch: project.default_branch || "main",
    private: project.visibility === "private",
  };
}

export function toPluginRemoteRepositories(provider: string, value: unknown): RemoteRepository[] {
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
      activityAt: readPluginActivity(repository),
      defaultBranch: readString(repository.defaultBranch) ?? "",
      private: repository.private === true,
    },
  ];
}

function readPluginActivity(repository: Record<string, unknown>): string | undefined {
  return (
    readString(repository.activityAt) ??
    readString(repository.activity_at) ??
    readString(repository.pushedAt) ??
    readString(repository.pushed_at) ??
    readString(repository.lastActivityAt) ??
    readString(repository.last_activity_at)
  );
}

function readString(value: unknown): string | undefined {
  return typeof value === "string" && value ? value : undefined;
}

export function toError(cause: unknown): Error {
  return cause instanceof Error ? cause : new Error(String(cause));
}

type RepositorySourceState = {
  repos: RemoteRepository[];
  availableProviders: RemoteRepositoryProvider[];
  sourceErrors: RemoteRepositorySourceError[];
  loading: boolean;
};

export function useBuiltInRepositorySource(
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

export function usePluginRepositorySource(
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
