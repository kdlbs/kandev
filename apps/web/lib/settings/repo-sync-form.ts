import type { WorkflowSyncProvider } from "@/lib/types/workflow-sync";
import { PUBLIC_GITHUB_HOST } from "@/lib/github/host";
import { buildGitHubRepoUrl, parseGitHubRepoUrl } from "@/lib/utils/github-repo-url";
import { parseGitLabProjectUrl } from "@/lib/utils/gitlab-repo-url";
import { isValidGitCloneUrl } from "@/lib/utils/git-clone-url";

// The default Prompt Sync and Workflow Sync directories.
export const DEFAULT_PROMPTS_PATH = ".kandev/prompts"; // i18n-exempt: repository path
export const DEFAULT_WORKFLOWS_PATH = ".kandev/workflows"; // i18n-exempt: repository path

/** Editable repository source shared by Workflow Sync and Prompt Sync. */
export type RepoSyncFormState = {
  github_host: string;
  provider: WorkflowSyncProvider;
  repo_owner: string;
  repo_name: string;
  project_path: string;
  /** Clone URL of the git source; the git provider's only repository field. */
  repo_url: string;
  /** Draft-only HTTPS credential of the git source; never loaded from config. */
  git_username: string;
  git_token: string;
  branch: string;
  path: string;
  interval_seconds: number;
  poll_enabled: boolean;
};

/** The repository coordinates a saved sync configuration carries. */
export type RepoSyncTarget = Pick<
  RepoSyncFormState,
  "provider" | "repo_owner" | "repo_name" | "project_path" | "repo_url" | "branch" | "path"
> & { github_host?: string };

/** The editable repository source of a saved sync configuration. */
export function repoFormFromConfig(
  cfg: RepoSyncTarget & Pick<RepoSyncFormState, "interval_seconds" | "poll_enabled">,
): RepoSyncFormState {
  return {
    provider: cfg.provider,
    github_host: cfg.provider === "github" ? (cfg.github_host ?? PUBLIC_GITHUB_HOST) : "",
    repo_owner: cfg.repo_owner,
    repo_name: cfg.repo_name,
    project_path: cfg.project_path,
    repo_url: cfg.repo_url ?? "",
    // The credential is write-only: a saved config never round-trips it.
    git_username: "",
    git_token: "",
    branch: cfg.branch,
    path: cfg.path,
    interval_seconds: cfg.interval_seconds,
    poll_enabled: cfg.poll_enabled,
  };
}

/** Request payload for the repository part of a sync configuration. */
type RepoSyncPayload = {
  provider: WorkflowSyncProvider;
  github_host?: string;
  repo_owner?: string;
  repo_name?: string;
  project_path?: string;
  repo_url?: string;
  git_username?: string;
  git_token?: string;
  branch: string;
  path: string;
  interval_seconds: number;
  poll_enabled: boolean;
};

// displayUrl redisplays only the repo identity (owner/repo, GitLab
// project_path, or the git clone URL), never branch or directory: those are
// their own editable fields because a branch name can contain slashes, which
// makes splitting a combined string ambiguous.
export function displayUrl(
  form: Pick<
    RepoSyncFormState,
    "provider" | "repo_owner" | "repo_name" | "project_path" | "repo_url" | "github_host"
  >,
): string {
  if (form.provider === "gitlab") {
    return form.project_path;
  }
  if (form.provider === "git") {
    return form.repo_url;
  }
  return form.repo_owner
    ? buildGitHubRepoUrl({ owner: form.repo_owner, repo: form.repo_name, host: form.github_host })
    : "";
}

function parseRepoUrl(provider: WorkflowSyncProvider, value: string, host?: string) {
  return provider === "gitlab" ? parseGitLabProjectUrl(value) : parseGitHubRepoUrl(value, host);
}

/** Reports whether a non-empty link is not recognized for the provider. */
export function repoUrlInvalid(
  form: Pick<RepoSyncFormState, "provider" | "github_host">,
  url: string,
  configuredHost?: string,
): boolean {
  if (form.provider === "git") {
    // An empty link is "missing target", not "invalid link".
    return !!url.trim() && !isValidGitCloneUrl(url);
  }
  return (
    !!url.trim() &&
    !parseRepoUrl(form.provider, url, configuredHost) &&
    !parseRepoUrl(form.provider, url, form.github_host)
  );
}

