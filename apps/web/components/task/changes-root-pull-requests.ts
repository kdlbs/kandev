import { sanitizeReviewRepositoryName } from "@/components/review/types";
import type { TaskPR } from "@/lib/types/github";
export type RootPullRequest = { prKey?: string } & Pick<
  TaskPR,
  "pr_url" | "pr_number" | "repository_id"
> &
  Partial<
    Pick<TaskPR, "state" | "is_draft" | "mergeable_state" | "head_branch" | "repo" | "owner">
  >;

type PullRequestRoot = {
  repositoryId: string;
  trackerName: string;
  branch?: string;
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
  for (const pr of prs) {
    if (!/^https?:\/\//i.test(pr.pr_url)) continue;
    const matches = roots.filter(
      (root) =>
        pr.repository_id &&
        (root.repositoryId === pr.repository_id || root.taskRepositoryId === pr.repository_id),
    );
    const candidates =
      matches.length > 1 ? matches.filter((root) => root.branch === pr.head_branch) : matches;
    let key: string | null = null;
    if (candidates.length === 1) key = multi ? candidates[0].trackerName : "";
    else if (!multi && !pr.repository_id) key = "";
    const list = links.get(key) ?? [];
    if (!list.some((item) => item.pr_url === pr.pr_url)) list.push(pr);
    links.set(key, list);
  }
  if (pending)
    addPendingLinks(links, pending, multi ? roots.map((root) => root.trackerName) : [""]);
  return links;
}

function addPendingLinks(
  links: Map<string | null, RootPullRequest[]>,
  pending: Record<string, string | undefined>,
  names: string[],
) {
  for (const name of names) {
    const url = pending[name];
    if (!url || links.has(name) || !/^https?:\/\//i.test(url)) continue;
    const match = url.match(/\/(?:pull|pullrequest|merge_requests)\/(\d+)(?:[/?#]|$)/i);
    if (match) links.set(name, [{ pr_url: url, pr_number: Number(match[1]) }]);
  }
}

// A reloaded session may expose only the task workspace until worktrees arrive.
export function resolveChangesRoots(
  repositories: { id: string; repository_id: string }[],
  checkouts: PullRequestRoot[],
  names: Record<string, string>,
  gitNames: string[],
): PullRequestRoot[] {
  return repositories.flatMap(({ id, repository_id: repositoryId }) => {
    const checkout = checkouts.find((root) => root.taskRepositoryId === id);
    if (checkout && gitNames.includes(checkout.trackerName)) return [checkout];
    const canonical = sanitizeReviewRepositoryName(names[repositoryId] ?? "");
    const unique =
      repositories.filter(
        (repo) => sanitizeReviewRepositoryName(names[repo.repository_id] ?? "") === canonical,
      ).length === 1;
    if (canonical && unique && gitNames.includes(canonical))
      return [{ ...checkout, taskRepositoryId: id, repositoryId, trackerName: canonical }];
    return checkout ? [checkout] : [];
  });
}
