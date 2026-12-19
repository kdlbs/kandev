import { test, expect } from "../../fixtures/test-base";
import { SessionPage } from "../../pages/session-page";
import { dwell } from "../../helpers/causal-waits";
import {
  holdInitialMembership,
  holdInitialTaskIdentity,
  registerRemovalSettingsHooks,
  REMOVAL_PRIMARY_TEXT,
  seedRemovalChoiceTask,
} from "../../helpers/session-removal";
import { waitForActiveTaskSession } from "../../helpers/session-store";
import {
  newestStoredMessageId,
  observeReadTraffic,
  sessionReadState,
} from "../../helpers/unread-divider";
import {
  expectConversationRouteAfterRemoval,
  expectPrimarySwapDuringRouteAdmission,
} from "../../helpers/session-route-admission";

registerRemovalSettingsHooks(test);

test.describe("owned removal transcript visibility", () => {
  // @covers AC-TASKS-TASK-UNREAD-DOT-001.6, AC-TASKS-TASK-UNREAD-DOT-001.17
  test("opens a Command Panel conversation after a settled same-task removal", async ({
    testPage,
    desktopTestPage,
    apiClient,
    seedData,
  }) => {
    await expectConversationRouteAfterRemoval(testPage, desktopTestPage, apiClient, seedData);
    await testPage.screenshot({ path: test.info().outputPath("explicit-route-after-removal.png") });
  });

  for (const [mode, moveOutcome] of [
    ["hidden", undefined],
    ["failed-workflow", "failed"],
    ["agentless-workflow", "agentless"],
    ["skip-prompt-workflow", "skip"],
  ] as const) {
    // @covers AC-TASKS-TASK-UNREAD-DOT-001.6, AC-TASKS-TASK-UNREAD-DOT-001.12
    test(`opens an explicit conversation route across ${mode}`, async ({
      testPage,
      desktopTestPage,
      apiClient,
      seedData,
    }) => {
      const closeBehavior = (await apiClient.getUserSettings()).agent_tab_close_behavior;
      try {
        if (mode === "hidden")
          await apiClient.saveUserSettings({ agent_tab_close_behavior: "hide_panel" });
        await expectConversationRouteAfterRemoval(testPage, desktopTestPage, apiClient, seedData, {
          hideTarget: mode === "hidden",
          moveOutcome,
        });
        await testPage.screenshot({ path: test.info().outputPath(`explicit-route-${mode}.png`) });
      } finally {
        await apiClient.saveUserSettings({ agent_tab_close_behavior: closeBehavior });
      }
    });
  }

  // @covers AC-TASKS-TASK-UNREAD-DOT-001.6, AC-TASKS-TASK-UNREAD-DOT-001.17
  test("uses the post-swap primary across independent initial HTTP legs", async ({
    testPage,
    desktopTestPage,
    apiClient,
    seedData,
  }) => {
    await expectPrimarySwapDuringRouteAdmission(testPage, desktopTestPage, apiClient, seedData);
    await testPage.screenshot({ path: test.info().outputPath("primary-snapshot-reconciled.png") });
  });

  // @covers AC-TASKS-TASK-UNREAD-DOT-001.6, AC-TASKS-TASK-UNREAD-DOT-001.17
  test("uses a primary created after the initial membership snapshot", async ({
    testPage,
    desktopTestPage,
    apiClient,
    seedData,
  }) => {
    await expectPrimarySwapDuringRouteAdmission(testPage, desktopTestPage, apiClient, seedData, {
      createAfterMembership: true,
    });
    await testPage.screenshot({ path: test.info().outputPath("created-primary-reconciled.png") });
  });

  // @covers AC-TASKS-TASK-UNREAD-DOT-001.6, AC-TASKS-TASK-UNREAD-DOT-001.17
  test("keeps a proven conversation despite unrelated primary refresh failure", async ({
    testPage,
    desktopTestPage,
    apiClient,
    seedData,
  }) => {
    await expectPrimarySwapDuringRouteAdmission(testPage, desktopTestPage, apiClient, seedData, {
      explicitMember: true,
    });
    await testPage.screenshot({ path: test.info().outputPath("explicit-member-primary-skew.png") });
  });

  // @covers AC-TASKS-TASK-UNREAD-DOT-001.6, AC-TASKS-TASK-UNREAD-DOT-001.11
  test("hydrates a Preview-to-workbench route when initial membership is retired", async ({
    testPage,
    desktopTestPage,
    apiClient,
    seedData,
  }) => {
    await apiClient.saveUserSettings({ enable_preview_on_click: true });
    const { task, old, primary, other } = await seedRemovalChoiceTask(apiClient, seedData);
    await apiClient.seedTaskSession(task.task_id, {
      sessionId: other.session_id,
      agentProfileId: seedData.agentProfileId,
      state: "COMPLETED",
      completedAt: new Date().toISOString(),
    });
    await apiClient.seedTaskSession(task.task_id, {
      sessionId: old.session_id,
      agentProfileId: seedData.agentProfileId,
      state: "WAITING_FOR_INPUT",
    });
    await apiClient.setPrimarySession(old.session_id);
    await apiClient.seedTaskSession(task.task_id, {
      sessionId: old.session_id,
      agentProfileId: seedData.agentProfileId,
      state: "FAILED",
      completedAt: new Date().toISOString(),
      errorMessage: "Removed conversation",
    });
    for (const page of [testPage, desktopTestPage]) {
      await page.goto(`/?taskId=${task.task_id}&sessionId=${old.session_id}`);
      await expect(
        page.getByTestId("task-preview-panel").locator('[data-testid="session-chat"]:visible'),
      ).toHaveAttribute("data-session-id", old.session_id);
    }
    const gate = await holdInitialMembership(testPage, task.task_id, old.session_id);
    const taskGate = await holdInitialTaskIdentity(testPage, task.task_id, old.session_id);
    const reads = observeReadTraffic(testPage);
    const primaryTail = await newestStoredMessageId(apiClient, primary.session_id);
    try {
      const started = await testPage.evaluate(() => performance.timeOrigin);
      await testPage
        .getByTestId("task-preview-panel")
        .getByRole("button", { name: "Open full page" })
        .click();
      await Promise.all([gate.queued, taskGate.queued]);
      await dwell(
        testPage,
        1500,
        "negative-assertion",
        "Initial route membership must settle before acknowledgement",
      );
      expect((await sessionReadState(apiClient, old.session_id)).cursor).toBeNull();
      const preview = desktopTestPage.getByTestId("task-preview-panel");
      await preview.getByTestId(`preview-session-tab-${old.session_id}`).click({ button: "right" });
      await desktopTestPage.getByRole("menuitem", { name: "Delete", exact: true }).click();
      await desktopTestPage.getByTestId("session-delete-confirm").click();
      await waitForActiveTaskSession(testPage, task.task_id, primary.session_id);
      const membership = await apiClient.listTaskSessions(task.task_id);
      expect(membership.sessions.map((row) => row.id)).toEqual([
        other.session_id,
        primary.session_id,
      ]);
      expect(membership.sessions.find((row) => row.is_primary)?.id).toBe(primary.session_id);
      gate.release();
      taskGate.release();
      const session = new SessionPage(testPage);
      await expect(session.activeChat()).toHaveAttribute("data-session-id", primary.session_id);
      await expect(
        session.activeChat().getByText(REMOVAL_PRIMARY_TEXT, { exact: true }),
      ).toBeVisible();
      await expect
        .poll(async () => (await sessionReadState(apiClient, primary.session_id)).cursor)
        .toBe(primaryTail);
      expect(await testPage.evaluate(() => performance.timeOrigin)).toBe(started);
      await dwell(
        testPage,
        1500,
        "negative-assertion",
        "The newer completed sibling was not selected",
      );
      expect((await sessionReadState(apiClient, other.session_id)).cursor).toBeNull();
      expect(reads.markReads.filter((read) => read.sessionId === other.session_id)).toEqual([]);
      await testPage.screenshot({
        path: test.info().outputPath("initial-membership-recovered.png"),
      });
    } finally {
      await gate.dispose();
      await taskGate.dispose();
    }
  });
});
