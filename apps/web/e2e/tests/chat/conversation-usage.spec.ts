import { expect, test } from "../../fixtures/test-base";
import { waitForFiniteAnimations } from "../../helpers/pr-capture";
import { SessionPage } from "../../pages/session-page";
import { openConversationUsageTask } from "./conversation-usage-helpers";

test("shows turn and session usage in the desktop popover", async ({
  testPage,
  apiClient,
  seedData,
  prCapture,
}) => {
  test.setTimeout(60_000);
  await openConversationUsageTask(testPage, apiClient, seedData, "Conversation usage details");

  const statusBar = testPage.getByTestId("chat-status-bar");
  const trigger = statusBar.getByTestId("conversation-usage-trigger");
  await expect(trigger).toBeVisible({ timeout: 15_000 });
  await expect(testPage.getByTestId("conversation-usage-trigger")).toHaveCount(1);
  await expect(trigger).toHaveAccessibleName("Usage");
  await expect(trigger).toHaveText(/^\$\d+\.\d{2}\+?$/);
  const triggerBox = await trigger.boundingBox();
  expect(triggerBox).not.toBeNull();
  expect(triggerBox!.width).toBeGreaterThan(24);
  expect(triggerBox!.height).toBe(24);
  await expect(trigger).toHaveAttribute("aria-expanded", "false");
  const tooltip = testPage.getByRole("tooltip").filter({ hasText: "Conversation usage" });
  await trigger.focus();
  await expect(tooltip).toContainText("Conversation usage");
  await trigger.press("Enter");
  await expect(trigger).toHaveAttribute("aria-expanded", "true");

  const popover = testPage.getByTestId("conversation-usage-popover");
  await expect(popover).toBeVisible();
  await expect(tooltip).toBeHidden();
  await expect(popover.getByTestId("usage-turn-summary")).toContainText("1,200");
  await expect(popover).toContainText("Estimated cost$1.23");
  await expect(popover).toContainText("From cache60%");
  await popover
    .getByTestId("usage-token-mix")
    .getByRole("img", { name: /^Cached input/ })
    .hover();
  await expect(testPage.getByRole("tooltip", { name: "Cached input 600, 50%" })).toBeVisible();
  const chart = popover.getByTestId("usage-turn-chart").getByRole("img");
  await expect(chart).toHaveCount(12);
  await expect(chart.last()).toHaveAccessibleName("Last turn: 1,200 tokens, $1.23");
  await chart.nth(10).hover();
  await expect(testPage.getByRole("tooltip", { name: "1 turn earlier 900 tokens" })).toBeVisible();
  await prCapture.screenshot("conversation-usage-chart");
  await popover.getByRole("button", { name: "Last turn details" }).click();
  await expect(popover).toContainText("Last response");
  await expect(popover.getByTestId("usage-last-response")).toContainText("80");
  await expect(popover).toBeVisible();
  // Escape closes the topmost layer, so the bar's tooltip has to be gone first.
  await popover.getByRole("button", { name: "Close", exact: true }).hover();
  await expect(testPage.getByRole("tooltip", { name: /Cached input|turn earlier/ })).toHaveCount(0);
  await testPage.keyboard.press("Escape");
  await expect(popover).toBeHidden();
  await expect(trigger).toBeFocused();
  await expect(trigger).toHaveAttribute("aria-expanded", "false");
  await trigger.hover();
  await expect(tooltip).toContainText("Conversation usage");
  await trigger.click();
  await expect(popover).toBeVisible();
  await expect(tooltip).toBeHidden();
  await prCapture.screenshot("conversation-usage-desktop", {
    caption: "Desktop composer status row with the usage entry point",
  });
});

// @covers AC-COSTS-CONVERSATION-USAGE-003.3
test("uses a touch-sized Usage drawer at a narrow fine-pointer viewport", async ({
  testPage,
  apiClient,
  seedData,
}) => {
  test.setTimeout(60_000);
  await openConversationUsageTask(
    testPage,
    apiClient,
    seedData,
    "Narrow window conversation usage",
  );
  await testPage.setViewportSize({ width: 500, height: 900 });

  await expect
    .poll(() => testPage.evaluate(() => window.matchMedia("(pointer: fine)").matches))
    .toBe(true);
  await testPage.getByTestId("app-nav-trigger").click();
  const menu = testPage.getByTestId("app-nav-sheet");
  const trigger = menu.getByTestId("conversation-usage-trigger");
  await expect(trigger).toBeVisible({ timeout: 15_000 });
  await expect(trigger).toHaveAccessibleName("Usage");
  await waitForFiniteAnimations(menu);
  const triggerBox = await trigger.boundingBox();
  expect(triggerBox).not.toBeNull();
  expect(triggerBox!.width).toBeGreaterThanOrEqual(44);
  expect(triggerBox!.height).toBeGreaterThanOrEqual(44);

  await trigger.click();
  const drawer = testPage.getByTestId("conversation-usage-drawer");
  await expect(drawer).toBeVisible();
  await expect(drawer).toContainText("1,200");
  await expect(testPage.getByTestId("conversation-usage-popover")).toHaveCount(0);
});

test("keeps Usage available in the archived transcript banner", async ({
  testPage,
  apiClient,
  seedData,
}) => {
  test.setTimeout(60_000);
  const { taskId } = await openConversationUsageTask(
    testPage,
    apiClient,
    seedData,
    "Archived conversation usage",
  );
  await apiClient.archiveTask(taskId);
  await testPage.goto(`/t/${taskId}`);
  await new SessionPage(testPage).waitForLoad();

  await expect(testPage.getByTestId("task-unarchive-button")).toBeVisible();
  const archivedFooter = testPage.getByTestId("archived-chat-footer");
  const trigger = archivedFooter.getByTestId("conversation-usage-trigger");
  await expect(trigger).toBeVisible();
  await expect(trigger).toHaveAccessibleName("Usage");
  await trigger.click();

  const popover = testPage.getByTestId("conversation-usage-popover");
  await expect(popover).toBeVisible();
  await expect(popover.getByTestId("usage-turn-summary")).toContainText("1,200");
});
