import { parseStrictRfc3339Timestamp } from "@/lib/utils/strict-timestamp";
import type { RepositoryUsage } from "@/lib/api/domains/repository-usage-api";
import type { RepositoryPickerSort } from "@/lib/state/slices/settings/types";
import type { Repository } from "@/lib/types/http";
import type { RemoteRepository } from "@/hooks/domains/integrations/use-remote-repositories";
import { normalizeRepoPath } from "./task-create-dialog-repo-chip-utils";
import { remoteRepositorySelectionIdentity } from "./task-create-dialog-remote-repo-identity";

type Remote = Pick<
  RemoteRepository,
  "provider" | "id" | "fullName" | "providerScope" | "providerHost"
> & { url?: string };
type Candidate = {
  label: string;
  relevance?: number;
  repositoryId?: string;
  localPath?: string;
  remote?: Remote;
};

function providerOrigin(host?: string) {
  if (!host) return host;
  const url = host.includes("://") ? host : "https://" + host;
  return URL.canParse(url) ? new URL(url).origin : host;
}

function remoteKey(remote: Remote, byName = false) {
  const providerHost = providerOrigin(remote.providerHost);
  const key = byName ? remote.fullName : remote.id;
  const id = byName && remote.provider === "github" ? key.toLowerCase() : key;
  return (
    (byName ? "name:" : "id:") + remoteRepositorySelectionIdentity({ ...remote, providerHost, id })
  );
}

function indexRepositories(catalog: Repository[]) {
  const aliases = new Map<string, string | null>();
  function register(key: string, id: string) {
    aliases.set(key, aliases.has(key) ? null : id);
  }
  for (const repo of catalog) {
    if (repo.local_path) {
      register(normalizeRepoPath(repo.local_path), repo.id);
    }
    if (
      (!repo.local_path || repo.managed_clone) &&
      repo.provider &&
      (repo.provider_repo_id || (repo.provider_owner && repo.provider_name))
    ) {
      const remote = {
        provider: repo.provider,
        id: repo.provider_repo_id,
        providerHost: repo.provider_host,
        providerScope: repo.provider_scope,
        url: repo.remote_url,
        fullName: repo.provider_owner + "/" + repo.provider_name,
      };
      register(remoteKey(remote, !remote.id), repo.id);
    }
  }
  return aliases;
}

export function createRepositoryOrder(
  mode: RepositoryPickerSort,
  locale: string,
  catalog: Repository[],
  usage: RepositoryUsage[],
) {
  const collator =
    mode === "alphabetical"
      ? new Intl.Collator(locale, { numeric: true, sensitivity: "base" })
      : null;
  const aliases = indexRepositories(usage.length ? catalog : []);
  const history = new Map(
    usage.map((row) => [
      row.repository_id,
      { count: row.task_count, date: parseStrictRfc3339Timestamp(row.last_used_at) },
    ]),
  );
  function resolve({ repositoryId, localPath, remote }: Candidate) {
    if (remote) {
      const key = remoteKey(remote);
      return aliases.has(key) ? aliases.get(key) : aliases.get(remoteKey(remote, true));
    }
    if (repositoryId && history.has(repositoryId)) return repositoryId;
    return localPath ? aliases.get(normalizeRepoPath(localPath)) : undefined;
  }
  return {
    sort<T>(items: readonly T[], describe: (item: T) => Candidate): T[] {
      const entries = items.map((item) => {
        const choice = describe(item);
        const stats = collator ? undefined : history.get(resolve(choice) ?? "");
        return {
          item,
          label: choice.label,
          relevance: choice.relevance ?? 0,
          count: stats?.count ?? 0,
          date: stats?.date ?? null,
        };
      });
      // Stable sort preserves the source order for ties and unused repositories.
      entries.sort((a, b) => {
        if (a.relevance !== b.relevance) return a.relevance - b.relevance;
        if (collator) return collator.compare(a.label, b.label);
        if (mode === "frequent" && a.count !== b.count) return b.count - a.count;
        if (a.date === b.date) return 0;
        if (a.date === null) return 1;
        return b.date === null || a.date > b.date ? -1 : 1;
      });
      return entries.map((entry) => entry.item);
    },
  };
}
