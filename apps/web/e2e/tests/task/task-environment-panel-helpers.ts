import fs from "node:fs";
import path from "node:path";
import { expect, type Page } from "@playwright/test";
import type { SeedData } from "../../fixtures/test-base";
import type { ApiClient } from "../../helpers/api-client";
import { waitForSessionDone, waitForWorkspacePath } from "../../helpers/session";

export const ENV_FILE_CONTENT =
  "# local settings\nAPI_URL=http://old.example\nPROMOTE_ME=promoted-value\n";

export type EnvironmentFixture = {
  taskId: string;
  sessionId: string;
  workspacePath: string;
  envFilePath: string;
  secretId: string;
  secretName: string;
  baselineBindings: Array<{ key: string; secret_id: string }>;
};

/** A worktree task whose workspace has a `.env`, plus one Workspace secret to bind. */
export async function seedEnvironmentTask(
  apiClient: ApiClient,
  seedData: SeedData,
  title: string,
): Promise<EnvironmentFixture> {
  const repository = await apiClient.getRepository(seedData.repositoryId);
  const secretName = `${title} secret`;
  const secret = await apiClient.createSecret(secretName, "e2e-env-panel-value", {
    scope: "workspace",
    workspaceId: seedData.workspaceId,
  });
  const task = await apiClient.createTaskWithAgent(
    seedData.workspaceId,
    title,
    seedData.agentProfileId,
    {
      description: "/e2e:simple-message",
      workflow_id: seedData.workflowId,
      workflow_step_id: seedData.startStepId,
      repository_ids: [seedData.repositoryId],
      executor_profile_id: seedData.worktreeExecutorProfileId,
    },
  );
  if (!task.session_id) throw new Error("createTaskWithAgent did not return a session_id");
  await waitForSessionDone(apiClient, task.id, task.session_id, "initial turn", 60_000);
  const workspacePath = await waitForWorkspacePath(apiClient, task.id, task.session_id);
  const envFilePath = path.join(workspacePath, ".env");
  fs.writeFileSync(envFilePath, ENV_FILE_CONTENT);
  return {
    taskId: task.id,
    sessionId: task.session_id,
    workspacePath,
    envFilePath,
    secretId: secret.id,
    secretName,
    baselineBindings: repository.secret_bindings ?? [],
  };
}

/** Restores the shared repository bindings and removes every secret the test created. */
export async function cleanupEnvironmentTask(
  apiClient: ApiClient,
  seedData: SeedData,
  fixture: EnvironmentFixture | undefined,
  createdSecretNames: string[] = [],
): Promise<void> {
  if (!fixture) return;
  await apiClient.updateRepository(seedData.repositoryId, {
    secret_bindings: fixture.baselineBindings,
  });
  const secrets = await apiClient.listSecrets({
    scope: "workspace",
    workspaceId: seedData.workspaceId,
  });
  const names = new Set([fixture.secretName, ...createdSecretNames]);
  for (const secret of secrets.filter((candidate) => names.has(candidate.name))) {
    await apiClient.deleteSecretIfPresent(secret.id, seedData.workspaceId);
  }
  fs.rmSync(fixture.envFilePath, { force: true });
}

export async function repositoryBindingKeys(apiClient: ApiClient, repositoryId: string) {
  const repository = await apiClient.getRepository(repositoryId);
  return (repository.secret_bindings ?? []).map((binding) => binding.key);
}

/** Selects a secret in the binding editor's Radix select. */
export async function chooseBindingSecret(page: Page, secretName: string) {
  await page.getByTestId("env-binding-secret").click();
  const listbox = page.getByRole("listbox");
  await listbox.getByRole("option", { name: new RegExp(`^${secretName}`) }).click();
}

export function envFileAction(page: Page, action: "edit" | "promote", key: string) {
  return page.locator(`[data-testid^="env-file-${action}-"][data-testid$="-${key}"]`);
}

export async function expectFileContent(filePath: string, matcher: (content: string) => boolean) {
  await expect
    .poll(() => matcher(fs.readFileSync(filePath, "utf8")), { timeout: 15_000 })
    .toBe(true);
}
