import { execSync } from "node:child_process";
import fs from "node:fs";
import path from "node:path";
import { expect, type Locator, type Page } from "@playwright/test";
import type { BackendContext } from "../../fixtures/backend";
import type { SeedData } from "../../fixtures/test-base";
import type { ApiClient } from "../../helpers/api-client";
import { makeGitEnv } from "../../helpers/git-helper";
import { openAddLocalRepositoryDialog } from "../../helpers/add-repository-menu";
import type { PrAssetCapture } from "../../helpers/pr-asset-capture";
import type { ListRepositoriesResponse, Repository } from "../../../lib/types/http";

function activate(locator: Locator, mobile: boolean) {
  return mobile ? locator.tap() : locator.click();
}

async function openRepositoryPicker(page: Page, mobile: boolean) {
  const newTask = mobile ? page.getByTestId("mobile-fab") : page.getByTestId("create-task-button");
  await activate(newTask, mobile);
  const dialog = page.getByTestId("create-task-dialog");
  if (mobile) await dialog.getByTestId("mobile-repository-manager").tap();
  const surface = mobile ? page.getByTestId("mobile-repository-management") : dialog;
  const repositoryChip = surface.getByTestId("repo-chip-trigger");
  await expect(repositoryChip).toHaveCount(1);
  await activate(repositoryChip, mobile);
  return dialog;
}

async function openSettingsFromTaskPicker(page: Page, workspaceId: string, mobile: boolean) {
  await page.goto("/");
  const dialog = await openRepositoryPicker(page, mobile);
  await expect(page.getByRole("option", { name: /^E2E Repo/ })).toBeVisible();
  await page.keyboard.press("Escape");
  if (mobile) await page.getByTestId("mobile-repository-done").tap();
  await activate(dialog.getByTestId("submit-cancel"), mobile);
  await page.evaluate(() => Reflect.set(window, "localRepositoryPickerDocument", true));

  if (mobile) {
    await page.getByTestId("app-nav-trigger").tap();
    const menu = page.getByTestId("app-nav-sheet");
    await menu.getByRole("link", { name: "Settings", exact: true }).tap();
  } else {
    await page.getByRole("button", { name: "Settings", exact: true }).click();
  }
  await activate(page.locator('a[href="/settings/workspaces"]:visible').first(), mobile);
  const repositories = page
    .getByRole("main")
    .locator(`a[href="/settings/workspaces/${workspaceId}/repositories"]`)
    .first();
  await activate(repositories, mobile);
  expect(await page.evaluate(() => Reflect.get(window, "localRepositoryPickerDocument"))).toBe(
    true,
  );
}

// @covers AC-WORKSPACES-REPOSITORY-SAVE-001.5
async function selectSavedRepository(
  page: Page,
  repository: Repository,
  mobile: boolean,
  prCapture: PrAssetCapture,
) {
  await activate(page.getByRole("button", { name: "Close settings", exact: true }), mobile);
  expect(await page.evaluate(() => Reflect.get(window, "localRepositoryPickerDocument"))).toBe(
    true,
  );

  const dialog = await openRepositoryPicker(page, mobile);
  const option = page.getByRole("option", { name: new RegExp(repository.name) });
  await expect(option).toHaveCount(1);
  await expect(option).toContainText(repository.local_path);
  await prCapture.screenshot("saved-repository-picker", {
    caption: mobile
      ? "Phone task picker offers the local repository immediately after saving it in Settings."
      : "Desktop task picker offers the local repository immediately after saving it in Settings.",
  });
  await activate(option, mobile);
  const surface = mobile ? page.getByTestId("mobile-repository-management") : dialog;
  await expect(surface.getByTestId("repo-chip-trigger")).toHaveText(repository.name);
  if (mobile) await page.getByTestId("mobile-repository-done").tap();
  await dialog.getByTestId("task-title-input").fill("Inspect local repository");
  await dialog.getByTestId("task-description-input").fill("Inspect the saved local repository");
  await expect(dialog.getByTestId("submit-start-agent")).toBeEnabled();
  await activate(dialog.getByTestId("submit-cancel"), mobile);
}

