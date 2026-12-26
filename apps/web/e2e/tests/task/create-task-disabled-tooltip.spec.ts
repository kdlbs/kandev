import { openTaskRepositoryPicker } from "../../helpers/task-repository-picker";
import { test, expect } from "../../fixtures/test-base";
import type { Page } from "@playwright/test";
import { dwell, waitForHttp } from "../../helpers/causal-waits";
import { useRegularMode } from "../../helpers/regular-mode";
import { KanbanPage } from "../../pages/kanban-page";
import { restoreSidebarLayout } from "../../helpers/sidebar-layout";
import { AppSidebarPage } from "../../pages/app-sidebar-page";
import type { ApiClient } from "../../helpers/api-client";

const START_AGENT_TEST_ID = "submit-start-agent";
const WRAPPER_TEST_ID = "submit-start-agent-wrapper";
const START_ENABLED_TIMEOUT = 30_000;

// Exercises the regular task-create dialog (New Task in the sidebar); run with office off.
useRegularMode();

async function withExpandedTaskNavigation(
  testPage: Page,
  apiClient: ApiClient,
  workspaceId: string,
  action: () => Promise<void>,
): Promise<void> {
  const initialLayout = (await apiClient.getUserSettings()).settings.sidebar_layouts_by_workspace?.[
    workspaceId
  ];
  try {
    await new KanbanPage(testPage).goto();
    await new AppSidebarPage(testPage).expandNavigationIfCollapsed();
    await action();
  } finally {
    await restoreSidebarLayout(apiClient, workspaceId, initialLayout);
  }
}

async function ensureSeedRepositorySelected(testPage: Page, repositoryId: string) {
  const repoChipWrapper = testPage.getByTestId("repo-chip").first();
  const repoChip = testPage.getByTestId("repo-chip-trigger").first();
  if ((await repoChipWrapper.getAttribute("data-repository-id")) !== repositoryId) {
    await repoChip.click();
    await testPage.locator(`[cmdk-item][data-value="${repositoryId}"]`).click();
  }
  await expect(repoChipWrapper).toHaveAttribute("data-repository-id", repositoryId);
  await expect(testPage.getByTestId("branch-chip-trigger").first()).toContainText("main", {
    timeout: 10_000,
  });
}

