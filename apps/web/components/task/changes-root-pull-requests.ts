import { sanitizeReviewRepositoryName } from "@/components/review/types";
import type { TaskPR } from "@/lib/types/github";
export type RootPullRequest = { prKey?: string } & Pick<
  TaskPR,
  "pr_url" | "pr_number" | "repository_id"
> &
  Partial<
    Pick<
      TaskPR,
      | "github_host"
      | "pr_title"
      | "state"
      | "is_draft"
      | "mergeable_state"
      | "head_branch"
      | "repo"
      | "owner"
      | "last_synced_at"
      | "updated_at"
    >
  >;

type PullRequestRoot = {
  repositoryId: string;
  trackerName: string;
  branch?: string;
  isPrimary?: boolean;
  taskRepositoryId?: string;
};

// null is an unassigned link. The empty string is the single-checkout Git target.
export function groupRootPullRequests(
  prs: RootPullRequest[],
  roots: PullRequestRoot[],
  multi = roots.length > 1,
  pending?: Record<string, string | undefined>,
) {
  const links = new Map<string | null, RootPullRequest[]>();
  const confirmedLinks = new Set<string>();
  for (const group of groupPRObservations(prs)) {
    const records = group.records.map((record) => record.pr);
    const pr = preferredPresentationPR(records);
    const key = groupedRootKey(records, roots, multi);
    const list = links.get(key) ?? [];
    list.push(pr);
    links.set(key, list);
    for (const record of records) {
      const link = canonicalPRIdentity(record.pr_url);
      if (link) confirmedLinks.add(link);
    }
  }
  if (pending)
    addPendingLinks(
      links,
      pending,
      multi ? roots.map((root) => root.trackerName) : [""],
      confirmedLinks,
    );
  return links;
}

/** Preserve every checkout association for branch-scoped actions. */
export function groupRootPullRequestAssociations(
  prs: RootPullRequest[],
  roots: PullRequestRoot[],
  multi = roots.length > 1,
) {
  const links = new Map<string | null, RootPullRequest[]>();
  for (const pr of prs) {
    if (!canonicalPRIdentity(pr.pr_url)) continue;
    const key = rootKeyForPR(pr, roots, multi);
    const list = links.get(key) ?? [];
    list.push(pr);
    links.set(key, list);
  }
  return links;
}

type PRObservation = { pr: RootPullRequest; index: number };
type PRObservationGroup = { records: PRObservation[]; keys: Set<string> };

function groupPRObservations(prs: RootPullRequest[]): PRObservationGroup[] {
  const groups: PRObservationGroup[] = [];
  const groupByIdentity = new Map<string, PRObservationGroup>();
  for (const [index, pr] of prs.entries()) {
    const keys = prIdentityKeys(pr);
    if (!keys.length) continue;
    const matches = [...new Set(keys.map((key) => groupByIdentity.get(key)).filter(isGroup))];
    const group = matches[0] ?? { records: [], keys: new Set<string>() };
    if (!matches.length) groups.push(group);
    for (const duplicate of matches.slice(1)) {
      group.records.push(...duplicate.records);
      for (const key of duplicate.keys) {
        group.keys.add(key);
        groupByIdentity.set(key, group);
      }
      duplicate.records = [];
      duplicate.keys.clear();
    }
    group.records.push({ pr, index });
    for (const key of keys) {
      group.keys.add(key);
      groupByIdentity.set(key, group);
    }
  }
  return groups
    .filter((group) => group.records.length > 0)
    .map((group) => ({
      ...group,
      records: [...group.records].sort((left, right) => left.index - right.index),
    }));
}

function isGroup(value: PRObservationGroup | undefined): value is PRObservationGroup {
  return value !== undefined;
}

function prIdentityKeys(pr: RootPullRequest): string[] {
  const link = canonicalPRIdentity(pr.pr_url);
  return link ? [`url:${link}`] : [];
}

