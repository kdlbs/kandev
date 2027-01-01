import type { Page } from "@playwright/test";
import { expect, test } from "./native-workflow-usage-fixture";
import { SessionPage } from "../../pages/session-page";
import {
  addTurnWithoutUsage,
  removeUsageCosts,
  scrolledHeaderInsets,
  seedWorkflowUsageTask,
} from "./workflow-usage-helpers";

async function openWorkflowTab(page: Page) {
  const trigger = page.locator("[data-testid='conversation-usage-trigger']:visible");
  await expect(trigger).toBeVisible({ timeout: 15_000 });
  await trigger.press("Enter");
  const popover = page.getByTestId("conversation-usage-popover");
  await popover.getByRole("tab", { name: "Conversation" }).focus();
  await page.keyboard.press("ArrowRight");
  await expect(popover.getByTestId("workflow-usage-summary")).toBeVisible();
  return popover;
}

test("shows both visits, keeps them across sessions and follows a step move", async ({
  testPage,
  apiClient,
  seedData,
  backend,
  prCapture,
}) => {
  test.setTimeout(90_000);
  const task = await seedWorkflowUsageTask(
    apiClient,
    seedData,
    backend,
    testPage,
    "Workflow usage",
  );

  const popover = await openWorkflowTab(testPage);
  const totals = popover.getByTestId("workflow-usage-totals");
  await expect(totals).toContainText("$4.50");
  await expect(totals).toContainText("4.8K");
  await expect(popover.getByTestId("usage-activity")).toHaveText("Waiting for you");
  const implement = popover.locator(`[data-step-key="${task.steps.implement}"]`);
  await expect(implement).toContainText("2 visits");
  await expect(implement).toContainText("Now");

  const split = popover.getByTestId("workflow-usage-split");
  await split.getByRole("img", { name: /^Implement/ }).hover();
  await expect(testPage.getByRole("tooltip", { name: "Implement $3.50, 78%" })).toBeVisible();
  await prCapture.screenshot("workflow-usage-hover");
  await split.getByRole("img", { name: /^Analysis/ }).focus();
  await expect(testPage.getByRole("tooltip", { name: "Analysis $1.00, 22%" })).toBeVisible();
  const stepColor = () =>
    split.getByRole("img", { name: /^Implement/ }).evaluate((part) => {
      return getComputedStyle(part).backgroundColor;
    });
  const costColor = await stepColor();
  await totals.getByRole("radio", { name: /Turns/ }).click();
  await expect(split).toContainText("Turns by step");
  await expect(implement).toContainText("75%");
  expect(await stepColor()).toBe(costColor);
  await totals.getByRole("radio", { name: /Est\. cost/ }).click();

  await implement.getByRole("button").first().press("Enter");
  await expect(implement.getByTestId("workflow-usage-visit")).toHaveCount(2);
  await expect(implement).toContainText("30s agent time, returned");
  await implement.getByTestId("workflow-usage-visit").first().getByRole("button").press("Enter");
  await expect(implement.getByTestId("workflow-usage-visit-details")).toContainText("mock-model");
  await prCapture.screenshot("workflow-usage-expanded");
  // @covers AC-COSTS-STEP-USAGE-003.1
  expect(await scrolledHeaderInsets(popover)).toEqual({
    scrolled: true,
    top: 0,
    left: 0,
    right: 0,
  });
  await prCapture.screenshot("workflow-usage-scrolled");
  await popover.getByRole("button", { name: "Close", exact: true }).click();
  await expect(popover).toBeHidden();

  const second = await apiClient.seedTaskSession(task.taskId, {
    state: "WAITING_FOR_INPUT",
    sessionId: `secondary-${task.taskId}`,
    repositoryId: seedData.repositoryId,
    agentProfileId: seedData.agentProfileId,
  });
  const session = new SessionPage(testPage);
  await session.sessionTabBySessionId(second.session_id).click();
  await expect(session.activeChat()).toHaveAttribute("data-session-id", second.session_id);
  const after = await openWorkflowTab(testPage);
  await expect(after.getByTestId("workflow-usage-totals")).toContainText("$4.50");

  await apiClient.moveTask(task.taskId, task.workflowId, task.steps.review);
  const review = after.locator(`[data-step-key="${task.steps.review}"]`);
  await expect(review).toContainText("Now");
  await expect(after.locator(`[data-step-key="${task.steps.implement}"]`)).not.toContainText("Now");
  await prCapture.screenshot("workflow-usage-desktop", {
    caption: "Usage by workflow step in the desktop popover",
  });
});

