import type { Locator } from "@playwright/test";
import { expect, test } from "../../fixtures/office-fixture";
import { waitForHttp } from "../../helpers/causal-waits";
import { expectControlHeight, expectTouchControl } from "../../helpers/control-sizing";
import { requireBox } from "../../helpers/layout-assertions";

async function expectTaskTitleVisibleInBody(body: Locator, title: Locator) {
  const [bodyBox, titleBox] = await Promise.all([
    requireBox(body, "task detail body"),
    requireBox(title, "task title"),
  ]);
  expect(await body.evaluate((element) => (element as HTMLElement).scrollTop)).toBe(0);
  expect(titleBox.y).toBeGreaterThanOrEqual(bodyBox.y);
  expect(titleBox.y + titleBox.height).toBeLessThanOrEqual(bodyBox.y + bodyBox.height);
}

test("keeps Office Board cards within columns and limits titles to two lines", async ({
  testPage,
  apiClient,
  officeSeed,
}) => {
  const title = "Review private incident access rules across all channels";
  const task = await apiClient.createTask(officeSeed.workspaceId, title, {
    workflow_id: officeSeed.workflowId,
  });

  await testPage.setViewportSize({ width: 1440, height: 950 });
  await testPage.goto("/office/tasks");
  await testPage.getByTestId("task-listing-view-board").click();

  const column = testPage.getByTestId("board-column-todo");
  const card = testPage.getByTestId(`board-card-${task.id}`);
  await expect(card).toBeVisible();
  const [columnBox, cardBox] = await Promise.all([
    requireBox(column, "Office Board column"),
    requireBox(card, "Office Board card"),
  ]);
  expect(cardBox.x).toBeGreaterThanOrEqual(columnBox.x);
  expect(cardBox.x + cardBox.width).toBeLessThanOrEqual(columnBox.x + columnBox.width + 1);

  const cardTitle = card.getByText(title, { exact: true });
  const titleMetrics = await cardTitle.evaluate((element) => {
    const style = window.getComputedStyle(element);
    return {
      height: element.getBoundingClientRect().height,
      lineClamp: style.webkitLineClamp,
    };
  });
  expect(titleMetrics.lineClamp).toBe("2");
  expect(titleMetrics.height).toBeGreaterThan(20);
  expect(titleMetrics.height).toBeLessThanOrEqual(40);
  await expectControlHeight(testPage.getByTestId("office-board-add-task-todo"), 28);
});

test("keeps the Office Board New Task action touch sized on a coarse tablet", async ({
  tabletTestPage,
}) => {
  expect(await tabletTestPage.evaluate(() => matchMedia("(pointer: coarse)").matches)).toBe(true);
  await tabletTestPage.goto("/office/tasks");
  await tabletTestPage.getByTestId("task-listing-view-board").click();

  const addTask = tabletTestPage.getByTestId("office-board-add-task-todo");
  await expect(addTask).toBeVisible();
  await expectTouchControl(addTask, "Office Board New Task action");
});

test("keeps the title visible while a populated Office chat opens at 1024px", async ({
  testPage,
  apiClient,
  officeApi,
  officeSeed,
}) => {
  const title = "Send incident updates to subscribers";
  const comment =
    "The email copy is ready. The remaining check is unsubscribe behavior in mobile mail clients.";
  const task = await apiClient.createTask(officeSeed.workspaceId, title, {
    workflow_id: officeSeed.workflowId,
    description:
      "Send one email when an incident opens and another when it is resolved. Include the affected service, a link to the public status page, and an unsubscribe link.",
  });
  await officeApi.createTaskComment(task.id, comment);
  await testPage.setViewportSize({ width: 1024, height: 810 });

  await testPage.goto(`/office/tasks/${task.id}`);
  const detailBody = testPage.getByTestId("office-task-body-content");
  await expect(detailBody).toContainText(comment);
  await expectTaskTitleVisibleInBody(detailBody, testPage.getByTestId("office-task-title"));

  await testPage.goto("/office/tasks");
  const row = testPage.getByTestId(`office-task-row-${task.id}`);
  await expect(row).toBeVisible();
  await row.locator("[data-office-task-open]").click();
  await expect(testPage).toHaveURL(new RegExp(`/office/tasks\\?peek=${task.id}$`));
  const pane = testPage.getByTestId("office-task-peek-panel");
  const peekBody = pane.getByTestId("office-task-body-content");
  await expect(peekBody).toContainText(comment);
  await expectTaskTitleVisibleInBody(peekBody, pane.getByTestId("office-task-title"));
});

test("keeps task search usable in a 1024px split peek", async ({
  testPage,
  apiClient,
  officeSeed,
}) => {
  const title = "Office split pane searchable task";
  const task = await apiClient.createTask(officeSeed.workspaceId, title, {
    workflow_id: officeSeed.workflowId,
  });

  await testPage.setViewportSize({ width: 1024, height: 810 });
  await testPage.goto("/office/tasks");
  const row = testPage.getByTestId(`office-task-row-${task.id}`);
  await expect(row).toBeVisible();
  await row.locator("[data-office-task-open]").click();
  await expect(testPage).toHaveURL(new RegExp(`/office/tasks\\?peek=${task.id}$`));

  const search = testPage.getByTestId("office-task-search");
  const searchBox = await requireBox(search, "Office split pane task search");
  expect(searchBox.width).toBeGreaterThanOrEqual(140);
  const searchResponse = waitForHttp(
    testPage,
    "GET",
    /\/api\/v1\/office\/workspaces\/[^/]+\/tasks\/search$/,
    { predicate: (response) => new URL(response.url()).searchParams.get("q") === title },
  );
  await search.fill(title);
  await searchResponse;
  await expect(row).toBeVisible();
});
