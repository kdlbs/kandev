import { expect, type Page } from "@playwright/test";
import { test as base } from "../fixtures/test-base";
import type { ApiClient } from "./api-client";
import { openTaskRepositoryPicker } from "./task-repository-picker";
import { KanbanPage } from "../pages/kanban-page";
import { MobileKanbanPage } from "../pages/mobile-kanban-page";

export const test = base.extend<{ orderApi: ApiClient }>({
  orderApi: async ({ apiClient }, use) => {
    const { settings } = await apiClient.getUserSettings();
    try {
      await use(apiClient);
    } finally {
      await apiClient.saveUserSettings({
        repository_picker_sort: settings.repository_picker_sort ?? "recent",
      });
    }
  },
});

export async function checkRepositorySetting(page: Page, api: ApiClient, mobile: boolean) {
  const path = "/settings/preferences/task-behavior";
  await api.saveUserSettings({ repository_picker_sort: "recent" });
  await page.goto(mobile ? "/settings" : path);
  if (!mobile) await page.getByRole("tab", { name: "Conversation", exact: true }).click();
  const nav = page.getByTestId(mobile ? "settings-index" : "app-sidebar-settings-mode");
  await nav.getByRole("searchbox", { name: "Search settings" }).fill("repo sort");
  await nav
    .getByTestId("settings-search-results")
    .getByRole("link")
    .filter({ hasText: "Repository order" })
    .click();
  const select = page.locator("#repository-order");
  await expect(select).toHaveText("Most recently used");
  await select.scrollIntoViewIfNeeded();
  const bar = page.getByTestId("settings-floating-save");
  await select.click();
  await expect(page.getByRole("option", { name: "Alphabetical" })).toBeVisible();
  await page.getByRole("option", { name: "Most used", exact: true }).click();
  await bar.getByRole("button", { name: "Reset", exact: true }).click();
  await expect(select).toHaveText("Most recently used");
  const observer = await page.context().newPage();
  await observer.goto(path);
  const observed = observer.locator("#repository-order");
  await expect(observed).toHaveText("Most recently used");
  const save = bar.getByRole("button", { name: "Save changes" });
  const baseline = (await api.getUserSettings()).settings;
  const patches: unknown[] = [];
  await page.route("**/api/v1/user/settings", async (route) => {
    if (
      route.request().method() === "PATCH" &&
      route.request().postDataJSON().repository_picker_sort
    ) {
      patches.push(route.request().postDataJSON());
      if (patches.length === 1) return route.fulfill({ status: 500, body: "{}" });
      if (patches.length === 2) {
        return route.fulfill({
          json: { settings: { ...baseline, repository_picker_sort: undefined } },
        });
      }
    }
    await route.continue();
  });
  try {
    await select.click();
    await page.getByRole("option", { name: "Alphabetical" }).click();
    await page.getByRole("tab", { name: "Conversation", exact: true }).click();
    await save.click();
    await expect(select).toBeVisible();
    await expect(select).toHaveText("Alphabetical");
    expect((await api.getUserSettings()).settings.repository_picker_sort).toBe("recent");
    await expect(observed).toHaveText("Most recently used");
    const retry = bar.getByRole("button", { name: "Retry save" });
    const unconfirmed = page.waitForResponse(
      (response) =>
        response.request().method() === "PATCH" && response.url().endsWith("/user/settings"),
    );
    await retry.click();
    await unconfirmed;
    await expect(retry).toBeEnabled();
    await expect(select).toHaveText("Alphabetical");
    await retry.click();
    await expect(bar).toBeHidden();
    await page.reload();
    await expect(select).toHaveText("Alphabetical");
    expect((await api.getUserSettings()).settings.repository_picker_sort).toBe("alphabetical");
    await expect(observed).toHaveText("Alphabetical");
    await select.click();
    await page.getByRole("option", { name: "Most used", exact: true }).click();
    await save.click();
    await expect(bar).toBeHidden();
    expect((await api.getUserSettings()).settings.repository_picker_sort).toBe("frequent");
    await expect(observed).toHaveText("Most used");
    expect(patches).toEqual(
      ["alphabetical", "alphabetical", "alphabetical", "frequent"].map(
        (repository_picker_sort) => ({
          repository_picker_sort,
        }),
      ),
    );
  } finally {
    await observer.close();
  }
}

