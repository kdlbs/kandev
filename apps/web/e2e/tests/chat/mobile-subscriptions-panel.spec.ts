import { expect, test } from "../../fixtures/test-base";
import { assertNoDocumentHorizontalOverflow } from "../../helpers/layout-assertions";
import { SessionPage } from "../../pages/session-page";
import {
  assertSubscriptionRetryStates,
  createSubscriptionsTask,
  failSubscriptionReadsUntilRetry,
  openPhoneSubscriptionsPanel,
  linkAutomationPullRequest,
  assertAutomationSwitchesReachable,
  stubPopulatedSubscriptions,
  removeFromWatchSummary,
  inspectWatchResponsive,
  expireFocusedWatch,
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
  await testPage.addInitScript(() => localStorage.setItem("theme", "dark"));
  await testPage.goto(`/t/${taskId}`);
  const session = new SessionPage(testPage);
  await session.waitForLoad();
  await openPhoneSubscriptionsPanel(testPage);

  const panel = testPage.getByTestId("subscriptions-mobile-panel");
  await expect(panel.getByRole("heading", { name: "Subscriptions", exact: true })).toHaveCount(1);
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
  const sessions = await apiClient.listTaskSessions(taskId);
  await linkAutomationPullRequest(apiClient, seedData, taskId);
  const subscription = await stubPopulatedSubscriptions(
    testPage,
    taskId,
    sessions.sessions[0].id,
    "Worker session",
    { includePanelRows: true },
  );
  await testPage.setViewportSize({ width: 375, height: 812 });
  await testPage.addInitScript(() => localStorage.setItem("theme", "dark"));
  await testPage.goto(`/t/${taskId}`);
  await new SessionPage(testPage).waitForLoad();
  await openPhoneSubscriptionsPanel(testPage);

  const panel = testPage.getByTestId("subscriptions-mobile-panel");
  const row = panel.getByTestId(`subscription-row-${subscription.subscriptionId}`);
  await expect(row).toBeVisible();
  await expect(row).toContainText("Worker session");
  await expect(row).toContainText("Observing");
  const details = row.getByTestId(`subscription-details-toggle-${subscription.subscriptionId}`);
  const detailsBox = await details.boundingBox();
  expect(detailsBox).not.toBeNull();
  expect(detailsBox!.height).toBeGreaterThanOrEqual(44);
  await expect(details).toHaveAttribute("aria-expanded", "false");
  await details.tap();
  await expect(details).toHaveAttribute("aria-expanded", "true");
  await expect(
    row.getByTestId(`subscription-details-${subscription.subscriptionId}`),
  ).toContainText("Observing in background");
  await expect(
    row.getByTestId(`subscription-details-${subscription.subscriptionId}`),
  ).toContainText("Notified 2 times");
  const targetLink = row.getByTestId(`subscription-target-link-${subscription.subscriptionId}`);
  const targetLinkBox = await targetLink.boundingBox();
  expect(targetLinkBox).not.toBeNull();
  expect(targetLinkBox!.height).toBeGreaterThanOrEqual(44);
  await expect(
    details.getByTestId(`subscription-target-link-${subscription.subscriptionId}`),
  ).toHaveCount(0);
  await panel.screenshot({
    animations: "disabled",
    path: test.info().outputPath("panel-phone-watching.png"),
  });
  await details.tap();
  await expect(details).toHaveAttribute("aria-expanded", "false");
  await expect(panel.getByTestId("subscription-session-heading")).toHaveCount(0);
  subscription.setAdditionalSession(true);
  await testPage.reload();
  await new SessionPage(testPage).waitForLoad();
  await openPhoneSubscriptionsPanel(testPage);
  await expect(panel.getByTestId("subscription-session-heading")).toHaveCount(2);
  await expect(panel).toContainText("Deploy session");
  for (const group of await panel.getByTestId("subscription-session-group").all()) {
    await expect(group.locator('[data-slot="badge"]')).toHaveCount(0);
  }
  const waiting = panel.getByTestId("subscription-row-fixture-watching-wait");
  await expect(waiting).toContainText("Agent is waiting");
  const stalled = panel.getByTestId("subscription-row-fixture-watching-stalled");
  await expect(stalled).toContainText("CI stuck");
  await expect(stalled.getByTestId("subscription-conditions")).not.toContainText("stalled");
  await assertAutomationSwitchesReachable(testPage, panel, true);
  const pullRequest = panel.getByTestId("subscription-row-fixture-watching-pr");
  await expect(pullRequest).toContainText("acme/app#42");
  await expect(pullRequest.getByTestId("subscription-conditions")).toContainText("CI finishes");
  await expect(pullRequest.getByTestId("subscription-conditions")).toContainText("new feedback");
  await panel.getByTestId("subscriptions-tab-watched-by").tap();
  const watchedBy = panel.getByTestId("subscription-row-fixture-watched-observe");
  await expect(watchedBy).toContainText("Release coordinator");
  await expect(watchedBy).toContainText("Watcher session");
  await expect(watchedBy).toContainText("Observing");
  await expect(panel.getByTestId("subscription-row-fixture-waiting-subscription")).toContainText(
    "Agent is waiting",
  );
  await panel.screenshot({
    animations: "disabled",
    path: test.info().outputPath("panel-phone-watched-by.png"),
  });
  await panel.getByTestId("subscriptions-tab-watching").tap();
  await expect(panel.getByTestId(`subscription-row-${subscription.subscriptionId}`)).toContainText(
    "Observing",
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
  await expect(historyRow).toContainText("Notified 2 times");
  await expect(historyRow).toContainText("Removed by user");
  await expect(historyRow.getByRole("button")).toHaveCount(0);
  await panel.screenshot({
    animations: "disabled",
    path: test.info().outputPath("panel-phone-history.png"),
  });
  expect(subscription.removeCount()).toBe(1);
  expect(subscription.readCount()).toBeGreaterThanOrEqual(2);
});

