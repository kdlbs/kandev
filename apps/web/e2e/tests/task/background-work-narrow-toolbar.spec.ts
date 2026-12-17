import { writeFile } from "node:fs/promises";
import type { TestInfo } from "@playwright/test";
import type { Locator, Page } from "@playwright/test";
import { expect, test } from "../../fixtures/test-base";
import type { BackendContext } from "../../fixtures/backend";
import type { SeedData } from "../../fixtures/test-base";
import { watchWs } from "../../helpers/causal-waits";
import { resizeColumnViaSplitview } from "../../helpers/dockview-resize";
import { firstSessionId } from "../../helpers/session";
import type { ApiClient } from "../../helpers/api-client";
import { SessionPage } from "../../pages/session-page";

const WORK_ID = "localized-narrow-actions";
const COMMAND = "timeout 77 sprite exec -- printf local-language-review";

type Hitbox = {
  left: number;
  right: number;
  center: { x: number; y: number };
  contentFits: boolean;
  centerReceivesPointer: boolean;
};

type PaneBounds = {
  left: number;
  right: number;
  innerWidth: number;
  contentWidth: number;
};

function expectControlReachable(control: Hitbox, pane: PaneBounds) {
  expect(pane.contentWidth).toBeLessThanOrEqual(pane.innerWidth);
  expect(control.left).toBeGreaterThanOrEqual(pane.left - 1);
  expect(control.right).toBeLessThanOrEqual(pane.right + 1);
  expect(control.contentFits).toBe(true);
  expect(control.centerReceivesPointer).toBe(true);
}

async function openBackgroundOverview(page: Page) {
  await page.getByTestId("dockview-add-panel-btn").first().click();
  await page.getByTestId("add-panel-background-work").click();
  await expect(page.getByTestId("background-work-overview")).toBeVisible();
}

async function moveWorkloadToRightDock(page: Page, panelId: string) {
  await page.evaluate((id) => {
    type Panel = {
      group: unknown;
      api: { moveTo(options: { group: unknown; position: "center" }): void };
    };
    type DockApi = {
      getPanel(id: string): Panel | undefined;
      addPanel(options: {
        id: string;
        component: string;
        title: string;
        position: { referencePanel: string; direction: "right" };
      }): void;
    };
    const api = (window as Window & { __dockviewApi__?: DockApi }).__dockviewApi__;
    if (!api?.getPanel(id)) throw new Error("The workload detail panel must be open");
    if (!api.getPanel("files")) {
      api.addPanel({
        id: "files",
        component: "files",
        title: "Files",
        position: { referencePanel: id, direction: "right" },
      });
    }
    const files = api.getPanel("files");
    if (!files) throw new Error("The right split did not open");
    api.getPanel(id)!.api.moveTo({ group: files.group, position: "center" });
  }, panelId);
  await page.locator(`.dv-tab:has([data-workload-id="${WORK_ID}"])`).click();
}

