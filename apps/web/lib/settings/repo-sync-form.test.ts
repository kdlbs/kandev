import { describe, expect, it } from "vitest";
import {
  displayUrl,
  formForProvider,
  formFromUrl,
  gitCredentialIncomplete,
  intervalInvalid,
  repoFormFromConfig,
  repoSyncPayload,
  repoTargetMissing,
  repoUrlInvalid,
  type RepoSyncFormState,
} from "./repo-sync-form";

const GIT_URL = "https://git.example.com/team/repo.git";
const PROMPTS_DIR = ".kandev/prompts";

const base: RepoSyncFormState = {
  github_host: "github.com",
  provider: "github",
  repo_owner: "",
  repo_name: "",
  project_path: "",
  repo_url: "",
  git_username: "",
  git_token: "",
  branch: "main",
  path: PROMPTS_DIR,
  interval_seconds: 300,
  poll_enabled: true,
};

const gitBase: RepoSyncFormState = { ...base, provider: "git", repo_url: GIT_URL };

describe("repo-sync-form", () => {
  it("fills owner and repo from a GitHub link and keeps extra fields", () => {
    const form = formFromUrl({ ...base, workspace_id: "ws-1" }, "https://github.com/acme/eng");
    expect(form.repo_owner).toBe("acme");
    expect(form.repo_name).toBe("eng");
    expect(form.workspace_id).toBe("ws-1");
    expect(repoTargetMissing(form)).toBe(false);
  });

  it("builds provider-specific payloads", () => {
    const gitlab = { ...formForProvider(base, "gitlab"), project_path: " acme/eng " };
    expect(repoSyncPayload(gitlab)).toEqual({
      provider: "gitlab",
      project_path: "acme/eng",
      branch: "main",
      path: PROMPTS_DIR,
      interval_seconds: 300,
      poll_enabled: true,
    });
    expect(gitlab.github_host).toBe("");
  });

  it("validates the polling interval only while polling", () => {
    expect(intervalInvalid({ ...base, interval_seconds: 30 })).toBe(true);
    expect(intervalInvalid({ ...base, interval_seconds: 30, poll_enabled: false })).toBe(false);
  });
});

describe("repo-sync-form git source", () => {
  it("builds a git payload with the clone URL and no credential fields when empty", () => {
    expect(repoSyncPayload(gitBase)).toEqual({
      provider: "git",
      repo_url: GIT_URL,
      branch: "main",
      path: PROMPTS_DIR,
      interval_seconds: 300,
      poll_enabled: true,
    });
  });

  it("includes trimmed git credentials when typed", () => {
    const payload = repoSyncPayload({ ...gitBase, git_username: " tester ", git_token: " tok " });
    expect(payload.git_username).toBe("tester");
    expect(payload.git_token).toBe("tok");
  });

  it("requires a clone URL for the git provider", () => {
    expect(repoTargetMissing(gitBase)).toBe(false);
    expect(repoTargetMissing({ ...gitBase, repo_url: "  " })).toBe(true);
  });

  it("validates git clone URLs inline and ignores the GitHub host", () => {
    expect(repoUrlInvalid(gitBase, GIT_URL)).toBe(false);
    expect(repoUrlInvalid(gitBase, "ssh://git@github.com/a/b.git")).toBe(false);
    expect(repoUrlInvalid(gitBase, "git@github.com:a/b.git")).toBe(false);
    expect(repoUrlInvalid(gitBase, "http://github.com/a/b")).toBe(true);
    expect(repoUrlInvalid(gitBase, "git://github.com/a/b")).toBe(true);
    expect(repoUrlInvalid(gitBase, "https://user:token@github.com/a/b")).toBe(true);
    // An empty link is "missing target", not "invalid link".
    expect(repoUrlInvalid(gitBase, "")).toBe(false);
  });

  it("keeps the pasted clone URL as the git form's repo_url", () => {
    const form = formFromUrl({ ...gitBase, repo_url: "" }, GIT_URL);
    expect(form.repo_url).toBe(GIT_URL);
    expect(form.branch).toBe("main");
    expect(form.path).toBe(PROMPTS_DIR);
  });

  it("redisplays a saved git config's clone URL, never its credential", () => {
    expect(displayUrl(gitBase)).toBe(GIT_URL);
    const form = repoFormFromConfig({
      provider: "git",
      github_host: "",
      repo_owner: "",
      repo_name: "",
      project_path: "",
      repo_url: GIT_URL,
      branch: "main",
      path: PROMPTS_DIR,
      interval_seconds: 300,
      poll_enabled: true,
    });
    expect(form.repo_url).toBe(GIT_URL);
    expect(form.git_username).toBe("");
    expect(form.git_token).toBe("");
  });

  it("clears git coordinates and credentials when the provider changes", () => {
    const git = { ...gitBase, git_username: "tester", git_token: "tok" };
    const github = formForProvider(git, "github");
    expect(github.repo_url).toBe("");
    expect(github.git_username).toBe("");
    expect(github.git_token).toBe("");
    expect(github.github_host).toBe("github.com");
    const back = formForProvider(github, "git");
    expect(back.provider).toBe("git");
    expect(back.repo_url).toBe("");
  });

  it("flags an incomplete git credential pair only for git", () => {
    expect(gitCredentialIncomplete(gitBase)).toBe(false);
    expect(gitCredentialIncomplete({ ...gitBase, git_username: "tester" })).toBe(true);
    expect(gitCredentialIncomplete({ ...gitBase, git_token: "tok" })).toBe(true);
    expect(gitCredentialIncomplete({ ...gitBase, git_username: "tester", git_token: "tok" })).toBe(
      false,
    );
    expect(gitCredentialIncomplete(base)).toBe(false);
  });
});
