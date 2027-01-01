// @covers AC-UI-INBOX-TRIAGE-001.1, AC-UI-INBOX-TRIAGE-001.2, AC-UI-INBOX-TRIAGE-002.3
import { test, expect } from "../../fixtures/test-base";
import { waitForSessionState } from "../../helpers/session";
import type { InboxPage } from "../../../lib/types/inbox";
import { readInboxPRAttention } from "../../helpers/inbox-pr-attention";
import {
  expectPhoneInboxRowLayout,
  seedFailedInboxTask,
  seedInboxTriageAllKinds,
} from "./inbox-triage.helpers";

const MIN_TOUCH_TARGET_PX = 44;

test.describe("Inbox triage on mobile", () => {
  test("counts and opens every Inbox item kind from another route", async ({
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
    await testPage.goto("/needs-you-inbox");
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
    await expectPhoneInboxRowLayout(list);
    await prCapture.screenshot("phone-all-six-inbox-item-kinds", {
      caption: "Phone Inbox counts and groups all six item kinds",
    });
    await list.locator('[data-kind="unanswered"]').scrollIntoViewIfNeeded();
    await prCapture.screenshot("phone-waiting-inbox-items", {
      caption: "Phone Inbox waiting group with pull request, failure, and unanswered rows",
    });

    await recoveryRow.getByRole("link", { name: "Open task", exact: true }).tap();
    await expect(testPage).toHaveURL((url) => url.pathname === `/t/${fixture.taskIds.recovery}`);
  });

  test("groups rows, keeps counts aligned, and opens row actions as a bottom sheet", async ({
    testPage,
    apiClient,
    seedData,
    prCapture,
  }) => {
    test.setTimeout(90_000);
    const failedTitle = "Mobile Inbox Failed Task";
    const { taskId: failedTaskId } = await seedFailedInboxTask(
      apiClient,
      seedData,
      failedTitle,
      "Failure fixture for the mobile Inbox",
    );
    const questionTitle = "Mobile Inbox Clarification";
    const questionTask = await apiClient.createTaskWithAgent(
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
    if (!questionTask.session_id) throw new Error("expected an active clarification session");
    await waitForSessionState(apiClient, {
      taskId: questionTask.id,
      sessionId: questionTask.session_id,
      expectedState: "WAITING_FOR_INPUT",
      message: "clarification should be waiting before the Inbox opens",
      timeout: 60_000,
    });

    await testPage.goto("/needs-you-inbox");
    const badge = testPage.getByTestId("inbox-tab-needs-you-badge");
    await expect(badge).toHaveText("2", { timeout: 30_000 });
    await expect(testPage.getByTestId("sidebar-needs-you-inbox")).toContainText("2");

    const list = testPage.getByTestId("inbox-item-list");
    const sectionNames = await list
      .locator("section[aria-label]")
      .evaluateAll((sections) => sections.map((section) => section.getAttribute("aria-label")));
    expect(sectionNames).toEqual(["Blocking an agent", "Waiting on you"]);
    const questionRow = testPage
      .getByTestId("needs-you-inbox-row")
      .filter({ hasText: questionTitle });
    const failedRow = testPage.getByTestId("failed-inbox-row").filter({ hasText: failedTitle });
    await expect(questionRow).toBeVisible();
    await expect(failedRow).toBeVisible();
    await prCapture.screenshot("phone-blocked-and-waiting", {
      caption: "Phone Inbox groups a blocked question and a waiting failure",
    });
    if (prCapture.capturing) {
      await testPage.emulateMedia({ colorScheme: "dark" });
      await expect(testPage.locator("html")).toHaveClass(/dark/);
      await prCapture.screenshot("phone-blocked-and-waiting-dark", {
        caption: "Phone Inbox grouped rows in dark theme",
      });
      await testPage.emulateMedia({ colorScheme: "light" });
      await expect(testPage.locator("html")).toHaveClass(/light/);
    }

    const quickAnswer = questionRow.getByTestId("inbox-quick-answer").first();
    const quickAnswerBox = await quickAnswer.boundingBox();
    expect(quickAnswerBox, "quick answer should have a box").not.toBeNull();
    expect(quickAnswerBox!.height).toBeGreaterThanOrEqual(MIN_TOUCH_TARGET_PX);

    await failedRow.getByTestId("inbox-row-actions").click();
    const menu = testPage.getByRole("menu");
    await expect(menu).toBeVisible();
    await prCapture.screenshot("phone-row-actions", {
      caption: "Phone Inbox row actions open as a bottom sheet",
    });
    await testPage.evaluate(async () => {
      const finiteAnimations = document.getAnimations().filter((animation) => {
        const iterations = animation.effect?.getComputedTiming().iterations;
        return Number.isFinite(iterations);
      });
      await Promise.all(
        finiteAnimations.map((animation) => animation.finished.catch(() => undefined)),
      );
    });
    const menuPosition = await menu.evaluate((element) => {
      const wrapper = element.closest<HTMLElement>("[data-radix-popper-content-wrapper]");
      if (!wrapper) throw new Error("row actions menu should have a Radix positioner");
      const style = window.getComputedStyle(wrapper);
      const bounds = wrapper.getBoundingClientRect();
      const safeAreaProbe = document.createElement("div");
      safeAreaProbe.style.position = "fixed";
      safeAreaProbe.style.bottom = "env(safe-area-inset-bottom, 0px)";
      safeAreaProbe.style.height = "0px";
      safeAreaProbe.style.visibility = "hidden";
      document.body.append(safeAreaProbe);
      const safeAreaInset = Number.parseFloat(window.getComputedStyle(safeAreaProbe).bottom);
      safeAreaProbe.remove();
      return {
        bottom: Number.parseFloat(style.bottom),
        safeAreaInset,
        bottomEdge: bounds.bottom,
        viewportHeight: window.innerHeight,
      };
    });
    const expectedBottomInset = Math.max(8, menuPosition.safeAreaInset);
    expect(menuPosition.bottom).toBeCloseTo(expectedBottomInset, 0);
    expect(menuPosition.viewportHeight - menuPosition.bottomEdge).toBeCloseTo(
      expectedBottomInset,
      0,
    );
    const snooze = menu.getByRole("menuitem", { name: "Snooze" });
    const snoozeBox = await snooze.boundingBox();
    expect(snoozeBox, "snooze action should have a box").not.toBeNull();
    expect(snoozeBox!.height).toBeGreaterThanOrEqual(MIN_TOUCH_TARGET_PX);
    await testPage.keyboard.press("Escape");
    await expect(failedRow.getByTestId("inbox-row-actions")).toBeFocused();

    await testPage.setViewportSize({ width: 568, height: 320 });
    await failedRow.getByTestId("inbox-row-actions").tap();
    const landscapeMenu = testPage.getByRole("menu");
    await expect(landscapeMenu).toBeVisible();
    await landscapeMenu.getByRole("menuitem", { name: "Snooze" }).tap();
    const snoozeOptions = testPage.getByRole("menu");
    const lastSnoozeOption = snoozeOptions.getByRole("menuitem", { name: "24 hours" });
    await expect(lastSnoozeOption).toBeVisible();
    await expect(lastSnoozeOption).toBeInViewport();
    await prCapture.screenshot("phone-row-actions-landscape", {
      caption: "Phone Inbox snooze options fit a short landscape viewport",
    });
    await lastSnoozeOption.tap();
    await expect(testPage.getByRole("menu")).toHaveCount(0);
    await testPage.getByRole("tab", { name: /Snoozed/ }).tap();
    const snoozedFailedRow = testPage
      .getByTestId("failed-inbox-row")
      .filter({ hasText: failedTitle });
    await expect(snoozedFailedRow).toBeVisible();
    await snoozedFailedRow.getByTestId("inbox-restore").tap();
    await testPage.getByRole("tab", { name: /Needs you/ }).tap();
    await expect(failedRow).toBeVisible();

    const overflow = await testPage.evaluate(() => ({
      scrollWidth: document.documentElement.scrollWidth,
      clientWidth: document.documentElement.clientWidth,
    }));
    expect(overflow.scrollWidth).toBeLessThanOrEqual(overflow.clientWidth);

    await questionRow.getByTestId("inbox-quick-answer").filter({ hasText: "PostgreSQL" }).click();
    await expect(questionRow).toHaveCount(0, { timeout: 15_000 });

    await failedRow.getByTestId("failed-inbox-open-task").click();
    await expect(testPage).toHaveURL((url) => url.pathname === `/t/${failedTaskId}`);
  });

  test("keeps long answer options inside their buttons", async ({
    testPage,
    apiClient,
    seedData,
  }) => {
    test.setTimeout(90_000);
    const task = await apiClient.createTaskWithAgent(
      seedData.workspaceId,
      "Inbox long answer options",
      seedData.agentProfileId,
      {
        description: "/e2e:clarification",
        workflow_id: seedData.workflowId,
        workflow_step_id: seedData.startStepId,
        repository_ids: [seedData.repositoryId],
      },
    );
    await waitForSessionState(apiClient, {
      taskId: task.id,
      sessionId: task.session_id!,
      expectedState: "WAITING_FOR_INPUT",
      message: "question should be waiting before the Inbox opens",
      timeout: 60_000,
    });
    const labels = [
      "Keep the current behavior and ".repeat(6).trim(),
      "unbroken_option_".repeat(12),
    ];
    await testPage.route("**/api/v1/inbox?*", async (route) => {
      if (new URL(route.request().url()).searchParams.get("view") !== "needs-you") {
        await route.continue();
        return;
      }
      const response = await route.fetch();
      const body = (await response.json()) as InboxPage;
      for (const item of body.items ?? []) {
        if (item.kind !== "question") continue;
        const [message] = item.detail as { metadata: { question: { options: object[] } } }[];
        message.metadata.question.options = labels.map((label, index) => ({
          option_id: `long-${index}`,
          label,
        }));
      }
      await route.fulfill({ response, json: body });
    });

    await testPage.goto("/needs-you-inbox");
    const answers = testPage.getByTestId("inbox-quick-answer");
    await expect(answers).toHaveCount(labels.length, { timeout: 20_000 });
    for (const answer of await answers.all()) {
      const overflow = await answer.evaluate((button) => {
        const range = document.createRange();
        range.selectNodeContents(button);
        const text = range.getBoundingClientRect();
        const box = button.getBoundingClientRect();
        return Math.max(
          box.left - text.left,
          text.right - box.right,
          box.top - text.top,
          text.bottom - box.bottom,
        );
      });
      expect(overflow).toBeLessThanOrEqual(0);
    }
    await testPage.unrouteAll({ behavior: "ignoreErrors" });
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
    await prCapture.screenshot("phone-incomplete-source", {
      caption: "Phone Inbox names an unavailable source",
    });
  });
});
