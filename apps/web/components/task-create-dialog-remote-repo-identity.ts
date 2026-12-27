import type { RemoteRepository } from "@/hooks/domains/integrations/use-remote-repositories";
import type { TaskRemoteRepoRow } from "@/components/task-create-dialog-types";
import type { RepositoryInspection } from "@/lib/plugins/types";

/**
 * Row fields that a provider inspection of a pasted URL settles: the verified
 * descriptor, the canonical clone URL, and (when the row has no branch yet)
 * the inspected head or default branch.
 */
export function inspectedRemoteRepositoryUpdate(
  inspection: RepositoryInspection,
  row: TaskRemoteRepoRow,
): Partial<TaskRemoteRepoRow> {
  return {
    remoteUrl: inspection.cloneUrl,
    provider: inspection.providerId,
    providerHost: inspection.providerHost,
    providerScope: inspection.providerScope,
    providerRepoId: inspection.repositoryId,
    providerOwner: inspection.ownerOrProject,
    providerName: inspection.repositoryName,
    fullName: `${inspection.ownerOrProject}/${inspection.repositoryName}`,
    prNumber: inspection.pullRequest?.number,
    prBaseBranch: inspection.baseBranch,
    prHeadBranch: inspection.headBranch,
    ...(!row.branch && (inspection.headBranch || inspection.defaultBranch)
      ? { branch: inspection.headBranch || inspection.defaultBranch }
      : {}),
  };
}

/** True when applying `update` would change at least one field of `row`. */
export function remoteRepositoryUpdateNeeded(
  row: TaskRemoteRepoRow,
  update: Partial<TaskRemoteRepoRow>,
): boolean {
  return Object.entries(update).some(
    ([key, value]) => row[key as keyof TaskRemoteRepoRow] !== value,
  );
}

export function selectedRemoteRepositoryIdentity(row: TaskRemoteRepoRow): string | undefined {
  if (row.provider && row.providerRepoId) {
    return remoteRepositorySelectionIdentity({
      provider: row.provider,
      id: row.providerRepoId,
      providerHost: row.providerHost,
      providerScope: row.providerScope,
      url: row.remoteUrl ?? row.url,
    });
  }
  const url = normalizeRemoteRepositoryURL(row.url);
  return url ? `url:${url}` : undefined;
}

export function remoteRepositoryMatchesSelection(
  repo: RemoteRepository,
  selectedIdentity: string,
): boolean {
  if (selectedIdentity === remoteRepositorySelectionIdentity(repo)) return true;
  if (
    !repo.providerHost &&
    !repo.providerScope &&
    selectedIdentity === `${repo.provider}:id:${repo.id}`
  ) {
    return true;
  }
  const normalizedURL = normalizeRemoteRepositoryURL(repo.url);
  return Boolean(normalizedURL && selectedIdentity === `url:${normalizedURL}`);
}

export function remoteRepositorySelectionIdentity(repository: {
  provider: string;
  id: string;
  providerHost?: string;
  providerScope?: string;
  url?: string;
}): string {
  const host = normalizeProviderHost(
    repository.providerHost ||
      providerHostFromURL(repository.url) ||
      defaultProviderHost(repository.provider),
  );
  const scope = repository.providerScope?.trim() ?? "";
  return `${repository.provider}:id:${repository.id}${host ? `:host:${host}` : ""}${scope ? `:scope:${scope}` : ""}`;
}

function normalizeProviderHost(value: string | undefined): string {
  return (value ?? "").trim().replace(/\/+$/, "").toLowerCase();
}

function providerHostFromURL(value: string | undefined): string | undefined {
  if (!value) return undefined;
  try {
    const url = new URL(value);
    return `${url.protocol}//${url.host}`;
  } catch {
    return undefined;
  }
}

function defaultProviderHost(provider: string): string | undefined {
  switch (provider.toLowerCase()) {
    case "github":
      return "https://github.com";
    case "gitlab":
      return "https://gitlab.com";
    case "azure_devops":
      return "https://dev.azure.com";
    default:
      return undefined;
  }
}

export function normalizeRemoteRepositoryURL(value: string): string | undefined {
  const trimmed = value.trim();
  if (!trimmed) return undefined;
  const sshIdentity = remoteSSHRepositoryIdentity(trimmed);
  if (sshIdentity) return sshIdentity;
  const candidate = /^[a-z][a-z\d+.-]*:\/\//i.test(trimmed) ? trimmed : `https://${trimmed}`;
  try {
    const url = new URL(candidate);
    const providerIdentity = remoteHTTPSRepositoryIdentity(url);
    if (providerIdentity) return providerIdentity;
    const path = url.pathname.replace(/\/+$/, "").replace(/\.git$/i, "");
    return `${url.protocol.toLowerCase()}//${url.hostname.toLowerCase()}${path}`;
  } catch {
    return trimmed
      .replace(/\/+$/, "")
      .replace(/\.git$/i, "")
      .toLowerCase();
  }
}

function remoteSSHRepositoryIdentity(value: string): string | undefined {
  const github = value.match(/^git@github\.com:([^/\s]+)\/([^/\s]+?)(?:\.git)?\/?$/i);
  if (github) return githubRepositoryIdentity(github[1], github[2]);

  const gitlab = value.match(/^git@gitlab\.com:([^\s]+?)(?:\.git)?\/?$/i);
  return gitlab ? `gitlab:${gitlab[1]}` : undefined;
}

function remoteHTTPSRepositoryIdentity(url: URL): string | undefined {
  const segments = url.pathname.split("/").filter(Boolean);
  switch (url.hostname.toLowerCase()) {
    case "github.com":
    case "www.github.com":
      return segments.length >= 2
        ? githubRepositoryIdentity(segments[0], stripGitSuffix(segments[1]))
        : undefined;
    case "gitlab.com": {
      const separatorIndex = segments.indexOf("-");
      const repositorySegments = separatorIndex >= 0 ? segments.slice(0, separatorIndex) : segments;
      return repositorySegments.length >= 2
        ? `gitlab:${repositorySegments.map(stripGitSuffix).join("/")}`
        : undefined;
    }
    default:
      return undefined;
  }
}

function githubRepositoryIdentity(owner: string, repository: string): string {
  return `github:${owner.toLowerCase()}/${repository.toLowerCase()}`;
}

function stripGitSuffix(value: string): string {
  return value.replace(/\.git$/i, "");
}
