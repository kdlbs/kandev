import { expect, test } from "../../fixtures/test-base";
import { assertNoDocumentHorizontalOverflow } from "../../helpers/layout-assertions";
import { SessionPage } from "../../pages/session-page";
import {
  assertSubscriptionRetryStates,
  createSubscriptionsTask,
  failSubscriptionReadsUntilRetry,
  openPhoneSubscriptionsPanel,
  stubPopulatedSubscriptions,
} from "./subscriptions-panel-helpers";

// @covers AC-TASKS-AGENT-SUBSCRIPTIONS-005.6, AC-TASKS-AGENT-SUBSCRIPTIONS-005.8
test("phone subscriptions view retries, stays contained, and returns to chat", async ({
  apiClient,
  seedData,
  testPage,
}) => {
  const taskId = await createSubscriptionsTask(
    apiClient,
    seedData,
    "Phone subscriptions empty state",
  );
  const subscriptionRead = await failSubscriptionReadsUntilRetry(testPage, taskId);
  await testPage.setViewportSize({ width: 375, height: 812 });
  await testPage.goto(`/t/${taskId}`);
  const session = new SessionPage(testPage);
  await session.waitForLoad();
  await openPhoneSubscriptionsPanel(testPage);

  const panel = testPage.getByTestId("subscriptions-mobile-panel");
  await expect(panel.getByTestId("subscriptions-error")).toContainText(
    "Couldn't load subscriptions.",
  );
  const retry = panel.getByTestId("subscriptions-retry");
  const retryBox = await retry.boundingBox();
  expect(retryBox).not.toBeNull();
  expect(retryBox!.height).toBeGreaterThanOrEqual(44);
  await testPage.screenshot({
    path: test.info().outputPath("subscriptions-phone-error.png"),
  });

  subscriptionRead.allowRetry();
  await retry.tap();
  await expect(panel).toContainText(
    "No agent in this task is watching anything. Agents create subscriptions with the subscribe tool.",
  );
  expect(subscriptionRead.readCount()).toBeGreaterThanOrEqual(2);

  const panelBox = await panel.boundingBox();
  const viewport = testPage.viewportSize();
  expect(viewport?.width).toBe(375);
  expect(panelBox).not.toBeNull();
  expect(panelBox!.height).toBeGreaterThan((viewport?.height ?? 0) * 0.6);
  for (const id of [
    "subscriptions-tab-watching",
    "subscriptions-tab-watched-by",
    "subscriptions-tab-history",
    "subscriptions-mobile-back",
  ]) {
    const control = panel.getByTestId(id);
    const box = await control.boundingBox();
    expect(box, `${id} should have a rendered hit target`).not.toBeNull();
    expect(box!.height, `${id} should be touch-sized`).toBeGreaterThanOrEqual(44);
  }
  await assertNoDocumentHorizontalOverflow(testPage, "phone subscriptions view");
  await testPage.screenshot({
    path: test.info().outputPath("subscriptions-phone-empty.png"),
  });

  await panel.getByTestId("subscriptions-mobile-back").tap();
  await expect(panel).toHaveCount(0);
  await expect(session.activeChat()).toBeVisible();
});

test("phone subscriptions panel removes a populated row into history", async ({
  apiClient,
  seedData,
  testPage,
  prCapture,
}) => {
  const taskId = await createSubscriptionsTask(
    apiClient,
    seedData,
    "Phone subscriptions populated state",
  );
  const subscription = await stubPopulatedSubscriptions(testPage, taskId);
  await testPage.setViewportSize({ width: 375, height: 812 });
  await testPage.goto(`/t/${taskId}`);
  await new SessionPage(testPage).waitForLoad();
  await openPhoneSubscriptionsPanel(testPage);

  const panel = testPage.getByTestId("subscriptions-mobile-panel");
  const row = panel.getByTestId(`subscription-row-${subscription.subscriptionId}`);
  await expect(row).toBeVisible();
  await expect(row).toContainText("Worker session");
  await expect(row).toContainText("Observing");
  await expect(panel.getByTestId("subscription-row-fixture-watching-wait")).toContainText(
    "Waiting",
  );
  await panel.screenshot({ path: test.info().outputPath("phone-watching-modes.png") });
  await panel.getByTestId("subscriptions-tab-watched-by").tap();
  await expect(panel.getByTestId("subscription-row-fixture-watched-observe")).toContainText(
    "Observing",
  );
  await expect(panel.getByTestId("subscription-row-fixture-waiting-subscription")).toContainText(
    "Waiting",
  );
  await panel.screenshot({ path: test.info().outputPath("phone-watched-by-modes.png") });
  await panel.getByTestId("subscriptions-tab-watching").tap();
  await testPage.reload();
  await new SessionPage(testPage).waitForLoad();
  await openPhoneSubscriptionsPanel(testPage);
  await expect(panel.getByTestId(`subscription-row-${subscription.subscriptionId}`)).toContainText(
    "Observing",
  );
  await assertSubscriptionRetryStates(
    panel,
    subscription,
    async () => {
      await testPage.reload();
      await new SessionPage(testPage).waitForLoad();
      await openPhoneSubscriptionsPanel(testPage);
    },
    "phone",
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
  await prCapture.screenshot("phone-subscriptions-panel", {
    caption: "Phone subscriptions panel with an active session watcher.",
    locator: panel,
  });
  const remove = panel.getByTestId(`subscription-remove-${subscription.subscriptionId}`);
  const removeBox = await remove.boundingBox();
  expect(removeBox).not.toBeNull();
  expect(removeBox!.height).toBeGreaterThanOrEqual(44);
  await remove.tap();

  const dialog = testPage.getByTestId("subscription-remove-dialog");
  await expect(dialog).toBeVisible();
  await dialog.getByTestId("subscription-remove-confirm").tap();
  await expect(panel.getByTestId("subscriptions-tab-watching")).toContainText("(0)");
  await panel.getByTestId("subscriptions-tab-history").tap();

  const historyRow = panel.getByTestId(`subscription-row-${subscription.subscriptionId}`);
  await expect(historyRow).toBeVisible();
  await expect(
    historyRow.getByTestId(`subscription-end-reason-${subscription.subscriptionId}`),
  ).toContainText("Removed by user");
  expect(subscription.removeCount()).toBe(1);
  expect(subscription.readCount()).toBeGreaterThanOrEqual(2);
});
