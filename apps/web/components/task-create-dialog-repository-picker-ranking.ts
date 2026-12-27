import type { createRepositoryOrder } from "./task-create-dialog-repository-order";
import type { RemoteRepository } from "@/hooks/domains/integrations/use-remote-repositories";
import { normalizeRepoPath } from "@/components/task-create-dialog-repo-chip-utils";
import { parseStrictRfc3339Timestamp } from "@/lib/utils/strict-timestamp";
import type { LocalRepository, Repository } from "@/lib/types/http";
import type { TaskRepoRow } from "./task-create-dialog-types";

export type RankedLocalRepositoryChoice = {
  key: string;
  label: string;
  path: string;
  choice: {
    repositoryId?: string;
    localPath?: string;
    defaultBranch?: string;
  };
  alreadyAdded?: boolean;
  repository?: Repository;
};

export type RepositoryPickerChoice =
  | ({ kind: "local" } & RankedLocalRepositoryChoice)
  | { kind: "remote"; key: string; repository: RemoteRepository };

type RankingInput = {
  order?: ReturnType<typeof createRepositoryOrder> | null;
  repositories: Repository[];
  discoveredRepositories: LocalRepository[];
  remoteRepositories: RemoteRepository[];
  activeSource: string;
  readyProviderIds: readonly string[];
  query: string;
  userRecentRepositoryIds?: readonly string[];
  selectedLocalRows?: TaskRepoRow[];
};

type Recency = {
  group: number;
  position: number;
  timestamp: number;
};

type Ranked<T> = {
  value: T;
  relevance: number;
  recency: Recency;
  name: string;
  sourceOrder: number;
  key: string;
};

const FALLBACK_RECENCY: Recency = { group: 4, position: Number.MAX_SAFE_INTEGER, timestamp: 0 };

/** Produces the same stable ranked rows for the desktop and phone pickers. */
export function rankRepositoryPickerChoices(input: RankingInput): RepositoryPickerChoice[] {
  const recentPosition = new Map(
    (input.userRecentRepositoryIds ?? []).map((repositoryId, index) => [repositoryId, index]),
  );
  const allRegisteredByIdentity = indexWorkspaceRepositories(input.repositories);
  const localChoices = buildLocalChoices(input);
  const ranked: Ranked<RepositoryPickerChoice>[] = [];

  for (const local of localChoices) {
    const repository = local.repository;
    const recency = repository
      ? registeredRepositoryRecency(repository, recentPosition)
      : FALLBACK_RECENCY;
    const relevance = localRelevance(local, input.query);
    if (relevance < 0) continue;
    ranked.push({
      value: { kind: "local", ...local },
      relevance,
      recency,
      name: local.label.toLowerCase(),
      sourceOrder: 0,
      key: local.key,
    });
  }

  for (const repository of input.remoteRepositories) {
    if (!isRemoteSourceAllowed(repository, input.activeSource, input.readyProviderIds)) continue;
    const relevance = remoteRelevance(repository, input.query);
    if (relevance < 0) continue;
    const matchingRepositories = resolveWorkspaceRepositories(repository, allRegisteredByIdentity);
    const recency = remoteRepositoryRecency(repository, matchingRepositories, recentPosition);
    const key = `remote:${repository.provider}:${repository.id}`;
    ranked.push({
      value: { kind: "remote", key, repository },
      relevance,
      recency,
      name: repository.fullName.toLowerCase(),
      sourceOrder: remoteSourceOrder(repository.provider, input.readyProviderIds),
      key,
    });
  }

  ranked.sort(compareRanked);
  const ordered = input.order?.sort(ranked, ({ value, relevance }) =>
    value.kind === "local"
      ? { relevance, label: value.label, ...value.choice }
      : { relevance, label: value.repository.fullName, remote: value.repository },
  );
  return (ordered ?? ranked).map(({ value }) => value);
}

