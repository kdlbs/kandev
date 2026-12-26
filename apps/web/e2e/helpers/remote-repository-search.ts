import { expect, type Locator, type Page } from "@playwright/test";
import fs from "node:fs";
import path from "node:path";
import type { ApiClient, MockGitLabProjectSeed } from "./api-client";
import { waitForFiniteAnimations } from "./animations";
import { KanbanPage } from "../pages/kanban-page";
import { MobileKanbanPage } from "../pages/mobile-kanban-page";
import { openTaskRepositoryPicker } from "./task-repository-picker";

export type SearchProvider = "github" | "gitlab";

/** The recent list is capped at this many repositories per provider. */
export const RECENT_REPOSITORY_COUNT = 100;

const GITHUB_OWNER = "mock-user";
const GITLAB_GROUP = "platform";
const QUIET_GITHUB_NAME = "quiet-ledger-github";
const QUIET_GITLAB_NAME = "quiet-ledger-gitlab";

/** The repository that sits outside the recent list for each provider. */
export const QUIET_REPOSITORY_FULL_NAME: Record<SearchProvider, string> = {
  github: `${GITHUB_OWNER}/${QUIET_GITHUB_NAME}`,
  gitlab: `${GITLAB_GROUP}/${QUIET_GITLAB_NAME}`,
};

/** A substring that matches the quiet repository of both providers. */
export const SHARED_SEARCH_TEXT = "quiet-ledger";

const OLD_PUSH_TIME = "2020-01-01T00:00:00.000Z";

function padIndex(index: number): string {
  return String(index + 1).padStart(3, "0");
}

/** Seeds 100 recently pushed GitHub repositories and one quiet repository. */
export async function seedGitHubRepositories(apiClient: ApiClient): Promise<void> {
  await apiClient.mockGitHubReset();
  const now = Date.now();
  const recent = Array.from({ length: RECENT_REPOSITORY_COUNT }, (_, index) => {
    const name = `recent-project-${padIndex(index)}`;
    return {
      full_name: `${GITHUB_OWNER}/${name}`,
      owner: GITHUB_OWNER,
      name,
      private: false,
      pushed_at: new Date(now - (index + 1) * 60_000).toISOString(),
    };
  });
  await apiClient.mockGitHubAddRepos(GITHUB_OWNER, [
    ...recent,
    {
      full_name: QUIET_REPOSITORY_FULL_NAME.github,
      owner: GITHUB_OWNER,
      name: QUIET_GITHUB_NAME,
      private: false,
      pushed_at: OLD_PUSH_TIME,
    },
  ]);
  await apiClient.mockGitHubAddBranches(GITHUB_OWNER, QUIET_GITHUB_NAME, [{ name: "main" }]);
}

function gitLabProject(fullPath: string, id: number, activityAt: string): MockGitLabProjectSeed {
  const [namespace, ...rest] = fullPath.split("/");
  const name = rest.join("/");
  return {
    id,
    path_with_namespace: fullPath,
    namespace: namespace ?? "",
    path: name,
    name,
    web_url: `https://gitlab.com/${fullPath}`,
    default_branch: "main",
    visibility: "private",
    last_activity_at: activityAt,
  };
}

/**
 * Configures GitLab, then seeds 100 recently active projects and one quiet
 * project. Configuring rebuilds the mock client, so seeding must come after it.
 */
export async function seedGitLabProjects(apiClient: ApiClient, workspaceId: string): Promise<void> {
  await apiClient.configureGitLab(workspaceId);
  const now = Date.now();
  const recent = Array.from({ length: RECENT_REPOSITORY_COUNT }, (_, index) =>
    gitLabProject(
      `${GITLAB_GROUP}/recent-project-${padIndex(index)}`,
      index + 1,
      new Date(now - (index + 1) * 60_000).toISOString(),
    ),
  );
  await apiClient.mockGitLabAddProjects(workspaceId, [
    ...recent,
    gitLabProject(QUIET_REPOSITORY_FULL_NAME.gitlab, RECENT_REPOSITORY_COUNT + 1, OLD_PUSH_TIME),
  ]);
  await apiClient.mockGitLabAddBranches(workspaceId, QUIET_REPOSITORY_FULL_NAME.gitlab, [
    { name: "main" },
  ]);
}

export async function seedRemoteRepositories(
  apiClient: ApiClient,
  workspaceId: string,
  providers: readonly SearchProvider[],
): Promise<void> {
  if (providers.includes("github")) await seedGitHubRepositories(apiClient);
  if (providers.includes("gitlab")) await seedGitLabProjects(apiClient, workspaceId);
}

