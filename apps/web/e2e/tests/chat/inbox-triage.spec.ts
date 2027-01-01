// @covers AC-UI-INBOX-TRIAGE-002.1, AC-UI-INBOX-TRIAGE-002.3
import { test, expect } from "../../fixtures/test-base";
import { waitForSessionState } from "../../helpers/session";
import type { InboxPage } from "../../../lib/types/inbox";
import { readInboxPRAttention } from "../../helpers/inbox-pr-attention";
import { seedFailedInboxTask, seedInboxTriageAllKinds } from "./inbox-triage.helpers";

test.describe("Inbox triage", () => {
  test("counts and orders one row for every Inbox item kind from another route", async ({
    testPage,
    apiClient,
    seedData,
    backend,
    prCapture,
  }) => {
    test.setTimeout(150_000);
    const fixture = await seedInboxTriageAllKinds(apiClient, seedData, backend);

    await testPage.goto("/");
    const sidebar = testPage.getByTestId("sidebar-needs-you-inbox");
    const sidebarCount = sidebar.getByText("6", { exact: true });
    await expect(sidebarCount).toHaveCount(1, { timeout: 30_000 });
    const inboxResponsePromise = testPage.waitForResponse((response) => {
      const url = new URL(response.url());
      return url.pathname === "/api/v1/inbox" && url.searchParams.get("view") === "needs-you";
    });
    await sidebar.click();
    await expect(testPage).toHaveURL(/\/needs-you-inbox$/);
    const inboxResponse = await inboxResponsePromise;
    const inboxPage = (await inboxResponse.json()) as InboxPage;
    expect(
      Object.fromEntries(
        Object.entries(inboxPage.sources).map(([source, result]) => [source, result.status]),
      ),
    ).toEqual({
      questions: "ok",
      permissions: "ok",
      recovery: "ok",
      unanswered: "ok",
      failed: "ok",
    });

    const list = testPage.getByTestId("inbox-item-list");
    const rows = list.locator("[data-kind]");
    await expect(rows).toHaveCount(6, { timeout: 30_000 });
    await expect(testPage.getByTestId("inbox-tab-needs-you-badge")).toHaveText("6");
    await expect(sidebarCount).toHaveText("6");
    await expect(testPage.getByTestId("inbox-source-status")).toHaveCount(0);
    await expect(testPage.getByTestId("pr-attention-status")).toHaveCount(0);
    // The GitHub mock does not report review policy or auto-merge, so an open PR stays incomplete.
    const prPage = await readInboxPRAttention(apiClient, seedData.workspaceId);
    expect(prPage).toMatchObject({ complete: false, health: { state: "unknown" } });

    const blockingKinds = await list
      .locator('section[aria-label="Blocking an agent"] [data-kind]')
      .evaluateAll((items) => items.map((item) => item.getAttribute("data-kind")));
    const waitingKinds = await list
      .locator('section[aria-label="Waiting on you"] [data-kind]')
      .evaluateAll((items) => items.map((item) => item.getAttribute("data-kind")));
    expect(blockingKinds).toEqual(["permission", "recovery", "question"]);
    expect(waitingKinds).toEqual(["pull_request", "failed", "unanswered"]);

    const recoveryRow = list.locator('[data-kind="recovery"]');
    await expect(recoveryRow).toContainText("The saved agent state is missing.");
    await expect(
      list.locator('[data-kind="pull_request"]').getByTestId("inbox-row-age"),
    ).toHaveCount(0);
    const overflow = await testPage.evaluate(() => ({
      scrollWidth: document.documentElement.scrollWidth,
      clientWidth: document.documentElement.clientWidth,
    }));
    expect(overflow.scrollWidth).toBeLessThanOrEqual(overflow.clientWidth);
    const columnWidth = await list.evaluate((element) => element.getBoundingClientRect().width);
    expect(columnWidth).toBeLessThanOrEqual(880);
    const questionRow = list.locator('[data-kind="question"]');
    const textBox = await questionRow.getByTestId("inbox-row-text").boundingBox();
    const answerBox = await questionRow.getByTestId("inbox-quick-answer").first().boundingBox();
    expect(answerBox!.x).toBeCloseTo(textBox!.x, 0);
    await prCapture.screenshot("desktop-all-six-inbox-item-kinds", {
      caption: "Desktop Inbox counts and groups all six item kinds",
    });

    await recoveryRow.focus();
    await testPage.keyboard.press("Enter");
    await expect(testPage).toHaveURL((url) => url.pathname === `/t/${fixture.taskIds.recovery}`);
  });

  test("groups blocked questions before failed tasks and keeps the count aligned", async ({
    testPage,
    apiClient,
    seedData,
    prCapture,
  }) => {
    test.setTimeout(90_000);
    const title = "Inbox triage failed task";
    const reason = "Simulated failure for the combined Inbox";
    await seedFailedInboxTask(apiClient, seedData, title, reason);
    const questionTitle = "Inbox triage clarification";
    const question = await apiClient.createTaskWithAgent(
      seedData.workspaceId,
      questionTitle,
      seedData.agentProfileId,
      {
        description: "/e2e:clarification",
        workflow_id: seedData.workflowId,
        workflow_step_id: seedData.startStepId,
        repository_ids: [seedData.repositoryId],
      },
    );
    if (!question.session_id) throw new Error("expected an active clarification session");
    await waitForSessionState(apiClient, {
      taskId: question.id,
      sessionId: question.session_id,
      expectedState: "WAITING_FOR_INPUT",
      message: "clarification should be waiting before the Inbox opens",
      timeout: 60_000,
    });

    const inboxResponsePromise = testPage.waitForResponse((response) => {
      const url = new URL(response.url());
      return url.pathname === "/api/v1/inbox" && url.searchParams.get("view") === "needs-you";
    });
    await testPage.goto("/needs-you-inbox");
    const inboxResponse = await inboxResponsePromise;
    const inboxPage = (await inboxResponse.json()) as {
      sources: Record<string, { status: string }>;
    };
    expect(
      Object.fromEntries(
        Object.entries(inboxPage.sources).map(([source, result]) => [source, result.status]),
      ),
    ).toEqual({
      questions: "ok",
      permissions: "ok",
      recovery: "ok",
      unanswered: "ok",
      failed: "ok",
    });
    await expect(testPage.getByTestId("inbox-source-status")).toHaveCount(0);

    const row = testPage.getByTestId("failed-inbox-row").filter({ hasText: title });
    await expect(row).toBeVisible();
    await expect(row).toContainText(reason);
    const questionRow = testPage
      .getByTestId("needs-you-inbox-row")
      .filter({ hasText: questionTitle });
    await expect(questionRow).toBeVisible();
    await prCapture.screenshot("desktop-blocked-and-waiting", {
      caption: "Desktop Inbox groups blocked questions and waiting failures",
    });
    if (prCapture.capturing) {
      await testPage.emulateMedia({ colorScheme: "dark" });
      await expect(testPage.locator("html")).toHaveClass(/dark/);
      await prCapture.screenshot("desktop-blocked-and-waiting-dark", {
        caption: "Desktop Inbox grouped rows in dark theme",
      });
      await testPage.emulateMedia({ colorScheme: "light" });
      await expect(testPage.locator("html")).toHaveClass(/light/);
    }
    await expect(testPage.getByTestId("inbox-tab-needs-you-badge")).toHaveText("2");
    await expect(testPage.getByTestId("sidebar-needs-you-inbox")).toContainText("2");

    const sectionNames = await testPage
      .getByTestId("inbox-item-list")
      .locator("section[aria-label]")
      .evaluateAll((sections) => sections.map((section) => section.getAttribute("aria-label")));
    expect(sectionNames).toEqual(["Blocking an agent", "Waiting on you"]);
  });

  test("snoozes, dismisses, restores, and reports a failed row action", async ({
    testPage,
    apiClient,
    seedData,
    prCapture,
  }) => {
    test.setTimeout(60_000);
    const snoozedTitle = "Inbox snooze restore task";
    const dismissedTitle = "Inbox dismissed task";
    await seedFailedInboxTask(apiClient, seedData, snoozedTitle, "Snoozable failure");
    await seedFailedInboxTask(apiClient, seedData, dismissedTitle, "Dismissible failure");

    await testPage.goto("/needs-you-inbox");
    const snoozedRow = testPage.getByTestId("failed-inbox-row").filter({ hasText: snoozedTitle });
    const dismissedRow = testPage
      .getByTestId("failed-inbox-row")
      .filter({ hasText: dismissedTitle });
    await expect(snoozedRow).toBeVisible({ timeout: 30_000 });
    await expect(dismissedRow).toBeVisible();
    await expect(testPage.getByTestId("inbox-tab-needs-you-badge")).toHaveText("2");

    let failNextHideWrite = true;
    let capturedMenu = false;
    let capturedSubmenu = false;
    await testPage.route("**/api/v1/inbox/hidden", async (route) => {
      if (failNextHideWrite && route.request().method() === "PUT") {
        failNextHideWrite = false;
        await route.fulfill({
          status: 503,
          contentType: "application/json",
          body: JSON.stringify({ error: "temporary failure" }),
        });
        return;
      }
      await route.continue();
    });

    async function chooseSnooze(row: typeof snoozedRow) {
      const actionsButton = row.getByTestId("inbox-row-actions");
      await expect(actionsButton).toBeEnabled();
      await actionsButton.click();
      await expect(testPage.getByRole("menu").first()).toBeVisible();
      if (!capturedMenu) {
        await prCapture.screenshot("desktop-row-menu", {
          caption: "Desktop Inbox row menu with dismiss and snooze actions",
        });
        capturedMenu = true;
      }
      const snooze = testPage.getByRole("menuitem", { name: "Snooze", exact: true });
      await expect(snooze).toBeVisible();
      await snooze.hover();
      if (!capturedSubmenu) {
        await prCapture.screenshot("desktop-snooze-submenu", {
          caption: "Desktop Inbox snooze duration submenu",
        });
        capturedSubmenu = true;
      }
      await testPage.getByRole("menuitem", { name: "1 hour" }).click();
      await expect(testPage.getByRole("menu")).toHaveCount(0);
    }

    await chooseSnooze(snoozedRow);
    await expect(snoozedRow).toContainText("Could not update this item");
    await expect(snoozedRow).toBeVisible();
    await chooseSnooze(snoozedRow);
    await expect(snoozedRow).toHaveCount(0);
    await expect(testPage.getByTestId("inbox-tab-needs-you-badge")).toHaveText("1");

    await dismissedRow.getByTestId("inbox-row-actions").click();
    await testPage.getByRole("menuitem", { name: "Dismiss" }).click();
    await expect(dismissedRow).toHaveCount(0);
    await expect(testPage.getByTestId("inbox-tab-needs-you-badge")).toHaveCount(0);

    await testPage.getByRole("tab", { name: /Snoozed/ }).click();
    const hiddenSnoozedRow = testPage
      .getByTestId("failed-inbox-row")
      .filter({ hasText: snoozedTitle });
    const hiddenDismissedRow = testPage
      .getByTestId("failed-inbox-row")
      .filter({ hasText: dismissedTitle });
    await expect(hiddenSnoozedRow).toBeVisible();
    await expect(hiddenDismissedRow).toBeVisible();
    await prCapture.screenshot("desktop-snoozed", {
      caption: "Desktop Inbox Snoozed tab with restore actions",
    });
    await hiddenSnoozedRow.getByTestId("inbox-restore").click();
    await expect(hiddenSnoozedRow).toHaveCount(0);

    await testPage.getByRole("tab", { name: /Needs you/ }).click();
    await expect(
      testPage.getByTestId("failed-inbox-row").filter({ hasText: snoozedTitle }),
    ).toBeVisible();
    await expect(testPage.getByTestId("inbox-tab-needs-you-badge")).toHaveText("1");
  });

  test("names snoozed items when the Needs you list is empty", async ({
    testPage,
    apiClient,
    seedData,
    prCapture,
  }) => {
    const title = "Inbox empty with snoozed task";
    await seedFailedInboxTask(apiClient, seedData, title, "Snoozed failure");
    await testPage.goto("/needs-you-inbox");
    const row = testPage.getByTestId("failed-inbox-row").filter({ hasText: title });
    await expect(row).toBeVisible({ timeout: 30_000 });
    await row.getByTestId("inbox-row-actions").click();
    await testPage.getByRole("menuitem", { name: "Snooze", exact: true }).hover();
    await testPage.getByRole("menuitem", { name: "1 hour" }).click();
    await expect(testPage.getByRole("menu")).toHaveCount(0);

    await expect(row).toHaveCount(0, { timeout: 30_000 });
    await expect(testPage.getByTestId("inbox-empty")).toContainText("1 item is snoozed");
    await expect(testPage.getByTestId("inbox-tab-snoozed-badge")).toHaveText("1");
    await prCapture.screenshot("desktop-empty-snoozed", {
      caption: "Desktop Inbox empty state points out the snoozed item",
    });
    prCapture.flush();
  });

  test("names an unavailable source and does not claim an empty Inbox", async ({
    testPage,
    prCapture,
  }) => {
    await testPage.route("**/api/v1/inbox?*", async (route) => {
      if (new URL(route.request().url()).searchParams.get("view") !== "needs-you") {
        await route.continue();
        return;
      }
      const response = await route.fetch();
      const body = (await response.json()) as InboxPage;
      body.sources.permissions = { status: "unavailable", has_more: false };
      await route.fulfill({ response, json: body });
    });

    await testPage.goto("/needs-you-inbox");
    const sourceNotice = testPage.getByTestId("inbox-source-status");
    await expect(sourceNotice).toContainText("Permissions could not be loaded");
    await expect(testPage.getByTestId("inbox-tab-needs-you-badge")).toHaveCount(0);
    await expect(testPage.getByTestId("inbox-empty")).toHaveCount(0);
    await prCapture.screenshot("desktop-incomplete-source", {
      caption: "Desktop Inbox names an unavailable source",
    });
  });
});