async function openPicker(page: Page, mobile: boolean) {
  if (mobile) {
    const board = new MobileKanbanPage(page);
    await board.goto();
    await board.mobileFab.tap();
  } else {
    const board = new KanbanPage(page);
    await board.goto();
    await board.createTaskButton.first().click();
  }
  await openTaskRepositoryPicker(page, { mobile });
}

export async function choosePickerOrder(
  page: Page,
  mobile: boolean,
  choice: string,
  saved = "Most recently used",
) {
  const button = page.getByRole("button", { name: "Repository order", exact: true });
  await expect(button).toBeVisible();
  const current = await button.getAttribute("aria-description");
  if (mobile) await button.tap({ timeout: 5000 });
  else await button.press("Enter");
  const items = page.getByRole("menuitemradio");
  await expect(items).toHaveCount(3);
  await expect(page.getByRole("menuitemradio", { checked: true })).toContainText(current!);
  await expect(items.filter({ hasText: saved })).toContainText("Default");
  const target = items.filter({ hasText: choice });
  if (mobile) await target.tap({ timeout: 5000 });
  else {
    await page.keyboard.press(choice === "Alphabetical" ? "End" : "Home");
    if (choice === "Most used") await page.keyboard.press("ArrowDown");
    await expect(target).toBeFocused();
    await page.keyboard.press("Enter");
  }
  await expect(items).toHaveCount(0);
  await expect(button).toHaveAccessibleDescription(choice);
}

export async function checkRepositoryOrder(
  page: Page,
  api: ApiClient,
  seed: { workspaceId: string; workflowId: string; startStepId: string },
  localId: string,
  mobile: boolean,
) {
  const workspace = seed.workspaceId;
  await api.mockGitHubAddRepos("mock-user", [
    {
      owner: "mock-user",
      name: "site-rank-web",
      full_name: "mock-user/site-rank-web",
      private: false,
    },
    ...Array.from({ length: 14 }, (_, index) => ({
      owner: "mock-user",
      name: "sample-" + index,
      full_name: "mock-user/sample-" + index,
      private: false,
    })),
  ]);
  const name = "site-rank-web";
  await api.mockGitHubAddBranches("mock-user", name, [{ name: "main" }]);
  const remote = "mock-user/" + name;
  const registered = await api.rawRequest(
    "POST",
    `/api/v1/workspaces/${workspace}/repositories/remote`,
    {
      remote_url: "https://github.com/" + remote,
      provider: "github",
      provider_host: "https://github.com",
      provider_repo_id: "github.com/" + remote,
      provider_owner: "mock-user",
      provider_name: name,
      default_branch: "main",
    },
  );
  expect(registered.ok).toBe(true);
  const { id } = (await registered.json()) as { id: string };
  for (const [index, repo] of [localId, localId, localId, id].entries()) {
    await api.createTask(workspace, "Saved task " + index, {
      workflow_id: seed.workflowId,
      workflow_step_id: seed.startStepId,
      repository_ids: [repo],
    });
  }
  const rows = page
    .getByTestId("task-repository-picker-results")
    .getByRole("button")
    .filter({ hasText: /rank/i });
  const input = page.getByTestId("task-repository-picker-input");
  const local = "Core Rank";
  let reads = 0;
  page.on("request", (request) => {
    if (request.url().endsWith("/repositories/usage")) reads++;
  });
  for (const mode of ["recent", "frequent", "alphabetical"] as const) {
    await api.saveUserSettings({ repository_picker_sort: mode });
    const baseline = reads;
    await openPicker(page, mobile);
    const unused = "Admin Rank";
    const expected = {
      recent: [remote, local, unused],
      frequent: [local, remote, unused],
      alphabetical: [unused, local, remote],
    }[mode];
    await expect(rows).toHaveText(
      expected.map((label) => new RegExp(label)),
      { timeout: 15000 },
    );
    if (mode === "recent" && mobile) {
      const last = page.getByTestId("task-repository-picker-results").getByRole("button").last();
      await last.scrollIntoViewIfNeeded();
      await expect(last).toBeInViewport();
    }
    await input.fill("rank");
    await expect(rows).toHaveText(expected.map((label) => new RegExp(label)));
    if (mode === "recent" && mobile) {
      const viewport = page.viewportSize()!;
      await page.setViewportSize({ ...viewport, height: 500 });
      await expect(input).toBeInViewport({ ratio: 0.95 });
      await expect(rows.first()).toBeInViewport();
      await page.setViewportSize(viewport);
    }
    const source = page.getByTestId("task-repository-source-filter");
    await source.selectOption("local");
    await expect(rows).toHaveCount(2);
    await source.selectOption("");
    if (mode === "recent") {
      await choosePickerOrder(page, mobile, "Most used");
      await expect(rows.first()).toContainText(local);
      await source.selectOption("local");
      await expect(rows.first()).toContainText(local);
      await source.selectOption("");
      await page.getByTestId("task-repository-picker-refresh").click();
      await expect(input).toHaveValue("rank");
      await expect(rows.first()).toContainText(local);
      await choosePickerOrder(page, mobile, "Alphabetical");
      await expect(rows.first()).toContainText(unused);
      expect((await api.getUserSettings()).settings.repository_picker_sort).toBe("recent");
      await page.keyboard.press("Escape");
      await expect(input).toBeHidden();
      await openTaskRepositoryPicker(page, { mobile });
      await expect(rows.first()).toContainText(remote);
    }
    await input.clear();
    await expect(rows).toHaveText(expected.map((label) => new RegExp(label)));
    if (mode === "alphabetical") expect(reads).toBe(baseline);
    await page.goto("about:blank");
  }
  await api.saveUserSettings({ repository_picker_sort: "frequent" });
  await checkRecovery(page, mobile, remote);
}