test("refreshes after a reconnect and keeps values when a refresh fails", async ({
  testPage,
  apiClient,
  seedData,
  backend,
  prCapture,
}) => {
  test.setTimeout(90_000);
  let dropSocket = () => {};
  await testPage.routeWebSocket(/\/ws$/, (socket) => {
    socket.connectToServer();
    dropSocket = () => void socket.close();
  });
  const task = await seedWorkflowUsageTask(
    apiClient,
    seedData,
    backend,
    testPage,
    "Workflow usage refresh",
  );
  const popover = await openWorkflowTab(testPage);
  const totals = popover.getByTestId("workflow-usage-totals");
  await expect(totals).toContainText("Turns4");

  addTurnWithoutUsage(backend, task);
  dropSocket();
  await expect(totals).toContainText("Turns5", { timeout: 30_000 });

  const url = `**/api/v1/tasks/${task.taskId}/usage/workflow`;
  await testPage.route(url, (route) => route.fulfill({ status: 503, json: { error: "down" } }));
  await apiClient.moveTask(task.taskId, task.workflowId, task.steps.review);
  await expect(popover.getByRole("alert")).toBeVisible();
  await expect(totals).toContainText("$4.50");
  await prCapture.screenshot("workflow-usage-failed");
  await testPage.unroute(url);
  await popover.getByRole("alert").getByRole("button").click();
  await expect(popover.getByRole("alert")).toBeHidden();
  await expect(popover.locator(`[data-step-key="${task.steps.review}"]`)).toContainText("Now");
});

test("agent time stands still while the task waits, and a step may have no work", async ({
  testPage,
  apiClient,
  seedData,
  backend,
  prCapture,
}) => {
  test.setTimeout(90_000);
  const task = await seedWorkflowUsageTask(
    apiClient,
    seedData,
    backend,
    testPage,
    "Workflow usage while waiting",
  );
  removeUsageCosts(backend, task);
  await testPage.clock.install();
  await testPage.reload();
  const popover = await openWorkflowTab(testPage);
  const time = popover.getByTestId("workflow-usage-totals").getByRole("radio", {
    name: /Agent time/,
  });
  await expect(time).toBeChecked();
  await expect(popover.getByTestId("usage-activity")).toHaveText("Waiting for you");
  await expect(popover.locator(`[data-step-key="${task.steps.implement}"]`)).toContainText(
    "Now, paused",
  );
  await expect(popover.locator(`[data-step-key="${task.steps.review}"]`)).toContainText(
    "No agent work yet",
  );
  await expect(time).toHaveText("Agent time2m");
  const before = await popover.getByTestId("workflow-usage-summary").innerText();
  await testPage.clock.runFor(10_000);
  expect(await popover.getByTestId("workflow-usage-summary").innerText()).toBe(before);
  await prCapture.screenshot("workflow-usage-waiting");

  const idle = await apiClient.createTask(seedData.workspaceId, "Workflow usage before a turn", {
    workflow_id: task.workflowId,
    workflow_step_id: task.steps.analysis,
    repository_ids: [seedData.repositoryId],
  });
  await apiClient.seedTaskSession(idle.id, {
    state: "WAITING_FOR_INPUT",
    sessionId: `idle-${idle.id}`,
    repositoryId: seedData.repositoryId,
    agentProfileId: seedData.agentProfileId,
  });
  await testPage.goto(`/t/${idle.id}`);
  await new SessionPage(testPage).waitForLoad();
  const empty = (await openWorkflowTab(testPage)).getByTestId("workflow-usage-empty");
  await expect(empty).toContainText("No agent work yet");
  await prCapture.screenshot("workflow-usage-empty");
});