// @covers AC-TASKS-CREATE-DISABLED-REASON-001.1, .2, .3, .4
test.describe("Create task button guidance", () => {
  test("distinguishes a failed lookup from an empty remote and keeps the draft", async ({
    testPage,
    apiClient,
    seedData,
    prCapture,
  }) => {
    await withExpandedTaskNavigation(testPage, apiClient, seedData.workspaceId, async () => {
      const branches = /\/github\/repos\/octo\/notes\/branches(?:\?|$)/;
      await testPage.route(branches, (route) => route.fulfill({ json: { branches: [] } }));
      await testPage.route(
        branches,
        (route) => route.fulfill({ status: 403, json: { error: "Access denied" } }),
        { times: 1 },
      );
      await testPage.getByTestId("create-task-button").first().click();
      const dialog = testPage.getByTestId("create-task-dialog");
      await ensureSeedRepositorySelected(testPage, seedData.repositoryId);
      const title = dialog.getByTestId("task-title-input");
      await title.fill("Compare releases");
      await dialog.getByTestId("task-description-input").fill("Review release notes");
      await openTaskRepositoryPicker(testPage, { mobile: false });
      const input = testPage.getByTestId("task-repository-picker-input");
      await input.fill("https://github.com/octo/notes");
      await input.press("Enter");
      const status = dialog.getByTestId("task-create-dialog-footer").getByRole("status");
      const start = dialog.getByTestId(START_AGENT_TEST_ID);
      const failed = "Could not load branches for octo/notes. Try again.";
      await expect(status).toHaveText(failed);
      await expect(start).toHaveAccessibleDescription(failed);
      await expect(start).toBeDisabled();
      await status.getByRole("button", { name: failed }).press("Enter");
      const retry = dialog.getByRole("button", { name: "Retry remote repository resolution" });
      await expect(retry).toBeFocused();
      await retry.press("Enter");
      const empty = "No branches found for octo/notes. Change or remove this repository.";
      await expect(status).toHaveText(empty);
      await expect(start).toHaveAccessibleDescription(empty);
      await expect(start).toBeDisabled();
      await prCapture.screenshot("branches-empty");
      await status.getByRole("button", { name: empty }).press("Enter");
      await expect(dialog.getByTestId("remote-repo-chip-trigger")).toBeFocused();
      await dialog.getByTestId("remote-chip-remove").click();
      await expect(start).toBeEnabled();
      await expect(status).toBeEmpty();
      await expect(title).toHaveValue("Compare releases");
    });
  });

  test("shows 'Add a task title' when title is empty", async ({
    testPage,
    apiClient,
    seedData,
    prCapture,
  }) => {
    await withExpandedTaskNavigation(testPage, apiClient, seedData.workspaceId, async () => {
      await testPage.getByTestId("create-task-button").first().click();
      const dialog = testPage.getByTestId("create-task-dialog");
      await expect(dialog).toBeVisible();

      const footer = dialog.getByTestId("task-create-dialog-footer");
      await expect(footer.getByRole("status")).toHaveText("Add a task title");
      await expect(
        footer.getByRole("button", { name: "Start Plan Mode" }),
      ).toHaveAccessibleDescription("Add a task title");
      await prCapture.screenshot("empty");

      await testPage.getByTestId("task-description-input").fill("some description");

      const startBtn = testPage.getByTestId(START_AGENT_TEST_ID);
      await expect(startBtn).toBeDisabled();

      await expect(startBtn).toHaveAccessibleDescription("Add a task title");
      await expect(footer.getByRole("status")).toBeVisible();
      await expect(dialog.getByTestId("task-description-input")).toBeFocused();
      await prCapture.screenshot("blocked");
      for (const width of [767, 768, 1280]) {
        await testPage.setViewportSize({ width, height: 900 });
        const reason = footer.getByRole("status");
        await expect(reason).toBeInViewport({ ratio: 1 });
        await expect(startBtn).toHaveAccessibleDescription("Add a task title");
        await expect
          .poll(async () => (await startBtn.boundingBox())?.height)
          .toBe(width < 768 ? 44 : 28);
        if (width >= 768) {
          await expect(footer.getByTestId("submit-start-agent-chevron")).toHaveCSS(
            "height",
            "28px",
          );
        }
      }
    });
  });

  test("tooltip omits any disabled reason once the form is valid", async ({
    testPage,
    apiClient,
    seedData,
    prCapture,
  }) => {
    await withExpandedTaskNavigation(testPage, apiClient, seedData.workspaceId, async () => {
      await testPage.getByTestId("create-task-button").first().click();
      const dialog = testPage.getByTestId("create-task-dialog");
      await expect(dialog).toBeVisible();
      await ensureSeedRepositorySelected(testPage, seedData.repositoryId);

      await testPage.getByTestId("task-title-input").fill("Valid Task");
      await testPage.getByTestId("task-description-input").fill("doing a thing");

      const startBtn = testPage.getByTestId(START_AGENT_TEST_ID);
      await expect(startBtn).toBeEnabled({ timeout: START_ENABLED_TIMEOUT });

      await expect(startBtn).toHaveAccessibleDescription("");
      await expect(dialog.getByTestId("task-create-dialog-footer").getByRole("status")).toBeEmpty();
      await prCapture.screenshot("ready");
      // Hover still shows the keyboard shortcut tooltip, but none of the
      // disabled-reason strings should appear.
      await testPage.getByTestId(WRAPPER_TEST_ID).hover();
      const tooltip = testPage.getByRole("tooltip");
      await expect(tooltip).toBeVisible({ timeout: 5_000 });
      await expect(tooltip).not.toContainText("Add a task title");
      await expect(tooltip).not.toContainText("Select a repository");
      await expect(tooltip).not.toContainText("Select a branch");
      await expect(tooltip).not.toContainText("Select an agent");
    });
  });

  test("shows 'Add a task title' after clearing a previously-filled title", async ({
    testPage,
    apiClient,
    seedData,
    prCapture,
  }) => {
    await withExpandedTaskNavigation(testPage, apiClient, seedData.workspaceId, async () => {
      await testPage.getByTestId("create-task-button").first().click();
      const dialog = testPage.getByTestId("create-task-dialog");
      await expect(dialog).toBeVisible();
      await ensureSeedRepositorySelected(testPage, seedData.repositoryId);

      const titleInput = testPage.getByTestId("task-title-input");
      await titleInput.fill("Temp Title");
      await testPage.getByTestId("task-description-input").fill("description text");

      const startBtn = testPage.getByTestId(START_AGENT_TEST_ID);
      await expect(startBtn).toBeEnabled({ timeout: START_ENABLED_TIMEOUT });

      await titleInput.fill("");
      await expect(startBtn).toBeDisabled();

      await expect(startBtn).toHaveAccessibleDescription("Add a task title");
      await expect(titleInput).toBeFocused();

      const title = `Corrected draft ${Date.now()}`;
      const hold = Promise.withResolvers<void>();
      let attempts = 0;
      await testPage.route("**/api/v1/tasks", async (route) => {
        if (route.request().method() === "POST") {
          attempts++;
          await hold.promise;
        }
        await route.continue();
      });
      try {
        await titleInput.press("ControlOrMeta+Enter");
        await dwell(
          testPage,
          200,
          "negative-assertion",
          "Blocked shortcut must not submit the draft",
        );
        expect(attempts).toBe(0);
        await titleInput.fill(title);
        await expect(startBtn).toBeEnabled();
        const response = waitForHttp(testPage, "POST", /^\/api\/v1\/tasks$/);
        await startBtn.click();
        await expect(startBtn).toBeDisabled();
        await expect(startBtn).toHaveAccessibleDescription("");
        await expect(startBtn).toContainText("Starting");
        await prCapture.screenshot("starting");
        hold.resolve();
        expect((await response).ok()).toBe(true);
        await expect(dialog).toBeHidden();
        await testPage.reload();
        expect(attempts).toBe(1);
        const { tasks } = await apiClient.listTasks(seedData.workspaceId);
        expect(tasks.filter((task) => task.title === title)).toHaveLength(1);
      } finally {
        hold.resolve();
        const { tasks } = await apiClient.listTasks(seedData.workspaceId);
        for (const task of tasks.filter((task) => task.title === title))
          await apiClient.deleteTask(task.id);
      }
    });
  });
});