test("phone subscriptions panel shows retry and recovered delivery states", async ({
  apiClient,
  seedData,
  testPage,
}) => {
  const taskId = await createSubscriptionsTask(apiClient, seedData, "Phone subscription retries");
  const sessions = await apiClient.listTaskSessions(taskId);
  const subscription = await stubPopulatedSubscriptions(testPage, taskId, sessions.sessions[0].id);
  await testPage.setViewportSize({ width: 375, height: 812 });
  await testPage.goto(`/t/${taskId}`);
  await new SessionPage(testPage).waitForLoad();
  await openPhoneSubscriptionsPanel(testPage);

  await assertSubscriptionRetryStates(
    testPage.getByTestId("subscriptions-mobile-panel"),
    subscription,
    async () => {
      await testPage.reload();
      await new SessionPage(testPage).waitForLoad();
      await openPhoneSubscriptionsPanel(testPage);
    },
    "phone",
    test.info(),
  );
});

// @covers AC-TASKS-AGENT-SUBSCRIPTIONS-005.5, AC-TASKS-AGENT-SUBSCRIPTIONS-005.12
test("summary cancellation and last-watch removal preserve the composer", async ({
  apiClient,
  seedData,
  testPage,
}, testInfo) => {
  const taskId = await createSubscriptionsTask(apiClient, seedData, "Watch summary removal");
  const sessions = await apiClient.listTaskSessions(taskId);
  const fixture = await stubPopulatedSubscriptions(testPage, taskId, sessions.sessions[0].id);
  await testPage.setViewportSize({ width: 375, height: 812 });
  await testPage.goto(`/t/${taskId}`);
  await new SessionPage(testPage).waitForLoad();
  fixture.failNextRemoval();
  await removeFromWatchSummary(testPage, true, fixture.subscriptionId, testInfo);
  expect(fixture.removeCount()).toBe(2);
});

// @covers AC-TASKS-AGENT-SUBSCRIPTIONS-005.8, AC-TASKS-AGENT-SUBSCRIPTIONS-005.13
test("watch summary contains long translated content at responsive boundaries", async ({
  apiClient,
  seedData,
  testPage,
}, testInfo) => {
  const taskId = await createSubscriptionsTask(apiClient, seedData, "Responsive watch summary");
  const sessions = await apiClient.listTaskSessions(taskId);
  await stubPopulatedSubscriptions(
    testPage,
    taskId,
    sessions.sessions[0].id,
    "Worker session with a very long target name that must wrap without hiding its controls",
  );
  await testPage.addInitScript(() => {
    localStorage.setItem("theme", "dark");
    document.cookie = "kandev_locale=pseudo; path=/";
  });
  await inspectWatchResponsive(testPage, taskId, true, testInfo);
});