function isSearchRequest(provider: SearchProvider, text: string) {
  return (url: URL): boolean => {
    if (provider === "github") {
      return url.pathname === "/api/v1/github/repos" && url.searchParams.get("q") === text;
    }
    return (
      url.pathname === "/api/v1/gitlab/projects/search" && url.searchParams.get("query") === text
    );
  };
}

/**
 * Holds the first search response for `text` until `release` is called. The
 * `reached` promise settles once the browser has sent that request.
 */
export async function holdFirstSearchResponse(
  page: Page,
  provider: SearchProvider,
  text: string,
): Promise<{ reached: Promise<void>; release: () => void }> {
  let markReached!: () => void;
  const reached = new Promise<void>((resolve) => {
    markReached = resolve;
  });
  let releaseResponse!: () => void;
  const released = new Promise<void>((resolve) => {
    releaseResponse = resolve;
  });
  let held = false;
  await page.route(isSearchRequest(provider, text), async (route) => {
    if (held) {
      await route.continue();
      return;
    }
    held = true;
    markReached();
    await released;
    await route.continue();
  });
  return { reached, release: releaseResponse };
}

/** Saves a PNG of the surface when the capture directory is configured. */
export async function captureSurface(page: Page, name: string): Promise<void> {
  const directory = process.env.REMOTE_REPOSITORY_SEARCH_CAPTURE_DIR;
  if (!directory) return;
  fs.mkdirSync(directory, { recursive: true });
  await page.screenshot({ path: path.join(directory, `${name}.png`) });
}

export type RemoteSearchJourneyOptions = {
  page: Page;
  apiClient: ApiClient;
  mobile: boolean;
  /** Short name for captures, such as "desktop" or "phone". */
  surface: string;
};

/** Opens New Task and the repository picker on the current responsive layout. */
export async function openRepositoryPickerForTask(
  page: Page,
  mobile: boolean,
  provider?: SearchProvider,
): Promise<void> {
  if (mobile) {
    const mobileKanban = new MobileKanbanPage(page);
    await mobileKanban.goto();
    await mobileKanban.mobileFab.tap();
  } else {
    const kanban = new KanbanPage(page);
    await kanban.goto();
    await kanban.createTaskButton.first().click();
  }
  await expect(page.getByTestId("create-task-dialog")).toBeVisible();
  await openTaskRepositoryPicker(page, { mobile, provider });
}

function pickerResults(page: Page): Locator {
  return page.getByTestId("task-repository-picker-results");
}

function remoteOption(page: Page, fullName: string): Locator {
  return pickerResults(page)
    .getByTestId("task-repository-remote-option")
    .filter({ hasText: fullName });
}

async function waitForRecentRepositories(page: Page): Promise<void> {
  await expect(
    pickerResults(page).getByTestId("task-repository-remote-option").first(),
  ).toBeVisible({ timeout: 15_000 });
}

async function chooseRemoteOption(page: Page, option: Locator, mobile: boolean): Promise<void> {
  if (mobile) {
    await option.tap();
    await expect(page.getByTestId("mobile-repository-sheet-content")).toBeHidden();
  } else {
    await option.click();
  }
}

type SubmittedRepository = { provider: string; provider_owner: string; provider_name: string };

async function submitAndReadRepository(
  page: Page,
  apiClient: ApiClient,
  mobile: boolean,
  title: string,
  expected: { provider: SearchProvider; fullName: string },
): Promise<void> {
  const dialog = page.getByTestId("create-task-dialog");
  await dialog.getByTestId("task-title-input").fill(title);
  await dialog
    .getByTestId("task-description-input")
    .fill("Create a task from a searched repository");
  const submit = dialog.getByTestId("submit-start-agent");
  await expect(submit).toBeEnabled({ timeout: 15_000 });
  const responsePromise = page.waitForResponse(
    (response) =>
      response.url().endsWith("/api/v1/tasks") && response.request().method() === "POST",
  );
  if (mobile) await submit.tap();
  else await submit.click();
  const response = await responsePromise;
  expect(response.ok()).toBe(true);
  const created = (await response.json()) as { id: string };
  await expect(dialog).not.toBeVisible({ timeout: 10_000 });

  const rows = await getTaskRepositories(apiClient, created.id);
  const [owner, ...nameParts] = expected.fullName.split("/");
  const matched = await Promise.all(
    rows.map(async (row) => getRepository(apiClient, row.repository_id)),
  );
  expect(matched).toContainEqual(
    expect.objectContaining({
      provider: expected.provider,
      provider_owner: owner,
      provider_name: nameParts.join("/"),
    } satisfies Partial<SubmittedRepository>),
  );
}

async function getTaskRepositories(
  apiClient: ApiClient,
  taskId: string,
): Promise<Array<{ repository_id: string }>> {
  const response = await apiClient.rawRequest("GET", `/api/v1/tasks/${taskId}`);
  expect(response.ok).toBe(true);
  const body = (await response.json()) as { repositories?: Array<{ repository_id: string }> };
  return body.repositories ?? [];
}

