import { expect, test } from "../../fixtures/test-base";
import { SessionPage } from "../../pages/session-page";
import {
  assertSubscriptionRetryStates,
  createSubscriptionsTask,
  failSubscriptionReadsUntilRetry,
  openDesktopSubscriptionsPanel,
  linkAutomationPullRequest,
  assertAutomationSwitchesReachable,
  stubPopulatedSubscriptions,
  openWatchSummary,
  removeFromWatchSummary,
  inspectWatchResponsive,
  expireFocusedWatch,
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
  await testPage.addInitScript(() => localStorage.setItem("theme", "dark"));
  await testPage.goto(`/t/${taskId}`);
  await new SessionPage(testPage).waitForLoad();
  await openDesktopSubscriptionsPanel(testPage);

  const panel = testPage.getByTestId("subscriptions-panel");
  await expect(panel.getByRole("heading", { name: "Subscriptions", exact: true })).toHaveCount(0);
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
  const sessions = await apiClient.listTaskSessions(taskId);
  await linkAutomationPullRequest(apiClient, seedData, taskId);
  const subscription = await stubPopulatedSubscriptions(
    testPage,
    taskId,
    sessions.sessions[0].id,
    "Worker session",
    { includePanelRows: true },
  );
  await testPage.addInitScript(() => localStorage.setItem("theme", "dark"));
  await testPage.goto(`/t/${taskId}`);
  await new SessionPage(testPage).waitForLoad();
  await openDesktopSubscriptionsPanel(testPage);

  const panel = testPage.getByTestId("subscriptions-panel");
  const row = panel.getByTestId(`subscription-row-${subscription.subscriptionId}`);
  await expect(row).toBeVisible();
  await expect(row).toContainText("Worker session");
  await expect(row).toContainText("Observing");
  const details = row.getByTestId(`subscription-details-toggle-${subscription.subscriptionId}`);
  await expect(details).toHaveAttribute("aria-expanded", "false");
  await details.focus();
  await testPage.keyboard.press("Enter");
  await expect(details).toHaveAttribute("aria-expanded", "true");
  await expect(
    row.getByTestId(`subscription-details-${subscription.subscriptionId}`),
  ).toContainText("Observing in background");
  await expect(
    row.getByTestId(`subscription-details-${subscription.subscriptionId}`),
  ).toContainText("Notified 2 times");
  const targetLink = row.getByTestId(`subscription-target-link-${subscription.subscriptionId}`);
  await expect(targetLink).toBeVisible();
  await expect(
    details.getByTestId(`subscription-target-link-${subscription.subscriptionId}`),
  ).toHaveCount(0);
  await panel.screenshot({
    animations: "disabled",
    path: test.info().outputPath("panel-desktop-watching.png"),
  });
  await details.focus();
  await testPage.keyboard.press("Space");
  await expect(details).toHaveAttribute("aria-expanded", "false");
  await expect(panel.getByTestId("subscription-session-heading")).toHaveCount(0);
  subscription.setAdditionalSession(true);
  await testPage.reload();
  await new SessionPage(testPage).waitForLoad();
  await openDesktopSubscriptionsPanel(testPage);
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
  await assertAutomationSwitchesReachable(testPage, panel, false);
  const pullRequest = panel.getByTestId("subscription-row-fixture-watching-pr");
  await expect(pullRequest).toContainText("acme/app#42");
  await expect(pullRequest.getByTestId("subscription-conditions")).toContainText("CI finishes");
  await expect(pullRequest.getByTestId("subscription-conditions")).toContainText("new feedback");
  await panel.getByTestId("subscriptions-tab-watched-by").click();
  const watchedBy = panel.getByTestId("subscription-row-fixture-watched-observe");
  await expect(watchedBy).toContainText("Release coordinator");
  await expect(watchedBy).toContainText("Watcher session");
  await expect(watchedBy).toContainText("Observing");
  await expect(panel.getByTestId("subscription-row-fixture-waiting-subscription")).toContainText(
    "Agent is waiting",
  );
  await panel.screenshot({
    animations: "disabled",
    path: test.info().outputPath("panel-desktop-watched-by.png"),
  });
  await panel.getByTestId("subscriptions-tab-history").click();
  await testPage.evaluate(() =>
    Object.defineProperty(window.crypto, "randomUUID", { value: undefined, configurable: true }),
  );
  await new SessionPage(testPage).showSessionContext();
  subscription.setPanelRows(false);
  subscription.setAdditionalSession(false);
  await testPage.reload();
  await new SessionPage(testPage).waitForLoad();
  await openWatchSummary(testPage, false, test.info());
  await expect(panel.getByTestId("subscriptions-tab-watching")).toHaveAttribute(
    "aria-selected",
    "true",
  );
  await expect(panel).toHaveCount(1);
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
  await expect(historyRow).toContainText("Notified 2 times");
  await expect(historyRow).toContainText("Removed by user");
  await expect(historyRow.getByRole("button")).toHaveCount(0);
  await panel.screenshot({
    animations: "disabled",
    path: test.info().outputPath("panel-desktop-history.png"),
  });
  expect(subscription.removeCount()).toBe(1);
  expect(subscription.readCount()).toBeGreaterThanOrEqual(2);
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

  await testPage.goto(`/t/${taskId}`);
  await new SessionPage(testPage).waitForLoad();
  fixture.failNextRemoval();
  await removeFromWatchSummary(testPage, false, fixture.subscriptionId, testInfo);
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
  await inspectWatchResponsive(testPage, taskId, false, testInfo);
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

test("desktop subscription links switch sessions and open the linked task", async ({
  apiClient,
  seedData,
  testPage,
}) => {
  const taskId = await createSubscriptionsTask(apiClient, seedData, "Desktop subscription links");
  const sourceSessions = await apiClient.listTaskSessions(taskId);
  const subscriberSessionId = sourceSessions.sessions[0].id;
  const targetSessionId = `subscription-target-${Date.now()}`;
  await apiClient.seedTaskSession(taskId, {
    state: "IDLE",
    sessionId: targetSessionId,
    agentProfileId: seedData.agentProfileId,
  });
  await apiClient.renameSession(targetSessionId, "Linked target session");
  const targetTaskTitle = "Desktop subscription link destination";
  const targetTaskId = await createSubscriptionsTask(apiClient, seedData, targetTaskTitle);
  const fixture = await stubPopulatedSubscriptions(
    testPage,
    taskId,
    subscriberSessionId,
    "Watcher session",
    {
      includePanelRows: true,
      targetSessionId,
      targetTaskTitle: "Desktop subscription links",
      targetSessionName: "Linked target session",
      linkedTaskId: targetTaskId,
      linkedTaskTitle: targetTaskTitle,
    },
  );

  await testPage.goto(`/t/${taskId}?sessionId=${subscriberSessionId}`);
  const sessionPage = new SessionPage(testPage);
  await sessionPage.waitForLoad();
  await openDesktopSubscriptionsPanel(testPage);
  let panel = testPage.getByTestId("subscriptions-panel");
  const sessionLink = panel
    .getByTestId("subscription-row-fixture-agent-subscription")
    .getByTestId(`subscription-target-link-${fixture.subscriptionId}`);
  await expect(sessionLink).toHaveAttribute("href", `/t/${taskId}?sessionId=${targetSessionId}`);
  await expect(sessionLink).not.toHaveAttribute("target", "_blank");
  await sessionLink.click();
  await expect
    .poll(() => new URL(testPage.url()).searchParams.get("sessionId"))
    .toBe(targetSessionId);
  await expect(sessionPage.activeChat()).toHaveAttribute("data-session-id", targetSessionId);

  await openDesktopSubscriptionsPanel(testPage);
  panel = testPage.getByTestId("subscriptions-panel");
  await panel.getByTestId("subscriptions-tab-watched-by").click();
  const watcherLink = panel
    .getByTestId("subscription-row-fixture-watched-observe")
    .getByTestId("subscription-target-link-fixture-watched-observe");
  await watcherLink.click();
  await expect
    .poll(() => new URL(testPage.url()).searchParams.get("sessionId"))
    .toBe(subscriberSessionId);
  await expect(sessionPage.activeChat()).toHaveAttribute("data-session-id", subscriberSessionId);

  await openDesktopSubscriptionsPanel(testPage);
  panel = testPage.getByTestId("subscriptions-panel");
  await panel.getByTestId("subscriptions-tab-watching").click();
  const pullRequestLink = panel
    .getByTestId("subscription-row-fixture-watching-pr")
    .getByTestId("subscription-target-link-fixture-watching-pr");
  await expect(pullRequestLink).toHaveAttribute("target", "_blank");
  await expect(pullRequestLink).toHaveAttribute("href", "https://github.test/acme/app/pull/42");
  const taskLink = panel
    .getByTestId("subscription-row-fixture-watching-task")
    .getByTestId("subscription-target-link-fixture-watching-task");
  await taskLink.click();
  await expect(testPage).toHaveURL(new RegExp(`/t/${targetTaskId}(?:\\?.*)?$`));
});