function buildLocalChoices(input: RankingInput): RankedLocalRepositoryChoice[] {
  if (input.activeSource && input.activeSource !== "local") return [];
  const registered = input.repositories.filter(
    (repository) =>
      repository.local_path?.trim() &&
      repository.managed_clone !== true &&
      repository.task_worktree !== true,
  );
  const workspacePaths = new Set(
    registered.map((repository) => normalizeRepoPath(repository.local_path)),
  );
  const selectedIds = new Set((input.selectedLocalRows ?? []).map((row) => row.repositoryId));
  const selectedPaths = new Set(
    (input.selectedLocalRows ?? []).flatMap((row) =>
      row.localPath ? [normalizeRepoPath(row.localPath)] : [],
    ),
  );
  const choices: RankedLocalRepositoryChoice[] = registered.map((repository) => ({
    key: `workspace:${repository.id}`,
    label: repository.name,
    path: repository.local_path,
    choice: { repositoryId: repository.id, defaultBranch: repository.default_branch },
    alreadyAdded:
      selectedIds.has(repository.id) || selectedPaths.has(normalizeRepoPath(repository.local_path)),
    repository,
  }));
  const seenPaths = new Set(workspacePaths);
  for (const repository of input.discoveredRepositories) {
    const path = normalizeRepoPath(repository.path);
    if (seenPaths.has(path)) continue;
    seenPaths.add(path);
    choices.push({
      key: `path:${repository.path}`,
      label: repository.name || repository.path,
      path: repository.path,
      choice: { localPath: repository.path, defaultBranch: repository.default_branch },
      alreadyAdded: selectedPaths.has(path),
    });
  }
  return choices;
}

function isRemoteSourceAllowed(
  repository: RemoteRepository,
  activeSource: string,
  readyProviderIds: readonly string[],
): boolean {
  if (activeSource === "local") return false;
  if (activeSource) return repository.provider === activeSource;
  return readyProviderIds.includes(repository.provider);
}

function localRelevance(choice: RankedLocalRepositoryChoice, query: string): number {
  const needle = query.trim().toLowerCase();
  if (!needle) return 0;
  const nameTier = nameRelevance(choice.label, needle);
  if (nameTier >= 0) return nameTier;
  return choice.path.toLowerCase().includes(needle) ? 4 : -1;
}

function remoteRelevance(repository: RemoteRepository, query: string): number {
  const needle = query.trim().toLowerCase();
  if (!needle) return 0;
  const nameTier = nameRelevance(repository.fullName, needle);
  if (nameTier >= 0) return nameTier;
  return [repository.fullName, repository.displayName, repository.url, repository.providerHost]
    .filter((value): value is string => Boolean(value))
    .some((value) => value.toLowerCase().includes(needle))
    ? 4
    : -1;
}

/** Already-filtered chip matches can also come from a path, URL or keyword. */
export function repositoryMatchTier(name: string, query: string): number {
  const needle = query.trim().toLowerCase();
  if (!needle) return 0;
  const tier = nameRelevance(name, needle);
  return tier < 0 ? 4 : tier;
}

function nameRelevance(name: string, needle: string): number {
  const normalized = name.toLowerCase();
  const shortName = normalized.slice(normalized.lastIndexOf("/") + 1);
  if (shortName === needle || normalized === needle) return 0;
  if (shortName.startsWith(needle) || normalized.startsWith(needle)) return 1;
  const startsWithSegment = (value: string) =>
    value.split(/[/\-_.\s]+/).some((segment) => segment.startsWith(needle));
  if (startsWithSegment(shortName) || startsWithSegment(normalized)) return 2;
  return normalized.includes(needle) ? 3 : -1;
}

function registeredRepositoryRecency(
  repository: Repository,
  recentPosition: Map<string, number>,
): Recency {
  const position = recentPosition.get(repository.id);
  if (position !== undefined) return { group: 0, position, timestamp: 0 };
  const lastUsed = timestamp(repository.last_used_at);
  if (lastUsed !== undefined) return { group: 1, position: 0, timestamp: lastUsed };
  return {
    group: 3,
    position: 0,
    timestamp: timestamp(repository.updated_at) ?? timestamp(repository.created_at) ?? 0,
  };
}

