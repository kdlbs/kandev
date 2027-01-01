import { openPhoneTaskSwitcher } from "../../helpers/phone-task-navigation";
import { expect } from "@playwright/test";
import { test } from "../../fixtures/test-base";
import { watchWs } from "../../helpers/causal-waits";
import { SessionPage } from "../../pages/session-page";
import {
  assertLocatorWithinViewportX,
  assertNoDocumentHorizontalOverflow,
} from "../../helpers/layout-assertions";
import {
  capturePRSidebarRefreshScreenshot,
  PR_SIDEBAR_REFRESH,
  holdTaskPRSync,
  publishPRSidebarBackgroundRefresh,
  publishPRSidebarReviewUpdate,
  recordGatewayFrames,
  seedPRSidebarBackgroundRefresh,
} from "./pr-sidebar-background-refresh-fixtures";

// @covers AC-INTEGRATIONS-GITHUB-PR-POLLING-001.8
test("updates an unopened phone task row while the picker stays open", async ({
  testPage,
  apiClient,
  seedData,
}) => {
  test.setTimeout(120_000);
  const seed = await seedPRSidebarBackgroundRefresh(apiClient, seedData);
  const ws = watchWs(testPage);
  const frames = recordGatewayFrames(testPage);

  await testPage.goto(`/t/${seed.navigationTaskId}`);
  await new SessionPage(testPage).waitForLoad();

  await openPhoneTaskSwitcher(testPage);
  const picker = testPage.getByRole("dialog", { name: "Tasks" });
  await expect(picker).toBeVisible();
  const targetRow = picker
    .getByTestId("sidebar-task-item")
    .filter({ hasText: PR_SIDEBAR_REFRESH.targetTitle });
  await expect(targetRow).toBeVisible();
  const icon = targetRow.getByTestId(`pr-task-icon-${seed.targetTaskId}`);
  await expect(icon).toBeVisible();
  await expect(icon).toHaveAttribute("data-pr-state", /^(open|Open)$/);

  frames.reset();
  const summary = ws.waitForEvent("task.status_summary.updated", {
    where: (payload) => {
      if (payload.task_id !== seed.targetTaskId) return false;
      const summaryPayload = payload.status_summary as
        | { pull_request?: { state?: string } }
        | undefined;
      return summaryPayload?.pull_request?.state === "merged";
    },
  });
  await publishPRSidebarBackgroundRefresh(apiClient, seedData, seed, "merged");
  await summary;

  await expect(icon).toHaveAttribute("data-pr-state", /^(merged|Merged)$/);
  await expect(picker).toBeVisible();
  await expect(testPage).toHaveURL(new RegExp(`/t/${seed.navigationTaskId}`));
  expect(frames.syncRequestsFor(seed.targetTaskId)).toHaveLength(0);
});

