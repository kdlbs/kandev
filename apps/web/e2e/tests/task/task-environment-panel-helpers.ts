import fs from "node:fs";
import path from "node:path";
import { expect, type Locator, type Page } from "@playwright/test";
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

/**
 * A worktree task whose workspace has a `.env`, plus one Workspace secret to
 * bind. With `bindKey`, the repository binds that key to the secret before the
 * session launches, so the launch record includes it.
 */
export async function seedEnvironmentTask(
  apiClient: ApiClient,
  seedData: SeedData,
  title: string,
  options: { bindKey?: string } = {},
): Promise<EnvironmentFixture> {
  const repository = await apiClient.getRepository(seedData.repositoryId);
  const secretName = `${title} secret`;
  const secret = await apiClient.createSecret(secretName, "e2e-env-panel-value", {
    scope: "workspace",
    workspaceId: seedData.workspaceId,
  });
  const baselineBindings = repository.secret_bindings ?? [];
  if (options.bindKey) {
    await apiClient.updateRepository(seedData.repositoryId, {
      secret_bindings: [...baselineBindings, { key: options.bindKey, secret_id: secret.id }],
    });
  }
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
    baselineBindings,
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

const SECTION_ORDER = ["env-section-launch", "env-section-files", "env-section-stores"];

async function testIds(scope: Locator, selector: string): Promise<(string | null)[]> {
  return scope
    .locator(selector)
    .evaluateAll((nodes) => nodes.map((node) => node.getAttribute("data-testid")));
}

/** Sections, and the groups inside them, render strongest source first. */
export async function expectSourceOrder(panel: Locator, repositoryId: string) {
  expect(
    await testIds(panel, '[data-testid^="env-section-"]:not([data-testid*="-info-"])'),
  ).toEqual(SECTION_ORDER);
  expect(
    await testIds(
      panel.getByTestId("env-section-launch"),
      '[data-testid^="env-group-"]:not([data-testid*="-info-"]):not([data-testid="env-group-pending"])',
    ),
  ).toEqual([
    `env-group-repository-${repositoryId}`,
    "env-group-executor-profile",
    "env-group-agent-profile",
  ]);
  expect(
    await testIds(
      panel.getByTestId("env-section-stores"),
      '[data-testid^="env-group-"]:not([data-testid*="-info-"]):not([data-testid="env-group-pending"])',
    ),
  ).toEqual(["env-group-workspace-secrets", "env-group-global-secrets"]);
}

/** The binding row and the Workspace secret it references carry the reset-needed mark. */
export async function expectResetNeeded(
  page: Page,
  panel: Locator,
  repositoryId: string,
  secretId: string,
) {
  const row = panel.getByTestId(`env-binding-${repositoryId}-E2E_PANEL_TOKEN`);
  await expect(row).toHaveAttribute("data-pending", "");
  await expect(row.getByTestId("env-row-pending")).toHaveAccessibleName("Not in this session");
  // A new binding to an unchanged secret marks only the binding row.
  await expect(panel.getByTestId(`env-workspace-secret-${secretId}`)).not.toHaveAttribute(
    "data-pending",
  );
  const notice = page.getByTestId("env-apply-notice");
  await expect(notice.getByTestId("env-apply-notice-key")).toHaveText(["E2E_PANEL_TOKEN"]);
  await expect(notice).toContainText("Uncommitted and unpushed changes are lost");
  await expect(panel.getByTestId("env-chip-pending")).toHaveText("1");
}

/** The reset-needed chip filters to marked rows and hides sections without one. */
export async function expectPendingFilter(panel: Locator, repositoryId: string) {
  const chip = panel.getByTestId("env-chip-pending");
  await chip.click();
  await expect(chip).toHaveAttribute("aria-pressed", "true");
  await expect(panel.getByTestId("env-filter-status")).toContainText("not in this session");
  await expect(panel.getByTestId("env-section-files")).toBeHidden();
  await expect(panel.getByTestId("env-group-agent-profile")).toHaveCount(0);
  await expect(
    panel.getByTestId(`env-group-repository-${repositoryId}`).locator("[data-env-count]"),
  ).toHaveText(/^1 of \d+$/);
  await panel.getByTestId("env-filter-show-all").click();
  await expect(chip).toHaveAttribute("aria-pressed", "false");
  await expect(panel.getByTestId("env-section-files")).toBeVisible();
}

/** The seed repository does not ignore `.env`, so its header warns that Git could commit it. */
export async function expectGitWarning(page: Page, panel: Locator) {
  const warning = panel.getByTestId("env-section-files").getByTestId("env-file-git-warning");
  await expect(warning).toHaveCount(1);
  await expect(warning).toHaveAccessibleName("Not ignored by Git");
  await warning.hover();
  await expect(
    page.locator('[data-slot="tooltip-content"]:not([data-state="closed"])'),
  ).toContainText("anything saved in it could be committed");
  await page.mouse.move(0, 0);
}

/** Reset environment sits at the notice's lower right, below the notice text. */
async function expectResetAtLowerRight(page: Page) {
  const notice = page.getByTestId("env-apply-notice");
  const [noticeBox, textBox, resetBox] = await Promise.all([
    notice.boundingBox(),
    notice.locator("p").last().boundingBox(),
    page.getByTestId("env-apply-reset").boundingBox(),
  ]);
  expect(noticeBox && textBox && resetBox).toBeTruthy();
  expect(resetBox!.y).toBeGreaterThanOrEqual(textBox!.y + textBox!.height);
  const rightGap = noticeBox!.x + noticeBox!.width - (resetBox!.x + resetBox!.width);
  expect(rightGap).toBeLessThan(16);
}

/** Confirms Reset environment from the apply notice. */
export async function resetFromNotice(page: Page) {
  await expectResetAtLowerRight(page);
  await page.getByTestId("env-apply-reset").click();
  await page.getByText("I understand any uncommitted changes will be lost.").click();
  await page.getByTestId("reset-env-confirm").click();
}

/** The worktree executor profile's environment, restored by the returned function. */
export async function captureExecutorProfileEnv(apiClient: ApiClient, profileId: string) {
  const { executors } = await apiClient.listExecutors();
  const executor = executors.find((candidate) => candidate.type === "worktree");
  if (!executor) throw new Error("no worktree executor");
  const profile = await apiClient.getExecutorProfile(executor.id, profileId);
  const baseline = profile.env_vars ?? [];
  return {
    add: (key: string, value: string) =>
      apiClient.updateExecutorProfileEnvVars(executor.id, profileId, [...baseline, { key, value }]),
    restore: () => apiClient.updateExecutorProfileEnvVars(executor.id, profileId, baseline),
  };
}

/** The agent profile's environment, restored by the returned function. */
export async function captureAgentProfileEnv(apiClient: ApiClient, profileId: string) {
  const profile = (await apiClient.getAgentProfile(profileId)) as {
    env_vars?: Array<{ key: string; value?: string; secret_id?: string }>;
  };
  const baseline = profile.env_vars ?? [];
  return {
    add: (key: string, value: string) =>
      apiClient.updateAgentProfile(profileId, { env_vars: [...baseline, { key, value }] }),
    restore: () => apiClient.updateAgentProfile(profileId, { env_vars: baseline }),
  };
}

/**
 * Section headings outrank group names, which outrank row keys; groups in a
 * section are separated by space, not borders.
 */
export async function expectVisualHierarchy(panel: Locator) {
  const heading = panel.getByTestId("env-section-launch").locator("h3");
  const group = panel.locator('[data-testid^="env-group-repository-"]');
  const key = panel.locator('[data-testid^="env-"] > code').first();
  await expect(heading).toBeVisible();
  await expect(key).toBeVisible();
  const style = (locator: Locator) =>
    locator.evaluate((element) => {
      const computed = getComputedStyle(element);
      return {
        weight: Number(computed.fontWeight),
        size: Number.parseFloat(computed.fontSize),
        borderTop: Number.parseFloat(computed.borderTopWidth),
      };
    });
  const [headingStyle, keyStyle, groupStyle] = await Promise.all([
    style(heading),
    style(key),
    style(group.first()),
  ]);
  expect(headingStyle.weight).toBeGreaterThan(keyStyle.weight);
  expect(headingStyle.size).toBeGreaterThanOrEqual(keyStyle.size * 0.95);
  expect(groupStyle.borderTop).toBe(0);
}
