import { execSync } from "node:child_process";
import fs from "node:fs";
import path from "node:path";
import { expect, type Page } from "@playwright/test";
import type { ApiClient } from "../../helpers/api-client";
import { makeGitEnv } from "../../helpers/git-helper";

export type RecoveryEstimateProfiles = {
  sprites: { id: string; name: string };
  spritesSecond: { id: string; name: string };
  limited: { id: string; name: string };
  local: { id: string; name: string };
  worktree: { id: string; name: string };
  cleanup: () => Promise<void>;
};

export async function createRecoveryEstimateProfiles(
  apiClient: ApiClient,
  suffix: string,
): Promise<RecoveryEstimateProfiles> {
  const createdExecutorIds: string[] = [];
  try {
    const spriteExecutor = await apiClient.createExecutor(`Estimates Sprite ${suffix}`, "sprites");
    createdExecutorIds.push(spriteExecutor.id);
    const sprites = await apiClient.createExecutorProfile(spriteExecutor.id, {
      name: `Northstar Sprite Profile ${suffix}`,
      // Profile creation requires a Sprites token source. This fixture value
      // is never used to launch a session or contact the provider.
      env_vars: [{ key: "SPRITES_API_TOKEN", value: "e2e-placeholder-not-used" }],
    });
    const spritesSecond = await apiClient.createExecutorProfile(spriteExecutor.id, {
      name: `Southstar Sprite Profile ${suffix}`,
      env_vars: [{ key: "SPRITES_API_TOKEN", value: "e2e-placeholder-not-used" }],
    });

    const limitedExecutor = await apiClient.createExecutor(
      `Estimates Kubernetes ${suffix}`,
      "k8s",
      {
        auth_mode: "kubeconfig",
        kubeconfig_path: "/tmp/e2e-estimates.kubeconfig",
        namespace: "default",
      },
    );
    createdExecutorIds.push(limitedExecutor.id);
    const limited = await apiClient.createExecutorProfile(limitedExecutor.id, {
      name: `Limited Kubernetes ${suffix}`,
      config: {
        platform: "linux/amd64",
        main_container: "kandev-agent",
        pod_template_yaml:
          "apiVersion: v1\nkind: PodTemplate\ntemplate:\n  spec:\n    containers:\n      - name: kandev-agent\n        image: ghcr.io/kdlbs/kandev:latest\n",
        "workspace.mode": "empty_dir",
      },
    });

    const { executors } = await apiClient.listExecutors();
    const local = executors
      .filter((executor) => ["local", "local_pc"].includes(executor.type))
      .flatMap((executor) => executor.profiles ?? [])[0];
    if (!local) throw new Error("The E2E fixture requires a local executor profile");
    const worktree = executors
      .filter((executor) => executor.type === "worktree")
      .flatMap((executor) => executor.profiles ?? [])[0];
    if (!worktree) throw new Error("The E2E fixture requires a worktree executor profile");

    return {
      sprites,
      spritesSecond,
      limited,
      local,
      worktree,
      cleanup: async () => {
        for (const executorId of createdExecutorIds.reverse()) {
          await apiClient.deleteExecutor(executorId);
        }
      },
    };
  } catch (error) {
    for (const executorId of createdExecutorIds.reverse()) {
      await apiClient.deleteExecutor(executorId);
    }
    throw error;
  }
}

export async function createRecoveryEstimateRepository(
  apiClient: ApiClient,
  backend: { tmpDir: string },
  workspaceId: string,
  suffix: string,
): Promise<{ id: string; name: string }> {
  const name = `Recovery Estimates ${suffix}`;
  const localPath = path.join(backend.tmpDir, `recovery-estimates-${suffix}`);
  fs.mkdirSync(localPath, { recursive: true });
  const gitEnv = makeGitEnv(backend.tmpDir);
  execSync("git init -b main", { cwd: localPath, env: gitEnv, stdio: "ignore" });
  execSync('git commit --allow-empty -m "init"', {
    cwd: localPath,
    env: gitEnv,
    stdio: "ignore",
  });
  return apiClient.createRepository(workspaceId, localPath, "main", { name });
}

export async function addLocalRepositoryToDialog(page: Page, name: string): Promise<void> {
  await page.getByTestId("add-repository").click();
  const repository = page.getByTestId("task-repository-local-option").filter({ hasText: name });
  await expect(repository).toBeVisible({ timeout: 15_000 });
  await repository.click();
}

export async function selectExecutorProfile(page: Page, profileName: string): Promise<void> {
  const selector = page.getByTestId("executor-profile-selector");
  await selector.click();
  const option = page.getByRole("option").filter({ hasText: profileName });
  await option.waitFor({ state: "visible" });
  await expect(option).toBeEnabled();
  await option.click();
  await expect(selector).toContainText(profileName);
  await expect(page.getByTestId("executor-profile-selector-dropdown")).toHaveCount(0);
}
