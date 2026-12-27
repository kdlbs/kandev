import { expect, type Locator, type Page } from "@playwright/test";
import type { SeedData } from "../../fixtures/test-base";
import type { ApiClient } from "../../helpers/api-client";
import type { ListRepositoriesResponse, Repository } from "../../../lib/types/http";

const REMOTE_OWNER = "mock-user";
const REMOTE_NAME = "settings-remote";
const REMOTE_FULL_NAME = `${REMOTE_OWNER}/${REMOTE_NAME}`;
const GITLAB_HOST = "https://gitlab.example.test:8443";
const GITLAB_PROJECT = "group/subgroup/project";
const GITLAB_URL = `${GITLAB_HOST}/${GITLAB_PROJECT}`;

/**
 * Proves a registered GitHub repository survives reload and API readback
 * without changing the task count. Shared by the short and long-list picker
 * registration cases for AC-WORKSPACES-REMOTE-REPOSITORY-REGISTRATION-001.1-.5
 * and, with `mobile`, .8.
 */
export async function expectRegisteredGitHubRepositoryPersisted(options: {
  page: Page;
  apiClient: ApiClient;
  seedData: SeedData;
  savedRepository: Repository;
  tasksBefore: number;
  fullName: string;
  mobile?: boolean;
}) {
  const {
    page,
    apiClient,
    seedData,
    savedRepository,
    tasksBefore,
    fullName,
    mobile = false,
  } = options;
  const [owner, name] = fullName.split("/");
  if (!owner || !name) throw new Error(`invalid repository full name: ${fullName}`);
  // The saved repository opens in its editor right away, so its name is an
  // input value here and plain card text only after the reload below. The
  // reload renders the list from the boot payload, so no request precedes
  // the card; the default assertion timeout covers hydration.
  await expect(page.getByPlaceholder("my-repo")).toHaveValue(fullName);
  await page.reload();
  await expect(page.locator('[data-slot="card"]', { hasText: fullName })).toBeVisible();

  const listResponse = await apiClient.rawRequest(
    "GET",
    `/api/v1/workspaces/${seedData.workspaceId}/repositories`,
  );
  expect(listResponse.ok).toBe(true);
  const listed = (await listResponse.json()) as ListRepositoriesResponse;
  expect(listed.repositories).toContainEqual(
    expect.objectContaining({
      id: savedRepository.id,
      provider: "github",
      provider_owner: owner,
      provider_name: name,
      default_branch: "main",
    }),
  );
  const tasksAfter = (await apiClient.listTasks(seedData.workspaceId)).tasks.length;
  expect(tasksAfter).toBe(tasksBefore);

  if (mobile) {
    expect(
      await page.evaluate(() => document.documentElement.scrollWidth > window.innerWidth),
    ).toBe(false);
  }
}

/**
 * Registers a mock GitHub repository through Settings > Workspace >
 * Repositories > Add repository > Remote repository and proves it persisted
 * without creating a task. Covers
 * AC-WORKSPACES-REMOTE-REPOSITORY-REGISTRATION-001.1 through .5 and, with
 * `mobile`, .8.
 */
export async function addRemoteRepositoryFromSettings(options: {
  page: Page;
  apiClient: ApiClient;
  seedData: SeedData;
  mobile?: boolean;
  paste?: boolean;
}) {
  const { page, apiClient, seedData, mobile = false, paste = false } = options;
  if (mobile) await page.setViewportSize({ width: 390, height: 844 });
  let savedRepository: Repository | undefined;
  const activate = (target: Locator) => (mobile ? target.tap() : target.click());

  await apiClient.mockGitHubReset();
  await apiClient.mockGitHubSetUser(REMOTE_OWNER);
  await apiClient.mockGitHubAddRepos(REMOTE_OWNER, [
    { full_name: REMOTE_FULL_NAME, owner: REMOTE_OWNER, name: REMOTE_NAME, private: false },
  ]);
  await apiClient.mockGitHubAddBranches(REMOTE_OWNER, REMOTE_NAME, [{ name: "main" }]);
  const tasksBefore = (await apiClient.listTasks(seedData.workspaceId)).tasks.length;

  try {
    await page.goto(`/settings/workspaces/${seedData.workspaceId}/repositories`);
    await activate(page.getByRole("button", { name: "Add repository" }));
    // Opening the dialog mounts the picker, which lists the connected
    // provider's repositories; the option can only render after that answer.
    const reposListed = page.waitForResponse(
      (response) =>
        response.url().includes("/api/v1/github/repos") &&
        response.request().method() === "GET" &&
        response.ok(),
    );
    await activate(page.getByRole("menuitem", { name: "Remote repository" }));

    const dialog = page.getByRole("dialog", { name: "Add Remote Repository" });
    await expect(dialog).toBeVisible();
    const confirm = dialog.getByRole("button", { name: "Add to workspace" });
    await expect(confirm).toBeDisabled();

    await reposListed;
    await activate(dialog.getByTestId("remote-repo-chip-trigger"));
    if (paste) {
      const input = page.getByTestId("remote-repo-input");
      await input.fill(`https://github.com/${REMOTE_FULL_NAME}`);
      await input.press("Enter");
    } else {
      const option = page.getByTestId("remote-repo-option").filter({ hasText: REMOTE_FULL_NAME });
      await expect(option).toHaveCount(1);
      await activate(option);
    }
    await expect(confirm).toBeEnabled();
    if (mobile) {
      await expect(confirm).toHaveCSS("height", "44px");
      await expect(dialog.getByRole("button", { name: "Cancel", exact: true })).toHaveCSS(
        "height",
        "44px",
      );
    }

    const registerResponse = page.waitForResponse(
      (response) =>
        response.url().endsWith(`/api/v1/workspaces/${seedData.workspaceId}/repositories/remote`) &&
        response.request().method() === "POST" &&
        response.ok(),
    );
    await activate(confirm);
    const response = await registerResponse;
    expect(response.status()).toBe(201);
    savedRepository = (await response.json()) as Repository;
    await expect(dialog).toBeHidden();
    await expectRegisteredGitHubRepositoryPersisted({
      page,
      apiClient,
      seedData,
      savedRepository,
      tasksBefore,
      fullName: REMOTE_FULL_NAME,
      mobile,
    });
  } finally {
    if (savedRepository) {
      await apiClient
        .rawRequest("DELETE", `/api/v1/repositories/${savedRepository.id}`)
        .catch(() => undefined);
    }
  }
}

