import { expect, test } from "../../fixtures/test-base";
import { SessionPage } from "../../pages/session-page";
import {
  assertSubscriptionRetryStates,
  createSubscriptionsTask,
  failSubscriptionReadsUntilRetry,
  openDesktopSubscriptionsPanel,
  stubPopulatedSubscriptions,
} from "./subscriptions-panel-helpers";

// @covers AC-TASKS-AGENT-SUBSCRIPTIONS-005.1, AC-TASKS-AGENT-SUBSCRIPTIONS-005.6
test("desktop subscriptions panel recovers from a read error to the empty state", async ({
  apiClient,
  seedData,
  testPage,
}) => {
  const taskId = await createSubscriptionsTask(
    apiClient,
    seedData,
    "Desktop subscriptions empty state",
  );
  const subscriptionRead = await failSubscriptionReadsUntilRetry(testPage, taskId);
  await testPage.goto(`/t/${taskId}`);
  await new SessionPage(testPage).waitForLoad();
  await openDesktopSubscriptionsPanel(testPage);

  const panel = testPage.getByTestId("subscriptions-panel");
  await expect(panel.getByTestId("subscriptions-error")).toContainText(
    "Couldn't load subscriptions.",
  );
  await testPage.screenshot({
    path: test.info().outputPath("subscriptions-desktop-error.png"),
  });

  subscriptionRead.allowRetry();
  await panel.getByTestId("subscriptions-retry").click();
  await expect(panel).toContainText(
    "No agent in this task is watching anything. Agents create subscriptions with the subscribe tool.",
  );
  expect(subscriptionRead.readCount()).toBeGreaterThanOrEqual(2);
  await testPage.screenshot({
    path: test.info().outputPath("subscriptions-desktop-empty.png"),
  });
});

test("desktop subscriptions panel removes a populated row into history", async ({
  apiClient,
  seedData,
  testPage,
  prCapture,
}) => {
  const taskId = await createSubscriptionsTask(
    apiClient,
    seedData,
    "Desktop subscriptions populated state",
  );
  const subscription = await stubPopulatedSubscriptions(testPage, taskId);
  await testPage.goto(`/t/${taskId}`);
  await new SessionPage(testPage).waitForLoad();
  await openDesktopSubscriptionsPanel(testPage);

  const panel = testPage.getByTestId("subscriptions-panel");
  const row = panel.getByTestId(`subscription-row-${subscription.subscriptionId}`);
  await expect(row).toBeVisible();
  await expect(row).toContainText("Worker session");
  await expect(row).toContainText("Observing");
  await expect(panel.getByTestId("subscription-row-fixture-watching-wait")).toContainText(
    "Waiting",
  );
  await panel.screenshot({ path: test.info().outputPath("desktop-watching-modes.png") });
  await panel.getByTestId("subscriptions-tab-watched-by").click();
  await expect(panel.getByTestId("subscription-row-fixture-watched-observe")).toContainText(
    "Observing",
  );
  await expect(panel.getByTestId("subscription-row-fixture-waiting-subscription")).toContainText(
    "Waiting",
  );
  await panel.screenshot({ path: test.info().outputPath("desktop-watched-by-modes.png") });
  await panel.getByTestId("subscriptions-tab-watching").click();
  await testPage.reload();
  await new SessionPage(testPage).waitForLoad();
  await openDesktopSubscriptionsPanel(testPage);
  await expect(panel.getByTestId(`subscription-row-${subscription.subscriptionId}`)).toContainText(
    "Observing",
  );
  await assertSubscriptionRetryStates(
    panel,
    subscription,
    async () => {
      await testPage.reload();
      await new SessionPage(testPage).waitForLoad();
      await openDesktopSubscriptionsPanel(testPage);
    },
    "desktop",
    test.info(),
  );
  const tabList = panel.getByRole("tablist");
  const tabListBox = await tabList.boundingBox();
  expect(tabListBox).not.toBeNull();
  for (const id of [
    "subscriptions-tab-watching",
    "subscriptions-tab-watched-by",
    "subscriptions-tab-history",
  ]) {
    const tabBox = await panel.getByTestId(id).boundingBox();
    expect(tabBox, `${id} should stay within the tab-list divider`).not.toBeNull();
    expect(tabListBox!.y + tabListBox!.height + 0.5).toBeGreaterThanOrEqual(
      tabBox!.y + tabBox!.height,
    );
  }
  await prCapture.screenshot("desktop-subscriptions-panel", {
    caption: "Desktop subscriptions panel with an active session watcher.",
    locator: panel,
  });
  await panel.getByTestId(`subscription-remove-${subscription.subscriptionId}`).click();

  const dialog = testPage.getByTestId("subscription-remove-dialog");
  await expect(dialog).toBeVisible();
  await dialog.getByTestId("subscription-remove-confirm").click();
  await expect(panel.getByTestId("subscriptions-tab-watching")).toContainText("(0)");
  await panel.getByTestId("subscriptions-tab-history").click();

  const historyRow = panel.getByTestId(`subscription-row-${subscription.subscriptionId}`);
  await expect(historyRow).toBeVisible();
  await expect(
    historyRow.getByTestId(`subscription-end-reason-${subscription.subscriptionId}`),
  ).toContainText("Removed by user");
  expect(subscription.removeCount()).toBe(1);
  expect(subscription.readCount()).toBeGreaterThanOrEqual(2);
});
