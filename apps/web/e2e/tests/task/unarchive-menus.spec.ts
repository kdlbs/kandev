import { expect, test } from "../../fixtures/test-base";
import { SessionPage } from "../../pages/session-page";
import {
  seedActiveConversation,
  selectArchivedSidebarView,
} from "./archived-task-navigation-helpers";

test("desktop unarchives from the sidebar without moving the open conversation", async ({
  testPage,
  apiClient,
  seedData,
  prCapture,
}) => {
  const active = await seedActiveConversation(
    apiClient,
    seedData,
    `Unarchive menu open task ${Date.now()}`,
    "open conversation remains after list unarchive",
  );
  const archived = await apiClient.createTask(seedData.workspaceId, "Archived row menu target", {
    workflow_id: seedData.workflowId,
    workflow_step_id: seedData.startStepId,
  });
  await apiClient.archiveTask(archived.id);

  await testPage.goto(`/t/${active.id}`);
  const session = new SessionPage(testPage);
  await session.waitForLoad();
  await expect(session.activeChat().getByText(active.response).last()).toBeVisible({
    timeout: 30_000,
  });
  const startingUrl = testPage.url();
  await selectArchivedSidebarView(testPage);

  const row = session.sidebar.getByTestId("sidebar-task-item").filter({ hasText: archived.title });
  await expect(row).toBeVisible({ timeout: 20_000 });

  let releaseRequest: (() => void) | undefined;
  let startRequest: (() => void) | undefined;
  const heldRequest = new Promise<void>((resolve) => {
    releaseRequest = resolve;
  });
  const requestStarted = new Promise<void>((resolve) => {
    startRequest = resolve;
  });
  let requestCount = 0;
  await testPage.route(`**/api/v1/tasks/${archived.id}/unarchive`, async (route) => {
    requestCount += 1;
    startRequest?.();
    await heldRequest;
    await route.continue();
  });

  try {
    await row.click({ button: "right" });
    const menu = testPage.locator('[data-slot="context-menu-content"][data-state="open"]').last();
    const unarchive = menu.getByTestId("task-context-unarchive");
    await expect(unarchive).toBeVisible();
    await prCapture.screenshot("desktop-sidebar-unarchive-menu", {
      locator: menu,
      caption: "Archived sidebar actions place Unarchive directly before Delete.",
    });
    const responsePromise = testPage.waitForResponse((response) =>
      response.url().endsWith(`/api/v1/tasks/${archived.id}/unarchive`),
    );
    await unarchive.click();
    await requestStarted;

    await row.click({ button: "right" });
    const pendingUnarchive = testPage
      .locator('[data-slot="context-menu-content"][data-state="open"]')
      .last()
      .getByTestId("task-context-unarchive");
    await expect(pendingUnarchive).toBeDisabled();
    await pendingUnarchive.click({ force: true });
    await expect.poll(() => requestCount).toBe(1);

    releaseRequest?.();
    await responsePromise;
    await expect(row).toHaveCount(0, { timeout: 20_000 });
    await expect(testPage).toHaveURL(startingUrl);
    await expect(session.activeChat().getByText(active.response).last()).toBeVisible();
  } finally {
    releaseRequest?.();
  }
});

test("desktop detail menu unarchives in place", async ({
  testPage,
  apiClient,
  seedData,
  prCapture,
}) => {
  const task = await apiClient.createTask(seedData.workspaceId, "Archived detail menu target", {
    workflow_id: seedData.workflowId,
    workflow_step_id: seedData.startStepId,
  });
  await apiClient.archiveTask(task.id);

  await testPage.goto(`/t/${task.id}`);
  const session = new SessionPage(testPage);
  await session.waitForLoad();
  const startingUrl = testPage.url();
  const menuButton = testPage.getByTestId("task-topbar-actions-menu");
  await menuButton.click();

  const menu = testPage.locator('[data-slot="dropdown-menu-content"][data-state="open"]').last();
  const unarchive = menu.getByTestId("task-action-unarchive");
  const deleteItem = menu.getByRole("menuitem", { name: "Delete", exact: true });
  await expect(unarchive).toBeVisible();
  const menuItemLabels = (await menu.getByRole("menuitem").allTextContents()).map((label) =>
    label.trim(),
  );
  const unarchiveIndex = menuItemLabels.findIndex((label) => label === "Unarchive");
  expect(unarchiveIndex).toBeGreaterThanOrEqual(0);
  expect(menuItemLabels[unarchiveIndex + 1]).toBe("Delete");
  const unarchiveBox = await unarchive.boundingBox();
  const deleteBox = await deleteItem.boundingBox();
  expect(unarchiveBox).not.toBeNull();
  expect(deleteBox).not.toBeNull();
  expect(unarchiveBox!.y).toBeLessThan(deleteBox!.y);
  await prCapture.screenshot("desktop-detail-unarchive-menu", {
    locator: menu,
    caption: "Archived detail actions place Unarchive immediately above Delete.",
  });

  const responsePromise = testPage.waitForResponse((response) =>
    response.url().endsWith(`/api/v1/tasks/${task.id}/unarchive`),
  );
  await unarchive.click();
  await responsePromise;
  await expect(testPage.getByTestId("task-unarchive-button")).toHaveCount(0);
  await expect(testPage).toHaveURL(startingUrl);
});

test("desktop sidebar refreshes the open task after unarchive", async ({
  testPage,
  apiClient,
  seedData,
}) => {
  const task = await apiClient.createTask(seedData.workspaceId, "Open archived sidebar target", {
    workflow_id: seedData.workflowId,
    workflow_step_id: seedData.startStepId,
  });
  await apiClient.archiveTask(task.id);

  await testPage.goto(`/t/${task.id}`);
  const session = new SessionPage(testPage);
  await session.waitForLoad();
  await expect(testPage.getByTestId("task-unarchive-button")).toBeVisible();
  const startingUrl = testPage.url();
  await selectArchivedSidebarView(testPage);

  const row = session.sidebar.getByTestId("sidebar-task-item").filter({ hasText: task.title });
  await expect(row).toBeVisible({ timeout: 20_000 });
  await row.click({ button: "right" });
  const menu = testPage.locator('[data-slot="context-menu-content"][data-state="open"]').last();
  const responsePromise = testPage.waitForResponse((response) =>
    response.url().endsWith(`/api/v1/tasks/${task.id}/unarchive`),
  );
  await menu.getByTestId("task-context-unarchive").click();
  await responsePromise;

  await expect(testPage.getByTestId("task-unarchive-button")).toHaveCount(0, { timeout: 20_000 });
  await expect(testPage).toHaveURL(startingUrl);
});
