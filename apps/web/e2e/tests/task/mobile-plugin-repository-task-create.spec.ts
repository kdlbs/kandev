import { phoneTaskCreationAction } from "../../helpers/create-task-dialog";
import type { Page } from "@playwright/test";
import { expect, test } from "../../fixtures/test-base";
import { installFixturePlugin, PLUGIN_ID } from "../../helpers/plugin-fixture";
import type { ApiClient } from "../../helpers/api-client";
import { waitForFiniteAnimations } from "../../helpers/animations";
import { MobileKanbanPage } from "../../pages/mobile-kanban-page";
import { assertNoDocumentHorizontalOverflow } from "../../helpers/layout-assertions";
import { openTaskRepositoryPicker } from "../../helpers/task-repository-picker";

const FIXTURE_PROVIDER = "fixture-source-control";
const FIXTURE_REPOSITORY_ID = "fixture-repository";
const FIXTURE_BRANCH = "feature/provider-contract";

type RepositorySummary = {
  id: string;
  provider?: string;
  provider_repo_id?: string;
};

async function fixtureRepositories(apiClient: ApiClient, workspaceId: string) {
  const response = await apiClient.rawRequest(
    "GET",
    `/api/v1/workspaces/${workspaceId}/repositories`,
  );
  const bodyText = await response.text();
  expect(response.ok, bodyText).toBe(true);
  const body = JSON.parse(bodyText) as { repositories?: RepositorySummary[] };
  return (body.repositories ?? []).filter(
    (repository) =>
      repository.provider === FIXTURE_PROVIDER &&
      repository.provider_repo_id === FIXTURE_REPOSITORY_ID,
  );
}

async function removeFixtureRepositories(apiClient: ApiClient, workspaceId: string): Promise<void> {
  for (const repository of await fixtureRepositories(apiClient, workspaceId)) {
    await apiClient
      .rawRequest("DELETE", `/api/v1/repositories/${repository.id}`)
      .catch(() => undefined);
  }
}

async function selectFixtureRepository(page: Page): Promise<void> {
  const manager = page.getByTestId("mobile-repository-manager");
  await expect(manager).toBeVisible();
  await manager.tap();
  const removeButtons = page.getByTestId("remove-repo-chip");
  while ((await removeButtons.count()) > 0) {
    await removeButtons.first().tap();
  }
  await openTaskRepositoryPicker(page, { mobile: true, provider: FIXTURE_PROVIDER });
  const repositoryOption = page
    .getByTestId("task-repository-remote-option")
    .filter({ hasText: "TEAM/fixture" });
  await expect(repositoryOption).toHaveCount(1);
  await expect(repositoryOption).toBeVisible({ timeout: 15_000 });
  await repositoryOption.dispatchEvent("click");
  const sheet = page.getByTestId("mobile-repository-sheet-content");
  await waitForFiniteAnimations(sheet);
  await expect
    .poll(() => sheet.isVisible().catch(() => false), {
      timeout: 10_000,
      message: "mobile repository picker did not finish closing",
    })
    .toBe(false);
  await page.getByTestId("mobile-repository-manager").dispatchEvent("click");
  await expect(page.getByTestId("mobile-repository-management")).toBeVisible();
  await expect(page.getByTestId("remote-repo-chip-trigger")).toHaveCount(1);
  await expect(page.getByTestId("remote-repo-chip-trigger")).toContainText("TEAM/fixture");
}

async function selectFixtureBranch(page: Page): Promise<void> {
  const branch = page.getByTestId("remote-branch-chip-trigger");
  await expect(branch).toHaveCount(1);
  await expect(branch).toBeEnabled({ timeout: 15_000 });
  await branch.tap();
  const branchPicker = page.getByRole("dialog", { name: "Branch" });
  await expect(branchPicker).toBeVisible();
  await waitForFiniteAnimations(branchPicker);
  const option = page.getByRole("option", { name: FIXTURE_BRANCH, exact: false });
  await expect(option).toHaveCount(1);
  await expect(option).toBeVisible({ timeout: 30_000 });
  await expect(option).toBeInViewport();
  await option.tap({ force: true });
  await expect(branch).toContainText(FIXTURE_BRANCH);
}

test.describe("first-use plugin repository task creation on mobile", () => {
  test.afterEach(async ({ apiClient, seedData }) => {
    await apiClient.rawRequest("DELETE", `/api/plugins/${PLUGIN_ID}`).catch(() => undefined);
    await removeFixtureRepositories(apiClient, seedData.workspaceId);
  });

  test("creates the same authoritative repository through the phone dialog", async ({
    testPage,
    apiClient,
    seedData,
  }) => {
    test.setTimeout(120_000);
    await removeFixtureRepositories(apiClient, seedData.workspaceId);
    expect(await fixtureRepositories(apiClient, seedData.workspaceId)).toHaveLength(0);
    await installFixturePlugin(testPage);

    const mobile = new MobileKanbanPage(testPage);
    await mobile.goto();
    await mobile.mobileFab.tap();
    const dialog = testPage.getByTestId("create-task-dialog");
    await expect(dialog).toBeVisible();
    await selectFixtureRepository(testPage);
    await selectFixtureBranch(testPage);
    await testPage.getByTestId("mobile-repository-done").dispatchEvent("click");
    await dialog.getByTestId("task-title-input").fill("Mobile first-use plugin repository task");
    await dialog
      .getByTestId("task-description-input")
      .fill("Create this task from a plugin repository on a phone.");

    const createOnly = await phoneTaskCreationAction(dialog);
    await expect(createOnly).toBeEnabled();
    const createBox = await createOnly.boundingBox();
    expect(createBox).not.toBeNull();
    expect(createBox!.height).toBeGreaterThanOrEqual(44);
    expect(createBox!.width).toBeGreaterThanOrEqual(44);
    await assertNoDocumentHorizontalOverflow(
      testPage,
      "plugin repository task dialog before submit",
    );

    const responsePromise = testPage.waitForResponse(
      (response) =>
        response.url().endsWith("/api/v1/tasks") && response.request().method() === "POST",
    );
    await createOnly.tap();
    const response = await responsePromise;
    const responseBody = await response.text();
    expect(response.status(), responseBody).toBe(200);
    const created = JSON.parse(responseBody) as { id: string };
    expect(created.id).toBeTruthy();
    await expect(dialog).toBeHidden({ timeout: 15_000 });
    await assertNoDocumentHorizontalOverflow(
      testPage,
      "plugin repository task dialog after submit",
    );

    const task = await apiClient.getTask(created.id);
    expect(task.repositories).toHaveLength(1);
    expect(task.repositories?.[0]).toMatchObject({
      base_branch: "main",
      checkout_branch: FIXTURE_BRANCH,
    });
    expect(await fixtureRepositories(apiClient, seedData.workspaceId)).toHaveLength(1);
  });
});