function canonicalPRIdentity(value: string): string | undefined {
  if (!/^https?:\/\//i.test(value)) return undefined;
  try {
    const url = new URL(value);
    if (url.protocol !== "http:" && url.protocol !== "https:") return undefined;
    const recognized = recognizedPRRoute(url)?.identity;
    if (recognized) return recognized;
    const pathname = url.pathname.replace(/\/+$/, "") || "/";
    return `${url.protocol}//${url.host.toLowerCase()}${pathname}${url.search}${url.hash}`;
  } catch {
    return undefined;
  }
}

type RecognizedPRRoute = { identity: string; number: number };

function recognizedPRRoute(url: URL): RecognizedPRRoute | undefined {
  const segments = url.pathname.split("/").filter(Boolean);
  const lowerSegments = segments.map((segment) => segment.toLowerCase());
  const host = url.host.toLowerCase();
  for (let index = lowerSegments.length - 3; index >= 2; index -= 1) {
    if (
      lowerSegments[index] === "-" &&
      lowerSegments[index + 1] === "merge_requests" &&
      /^\d+$/.test(segments[index + 2] ?? "")
    ) {
      const repositoryPath = lowerSegments.slice(0, index).join("/");
      const number = Number(segments[index + 2]);
      return {
        identity: `provider-pr:${host}:${repositoryPath}:merge_requests:${segments[index + 2]}`,
        number,
      };
    }
  }

  const azureGitIndex = lowerSegments.findIndex(
    (segment, index) =>
      segment === "_git" &&
      lowerSegments[index + 2] === "pullrequest" &&
      /^\d+$/.test(segments[index + 3] ?? ""),
  );
  if (azureGitIndex >= 1) {
    const repositoryPath = lowerSegments.slice(0, azureGitIndex + 2).join("/");
    const number = Number(segments[azureGitIndex + 3]);
    return {
      identity: `provider-pr:${host}:${repositoryPath}:${segments[azureGitIndex + 3]}`,
      number,
    };
  }

  if (
    lowerSegments.length >= 4 &&
    (lowerSegments[2] === "pull" || lowerSegments[2] === "pullrequest") &&
    /^\d+$/.test(segments[3] ?? "")
  ) {
    const repositoryPath = lowerSegments.slice(0, 2).join("/");
    const number = Number(segments[3]);
    return {
      identity: `provider-pr:${host}:${repositoryPath}:${segments[3]}`,
      number,
    };
  }

  return undefined;
}

function preferredPresentationPR(records: RootPullRequest[]): RootPullRequest {
  const statusRecords = records.filter(hasPresentationStatus);
  const freshness = statusRecords.some((pr) => lastSyncedTimestamp(pr) !== undefined)
    ? lastSyncedTimestamp
    : persistedUpdateTimestamp;
  return statusRecords.reduce((preferred, candidate) => {
    const preferredTimestamp = freshness(preferred);
    const candidateTimestamp = freshness(candidate);
    return candidateTimestamp !== undefined &&
      (preferredTimestamp === undefined || candidateTimestamp > preferredTimestamp)
      ? candidate
      : preferred;
  }, statusRecords[0] ?? records[0]!);
}

function hasPresentationStatus(pr: RootPullRequest): boolean {
  return pr.state !== undefined || pr.is_draft != null || pr.mergeable_state !== undefined;
}

function lastSyncedTimestamp(pr: RootPullRequest): number | undefined {
  return parsedTimestamp(pr.last_synced_at);
}

function persistedUpdateTimestamp(pr: RootPullRequest): number | undefined {
  return parsedTimestamp(pr.updated_at);
}

function parsedTimestamp(value: string | null | undefined): number | undefined {
  if (!value) return undefined;
  const timestamp = Date.parse(value);
  return Number.isFinite(timestamp) ? timestamp : undefined;
}

export function unassignedRootPullRequestLabel(
  pr: Pick<RootPullRequest, "owner" | "repo" | "pr_url">,
): string {
  const owner = pr.owner?.trim();
  const repository = pr.repo?.trim();
  return owner && repository ? `${owner}/${repository}` : pr.pr_url;
}

function groupedRootKey(
  prs: RootPullRequest[],
  roots: PullRequestRoot[],
  multi: boolean,
): string | null {
  const matches = roots.filter((root) =>
    prs.some(
      (pr) =>
        pr.repository_id &&
        (root.repositoryId === pr.repository_id || root.taskRepositoryId === pr.repository_id),
    ),
  );
  const branches = new Set(prs.map((pr) => pr.head_branch).filter(Boolean));
  const candidates =
    matches.length > 1
      ? matches.filter((root) => root.branch && branches.has(root.branch))
      : matches;
  if (candidates.length === 1) return multi ? candidates[0]!.trackerName : "";
  if (!multi && prs.every((pr) => !pr.repository_id)) return "";
  return null;
}

function rootKeyForPR(
  pr: RootPullRequest,
  roots: PullRequestRoot[],
  multi: boolean,
): string | null {
  const matches = roots.filter(
    (root) =>
      pr.repository_id &&
      (root.repositoryId === pr.repository_id || root.taskRepositoryId === pr.repository_id),
  );
  const candidates =
    matches.length > 1 ? matches.filter((root) => root.branch === pr.head_branch) : matches;
  if (candidates.length === 1) return multi ? candidates[0]!.trackerName : "";
  if (!multi && !pr.repository_id) return "";
  return null;
}

export function branchPullRequestUrls(
  links: ReadonlyMap<string | null, RootPullRequest[]>,
  branchPRs: RootPullRequest[],
  pending?: Record<string, string | undefined>,
) {
  const urls = { ...pending };
  const current = new Set(branchPRs.map((pr) => pr.pr_url));
  for (const [name, prs] of links) {
    if (name === null) continue;
    const match = prs.find((pr) => current.has(pr.pr_url));
    if (match) urls[name] = match.pr_url;
  }
  return urls;
}

function addPendingLinks(
  links: Map<string | null, RootPullRequest[]>,
  pending: Record<string, string | undefined>,
  names: string[],
  confirmedLinks: ReadonlySet<string>,
) {
  const groups = new Map<string, { url: string; number: number; names: Set<string> }>();
  for (const name of names) {
    const url = pending[name];
    const route = url ? recognizedPRRouteFromString(url) : undefined;
    if (!url || !route || confirmedLinks.has(route.identity)) continue;
    const group = groups.get(route.identity) ?? {
      url,
      number: route.number,
      names: new Set<string>(),
    };
    group.names.add(name);
    groups.set(route.identity, group);
  }
  for (const [link, group] of groups) {
    const key = group.names.size === 1 ? group.names.values().next().value! : null;
    const existing = links.get(key) ?? [];
    if (existing.some((pr) => canonicalPRIdentity(pr.pr_url) === link)) continue;
    if (key !== null && existing.length) continue;
    links.set(key, [...existing, { pr_url: group.url, pr_number: group.number }]);
  }
}

function recognizedPRRouteFromString(value: string): RecognizedPRRoute | undefined {
  if (!/^https?:\/\//i.test(value)) return undefined;
  try {
    const url = new URL(value);
    if (url.protocol !== "http:" && url.protocol !== "https:") return undefined;
    return recognizedPRRoute(url);
  } catch {
    return undefined;
  }
}

// A reloaded session may expose only the task workspace until worktrees arrive.
export function resolveChangesRoots(
  repositories: { id: string; repository_id: string }[],
  checkouts: PullRequestRoot[],
  names: Record<string, string>,
  gitNames: string[],
  statuses: { repository_name: string; branch: string | null }[] = [],
): PullRequestRoot[] {
  const roots = repositories.flatMap(({ id, repository_id: repositoryId }) => {
    const checkout = checkouts.find((root) => root.taskRepositoryId === id);
    if (checkout && gitNames.includes(checkout.trackerName)) return [checkout];
    const canonical = sanitizeReviewRepositoryName(names[repositoryId] ?? "");
    const unique =
      repositories.filter(
        (repo) => sanitizeReviewRepositoryName(names[repo.repository_id] ?? "") === canonical,
      ).length === 1;
    if (canonical && unique && gitNames.includes(canonical))
      return [{ ...checkout, taskRepositoryId: id, repositoryId, trackerName: canonical }];
    if (checkout?.isPrimary && gitNames.includes("")) return [{ ...checkout, trackerName: "" }];
    return checkout ? [checkout] : [];
  });
  return roots.map((root) => {
    const branch = statuses.find((entry) => entry.repository_name === root.trackerName)?.branch;
    return branch ? { ...root, branch } : root;
  });
}
