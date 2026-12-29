import { expect, type Locator, type Page } from "@playwright/test";
import type { StoreApi } from "zustand";
import type { AppState } from "@/lib/state/store";
import type { ApiClient } from "../../helpers/api-client";
import type { SeedData } from "../../fixtures/test-base";
import type { PrAssetCapture } from "../../helpers/pr-asset-capture";
import { firstSessionId } from "../../helpers/session";
import { SessionPage } from "../../pages/session-page";

const WORK_ID = "paused-output";
const INITIAL_LINES = 4_800;
const OBSERVED_LINE = numberedLine(2_400);

function numberedLine(index: number): string {
  return `line ${String(index).padStart(5, "0")} ${"x".repeat(28)}`;
}

function numberedLines(from: number, count: number): string {
  return Array.from({ length: count }, (_, offset) => `${numberedLine(from + offset)}\n`).join("");
}

/** Viewport position of one line inside the single output text node. */
function lineTop(detail: Locator, line: string): Promise<number | null> {
  return detail
    .locator("pre")
    .last()
    .evaluate((pre, text) => {
      const node = pre.firstChild;
      const start = node?.textContent?.indexOf(text) ?? -1;
      if (!node || start < 0) return null;
      const range = document.createRange();
      range.setStart(node, start);
      range.setEnd(node, start + text.length);
      return range.getBoundingClientRect().top;
    }, line);
}

/**
 * Resumes and pauses again while the smooth scroll is still running, without
 * any scroll of its own that could stop the animation.
 */
function pauseDuringSmoothScroll(detail: Locator) {
  return detail.evaluate(async (panel) => {
    const frame = () => new Promise((resolve) => requestAnimationFrame(resolve));
    const scroller = panel.querySelector('[data-testid="background-work-detail-scroll"]')!;
    const toggle = panel.querySelector<HTMLElement>(
      '[data-testid="background-work-output-auto-scroll"]',
    )!;
    const start = scroller.scrollTop;
    toggle.click();
    for (let frames = 0; scroller.scrollTop === start && frames < 120; frames += 1) await frame();
    toggle.click();
    // The pause takes effect once React has committed it.
    await frame();
    await frame();
    const paused = scroller.scrollTop;
    for (let frames = 0; frames < 60; frames += 1) await frame();
    return {
      start,
      paused,
      settled: scroller.scrollTop,
      end: scroller.scrollHeight - scroller.clientHeight,
    };
  });
}

export async function expectPausedOutputStaysInPlace({
  apiClient,
  seedData,
  page,
  prCapture,
}: {
  apiClient: ApiClient;
  seedData: SeedData;
  page: Page;
  prCapture: PrAssetCapture;
}): Promise<void> {
  const task = await apiClient.createTaskWithAgent(
    seedData.workspaceId,
    "Paused background output",
    seedData.agentProfileId,
    {
      description: "paused background output",
      repository_ids: [seedData.repositoryId],
      workflow_id: seedData.workflowId,
      workflow_step_id: seedData.startStepId,
    },
  );
  await page.goto(`/t/${task.id}`);
  await new SessionPage(page).waitForLoad();
  const sessionId = await firstSessionId(apiClient, task.id);
  await apiClient.recordBackgroundWorkload(sessionId, {
    work_id: WORK_ID,
    run_id: WORK_ID,
    kind: "shell",
    title: "Run the test suite",
    command: "make test",
    state: "running",
    output: numberedLines(0, INITIAL_LINES),
    capabilities: {
      discovery: "snapshot",
      output: "stream",
      transcript: false,
      parentage: false,
      reasoning_summary: false,
      attributable_usage: false,
    },
    revision: 10,
  });
  await page.getByTestId("dockview-add-panel-btn").first().click();
  await page.getByTestId("add-panel-background-work").click();
  await page.getByTestId(`background-workload-title-${WORK_ID}`).click();
  const detail = page.getByTestId(`background-work-detail-${WORK_ID}`);
  const truncated = detail.getByText(/Earlier output truncated/);
  await expect(detail.locator("pre").last()).toContainText(OBSERVED_LINE);
  await expect(truncated).toHaveCount(0);

  await detail.getByRole("button", { name: "Auto-scroll: on" }).click();
  const scroller = detail.getByTestId("background-work-detail-scroll");
  const initialTop = (await lineTop(detail, OBSERVED_LINE))!;
  const box = (await scroller.boundingBox())!;
  await scroller.evaluate(
    (element, delta) => element.scrollBy({ top: delta, behavior: "instant" }),
    initialTop - (box.y + box.height / 2),
  );
  const before = (await lineTop(detail, OBSERVED_LINE))!;
  expect(before).toBeGreaterThan(box.y);
  expect(before).toBeLessThan(box.y + box.height);

  // 300 lines cross the retained window, then 200 more roll the full window.
  const newest = numberedLine(INITIAL_LINES + 499);
  for (const [from, count] of [
    [INITIAL_LINES, 300],
    [INITIAL_LINES + 300, 200],
  ] as const) {
    await page.evaluate(
      ({ session, workId, chunk }) => {
        (window as Window & { __KANDEV_E2E_STORE__: StoreApi<AppState> }).__KANDEV_E2E_STORE__
          .getState()
          .appendBackgroundWorkloadOutput(session, {
            work_id: workId,
            chunk,
            offset: 0,
          });
      },
      { session: sessionId, workId: WORK_ID, chunk: numberedLines(from, count) },
    );
  }
  await expect(detail.locator("pre").last()).toContainText(newest);
  const after = await lineTop(detail, OBSERVED_LINE);
  expect(after).not.toBeNull();
  expect(Math.abs(after! - before)).toBeLessThanOrEqual(1);
  await expect(truncated).toHaveCount(0);
  await prCapture.screenshot("background-work-paused-output", {
    caption: "Paused job output stays on the same line while the job keeps writing",
  });

  const interrupted = await pauseDuringSmoothScroll(detail);
  await expect(detail.getByRole("button", { name: "Auto-scroll: off" })).toBeVisible();
  expect(interrupted.paused).toBeGreaterThan(interrupted.start);
  expect(interrupted.paused).toBeLessThan(interrupted.end);
  expect(Math.abs(interrupted.settled - interrupted.paused)).toBeLessThanOrEqual(1);

  await detail.getByRole("button", { name: "Auto-scroll: off" }).click();
  await expect(truncated).toHaveCount(1);
  await expect
    .poll(async () => {
      const top = await lineTop(detail, newest);
      return top !== null && top >= box.y && top < box.y + box.height;
    })
    .toBe(true);
  await prCapture.screenshot("background-work-resumed-output", {
    caption: "Turning auto-scroll on returns to the newest job output",
  });
}
