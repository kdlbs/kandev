import type { Locator, Page } from "@playwright/test";
import { test, expect } from "../../fixtures/test-base";
import type { SeedData } from "../../fixtures/test-base";
import type { ApiClient } from "../../helpers/api-client";
import {
  attachIdleRequestCounter,
  expectNoAutomationOrCanvasReads,
  formatIdleRequestReport,
} from "../../helpers/idle-requests";
import {
  PINNED_AUTOMATION_TEST_ID,
  PINNED_CANVAS_TEST_ID,
  createLiveAutomation,
  expectPinnedNavigationReady,
  installPinFlashMonitor,
  seedIdleSurfaceFixture,
  type IdleSurfaceFixture,
} from "../../helpers/idle-live-updates-fixture";

const IDLE_WINDOW_MS = 60_000;
const UI_UPDATE_TIMEOUT_MS = 2_000;

async function openMobileNavigation(page: Page, workspaceId: string): Promise<Locator> {
  await page.goto(`/?workspaceId=${encodeURIComponent(workspaceId)}`);
  await expect(page.getByTestId("kanban-board")).toBeVisible({ timeout: 20_000 });
  await page.getByTestId("app-nav-trigger").tap();
  const menu = page.getByTestId("app-nav-sheet");
  await expect(menu).toBeVisible();
  const automationsHeader = menu
    .getByTestId("mobile-automations-section")
    .getByRole("button", { name: "Automations", exact: true });
  await expect(automationsHeader).toBeVisible();
  if ((await automationsHeader.getAttribute("aria-expanded")) !== "true") {
    await automationsHeader.tap();
  }
  await expect(automationsHeader).toHaveAttribute("aria-expanded", "true");
  return menu;
}

function mobileAutomationRow(menu: Locator, automationId: string): Locator {
  return menu
    .getByTestId("mobile-automations-section")
    .locator(`a[href="/automations/${automationId}"]`);
}

async function expectMobileAutomationRow(
  menu: Locator,
  automationId: string,
  expectedName: string,
): Promise<Locator> {
  const row = mobileAutomationRow(menu, automationId);
  await expect(row).toBeVisible({ timeout: UI_UPDATE_TIMEOUT_MS });
  await expect(row.getByTestId("mobile-automation-name")).toHaveText(expectedName, {
    timeout: UI_UPDATE_TIMEOUT_MS,
  });
  return row;
}

async function runMobileAutomationChanges(
  menu: Locator,
  apiClient: ApiClient,
  seedData: SeedData,
  liveAutomationIds: string[],
): Promise<void> {
  const createdId = await createLiveAutomation(apiClient, seedData, "Phone live automation");
  liveAutomationIds.push(createdId);
  await expectMobileAutomationRow(menu, createdId, "Phone live automation");

  await apiClient.wsRequest("automation.update", {
    id: createdId,
    name: "Phone renamed automation",
  });
  const row = await expectMobileAutomationRow(menu, createdId, "Phone renamed automation");

  await apiClient.seedAutomationRun(createdId, "triggered");
  await expect(row.getByTestId("mobile-automation-status")).toContainText("Running", {
    timeout: UI_UPDATE_TIMEOUT_MS,
  });

  await apiClient.wsRequest("automation.delete", { id: createdId });
  liveAutomationIds.length = 0;
  await expect(mobileAutomationRow(menu, createdId)).toHaveCount(0, {
    timeout: UI_UPDATE_TIMEOUT_MS,
  });
}

async function deleteLiveAutomations(
  apiClient: ApiClient,
  liveAutomationIds: readonly string[],
): Promise<void> {
  for (const id of liveAutomationIds) {
    await apiClient.wsRequest("automation.delete", { id }).catch(() => undefined);
  }
}

test.describe("idle live updates on phone", () => {
  // @covers AC-PLATFORM-IDLE-LIVE-UPDATES-001.1 AC-PLATFORM-IDLE-LIVE-UPDATES-002.1 AC-PLATFORM-IDLE-LIVE-UPDATES-003.1
  test("an open idle phone navigation stays quiet and updates from API changes", async ({
    testPage,
    apiClient,
    seedData,
  }) => {
    test.setTimeout(240_000);
    const fixture: IdleSurfaceFixture = await seedIdleSurfaceFixture(testPage, apiClient, seedData);
    const liveAutomationIds: string[] = [];
    try {
      const counter = attachIdleRequestCounter(testPage);
      const menu = await openMobileNavigation(testPage, seedData.workspaceId);
      await expectPinnedNavigationReady(menu, fixture.target);
      const monitor = await installPinFlashMonitor(testPage, {
        scopeTestId: "app-nav-sheet",
        canvasTestId: PINNED_CANVAS_TEST_ID,
        automationTestId: PINNED_AUTOMATION_TEST_ID,
        expected: {
          canvasTitle: fixture.target.canvasTitle,
          canvasHref: fixture.target.canvasHref,
          automationName: fixture.target.automationName,
        },
      });

      const idleReport = await counter.measure(
        IDLE_WINDOW_MS,
        "an open idle phone navigation surface has no event for an absent request; the absence is the assertion",
      );
      expectNoAutomationOrCanvasReads(idleReport);

      await runMobileAutomationChanges(menu, apiClient, seedData, liveAutomationIds);
      const violations = await monitor.stop();
      expect(
        violations,
        `Pinned phone navigation flashed unavailable or unknown:\n${violations.join("\n")}\n${formatIdleRequestReport(idleReport)}`,
      ).toEqual([]);
      await expect(menu).toBeVisible();
      await expectPinnedNavigationReady(menu, fixture.target);
    } finally {
      await deleteLiveAutomations(apiClient, liveAutomationIds);
      await fixture.cleanup();
    }
  });
});