export async function addExplicitLocalRepository(options: {
  page: Page;
  apiClient: ApiClient;
  backend: BackendContext;
  seedData: SeedData;
  prCapture: PrAssetCapture;
  mobile?: boolean;
}) {
  const { page, apiClient, backend, seedData, prCapture, mobile = false } = options;

  const externalRoot = fs.mkdtempSync(
    path.join(path.dirname(backend.tmpDir), "kandev-e2e-external-repository-"),
  );
  const repoName = mobile ? "outside-mobile-repository" : "outside-desktop-repository";
  const repoPath = path.join(externalRoot, repoName);
  const canonicalPath = fs.realpathSync(externalRoot);
  let savedRepository: Repository | undefined;

  try {
    fs.mkdirSync(repoPath, { recursive: true });
    const gitEnv = makeGitEnv(backend.tmpDir);
    execSync("git init -b main", { cwd: repoPath, env: gitEnv });
    fs.writeFileSync(path.join(repoPath, "README.md"), "# Explicit local repository\n");
    execSync("git add README.md", { cwd: repoPath, env: gitEnv });
    execSync('git commit -m "init explicit repository"', { cwd: repoPath, env: gitEnv });

    const relativeToBackendHome = path.relative(backend.tmpDir, repoPath);
    expect(relativeToBackendHome.startsWith(`..${path.sep}`)).toBe(true);

    await openSettingsFromTaskPicker(page, seedData.workspaceId, mobile);
    const dialog = await openAddLocalRepositoryDialog(page);
    await expect(dialog).toBeVisible();
    const manualPath = dialog.getByPlaceholder("/absolute/path/to/repository");
    await manualPath.fill(repoPath);

    const validationResponse = page.waitForResponse(
      (response) =>
        response.url().includes("/repositories/validate?") &&
        response.request().method() === "GET" &&
        response.ok(),
    );
    await dialog.getByRole("button", { name: "Validate", exact: true }).click();
    await validationResponse;
    await expect(dialog.getByText("Valid git repository", { exact: true })).toBeVisible();

    const useRepository = dialog.getByRole("button", { name: "Use Repository" });
    await expect(useRepository).toBeEnabled();
    await useRepository.click();
    await expect(dialog).toBeHidden();

    await expect(page.getByPlaceholder("/path/to/repository")).toHaveValue(repoPath);
    const createResponse = page.waitForResponse(
      (response) =>
        response.url().endsWith(`/api/v1/workspaces/${seedData.workspaceId}/repositories`) &&
        response.request().method() === "POST" &&
        response.ok(),
    );
    await page
      .getByTestId("settings-floating-save")
      .getByRole("button", { name: "Save changes" })
      .click();
    savedRepository = (await (await createResponse).json()) as Repository;
    await expect(page.getByTestId("settings-floating-save")).toBeHidden();
    await selectSavedRepository(page, savedRepository, mobile, prCapture);

    await page.goto(`/settings/workspaces/${seedData.workspaceId}/repositories`);
    const savedCard = page.locator('[data-slot="card"]', { hasText: repoName });
    await expect(savedCard).toBeVisible({ timeout: 15_000 });
    await expect(savedCard.getByText(fs.realpathSync(repoPath), { exact: true })).toBeVisible();

    const listResponse = await apiClient.rawRequest(
      "GET",
      `/api/v1/workspaces/${seedData.workspaceId}/repositories`,
    );
    expect(listResponse.ok).toBe(true);
    const listed = (await listResponse.json()) as ListRepositoriesResponse;
    expect(listed.repositories).toContainEqual(
      expect.objectContaining({ id: savedRepository.id, local_path: fs.realpathSync(repoPath) }),
    );

    if (mobile) {
      expect(
        await page.evaluate(() => document.documentElement.scrollWidth > window.innerWidth),
      ).toBe(false);
    }
  } finally {
    if (savedRepository) {
      await apiClient
        .rawRequest("DELETE", `/api/v1/repositories/${savedRepository.id}`)
        .catch(() => undefined);
    }
    fs.rmSync(canonicalPath, { recursive: true, force: true });
  }
}
