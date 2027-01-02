import { expect, test } from "../../fixtures/test-base";
import { openPhoneTaskSwitcher } from "../../helpers/phone-task-navigation";
import { assertNoDocumentHorizontalOverflow } from "../../helpers/layout-assertions";
import { SessionPage } from "../../pages/session-page";
import {
  seedActiveConversation,
  selectArchivedSidebarView,
} from "./archived-task-navigation-helpers";

async function expectPhoneUnarchiveItem(page: import("@playwright/test").Page) {
  const actionSheet = page.getByTestId("sidebar-task-action-sheet");
  const unarchive = actionSheet.getByTestId("task-context-unarchive");
  await expect(unarchive).toBeVisible();
  const box = await unarchive.boundingBox();
  expect(box).not.toBeNull();
  expect(box!.height).toBeGreaterThanOrEqual(44);
  return { actionSheet, unarchive };
}

test("phone Tasks page unarchives from the row action sheet and keeps the list open", async ({
  testPage,
  apiClient,
  seedData,
  prCapture,
}) => {
  const task = await apiClient.createTask(seedData.workspaceId, "Phone Tasks unarchive target", {
    workflow_id: seedData.workflowId,
    workflow_step_id: seedData.startStepId,
  });
  await apiClient.archiveTask(task.id);
  await testPage.goto(`/tasks?workspace=${seedData.workspaceId}&archive=archived`);

  const list = testPage.getByTestId("mobile-tasks-list-scroll");
  const row = list.getByTestId("sidebar-task-item").filter({ hasText: task.title });
  await expect(row).toBeVisible({ timeout: 20_000 });
  const startingUrl = testPage.url();
  await row.getByRole("button", { name: "Task actions" }).tap();
  const { actionSheet, unarchive } = await expectPhoneUnarchiveItem(testPage);
  await prCapture.screenshot("phone-tasks-unarchive-action-sheet", {
    locator: actionSheet,
    caption: "The phone Tasks action sheet keeps Unarchive directly above Delete.",
  });

  const responsePromise = testPage.waitForResponse((response) =>
    response.url().endsWith(`/api/v1/tasks/${task.id}/unarchive`),
  );
  await unarchive.tap();
  await responsePromise;
  await expect(actionSheet).toBeHidden();
  await expect(row).toHaveCount(0, { timeout: 20_000 });
  await expect(testPage).toHaveURL(startingUrl);
  await assertNoDocumentHorizontalOverflow(testPage, "phone Tasks page unarchive");
});

test("phone task switcher unarchives without closing the list or conversation", async ({
  testPage,
  apiClient,
  seedData,
  prCapture,
}) => {
  const active = await seedActiveConversation(
    apiClient,
    seedData,
    `Phone switcher open task ${Date.now()}`,
    "open phone conversation remains after list unarchive",
  );
  const archived = await apiClient.createTask(seedData.workspaceId, "Phone switcher archived row", {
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
  await openPhoneTaskSwitcher(testPage);
  const taskSwitcher = testPage.getByRole("dialog", { name: "Tasks", exact: true });
  await selectArchivedSidebarView(testPage);

  const row = taskSwitcher.getByTestId("sidebar-task-item").filter({ hasText: archived.title });
  await expect(row).toBeVisible({ timeout: 20_000 });
  await row.getByRole("button", { name: "Task actions" }).tap();
  const { actionSheet, unarchive } = await expectPhoneUnarchiveItem(testPage);
  await prCapture.screenshot("phone-switcher-unarchive-action-sheet", {
    locator: actionSheet,
    caption: "The phone task switcher action sheet keeps Unarchive directly above Delete.",
  });
  const responsePromise = testPage.waitForResponse((response) =>
    response.url().endsWith(`/api/v1/tasks/${archived.id}/unarchive`),
  );
  await unarchive.tap();
  await responsePromise;

  await expect(actionSheet).toBeHidden();
  await expect(taskSwitcher).toBeVisible();
  await expect(row).toHaveCount(0, { timeout: 20_000 });
  await expect(testPage).toHaveURL(startingUrl);
  await expect(session.activeChat().getByText(active.response).last()).toBeVisible();
  await assertNoDocumentHorizontalOverflow(testPage, "phone task switcher unarchive");
});

test("phone task switcher refreshes the open task after unarchive", async ({
  testPage,
  apiClient,
  seedData,
}) => {
  const task = await apiClient.createTask(seedData.workspaceId, "Phone open archived target", {
    workflow_id: seedData.workflowId,
    workflow_step_id: seedData.startStepId,
  });
  await apiClient.archiveTask(task.id);

  await testPage.goto(`/t/${task.id}`);
  const session = new SessionPage(testPage);
  await session.waitForLoad();
  await expect(testPage.getByTestId("task-unarchive-button")).toBeVisible();
  const startingUrl = testPage.url();
  await openPhoneTaskSwitcher(testPage);
  const taskSwitcher = testPage.getByRole("dialog", { name: "Tasks", exact: true });
  await selectArchivedSidebarView(testPage);

  const row = taskSwitcher.getByTestId("sidebar-task-item").filter({ hasText: task.title });
  await expect(row).toBeVisible({ timeout: 20_000 });
  await row.getByRole("button", { name: "Task actions" }).tap();
  const { actionSheet, unarchive } = await expectPhoneUnarchiveItem(testPage);
  const responsePromise = testPage.waitForResponse((response) =>
    response.url().endsWith(`/api/v1/tasks/${task.id}/unarchive`),
  );
  await unarchive.tap();
  await responsePromise;

  await expect(actionSheet).toBeHidden();
  await expect(testPage.getByTestId("task-unarchive-button")).toHaveCount(0, { timeout: 20_000 });
  await expect(testPage).toHaveURL(startingUrl);
  await expect(taskSwitcher).toBeVisible();
});