function remoteRepositoryRecency(
  remote: RemoteRepository,
  registered: Repository[],
  recentPosition: Map<string, number>,
): Recency {
  const position = registered.reduce<number | undefined>((best, repository) => {
    const candidate = recentPosition.get(repository.id);
    return candidate === undefined || (best !== undefined && best <= candidate) ? best : candidate;
  }, undefined);
  if (position !== undefined) return { group: 0, position, timestamp: 0 };

  const lastUsed = registered.reduce(
    (latest, repository) => maxTimestamp(latest, timestamp(repository.last_used_at)),
    undefined as number | undefined,
  );
  if (lastUsed !== undefined) return { group: 1, position: 0, timestamp: lastUsed };

  const activity = timestamp(remote.activityAt);
  if (activity !== undefined) return { group: 2, position: 0, timestamp: activity };
  if (registered.length > 0) {
    return {
      group: 3,
      position: 0,
      timestamp:
        registered.reduce(
          (latest, repository) =>
            maxTimestamp(
              latest,
              timestamp(repository.updated_at) ?? timestamp(repository.created_at),
            ),
          undefined as number | undefined,
        ) ?? 0,
    };
  }
  return FALLBACK_RECENCY;
}

function indexWorkspaceRepositories(repositories: Repository[]): Map<string, Repository[]> {
  const index = new Map<string, Repository[]>();
  for (const repository of repositories) {
    for (const identity of workspaceRepositoryIdentityKeys(repository)) {
      const matches = index.get(identity) ?? [];
      matches.push(repository);
      index.set(identity, matches);
    }
  }
  return index;
}

function workspaceRepositoryIdentityKeys(repository: Repository): string[] {
  const provider = repository.provider?.toLowerCase();
  const host = canonicalHost(provider, repository.provider_host, repository.remote_url);
  if (!provider || !host) return [];
  const scope = repository.provider_scope?.trim().toLowerCase() ?? "";
  const keys: string[] = [];
  if (scope && repository.provider_repo_id?.trim()) {
    keys.push(identityKey(provider, host, scope, "id", repository.provider_repo_id.trim()));
  }
  const path = providerPath(
    repository.provider_owner,
    repository.provider_name,
    repository.remote_url,
  );
  if (path) keys.push(identityKey(provider, host, scope, "name", path));
  const url = canonicalRemoteUrl(repository.remote_url);
  if (url) keys.push(identityKey(provider, host, scope, "url", url));
  return keys;
}

function remoteRepositoryIdentityKeys(repository: RemoteRepository): string[] {
  const provider = repository.provider?.toLowerCase();
  const host = canonicalHost(provider, repository.providerHost, repository.url);
  if (!provider || !host) return [];
  const scope = repository.providerScope?.trim().toLowerCase() ?? "";
  const keys: string[] = [];
  if (scope && repository.id.trim()) {
    keys.push(identityKey(provider, host, scope, "id", repository.id.trim()));
  }
  const path = normalizeProviderPath(
    repository.fullName || `${repository.owner}/${repository.name}`,
  );
  if (path) keys.push(identityKey(provider, host, scope, "name", path));
  const url = canonicalRemoteUrl(repository.url);
  if (url) keys.push(identityKey(provider, host, scope, "url", url));
  return keys;
}

function resolveWorkspaceRepositories(
  remote: RemoteRepository,
  index: Map<string, Repository[]>,
): Repository[] {
  const remoteScopedId = remoteScopedProviderIDKey(remote);
  const unique = new Map<string, Repository>();
  for (const key of remoteRepositoryIdentityKeys(remote)) {
    for (const repository of index.get(key) ?? []) {
      const workspaceScopedId = workspaceScopedProviderIDKey(repository);
      if (remoteScopedId && workspaceScopedId && workspaceScopedId !== remoteScopedId) {
        continue;
      }
      unique.set(repository.id, repository);
    }
  }
  return [...unique.values()];
}

function workspaceScopedProviderIDKey(repository: Repository): string {
  const provider = repository.provider?.toLowerCase();
  const host = canonicalHost(provider, repository.provider_host, repository.remote_url);
  return scopedProviderIDKey(
    provider,
    host,
    repository.provider_scope,
    repository.provider_repo_id,
  );
}

function remoteScopedProviderIDKey(repository: RemoteRepository): string {
  const provider = repository.provider?.toLowerCase();
  const host = canonicalHost(provider, repository.providerHost, repository.url);
  return scopedProviderIDKey(provider, host, repository.providerScope, repository.id);
}

