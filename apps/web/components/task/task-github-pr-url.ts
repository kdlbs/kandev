import type { Repository } from "@/lib/types/http";

export type TaskPullRequestLinkTarget = {
  id: string;
  title: string;
  repositoryId?: string;
  repositories?: Array<{ repository_id: string }>;
};

export type GitHubPRRepoRef = {
  owner: string;
  repo: string;
  repositoryId: string;
};

export type ParsedPullRequestURL = {
  owner: string;
  repo: string;
  number: number;
  url: string;
};

export function githubReposForTask(
  task: TaskPullRequestLinkTarget,
  repositories: Repository[],
): GitHubPRRepoRef[] {
  const repoIds = new Set((task.repositories ?? []).map((repo) => repo.repository_id));
  if (task.repositoryId) repoIds.add(task.repositoryId);

  return repositories
    .filter((repo) => repoIds.has(repo.id) && repo.provider === "github")
    .map((repo) => ({
      owner: repo.provider_owner,
      repo: repo.provider_name,
      repositoryId: repo.id,
    }))
    .filter((repo) => repo.owner && repo.repo);
}

function buildParsedPullRequestURL(
  owner: string,
  repo: string,
  numberInput: string,
): ParsedPullRequestURL | null {
  const parsedNumber = Number(numberInput);
  if (!Number.isSafeInteger(parsedNumber) || parsedNumber <= 0) return null;
  return {
    owner,
    repo,
    number: parsedNumber,
    url: `https://github.com/${owner}/${repo}/pull/${parsedNumber}`,
  };
}

export function parseGitHubPullRequestURL(input: string): ParsedPullRequestURL | null {
  const match = input
    .trim()
    .match(/^(?:https?:\/\/)?github\.com\/([^/\s]+)\/([^/\s]+)\/pull\/(\d+)(?:[/?#].*)?$/i);
  if (!match) return null;
  return buildParsedPullRequestURL(match[1], match[2], match[3]);
}

const CHAT_PATH_PART_RE = /^[A-Za-z0-9_.-]+$/;

function isChatPullRequestPath(pathname: string): boolean {
  if (pathname.includes("%") || pathname.includes("\\")) return false;
  const trimmed = pathname.replace(/^\/+|\/+$/g, "");
  const parts = trimmed.split("/");
  if (parts.length < 4 || parts[2] !== "pull") return false;
  if (!parts.slice(0, 2).every((part) => CHAT_PATH_PART_RE.test(part) && !part.includes(".."))) {
    return false;
  }
  if (!/^\d+$/.test(parts[3])) return false;
  return parts.slice(4).every((part) => part.length > 0);
}

/**
 * Strict GitHub PR URL parser for chat links. Chat validation requires HTTPS,
 * public github.com without credentials or a custom port, and a canonical
 * owner/repo/pull/number path with an optional suffix, query, or fragment.
 * Manual linking keeps the looser parseGitHubPullRequestURL contract.
 */
export function parseChatGitHubPullRequestURL(input: string): ParsedPullRequestURL | null {
  const raw = input.trim();
  if (!raw) return null;
  let url: URL;
  try {
    url = new URL(raw);
  } catch {
    return null;
  }
  if (
    url.protocol !== "https:" ||
    url.hostname !== "github.com" ||
    url.username ||
    url.password ||
    url.port ||
    !isChatPullRequestPath(url.pathname)
  ) {
    return null;
  }
  return parseGitHubPullRequestURL(`https://github.com${url.pathname}${url.search}${url.hash}`);
}

function positivePullRequestNumber(input: string): string | null {
  const number = input.replace(/^#/, "");
  if (!/^\d+$/.test(number)) return null;
  const parsedNumber = Number(number);
  if (!Number.isSafeInteger(parsedNumber) || parsedNumber <= 0) return null;
  return String(parsedNumber);
}

export function pullRequestPayload(input: string, githubRepos: GitHubPRRepoRef[]) {
  const trimmed = input.trim();
  const inferredNumber = positivePullRequestNumber(trimmed);
  const inferredRepo = inferredNumber && githubRepos.length === 1 ? githubRepos[0] : null;
  if (inferredRepo && inferredNumber) {
    return {
      pr_url: `https://github.com/${inferredRepo.owner}/${inferredRepo.repo}/pull/${inferredNumber}`,
      repository_id: inferredRepo.repositoryId,
    };
  }

  const parsed = parseGitHubPullRequestURL(trimmed);
  const matchingRepo = parsed
    ? githubRepos.find(
        (repo) =>
          repo.owner.toLowerCase() === parsed.owner.toLowerCase() &&
          repo.repo.toLowerCase() === parsed.repo.toLowerCase(),
      )
    : null;

  return {
    pr_url: parsed?.url ?? trimmed,
    repository_id: matchingRepo?.repositoryId,
  };
}
