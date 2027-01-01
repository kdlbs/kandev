import { execSync } from "node:child_process";
import fs from "node:fs";
import path from "node:path";
import type { SeedData } from "../../fixtures/test-base";
import type { ApiClient } from "../../helpers/api-client";
import { makeGitEnv } from "../../helpers/git-helper";

export const REPOSITORY_NAMES = ["cloud-app", "cloud-api", "cloud-web"];
export const LONG_REPOSITORY_NAME = "infrastructure-modules-for-every-region-and-environment";

/** Seeds local repositories and flat-list tasks with one, three and long-named ones. */
export async function seedRepositoryCountTasks(
  apiClient: ApiClient,
  seedData: SeedData,
  tmpDir: string,
) {
  const env = makeGitEnv(tmpDir);
  const ids: Record<string, string> = {};
  for (const name of [...REPOSITORY_NAMES, LONG_REPOSITORY_NAME]) {
    const cwd = path.join(tmpDir, "repos", name);
    fs.mkdirSync(cwd, { recursive: true });
    execSync("git init -b main", { cwd, env });
    execSync('git commit --allow-empty -m "init"', { cwd, env });
    const repository = await apiClient.createRepository(seedData.workspaceId, cwd, "main", {
      name,
    });
    ids[name] = repository.id;
  }
  const createTask = (title: string, names: string[]) =>
    apiClient.createTask(seedData.workspaceId, title, {
      workflow_id: seedData.workflowId,
      workflow_step_id: seedData.startStepId,
      repositories: names.map((name) => ({ repository_id: ids[name] })),
    });
  return {
    one: await createTask("Fix the login page", ["cloud-app"]),
    three: await createTask("Add the export button", REPOSITORY_NAMES),
    long: await createTask("Move the network rules", [LONG_REPOSITORY_NAME, "cloud-api"]),
  };
}

export async function showSidebarView(
  apiClient: ApiClient,
  workspaceId: string,
  group: "none" | "repository",
) {
  const view = {
    id: `repository-count-${group}`,
    name: "Repository count",
    filters: [],
    sort: { key: "createdAt", direction: "asc" },
    group,
    group_indent: true,
    collapsed_groups: [],
  };
  await apiClient.saveUserSettings({
    sidebar_view_state: {
      workspace_id: workspaceId,
      views: [view],
      active_view_id: view.id,
      draft: null,
    },
  });
}