// @covers AC-TASKS-AGENT-SUBSCRIPTIONS-005.12
test("expired focused watch returns keyboard focus to the composer", async ({
  apiClient,
  seedData,
  testPage,
}) => {
  const taskId = await createSubscriptionsTask(apiClient, seedData, "Focused watch expiry");
  const sessions = await apiClient.listTaskSessions(taskId);
  await stubPopulatedSubscriptions(testPage, taskId, sessions.sessions[0].id);
  await testPage.goto(`/t/${taskId}`);
  await new SessionPage(testPage).waitForLoad();
  await expireFocusedWatch(testPage, taskId);
});

test("phone subscription links switch sessions, close the drawer, and open the linked task", async ({
  apiClient,
  seedData,
  testPage,
}) => {
  const taskId = await createSubscriptionsTask(apiClient, seedData, "Phone subscription links");
  const sourceSessions = await apiClient.listTaskSessions(taskId);
  const subscriberSessionId = sourceSessions.sessions[0].id;
  const targetSessionId = `subscription-target-${Date.now()}`;
  await apiClient.seedTaskSession(taskId, {
    state: "IDLE",
    sessionId: targetSessionId,
    agentProfileId: seedData.agentProfileId,
  });
  await apiClient.renameSession(targetSessionId, "Linked target session");
  const targetTaskTitle = "Phone subscription link destination";
  const targetTaskId = await createSubscriptionsTask(apiClient, seedData, targetTaskTitle);
  const fixture = await stubPopulatedSubscriptions(
    testPage,
    taskId,
    subscriberSessionId,
    "Watcher session",
    {
      includePanelRows: true,
      targetSessionId,
      targetTaskTitle: "Phone subscription links",
      targetSessionName: "Linked target session",
      linkedTaskId: targetTaskId,
      linkedTaskTitle: targetTaskTitle,
    },
  );

  await testPage.setViewportSize({ width: 375, height: 812 });
  await testPage.goto(`/t/${taskId}?sessionId=${subscriberSessionId}`);
  const sessionPage = new SessionPage(testPage);
  await sessionPage.waitForLoad();
  await openPhoneSubscriptionsPanel(testPage);
  let panel = testPage.getByTestId("subscriptions-mobile-panel");
  const firstDetails = panel.getByTestId("subscription-details-toggle-fixture-agent-subscription");
  await firstDetails.tap();
  const sessionLink = panel.getByTestId(`subscription-target-link-${fixture.subscriptionId}`);
  await expect(sessionLink).not.toHaveAttribute("target", "_blank");
  await sessionLink.tap();
  await expect(panel).toHaveCount(0);
  await expect
    .poll(() => new URL(testPage.url()).searchParams.get("sessionId"))
    .toBe(targetSessionId);
  await expect(sessionPage.activeChat()).toHaveAttribute("data-session-id", targetSessionId);

  await openPhoneSubscriptionsPanel(testPage);
  panel = testPage.getByTestId("subscriptions-mobile-panel");
  await panel.getByTestId("subscriptions-tab-watched-by").tap();
  const watcherRow = panel.getByTestId("subscription-row-fixture-watched-observe");
  await watcherRow.getByTestId("subscription-details-toggle-fixture-watched-observe").tap();
  await watcherRow.getByTestId("subscription-target-link-fixture-watched-observe").tap();
  await expect(panel).toHaveCount(0);
  await expect
    .poll(() => new URL(testPage.url()).searchParams.get("sessionId"))
    .toBe(subscriberSessionId);
  await expect(sessionPage.activeChat()).toHaveAttribute("data-session-id", subscriberSessionId);

  await openPhoneSubscriptionsPanel(testPage);
  panel = testPage.getByTestId("subscriptions-mobile-panel");
  await panel.getByTestId("subscriptions-tab-watching").tap();
  const pullRequestRow = panel.getByTestId("subscription-row-fixture-watching-pr");
  await pullRequestRow.getByTestId("subscription-details-toggle-fixture-watching-pr").tap();
  const pullRequestLink = pullRequestRow.getByTestId(
    "subscription-target-link-fixture-watching-pr",
  );
  await expect(pullRequestLink).toHaveAttribute("target", "_blank");
  await expect(pullRequestLink).toHaveAttribute("href", "https://github.test/acme/app/pull/42");
  await panel
    .getByTestId("subscription-row-fixture-watching-task")
    .getByTestId("subscription-details-toggle-fixture-watching-task")
    .tap();
  await panel
    .getByTestId("subscription-row-fixture-watching-task")
    .getByTestId("subscription-target-link-fixture-watching-task")
    .tap();
  await expect(panel).toHaveCount(0);
  await expect(testPage).toHaveURL(new RegExp(`/t/${targetTaskId}(?:\\?.*)?$`));
});
