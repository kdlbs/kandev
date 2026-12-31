import type { Locator } from "@playwright/test";
import { test, expect } from "../../fixtures/test-base";
import { SessionPage } from "../../pages/session-page";
import {
  LONG_REPOSITORY_NAME,
  REPOSITORY_NAMES,
  seedRepositoryCountTasks,
  showSidebarView,
} from "./sidebar-repository-count-helpers";
import {
  readPreviousSidebarViewState,
  restoreSidebarViewState,
} from "./sidebar-running-first-activity-sort-helpers";

const LABEL = "sidebar-task-repository";
const COUNT = "task-repository-count";

async function expectShortenedNameWithCount(label: Locator, row: Locator) {
  const name = label.getByText(LONG_REPOSITORY_NAME, { exact: true });
  expect(await name.evaluate((node) => node.scrollWidth > node.clientWidth)).toBe(true);
  const [countBox, rowBox] = await Promise.all([
    label.getByTestId(COUNT).boundingBox(),
    row.boundingBox(),
  ]);
  expect(countBox!.width).toBeGreaterThan(0);
  expect(countBox!.x + countBox!.width).toBeLessThanOrEqual(rowBox!.x + rowBox!.width);
}

// @covers AC-UI-SIDEBAR-TASK-ROW-PRESENTATION-001.18 AC-UI-SIDEBAR-TASK-ROW-PRESENTATION-001.19
// @covers AC-UI-SIDEBAR-TASK-ROW-PRESENTATION-001.21
test("a task row counts its other repositories and names them on hover and focus", async ({
  testPage,
  apiClient,
  seedData,
  backend,
  prCapture,
}) => {
  const previous = await readPreviousSidebarViewState(apiClient, seedData.workspaceId);
  const tasks = await seedRepositoryCountTasks(apiClient, seedData, backend.tmpDir);
  try {
    await showSidebarView(apiClient, seedData.workspaceId, "none");
    await testPage.goto(`/t/${tasks.one.id}`);
    const session = new SessionPage(testPage);
    await session.waitForLoad();
    const row = (id: string) => session.sidebar.locator(`[data-task-row-id="${id}"]`);

    await expect(row(tasks.one.id).getByTestId(LABEL)).toHaveText("cloud-app");
    await expect(row(tasks.one.id).getByTestId(COUNT)).toHaveCount(0);

    const label = row(tasks.three.id).getByTestId(LABEL);
    await expect(label.getByText("cloud-app", { exact: true })).toBeVisible();
    await expect(label.getByTestId(COUNT)).toHaveText("+2");
    await expect(
      session.sidebar.getByRole("button", { name: /cloud-app, cloud-api, cloud-web/ }),
    ).toHaveCount(1);
    await expectShortenedNameWithCount(row(tasks.long.id).getByTestId(LABEL), row(tasks.long.id));

    const lines = testPage.locator('[data-slot="tooltip-content"] > ul > li');
    await label.hover();
    await expect(lines).toHaveText(REPOSITORY_NAMES);
    await prCapture.screenshot("sidebar-repository-count", {
      caption: "A task row counts its other repositories and lists them on hover.",
    });
    await testPage.mouse.move(0, 0);
    await expect(lines).toHaveCount(0);

    await row(tasks.three.id).focus();
    await testPage.keyboard.press("Tab");
    await expect(label).toBeFocused();
    await expect(lines).toHaveText(REPOSITORY_NAMES);

    await label.click();
    await expect(testPage).toHaveURL(new RegExp(`/t/${tasks.three.id}`));

    // A focused row handles Space itself, so start from a fresh page.
    await testPage.reload();
    await expect(row(tasks.three.id)).toBeVisible();
    const modifier = process.platform === "darwin" ? "Meta" : "Control";
    await testPage.keyboard.down(modifier);
    await testPage.keyboard.press("Space");
    const badge = testPage
      .getByTestId(`recent-task-switcher-item-${tasks.three.id}`)
      .getByTestId("recent-task-switcher-badge-repository");
    await expect(badge.getByTestId(COUNT)).toHaveText("+2");
    await testPage.keyboard.press("Escape");
    await testPage.keyboard.up(modifier);

    await showSidebarView(apiClient, seedData.workspaceId, "repository");
    await testPage.reload();
    await expect(row(tasks.three.id)).toBeVisible();
    await expect(row(tasks.three.id).getByTestId(LABEL)).toHaveCount(0);
  } finally {
    await restoreSidebarViewState(apiClient, seedData.workspaceId, previous);
  }
});