async function getRepository(
  apiClient: ApiClient,
  repositoryId: string,
): Promise<SubmittedRepository & { id: string }> {
  const response = await apiClient.rawRequest("GET", `/api/v1/repositories/${repositoryId}`);
  expect(response.ok).toBe(true);
  return (await response.json()) as SubmittedRepository & { id: string };
}

/**
 * Journey 1: a repository outside the recent list is absent, is found by typing
 * while the search is held, clears back to the recent list, and is saved on a
 * submitted task.
 */
export async function runFindAndSubmitJourney(
  options: RemoteSearchJourneyOptions & { provider: SearchProvider },
): Promise<void> {
  const { page, apiClient, mobile, surface, provider } = options;
  const quiet = QUIET_REPOSITORY_FULL_NAME[provider];
  const prefix = `${surface}-${provider}`;
  await openRepositoryPickerForTask(page, mobile, provider);
  await waitForRecentRepositories(page);
  const quietOption = remoteOption(page, quiet);
  await expect(quietOption).toHaveCount(0);

  const input = page.getByTestId("task-repository-picker-input");
  const results = pickerResults(page);
  const held = await holdFirstSearchResponse(page, provider, quiet);
  await input.fill(quiet);
  await held.reached;
  await expect(results.getByRole("status")).toContainText(/Loading repositories/);
  await expect(results.getByText("No repositories found.")).toHaveCount(0);
  await waitForFiniteAnimations(page.getByTestId("task-repository-picker"));
  await captureSurface(page, `${prefix}-searching`);

  held.release();
  await expect(quietOption).toBeVisible({ timeout: 15_000 });
  await expect(results.getByRole("status")).toHaveCount(0);
  await captureSurface(page, `${prefix}-found`);

  await input.fill("");
  await expect(quietOption).toHaveCount(0);
  await waitForRecentRepositories(page);

  await input.fill(quiet);
  await expect(quietOption).toBeVisible({ timeout: 15_000 });
  await chooseRemoteOption(page, quietOption, mobile);
  await submitAndReadRepository(page, apiClient, mobile, `Search ${provider} task`, {
    provider,
    fullName: quiet,
  });
}

/**
 * Journey 2: the first GitLab search fails while GitHub has a match. The error
 * with Retry sits above the GitHub match and the empty message stays hidden.
 * Retry then shows the GitLab match.
 */
export async function runFailedSearchJourney(options: RemoteSearchJourneyOptions): Promise<void> {
  const { page, mobile, surface } = options;
  let gitLabSearches = 0;
  await page.route(isSearchRequest("gitlab", SHARED_SEARCH_TEXT), async (route) => {
    gitLabSearches += 1;
    if (gitLabSearches === 1) {
      await route.fulfill({
        status: 500,
        contentType: "application/json",
        body: JSON.stringify({ error: "GitLab search is unavailable" }),
      });
      return;
    }
    await route.continue();
  });

  await openRepositoryPickerForTask(page, mobile);
  await waitForRecentRepositories(page);
  const results = pickerResults(page);
  const input = page.getByTestId("task-repository-picker-input");
  await input.fill(SHARED_SEARCH_TEXT);

  // Source errors render above the results viewport, inside the picker.
  const picker = page.getByTestId("task-repository-picker");
  const gitLabError = picker.getByText(/Could not load repositories/);
  const gitHubMatch = remoteOption(page, QUIET_REPOSITORY_FULL_NAME.github);
  const gitLabMatch = remoteOption(page, QUIET_REPOSITORY_FULL_NAME.gitlab);
  await expect(gitLabError).toBeVisible({ timeout: 15_000 });
  await expect(gitLabError).toContainText("GitLab search is unavailable");
  await expect(gitHubMatch).toBeVisible({ timeout: 15_000 });
  await expect(results.getByText("No repositories found.")).toHaveCount(0);
  await expect(gitLabMatch).toHaveCount(0);
  const errorBox = await gitLabError.boundingBox();
  const matchBox = await gitHubMatch.boundingBox();
  expect(errorBox).not.toBeNull();
  expect(matchBox).not.toBeNull();
  expect(errorBox!.y).toBeLessThan(matchBox!.y);
  await captureSurface(page, `${surface}-failed`);

  const retry = picker.getByRole("button", { name: "Retry", exact: true });
  await expect(retry).toHaveCount(1);
  await retry.click();
  await expect(gitLabMatch).toBeVisible({ timeout: 15_000 });
  await expect(gitLabError).toHaveCount(0);
  await expect(results.getByText("No repositories found.")).toHaveCount(0);
  // One failed search and one Retry search: status refreshes must not resend it.
  expect(gitLabSearches).toBe(2);
}
