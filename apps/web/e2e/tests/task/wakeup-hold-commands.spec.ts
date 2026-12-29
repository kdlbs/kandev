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

async function openBackgroundWork(page: import("@playwright/test").Page) {
  await page.getByTestId("dockview-add-panel-btn").first().click();
  await page.getByTestId("add-panel-background-work").click();
  const overview = page.locator('[data-testid="background-work-overview"]:visible');
  await expect(overview).toHaveCount(1);
  await expect(overview).toBeVisible();
  return overview;
}

async function openUnreportedCommand(
  page: import("@playwright/test").Page,
  overview: import("@playwright/test").Locator,
  workId: string,
) {
  const card = overview
    .locator('[data-testid^="background-workload-card-"]')
    .filter({ hasText: "sleep 32" });
  await expect(card).toHaveCount(1);
  await card.getByRole("button").click();
  const detail = page.locator(`[data-testid="background-work-detail-${workId}"]:visible`);
  await expect(detail).toHaveCount(1);
  return detail;
}

test("Stop command ends only the unreported group and leaves the held session idle", async ({
  apiClient,
  backend,
  seedData,
  testPage,
  prCapture,
}, testInfo) => {
  test.setTimeout(120_000);
  const files = createWakeupHoldSignalFiles(
    backend,
    `desktop-commands-${Date.now()}-${testInfo.workerIndex}`,
  );
  const fixture = await createWakeupHoldFixture(
    apiClient,
    seedData,
    files.signalFile,
    "Desktop wakeup hold commands",
    WAKEUP_HOLD_COMMANDS_PROMPT,
  );

  try {
    let session = await openWakeupHoldFixture(testPage, fixture);
    await session.cancelAgentButton().click();
    await expectWakeupHoldState(apiClient, fixture.sessionId, "held");
    await expect
      .poll(async () => (await apiClient.getTaskSession(fixture.sessionId)).session.state)
      .toBe("WAITING_FOR_INPUT");
    await waitForWakeupHoldPromptDone(fixture);

    await testPage.reload();
    session = await openWakeupHoldFixture(testPage, fixture, false);
    await expectWakeupHoldState(apiClient, fixture.sessionId, "held");
    await expect(testPage.getByTestId("wakeup-hold-held")).toBeVisible();

    await testPage.getByTestId("dockview-add-panel-btn").first().click();
    await testPage.getByTestId("new-terminal-button").click();
    await expect(testPage.getByTestId("terminal-panel").last()).toBeVisible();
    await session.expectTerminalShellReady();
    await session.typeInTerminal("printf 'terminal-before-stop\\n'");
    await session.expectTerminalHasText("terminal-before-stop");

    const overview = await openBackgroundWork(testPage);
    const { workload: reportedWorkload, processGroups } = await readWakeupHoldReportedWorkload(
      apiClient,
      fixture.sessionId,
    );
    expect(["known", "unknown"]).toContain(processGroups?.status);
    const groups = processGroups?.groups ?? [];
    expect(groups.map((group) => group.command).sort()).toEqual(["sleep 31", "sleep 32"]);
    const reportedGroup = groups.find((group) => group.command === "sleep 31");
    expect(
      reportedGroup?.matched_work_id,
      `reported=${JSON.stringify({
        command: reportedWorkload.command,
        started_at: reportedWorkload.started_at,
      })} process=${JSON.stringify({
        command: reportedGroup?.command,
        started_at: reportedGroup?.started_at,
      })}`,
    ).toBe(reportedWorkload.work_id);
    const visibleCards = overview.locator('[data-testid^="background-workload-card-"]:visible');
    const reported = overview.locator(
      `[data-testid="background-workload-card-${reportedWorkload.work_id}"]:visible`,
    );
    const unreported = visibleCards.filter({ hasText: "sleep 32" });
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
    await prCapture.screenshot("stop-unreported-command-desktop-list", {
      caption: "Background Work lists the unreported command beside the reported sibling",
    });

    const unreportedGroup = groups.find((group) => group.command === "sleep 32");
    if (!unreportedGroup) throw new Error("The unreported process group is missing");
    const detail = await openUnreportedCommand(
      testPage,
      overview,
      `turn-process-group:${unreportedGroup.handle}`,
    );
    await expect(detail.getByTestId("background-work-detail-command-preview")).toContainText(
      "sleep 32",
    );
    await expect(detail).toContainText("Not reported by the agent. Output unavailable.");
    await expect(detail.getByTestId("stop-workload-button")).toContainText("Stop command");
    await prCapture.screenshot("stop-unreported-command-desktop-detail", {
      caption: "The unreported command detail offers a verified Stop command action",
    });

    await detail.getByTestId("stop-workload-button").click();
    await expect(detail.getByTestId("background-work-detail-error")).toHaveCount(0);
    await expect
      .poll(
        async () => {
          const snapshot = await apiClient.listBackgroundWorkloads(fixture.sessionId);
          return snapshot.turn_process_groups?.groups?.some(
            (group) => group.command === "sleep 32",
          );
        },
        { timeout: 10_000 },
      )
      .toBe(false);
    await expect(unreported).toHaveCount(0);
    await expect(reported).toHaveCount(1);
    await expect(reported).toContainText("Running");
    await expectWakeupHoldState(apiClient, fixture.sessionId, "held");
    await expect
      .poll(async () => (await apiClient.getTaskSession(fixture.sessionId)).session.state)
      .toBe("WAITING_FOR_INPUT");
    await session.clickTab("Terminal");
    await session.typeInTerminal("printf 'terminal-after-stop\\n'");
    await session.expectTerminalHasText("terminal-after-stop");
    await session.clickSessionChatTab();
    await expect(testPage.getByTestId("wakeup-hold-held")).toBeVisible();
  } finally {
    await cleanupWakeupHoldFixture(fixture);
  }
});
