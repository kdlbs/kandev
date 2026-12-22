import { expect } from "@playwright/test";
import { test } from "../../fixtures/test-base";
import { watchWs } from "../../helpers/causal-waits";
import { SessionPage } from "../../pages/session-page";
import { assertLocatorWithinViewportX } from "../../helpers/layout-assertions";
import {
  PR_SIDEBAR_REFRESH,
  holdTaskPRSync,
  capturePRSidebarRefreshScreenshot,
  publishPRSidebarBackgroundRefresh,
  publishPRSidebarReviewUpdate,
  recordGatewayFrames,
  seedPRSidebarBackgroundRefresh,
} from "./pr-sidebar-background-refresh-fixtures";

// @covers AC-INTEGRATIONS-GITHUB-PR-POLLING-001.8
test("updates an inactive desktop task row from a newer task summary", async ({
  testPage,
  apiClient,
  seedData,
}) => {
  test.setTimeout(120_000);
  const seed = await seedPRSidebarBackgroundRefresh(apiClient, seedData);
  const ws = watchWs(testPage);
  const frames = recordGatewayFrames(testPage);

  await testPage.goto(`/t/${seed.navigationTaskId}`);
  const session = new SessionPage(testPage);
  await session.waitForLoad();

  const targetRow = session.sidebarTaskItem(PR_SIDEBAR_REFRESH.targetTitle);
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
  await expect(testPage).toHaveURL(new RegExp(`/t/${seed.navigationTaskId}`));
  expect(frames.syncRequestsFor(seed.targetTaskId)).toHaveLength(0);
});

// @covers AC-INTEGRATIONS-GITHUB-TASK-PR-ENTRY-001.1 through 001.3, AC-INTEGRATIONS-GITHUB-PR-REVIEW-CONSISTENCY-001.3
test("keeps requested review status on the inactive desktop row through entry and reload", async ({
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

    const targetRow = session.sidebarTaskItem(PR_SIDEBAR_REFRESH.targetTitle);
    await expect(targetRow).toBeVisible();
    const icon = targetRow.getByTestId(`pr-task-icon-${seed.targetTaskId}`);
    await expect(icon).toBeVisible();
    await expect(icon).toHaveClass(/text-sky-400/);
    await expect(testPage).toHaveURL(new RegExp(`/t/${seed.navigationTaskId}`));
    expect(frames.syncRequestsFor(seed.targetTaskId)).toHaveLength(0);
    await capturePRSidebarRefreshScreenshot(testPage, testInfo, "desktop-review-row-blue.png");

    await targetRow.click();
    await expect(testPage).toHaveURL(new RegExp(`/t/${seed.targetTaskId}`));
    const heldSync = await hold.waitForRequest();
    expect(heldSync.payload?.task_id).toBe(seed.targetTaskId);

    const topbar = session.prTopbarButton();
    await expect(topbar).toBeVisible({ timeout: 15_000 });
    await expect(topbar).toHaveAttribute("data-pr-entry-status", "true");
    await expect(topbar).toHaveAttribute("data-pr-number", String(PR_SIDEBAR_REFRESH.prNumber));
    const chip = session.prStatusChip();
    await expect(chip).toBeVisible({ timeout: 15_000 });
    await expect(chip).toHaveAttribute("data-pr-entry-status", "true");
    await expect(chip).toHaveAttribute("data-pr-number", String(PR_SIDEBAR_REFRESH.prNumber));

    hold.release();

    await expect(topbar).not.toHaveAttribute("data-pr-entry-status", "true");
    await expect(topbar).toHaveAttribute("data-pr-ready-to-merge", /^(true|false)$/);
    await expect(chip).not.toHaveAttribute("data-pr-entry-status", "true");
    await expect(session.prTaskIcon(seed.targetTaskId)).toHaveClass(/text-sky-400/);
    await session.hoverPRTopbar();
    const popover = session.prTopbarPopover();
    await expect(popover).toBeVisible({ timeout: 15_000 });
    await expect(session.prReviewRow()).toContainText("2 requested");
    await expect(session.prCommentsRow()).toBeVisible();
    await assertLocatorWithinViewportX(popover, "desktop PR review popover");
    await capturePRSidebarRefreshScreenshot(
      testPage,
      testInfo,
      "desktop-review-detail-two-requested.png",
    );
    await testPage.keyboard.press("Escape");
    await topbar.click();
    const detail = session.prDetailPanel();
    await expect(detail).toBeVisible({ timeout: 15_000 });
    await expect(detail.locator("[data-testid^='change-request-pending-reviewer-']")).toHaveCount(
      2,
    );
    await expect(detail.getByText(PR_SIDEBAR_REFRESH.commentBody, { exact: true })).toBeVisible();

    await testPage.goto(`/t/${seed.navigationTaskId}`);
    const returnedSession = new SessionPage(testPage);
    await returnedSession.waitForLoad();
    await testPage.reload();
    await returnedSession.waitForLoad();
    const returnedIcon = returnedSession
      .sidebarTaskItem(PR_SIDEBAR_REFRESH.targetTitle)
      .getByTestId(`pr-task-icon-${seed.targetTaskId}`);
    await expect(returnedIcon).toHaveClass(/text-sky-400/);
    frames.reset();
    await capturePRSidebarRefreshScreenshot(
      testPage,
      testInfo,
      "desktop-review-row-after-reload.png",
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

    await returnedSession.sidebarTaskItem(PR_SIDEBAR_REFRESH.targetTitle).click();
    await expect(testPage).toHaveURL(new RegExp(`/t/${seed.targetTaskId}`));
    await returnedSession.hoverPRTopbar();
    const clearedPopover = returnedSession.prTopbarPopover();
    await expect(clearedPopover).toBeVisible({ timeout: 15_000 });
    const clearedReviewRow = clearedPopover.getByTestId("pr-review-row");
    await expect(clearedReviewRow).toBeVisible();
    await expect(clearedReviewRow).not.toContainText("requested");
    await expect(clearedPopover.getByTestId("pr-comments-row")).toBeVisible();
    await capturePRSidebarRefreshScreenshot(
      testPage,
      testInfo,
      "desktop-review-comment-remains-gray.png",
    );
  } finally {
    hold.release();
  }
});