// formFromUrl applies a pasted link to the form. Branch and directory change
// only when the link carried them, so a bare repository keeps their values.
export function formFromUrl<T extends RepoSyncFormState>(
  form: T,
  url: string,
  configuredHost?: string,
): T {
  if (form.provider === "git") {
    // A clone URL is the git source's only coordinate: it is stored as typed,
    // trimmed, and never parsed into owner/repo parts.
    return { ...form, repo_url: url.trim() };
  }
  const parsed =
    parseRepoUrl(form.provider, url, configuredHost) ??
    parseRepoUrl(form.provider, url, form.github_host);
  if (!parsed) return form;
  if (form.provider === "gitlab" && "projectPath" in parsed) {
    return {
      ...form,
      project_path: parsed.projectPath,
      branch: parsed.branch ?? form.branch,
      path: parsed.path ?? form.path,
    };
  }
  if (form.provider === "github" && "owner" in parsed) {
    return {
      ...form,
      github_host: parsed.host ?? PUBLIC_GITHUB_HOST,
      repo_owner: parsed.owner,
      repo_name: parsed.repo,
      branch: parsed.branch ?? form.branch,
      path: parsed.path ?? form.path,
    };
  }
  return form;
}

/** Clears the other provider's coordinates when the provider changes. */
export function formForProvider<T extends RepoSyncFormState>(
  form: T,
  provider: WorkflowSyncProvider,
  configuredHost?: string,
): T {
  return {
    ...form,
    provider,
    // GitHub keeps the configured host; GitLab and git carry none.
    github_host: provider === "github" ? (configuredHost ?? PUBLIC_GITHUB_HOST) : "",
    // Switching providers drops every provider's coordinates, including the
    // git clone URL and any draft credential.
    repo_owner: "",
    repo_name: "",
    project_path: "",
    repo_url: "",
    git_username: "",
    git_token: "",
  };
}

/** Builds the provider-specific repository payload from a form. */
export function repoSyncPayload(form: RepoSyncFormState): RepoSyncPayload {
  const common = {
    branch: form.branch.trim(),
    path: form.path.trim(),
    interval_seconds: form.interval_seconds,
    poll_enabled: form.poll_enabled,
  };
  if (form.provider === "git") {
    const payload: RepoSyncPayload = {
      provider: "git",
      repo_url: form.repo_url.trim(),
      ...common,
    };
    // The credential is optional and write-only: send it only when typed, so
    // an untouched form never clears an existing stored credential by accident.
    const username = form.git_username.trim();
    const token = form.git_token.trim();
    if (username || token) {
      payload.git_username = username;
      payload.git_token = token;
    }
    return payload;
  }
  return form.provider === "gitlab"
    ? { provider: "gitlab", project_path: form.project_path.trim(), ...common }
    : {
        provider: "github",
        github_host: form.github_host,
        repo_owner: form.repo_owner.trim(),
        repo_name: form.repo_name.trim(),
        ...common,
      };
}

/** Reports whether the form lacks the provider's required repository. */
export function repoTargetMissing(form: RepoSyncFormState): boolean {
  if (form.provider === "gitlab") return !form.project_path.trim();
  if (form.provider === "git") return !form.repo_url.trim();
  return !form.repo_owner.trim() || !form.repo_name.trim();
}

/**
 * Reports whether the git credential is half-typed. The backend stores a
 * credential only when both fields are non-empty, and treats empty fields as
 * "remove the stored credential", so a partial pair would silently overwrite
 * it; the form blocks saving until both fields are filled or both are empty.
 */
export function gitCredentialIncomplete(form: RepoSyncFormState): boolean {
  if (form.provider !== "git") return false;
  return !!form.git_username.trim() !== !!form.git_token.trim();
}

/** Reports whether polling is on with an interval below the 60s minimum. */
export function intervalInvalid(form: RepoSyncFormState): boolean {
  return (
    form.poll_enabled && (!Number.isInteger(form.interval_seconds) || form.interval_seconds < 60)
  );
}