async function openLocalizedNarrowDetail({
  apiClient,
  seedData,
  page,
  backend,
  rightDockWidth = 200,
}: {
  apiClient: ApiClient;
  seedData: SeedData;
  page: Page;
  backend: BackendContext;
  rightDockWidth?: number;
}) {
  await page
    .context()
    .addCookies([{ name: "kandev_locale", value: "pt-pt", url: backend.baseUrl }]);
  await page.setViewportSize({ width: 1440, height: 900 });
  const task = await apiClient.createTaskWithAgent(
    seedData.workspaceId,
    "Localized narrow background actions",
    seedData.agentProfileId,
    {
      description: "keep localized output and command actions reachable",
      repository_ids: [seedData.repositoryId],
      workflow_id: seedData.workflowId,
      workflow_step_id: seedData.startStepId,
    },
  );
  const ws = watchWs(page);
  await page.goto(`/t/${task.id}`);
  const session = new SessionPage(page);
  await session.waitForLoad();
  await session.waitForDockviewReady();
  const sessionId = await firstSessionId(apiClient, task.id);
  const workloadUpdate = ws.waitForEvent("session.background_work.updated");
  await apiClient.recordBackgroundWorkload(sessionId, {
    work_id: WORK_ID,
    run_id: WORK_ID,
    kind: "shell",
    title: COMMAND,
    state: "running",
    output: "Review Portuguese output",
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
  await workloadUpdate;

  await openBackgroundOverview(page);
  await page.getByTestId(`background-workload-title-${WORK_ID}`).click();
  const detail = page.getByTestId(`background-work-detail-${WORK_ID}`);
  await expect(detail.getByText("Review Portuguese output", { exact: true })).toBeVisible();
  await moveWorkloadToRightDock(page, `background-work:${sessionId}:${WORK_ID}`);
  expect(await resizeColumnViaSplitview(page, "right", rightDockWidth)).toBe(rightDockWidth);
  return detail;
}

async function measureOutputActions(detail: Locator) {
  return detail.evaluate((panel) => {
    const toolbar = panel.querySelector<HTMLElement>(
      '[data-testid="background-work-detail-toolbar"]',
    )!;
    const pane = toolbar.getBoundingClientRect();
    const describe = (testId: string) => {
      const element = toolbar.querySelector<HTMLElement>(`[data-testid="${testId}"]`)!;
      const box = element.getBoundingClientRect();
      const target = document.elementFromPoint(box.x + box.width / 2, box.y + box.height / 2);
      return {
        left: box.left,
        right: box.right,
        center: { x: box.x + box.width / 2, y: box.y + box.height / 2 },
        contentFits: element.scrollWidth <= element.clientWidth,
        centerReceivesPointer: target !== null && element.contains(target),
      };
    };

    return {
      left: pane.left,
      right: pane.right,
      width: pane.width,
      innerWidth: toolbar.clientWidth,
      contentWidth: toolbar.scrollWidth,
      autoScroll: describe("background-work-output-auto-scroll"),
      clear: describe("background-work-output-clear"),
    };
  });
}

async function measureCommandActions(detail: Locator) {
  return detail.evaluate((panel) => {
    const scroll = panel.querySelector<HTMLElement>(
      '[data-testid="background-work-detail-scroll"]',
    )!;
    const pane = scroll.getBoundingClientRect();
    const describe = (testId: string) => {
      const element = panel.querySelector<HTMLElement>(`[data-testid="${testId}"]`)!;
      const box = element.getBoundingClientRect();
      const target = document.elementFromPoint(box.x + box.width / 2, box.y + box.height / 2);
      return {
        left: box.left,
        right: box.right,
        center: { x: box.x + box.width / 2, y: box.y + box.height / 2 },
        contentFits: element.scrollWidth <= element.clientWidth,
        centerReceivesPointer: target !== null && element.contains(target),
      };
    };

    return {
      left: pane.left,
      right: pane.right,
      innerWidth: scroll.clientWidth,
      contentWidth: scroll.scrollWidth,
      show: describe("background-work-command-toggle"),
      copy: describe("background-work-copy-command"),
    };
  });
}

async function saveGeometry(
  info: TestInfo,
  geometry: unknown,
  fileName = "portuguese-minimum-dock-geometry.json",
) {
  const path = info.outputPath(fileName);
  await writeFile(path, JSON.stringify(geometry, null, 2));
  await info.attach("portuguese-minimum-dock-geometry", {
    path,
    contentType: "application/json",
  });
}

test("wraps Portuguese output and command controls within a 200px right dock", async ({
  apiClient,
  seedData,
  testPage,
  backend,
  prCapture,
}, testInfo) => {
  test.setTimeout(120_000);
  const detail = await openLocalizedNarrowDetail({
    apiClient,
    seedData,
    page: testPage,
    backend,
  });
  const toolbar = await measureOutputActions(detail);
  const command = await measureCommandActions(detail);
  await prCapture.screenshot("background-work-pt-200-output-before-actions", {
    caption: "Portuguese output and command actions wrap inside a 200px right dock",
  });

  expect(toolbar.width).toBe(200);
  expect(toolbar.contentWidth).toBeLessThanOrEqual(toolbar.innerWidth);
  expectControlReachable(toolbar.autoScroll, toolbar);
  expectControlReachable(toolbar.clear, toolbar);
  expect(command.contentWidth).toBeLessThanOrEqual(command.innerWidth);
  expectControlReachable(command.show, command);
  expectControlReachable(command.copy, command);

  await testPage.mouse.click(toolbar.autoScroll.center.x, toolbar.autoScroll.center.y);
  await expect(detail.getByTestId("background-work-output-auto-scroll")).toHaveText(
    "Rolagem automática: desligada",
  );
  const outputAfterToggle = await measureOutputActions(detail);
  expectControlReachable(outputAfterToggle.clear, outputAfterToggle);
  await testPage.mouse.click(outputAfterToggle.clear.center.x, outputAfterToggle.clear.center.y);
  await expect(detail.getByText("Review Portuguese output", { exact: true })).toHaveCount(0);
  const outputAfterClear = await measureOutputActions(detail);

  const commandAfterClear = await measureCommandActions(detail);
  expectControlReachable(commandAfterClear.copy, commandAfterClear);
  await testPage.context().grantPermissions(["clipboard-read", "clipboard-write"]);
  await testPage.mouse.click(commandAfterClear.copy.center.x, commandAfterClear.copy.center.y);
  await expect(detail.getByRole("status")).toHaveText("Comando copiado");
  await expect.poll(() => testPage.evaluate(() => navigator.clipboard.readText())).toBe(COMMAND);

  const commandAfterCopy = await measureCommandActions(detail);
  const outputAfterCopy = await measureOutputActions(detail);
  await prCapture.screenshot("background-work-pt-200-command-copied", {
    caption: "Copy feedback and both command actions remain clickable at 200px",
  });
  expect(commandAfterCopy.contentWidth).toBeLessThanOrEqual(commandAfterCopy.innerWidth);
  expectControlReachable(commandAfterCopy.show, commandAfterCopy);
  expectControlReachable(commandAfterCopy.copy, commandAfterCopy);
  expect(outputAfterCopy.contentWidth).toBeLessThanOrEqual(outputAfterCopy.innerWidth);
  expectControlReachable(outputAfterCopy.autoScroll, outputAfterCopy);
  expectControlReachable(outputAfterCopy.clear, outputAfterCopy);
  await saveGeometry(testInfo, {
    viewport: { width: 1440, height: 900 },
    locale: "pt-pt",
    rightDockWidth: 200,
    beforeActions: { toolbar, command },
    afterAutoScrollToggle: outputAfterToggle,
    afterClear: { toolbar: outputAfterClear, command: commandAfterClear },
    afterCopyFeedback: { toolbar: outputAfterCopy, command: commandAfterCopy },
  });
  await testPage.mouse.click(commandAfterCopy.copy.center.x, commandAfterCopy.copy.center.y);
  await expect.poll(() => testPage.evaluate(() => navigator.clipboard.readText())).toBe(COMMAND);
  await testPage.mouse.click(commandAfterCopy.show.center.x, commandAfterCopy.show.center.y);
  await expect(detail.getByTestId("background-work-detail-command")).toContainText(
    "local-language-review",
  );
});

test("keeps both Portuguese auto-scroll labels and Clear reachable at 180px", async ({
  apiClient,
  seedData,
  testPage,
  backend,
  prCapture,
}, testInfo) => {
  test.setTimeout(120_000);
  const detail = await openLocalizedNarrowDetail({
    apiClient,
    seedData,
    page: testPage,
    backend,
    rightDockWidth: 180,
  });
  const toolbar = detail.getByTestId("background-work-detail-toolbar");
  const autoScroll = toolbar.getByTestId("background-work-output-auto-scroll");
  const initial = await measureOutputActions(detail);
  expect(initial.width).toBe(180);
  await expect(autoScroll).toHaveText("Rolagem automática: ligada");
  expectControlReachable(initial.autoScroll, initial);
  expectControlReachable(initial.clear, initial);
  await saveGeometry(
    testInfo,
    { viewport: { width: 1440, height: 900 }, locale: "pt-pt", autoScrollOn: initial },
    "portuguese-auto-scroll-on-geometry.json",
  );
  await prCapture.screenshot("background-work-pt-180-autoscroll-on", {
    caption: "Both Portuguese output controls fit at the 180px minimum dock width",
  });

  await testPage.mouse.click(initial.autoScroll.center.x, initial.autoScroll.center.y);
  await expect(autoScroll).toHaveText("Rolagem automática: desligada");
  const offState = await measureOutputActions(detail);
  await saveGeometry(
    testInfo,
    { viewport: { width: 1440, height: 900 }, locale: "pt-pt", autoScrollOff: offState },
    "portuguese-auto-scroll-off-geometry.json",
  );
  expectControlReachable(offState.autoScroll, offState);
  expectControlReachable(offState.clear, offState);
  await prCapture.screenshot("background-work-pt-180-autoscroll-off", {
    caption: "The longer disabled label wraps and Clear remains reachable at 180px",
  });

  await testPage.mouse.click(offState.autoScroll.center.x, offState.autoScroll.center.y);
  await expect(autoScroll).toHaveText("Rolagem automática: ligada");
  const onAgain = await measureOutputActions(detail);
  expectControlReachable(onAgain.autoScroll, onAgain);
  expectControlReachable(onAgain.clear, onAgain);
  await testPage.mouse.click(onAgain.clear.center.x, onAgain.clear.center.y);
  await expect(detail.getByText("Review Portuguese output", { exact: true })).toHaveCount(0);
  const afterClear = await measureOutputActions(detail);
  expectControlReachable(afterClear.autoScroll, afterClear);
  expectControlReachable(afterClear.clear, afterClear);
  await prCapture.screenshot("background-work-pt-180-output-cleared", {
    caption: "Clear remains a physical pointer target at the 180px minimum dock width",
  });
  await saveGeometry(testInfo, {
    viewport: { width: 1440, height: 900 },
    locale: "pt-pt",
    rightDockWidth: 180,
    autoScrollOn: initial,
    autoScrollOff: offState,
    autoScrollRestored: onAgain,
    afterClear,
  });
});