async function checkRecovery(page: Page, mobile: boolean, remote: string) {
  const delayed = Promise.withResolvers<void>();
  await page.route(
    "**/repositories/usage",
    async (route) => {
      await delayed.promise;
      await route.fulfill({ status: 503, body: "{}" });
    },
    { times: 1 },
  );
  await openPicker(page, mobile);
  const input = page.getByTestId("task-repository-picker-input");
  await input.fill("rank");
  const rows = page.getByTestId("task-repository-picker-results").getByRole("button");
  await expect(rows).toHaveCount(3);
  const failed = page.waitForResponse(
    (response) => response.url().endsWith("/repositories/usage") && response.status() === 503,
  );
  delayed.resolve();
  await failed;
  await expect(rows.first()).toContainText(remote);
  await input.fill("no-result-here");
  await expect(rows).toHaveCount(0);
  await input.fill("rank");
  const retry = Promise.withResolvers<void>();
  await page.route(
    "**/repositories/usage",
    async (route) => {
      await retry.promise;
      await route.continue();
    },
    { times: 1 },
  );
  await page.getByTestId("task-repository-picker-refresh").click();
  const local = rows.filter({ hasText: "Core Rank" });
  try {
    if (!mobile) {
      await expect(rows.first()).toContainText(remote);
      await input.press("ArrowDown");
      await page.keyboard.press("ArrowDown");
      await expect(local).toBeFocused();
    }
  } finally {
    retry.resolve();
  }
  await expect(rows.first()).toContainText("Core Rank");
  await expect(input).toHaveValue("rank");
  if (mobile) await rows.first().tap();
  else {
    await expect(local).toBeFocused();
    await page.keyboard.press("Enter");
  }
  await expect(input).toBeHidden();
}

export async function expectAttachmentUsage(api: ApiClient, workspace: string, id: string) {
  const response = await api.rawRequest(
    "GET",
    `/api/v1/workspaces/${workspace}/repositories/usage`,
  );
  expect(response.ok).toBe(true);
  const { usage } = (await response.json()) as {
    usage: { repository_id: string; task_count: number }[];
  };
  expect(usage).toContainEqual(expect.objectContaining({ repository_id: id, task_count: 3 }));
}