// @covers AC-INTEGRATIONS-GITHUB-TASK-PR-ENTRY-001.1 through 001.3, AC-INTEGRATIONS-GITHUB-PR-REVIEW-CONSISTENCY-001.3
test("keeps requested review status on the phone row through entry and reload", async ({
  testPage,
  apiClient,
  seedData,
}, testInfo) => {
  test.setTimeout(180_000);
  const seed = await seedPRSidebarBackgroundRefresh(apiClient, seedData);
  const hold = await holdTaskPRSync(testPage, seed.targetTaskId);
  const ws = watchWs(testPage);
  const frames = recordGatewayFrames(testPage);
  try {
    await testPage.goto(`/t/${seed.navigationTaskId}`);
    const session = new SessionPage(testPage);
    await session.waitForLoad();

    await openPhoneTaskSwitcher(testPage);
    const picker = testPage.getByRole("dialog", { name: "Tasks" });
    await expect(picker).toBeVisible();
    const targetRow = picker
      .getByTestId("sidebar-task-item")
      .filter({ hasText: PR_SIDEBAR_REFRESH.targetTitle });
    await expect(targetRow).toBeVisible();
    const icon = targetRow.getByTestId(`pr-task-icon-${seed.targetTaskId}`);
    await expect(icon).toBeVisible();
    await expect(icon).toHaveClass(/text-sky-400/);
    await expect(testPage).toHaveURL(new RegExp(`/t/${seed.navigationTaskId}`));
    expect(frames.syncRequestsFor(seed.targetTaskId)).toHaveLength(0);
    await capturePRSidebarRefreshScreenshot(testPage, testInfo, "mobile-review-picker-blue.png");

    await targetRow.getByText(PR_SIDEBAR_REFRESH.targetTitle, { exact: true }).tap();
    await expect(testPage).toHaveURL(new RegExp(`/t/${seed.targetTaskId}`));
    const heldSync = await hold.waitForRequest();
    expect(heldSync.payload?.task_id).toBe(seed.targetTaskId);

    const chip = session.prStatusChip();
    await expect(chip).toBeVisible({ timeout: 15_000 });
    await expect(chip).toHaveAttribute("data-pr-entry-status", "true");
    await expect(chip).toHaveAttribute("data-pr-number", String(PR_SIDEBAR_REFRESH.prNumber));

    hold.release();

    await expect(chip).not.toHaveAttribute("data-pr-entry-status", "true");
    await expect(chip).toHaveAttribute("aria-haspopup", "dialog");
    await chip.tap();
    const drawer = session.prStatusChipDrawer();
    await expect(drawer).toBeVisible({ timeout: 15_000 });
    await expect(session.prStatusChipPopoverInner()).toBeVisible({ timeout: 15_000 });
    await expect(drawer.getByTestId("pr-review-row")).toContainText("2 requested");
    await expect(drawer.getByTestId("pr-comments-row")).toBeVisible();
    await assertLocatorWithinViewportX(drawer, "phone PR status drawer");
    await assertNoDocumentHorizontalOverflow(testPage, "phone requested-review drawer");
    await capturePRSidebarRefreshScreenshot(
      testPage,
      testInfo,
      "mobile-review-drawer-two-requested.png",
    );

    await testPage.goto(`/t/${seed.navigationTaskId}`);
    await session.waitForLoad();
    await testPage.reload();
    await session.waitForLoad();
    await openPhoneTaskSwitcher(testPage);
    const returnedPicker = testPage.getByRole("dialog", { name: "Tasks" });
    await expect(returnedPicker).toBeVisible();
    const returnedTargetRow = returnedPicker
      .getByTestId("sidebar-task-item")
      .filter({ hasText: PR_SIDEBAR_REFRESH.targetTitle });
    const returnedIcon = returnedTargetRow.getByTestId(`pr-task-icon-${seed.targetTaskId}`);
    await expect(returnedIcon).toHaveClass(/text-sky-400/);
    frames.reset();
    await capturePRSidebarRefreshScreenshot(
      testPage,
      testInfo,
      "mobile-review-picker-after-reload.png",
    );

    const clearedSummary = ws.waitForEvent("task.status_summary.updated", {
      where: (payload) => {
        if (payload.task_id !== seed.targetTaskId) return false;
        const summaryPayload = payload.status_summary as
          | { pull_request?: { aggregate_state?: string } }
          | undefined;
        return summaryPayload?.pull_request?.aggregate_state === "blocked";
      },
    });
    await publishPRSidebarReviewUpdate(apiClient, seedData, seed, false);
    await clearedSummary;
    await expect(returnedIcon).toHaveClass(/text-muted-foreground/);
    expect(frames.syncRequestsFor(seed.targetTaskId)).toHaveLength(0);

    await returnedTargetRow.getByText(PR_SIDEBAR_REFRESH.targetTitle, { exact: true }).tap();
    await expect(testPage).toHaveURL(new RegExp(`/t/${seed.targetTaskId}`));
    await expect(session.prStatusChip()).toBeVisible({ timeout: 15_000 });
    await session.prStatusChip().tap();
    const clearedDrawer = session.prStatusChipDrawer();
    await expect(clearedDrawer).toBeVisible({ timeout: 15_000 });
    const clearedReviewRow = clearedDrawer.getByTestId("pr-review-row");
    await expect(clearedReviewRow).toBeVisible();
    await expect(clearedReviewRow).not.toContainText("requested");
    await expect(clearedDrawer.getByTestId("pr-comments-row")).toBeVisible();
    await assertLocatorWithinViewportX(clearedDrawer, "phone PR comments drawer after removal");
    await assertNoDocumentHorizontalOverflow(testPage, "phone PR comments drawer after removal");
    await capturePRSidebarRefreshScreenshot(
      testPage,
      testInfo,
      "mobile-review-comment-remains-gray.png",
    );
  } finally {
    hold.release();
  }
});