function scopedProviderIDKey(
  provider: string | undefined,
  host: string,
  scope?: string,
  id?: string,
): string {
  const normalizedScope = scope?.trim().toLowerCase() ?? "";
  const normalizedId = id?.trim() ?? "";
  if (!provider || !host || !normalizedScope || !normalizedId) return "";
  return identityKey(provider, host, normalizedScope, "id", normalizedId);
}

function identityKey(
  provider: string,
  host: string,
  scope: string,
  identityType: string,
  identityValue: string,
) {
  return [provider, host, scope, identityType, identityValue].join("\u0000");
}

function providerPath(
  owner: string | undefined,
  name: string | undefined,
  remoteUrl?: string,
): string {
  const normalizedName = name?.trim().replace(/^\/+|\/+$/g, "");
  const normalizedOwner = owner?.trim().replace(/^\/+|\/+$/g, "");
  if (normalizedName && normalizedOwner) {
    return normalizeProviderPath(`${normalizedOwner}/${normalizedName}`);
  }
  if (normalizedName) return normalizeProviderPath(normalizedName);
  return remoteUrl ? urlRepositoryPath(remoteUrl) : "";
}

function normalizeProviderPath(value: string): string {
  return value
    .replace(/^\/+|\/+$/g, "")
    .replace(/\.git$/i, "")
    .toLowerCase();
}

function urlRepositoryPath(value: string): string {
  try {
    return normalizeProviderPath(new URL(addScheme(value)).pathname);
  } catch {
    return "";
  }
}

function canonicalHost(
  provider: string | undefined,
  hostValue?: string,
  fallbackUrl?: string,
): string {
  const rawHost = hostValue?.trim() || fallbackUrl?.trim();
  if (!rawHost) return providerDefaultHost(provider);
  const lowerRawHost =
    rawHost
      .toLowerCase()
      .replace(/^https?:\/\//, "")
      .split(/[/?#]/, 1)[0] ?? "";
  if (lowerRawHost === "github" || lowerRawHost === "github.com") return "github.com";
  if (lowerRawHost === "gitlab" || lowerRawHost === "gitlab.com") return "gitlab.com";
  try {
    const url = new URL(addScheme(rawHost));
    if (url.username || url.password) return "";
    return url.host.toLowerCase();
  } catch {
    return "";
  }
}

function providerDefaultHost(provider: string | undefined): string {
  if (provider === "github") return "github.com";
  if (provider === "gitlab") return "gitlab.com";
  return "";
}

function canonicalRemoteUrl(value?: string): string {
  if (!value) return "";
  try {
    const url = new URL(addScheme(value));
    const path = url.pathname
      .replace(/\/+$/, "")
      .replace(/\.git$/i, "")
      .toLowerCase();
    return `${url.protocol.toLowerCase()}//${url.host.toLowerCase()}${path}`;
  } catch {
    return "";
  }
}

function addScheme(value: string): string {
  return /^[a-z][a-z\d+.-]*:\/\//i.test(value) ? value : `https://${value}`;
}

function timestamp(value?: string): number | undefined {
  const parsed = parseStrictRfc3339Timestamp(value);
  if (parsed === null) return undefined;
  return Number(parsed / BigInt(1_000_000));
}

function maxTimestamp(...values: Array<number | undefined>): number | undefined {
  const valid = values.filter((value): value is number => value !== undefined);
  return valid.length ? Math.max(...valid) : undefined;
}

function compareRanked<T>(left: Ranked<T>, right: Ranked<T>): number {
  return (
    left.relevance - right.relevance ||
    left.recency.group - right.recency.group ||
    compareRecency(left.recency, right.recency) ||
    left.name.localeCompare(right.name) ||
    left.sourceOrder - right.sourceOrder ||
    left.key.localeCompare(right.key)
  );
}

function remoteSourceOrder(provider: string, readyProviderIds: readonly string[]): number {
  const index = readyProviderIds.indexOf(provider);
  return index < 0 ? readyProviderIds.length + 1 : index + 1;
}

function compareRecency(left: Recency, right: Recency): number {
  if (left.group === 0) return left.position - right.position;
  return right.timestamp - left.timestamp;
}
