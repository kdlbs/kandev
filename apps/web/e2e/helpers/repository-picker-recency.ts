import { execFileSync } from "node:child_process";
import fs from "node:fs";
import path from "node:path";
import type { ApiClient } from "./api-client";
import { makeGitEnv } from "./git-helper";

export type RepositoryRecentUseRecord = {
  workspace_id: string;
  repository_ids: string[];
  revision: number;
  updated_at: string;
};

export type RepositoryFixture = { id: string; localPath: string };

type ManagedRepositoryIdentity = {
  workspaceId: string;
  provider: string;
  providerHost: string;
  owner: string;
  name: string;
};

function initializeFixtureRepository(
  localPath: string,
  backendTmpDir: string,
  remoteUrl?: string,
): void {
  fs.mkdirSync(localPath, { recursive: true });
  const env = makeGitEnv(backendTmpDir);
  execFileSync("git", ["init", "-b", "main"], { cwd: localPath, env });
  execFileSync("git", ["commit", "--allow-empty", "-m", "init"], {
    cwd: localPath,
    env,
  });
  if (remoteUrl) {
    execFileSync("git", ["remote", "add", "origin", remoteUrl], { cwd: localPath, env });
  }
}

export async function registerManagedProviderRepository(
  apiClient: ApiClient,
  backendTmpDir: string,
  identity: ManagedRepositoryIdentity,
): Promise<RepositoryFixture> {
  const { workspaceId, provider, providerHost, owner, name } = identity;
  const localPath = path.join(
    backendTmpDir,
    "managed-repos",
    "workspaces",
    workspaceId,
    provider,
    owner,
    name,
  );
  const remoteUrl = `https://${providerHost}/${owner}/${name}.git`;
  initializeFixtureRepository(localPath, backendTmpDir, remoteUrl);

  const response = await apiClient.rawRequest(
    "POST",
    `/api/v1/workspaces/${workspaceId}/repositories`,
    {
      name: `${owner}/${name}`,
      source_type: "provider",
      local_path: localPath,
      provider,
      provider_host: `https://${providerHost}`,
      provider_owner: owner,
      provider_name: name,
      remote_url: remoteUrl,
      default_branch: "main",
      pull_before_worktree: false,
    },
  );
  if (!response.ok) {
    throw new Error(`managed provider repository creation failed: ${response.status}`);
  }
  const repository = (await response.json()) as { id: string };
  return { id: repository.id, localPath };
}

export async function registerTaskWorktreeRepository(
  apiClient: ApiClient,
  backendTmpDir: string,
  workspaceId: string,
): Promise<RepositoryFixture> {
  const localPath = path.join(backendTmpDir, ".kandev", "tasks", "picker-task-worktree");
  initializeFixtureRepository(localPath, backendTmpDir);
  const repository = await apiClient.createRepository(workspaceId, localPath, "main", {
    name: "Kandev Task Worktree",
  });
  return { id: repository.id, localPath };
}

export async function getWorkspaceRepositoryRecentUse(
  apiClient: ApiClient,
  workspaceId: string,
): Promise<RepositoryRecentUseRecord | undefined> {
  const response = await apiClient.rawRequest("GET", "/api/v1/user/repository-recent-use");
  if (!response.ok) {
    throw new Error(`repository recent-use fetch failed: ${response.status}`);
  }
  const records = (await response.json()) as RepositoryRecentUseRecord[];
  return records.find((record) => record.workspace_id === workspaceId);
}
