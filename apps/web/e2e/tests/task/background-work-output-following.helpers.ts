import { expect, type Locator, type Page } from "@playwright/test";
import type { StoreApi } from "zustand";
import type { AppState } from "@/lib/state/store";
import type { ApiClient } from "../../helpers/api-client";
import type { SeedData } from "../../fixtures/test-base";
import type { PrAssetCapture } from "../../helpers/pr-asset-capture";
import { firstSessionId } from "../../helpers/session";
import { SessionPage } from "../../pages/session-page";

const WORK_ID = "following-output";
const TITLE = "Following output";
const INITIAL_LINES = 800;
const APPENDED_LINES = 100;

function numberedLine(index: number): string {
  return `line ${String(index).padStart(5, "0")} ${"x".repeat(28)}`;
}

function numberedLines(from: number, count: number): string {
  return Array.from({ length: count }, (_, offset) => `${numberedLine(from + offset)}\n`).join("");
}

async function lineIsInsideScroller(detail: Locator, line: string): Promise<boolean> {
  return detail.evaluate((panel, text) => {
    const scroller = panel.querySelector<HTMLElement>(
      '[data-testid="background-work-detail-scroll"]',
    )!;
    const pres = panel.querySelectorAll<HTMLPreElement>("pre");
    const node = pres[pres.length - 1]?.firstChild;
    const start = node?.textContent?.indexOf(text) ?? -1;
    if (!node || start < 0) return false;
    const range = document.createRange();
    range.setStart(node, start);
    range.setEnd(node, start + text.length);
    const lineBox = range.getBoundingClientRect();
    const scrollerBox = scroller.getBoundingClientRect();
    return lineBox.top >= scrollerBox.top - 1 && lineBox.bottom <= scrollerBox.bottom + 1;
  }, line);
}

export async function expectNewestOutputAfterTabReturn({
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
    "Following background output",
    seedData.agentProfileId,
    {
      description: "following background output",
      repository_ids: [seedData.repositoryId],
      workflow_id: seedData.workflowId,
      workflow_step_id: seedData.startStepId,
    },
  );
  await page.goto(`/t/${task.id}`);
  const session = new SessionPage(page);
  await session.waitForLoad();
  const sessionId = await firstSessionId(apiClient, task.id);
  await apiClient.recordBackgroundWorkload(sessionId, {
    work_id: WORK_ID,
    run_id: WORK_ID,
    kind: "shell",
    title: TITLE,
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
  const scroller = detail.getByTestId("background-work-detail-scroll");
  await expect(detail.locator("pre").last()).toContainText(numberedLine(INITIAL_LINES - 1));

  await session.sessionTabBySessionId(sessionId).click();
  await expect.poll(() => scroller.evaluate((element) => element.clientHeight)).toBe(0);
  const newest = numberedLine(INITIAL_LINES + APPENDED_LINES - 1);
  await page.evaluate(
    ({ session: sessionKey, workId, chunk }) => {
      const store = (window as Window & { __KANDEV_E2E_STORE__: StoreApi<AppState> })
        .__KANDEV_E2E_STORE__;
      store.getState().appendBackgroundWorkloadOutput(sessionKey, {
        work_id: workId,
        chunk,
        offset: 0,
      });
      const current = store
        .getState()
        .backgroundWork.workloadsBySessionId[
          sessionKey
        ]?.find((workload) => workload.work_id === workId);
      if (!current) throw new Error("background workload missing before completion");
      const { output: _output, ...withoutOutput } = current;
      store.getState().updateBackgroundWorkload(sessionKey, {
        ...withoutOutput,
        state: "completed",
        exit_code: 0,
        revision: current.revision + 1,
      });
    },
    { session: sessionId, workId: WORK_ID, chunk: numberedLines(INITIAL_LINES, APPENDED_LINES) },
  );

  await page.locator(`.dv-tab:has([data-workload-id="${WORK_ID}"])`).click();
  await expect(detail).toBeVisible();
  await expect
    .poll(() => lineIsInsideScroller(detail, newest), {
      message: "returning to the job tab should show the newest line",
    })
    .toBe(true);
  await prCapture.screenshot("background-work-returned-output", {
    caption: "Returning to the job tab shows the newest job output",
  });

  const scrolledUpTo = await scroller.evaluate((element) => {
    const bottom = element.scrollHeight - element.clientHeight;
    element.scrollTop = Math.max(0, bottom - 600);
    return element.scrollTop;
  });
  await session.sessionTabBySessionId(sessionId).click();
  await expect.poll(() => scroller.evaluate((element) => element.clientHeight)).toBe(0);
  await page.locator(`.dv-tab:has([data-workload-id="${WORK_ID}"])`).click();
  await expect(detail).toBeVisible();
  await expect.poll(() => scroller.evaluate((element) => element.clientHeight)).toBeGreaterThan(0);
  const afterReturn = await scroller.evaluate(async (element) => {
    const frame = () => new Promise((resolve) => requestAnimationFrame(resolve));
    for (let frames = 0; frames < 5; frames += 1) await frame();
    return element.scrollTop;
  });
  expect(Math.abs(afterReturn - scrolledUpTo)).toBeLessThanOrEqual(1);
}