/**
 * Registers a nested project from the workspace's configured self-managed
 * GitLab origin and proves the paste hint, branch choice, and readback persist
 * without creating a task. Covers
 * AC-WORKSPACES-REMOTE-REPOSITORY-REGISTRATION-001.2 through .5 and, with
 * `mobile`, .8.
 */
export async function addSelfManagedGitLabRepositoryFromSettings(options: {
  page: Page;
  apiClient: ApiClient;
  seedData: SeedData;
  mobile?: boolean;
}) {
  const { page, apiClient, seedData, mobile = false } = options;
  if (mobile) await page.setViewportSize({ width: 390, height: 844 });
  let savedRepository: Repository | undefined;
  const activate = (target: Locator) => (mobile ? target.tap() : target.click());

  await apiClient.configureGitLab(seedData.workspaceId, GITLAB_HOST);
  await apiClient.mockGitLabAddBranches(seedData.workspaceId, GITLAB_PROJECT, [
    { name: "main" },
    { name: "develop" },
  ]);
  const tasksBefore = (await apiClient.listTasks(seedData.workspaceId)).tasks.length;

  try {
    await page.goto(`/settings/workspaces/${seedData.workspaceId}/repositories`);
    await activate(page.getByRole("button", { name: "Add repository" }));
    await activate(page.getByRole("menuitem", { name: "Remote repository" }));

    const dialog = page.getByRole("dialog", { name: "Add Remote Repository" });
    await expect(dialog).toBeVisible();
    const confirm = dialog.getByRole("button", { name: "Add to workspace" });
    await expect(confirm).toBeDisabled();

    await activate(dialog.getByTestId("remote-repo-chip-trigger"));
    const input = page.getByTestId("remote-repo-input");
    await input.fill(GITLAB_URL);
    await expect(page.getByText(/press Enter to submit it/i)).toBeVisible();
    const branchResponse = page.waitForResponse(
      (response) =>
        response.url().includes("/api/v1/gitlab/projects/branches") &&
        response.request().method() === "GET" &&
        response.ok(),
    );
    await input.press("Enter");

    const branchRequest = new URL((await branchResponse).url());
    expect(branchRequest.searchParams.get("workspace_id")).toBe(seedData.workspaceId);
    expect(branchRequest.searchParams.get("project")).toBe(GITLAB_PROJECT);
    expect(branchRequest.searchParams.get("expected_host")).toBe(GITLAB_HOST);

    await expect(confirm).toBeEnabled();
    const branchTrigger = dialog.getByTestId("remote-branch-chip-trigger");
    await expect(branchTrigger).toBeEnabled();
    await activate(branchTrigger);
    await activate(page.getByRole("option", { name: /^develop/ }));
    if (mobile) {
      await expect(confirm).toHaveCSS("height", "44px");
      await expect(dialog.getByRole("button", { name: "Cancel", exact: true })).toHaveCSS(
        "height",
        "44px",
      );
    }

    const registerResponse = page.waitForResponse(
      (response) =>
        response.url().endsWith(`/api/v1/workspaces/${seedData.workspaceId}/repositories/remote`) &&
        response.request().method() === "POST",
    );
    await activate(confirm);
    const response = await registerResponse;
    expect(response.status()).toBe(201);
    savedRepository = (await response.json()) as Repository;
    expect(response.request().postDataJSON()).toMatchObject({
      remote_url: GITLAB_URL,
      default_branch: "develop",
      provider: "gitlab",
      provider_host: GITLAB_HOST,
      provider_owner: "group/subgroup",
      provider_name: "project",
    });
    expect(savedRepository).toMatchObject({
      provider: "gitlab",
      provider_host: GITLAB_HOST,
      provider_owner: "group/subgroup",
      provider_name: "project",
      default_branch: "develop",
      remote_url: `${GITLAB_URL}.git`,
    });
    await expect(dialog).toBeHidden();

    await expect(page.getByPlaceholder("my-repo")).toHaveValue(GITLAB_PROJECT);
    await page.reload();
    await expect(page.locator('[data-slot="card"]', { hasText: GITLAB_PROJECT })).toBeVisible();

    const listResponse = await apiClient.rawRequest(
      "GET",
      `/api/v1/workspaces/${seedData.workspaceId}/repositories`,
    );
    expect(listResponse.ok).toBe(true);
    const listed = (await listResponse.json()) as ListRepositoriesResponse;
    expect(listed.repositories).toContainEqual(
      expect.objectContaining({
        id: savedRepository.id,
        provider: "gitlab",
        provider_host: GITLAB_HOST,
        provider_owner: "group/subgroup",
        provider_name: "project",
        default_branch: "develop",
      }),
    );
    const tasksAfter = (await apiClient.listTasks(seedData.workspaceId)).tasks.length;
    expect(tasksAfter).toBe(tasksBefore);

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
  }
}
