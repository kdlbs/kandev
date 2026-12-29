import type { Locator, Page } from "@playwright/test";
import { expect, test } from "../../fixtures/test-base";
import {
  cleanupWakeupHoldFixture,
  createWakeupHoldFixture,
  createWakeupHoldSignalFiles,
  expectWakeupHoldState,
  openWakeupHoldFixture,
  readWakeupHoldReportedWorkload,
  WAKEUP_HOLD_COMMANDS_PROMPT,
  waitForWakeupHoldPromptDone,
} from "./wakeup-hold-helpers";
import { switchMobileTaskView } from "../../helpers/mobile-task-views";
import { switchToTerminalPanel, waitForShellReady } from "../terminal/mobile-terminal-helpers";

async function expectTouchTarget(locator: Locator): Promise<void> {
  const box = await locator.boundingBox();
  expect(box).not.toBeNull();
  expect(box!.height).toBeGreaterThanOrEqual(44);
  expect(box!.width).toBeGreaterThanOrEqual(44);
}

async function expectNoHorizontalOverflow(page: Page): Promise<void> {
  const overflow = await page.evaluate(
    () => document.documentElement.scrollWidth - document.documentElement.clientWidth,
  );
  expect(overflow).toBeLessThanOrEqual(0);
}

async function openBackgroundWorkOnPhone(page: Page) {
  await page.getByTestId("mobile-task-views-trigger").tap();
  await page.getByTestId("mobile-background-work-open").tap();
  const overview = page.getByTestId("background-work-mobile-overview");
  await expect(overview).toBeVisible();
  return overview;
}

test("phone can stop only the unreported command while the held session stays idle", async ({
  apiClient,
  backend,
  seedData,
  testPage,
  prCapture,
}, testInfo) => {
  test.setTimeout(120_000);
  const files = createWakeupHoldSignalFiles(
    backend,
    `phone-commands-${Date.now()}-${testInfo.workerIndex}`,
  );
  const fixture = await createWakeupHoldFixture(
    apiClient,
    seedData,
    files.signalFile,
    "Phone wakeup hold commands",
    WAKEUP_HOLD_COMMANDS_PROMPT,
  );

  try {
    let session = await openWakeupHoldFixture(testPage, fixture);
    await session.cancelAgentButton().tap();
    await expectWakeupHoldState(apiClient, fixture.sessionId, "held");
    await expect
      .poll(async () => (await apiClient.getTaskSession(fixture.sessionId)).session.state)
      .toBe("WAITING_FOR_INPUT");
    await waitForWakeupHoldPromptDone(fixture);

    await testPage.reload();
    session = await openWakeupHoldFixture(testPage, fixture, false);
    await expectWakeupHoldState(apiClient, fixture.sessionId, "held");
    await expect(testPage.getByTestId("wakeup-hold-held")).toBeVisible();

    await switchToTerminalPanel(testPage);
    await waitForShellReady(testPage);
    await session.typeInTerminal("printf 'terminal-before-stop\\n'");
    await session.expectTerminalHasText("terminal-before-stop");
    await switchMobileTaskView(testPage, "Chat");

    const overview = await openBackgroundWorkOnPhone(testPage);
    const { workload: reportedWorkload, processGroups } = await readWakeupHoldReportedWorkload(
      apiClient,
      fixture.sessionId,
    );
    expect(["known", "unknown"]).toContain(processGroups?.status);
    const groups = processGroups?.groups ?? [];
    expect(groups.map((group) => group.command).sort()).toEqual(["sleep 31", "sleep 32"]);
    const reported = overview.getByTestId(`background-workload-card-${reportedWorkload.work_id}`);
    const unreported = overview
      .locator('[data-testid^="background-workload-card-"]')
      .filter({ hasText: "sleep 32" });
    await expect(reported).toHaveCount(1);
    await expect(unreported).toHaveCount(1);
    await expect(reported).toContainText("Running");
    await expect(overview).toHaveAttribute("data-process-groups-status", /^(known|unknown)$/);
    const processGroupsStatus = await overview.getAttribute("data-process-groups-status");
    const inventoryNotice = overview.getByTestId("turn-process-groups-unknown");
    if (processGroupsStatus === "unknown") {
      await expect(inventoryNotice).toBeVisible();
    } else {
      await expect(inventoryNotice).toHaveCount(0);
    }

    await unreported.getByRole("button").tap();
    const detail = testPage.getByTestId("background-work-drawer-detail");
    await expect(detail).toBeVisible();
    await expect(detail).toContainText("Not reported by the agent. Output unavailable.");
    await expect(detail.getByTestId("background-work-detail-command")).toContainText("sleep 32");
    const stop = detail.getByTestId("stop-workload-button");
    await expect(stop).toContainText("Stop command");
    await expectTouchTarget(stop);
    await expectNoHorizontalOverflow(testPage);
    await prCapture.screenshot("stop-unreported-command-phone-detail", {
      caption: "Phone detail makes the reported command and Stop control reachable by touch",
    });

    await stop.tap();
    await expect(unreported).toHaveCount(0);
    await expect(reported).toHaveCount(1);
    await expect(reported).toContainText("Running");
    await expectWakeupHoldState(apiClient, fixture.sessionId, "held");
    await expect
      .poll(async () => (await apiClient.getTaskSession(fixture.sessionId)).session.state)
      .toBe("WAITING_FOR_INPUT");
    await switchToTerminalPanel(testPage);
    await session.typeInTerminal("printf 'terminal-after-stop\\n'");
    await session.expectTerminalHasText("terminal-after-stop");
    await switchMobileTaskView(testPage, "Chat");
    await expect(session.activeChat()).toContainText("Background shell is waiting to finish.");
    await expect(testPage.getByTestId("wakeup-hold-held")).toBeVisible();
    await expectNoHorizontalOverflow(testPage);
  } finally {
    await cleanupWakeupHoldFixture(fixture);
  }
});
