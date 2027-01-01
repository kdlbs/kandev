import { openPhoneTaskContext, openPhoneTaskSwitcher } from "../../helpers/phone-task-navigation";
import { expect, test } from "../../fixtures/test-base";
import { assertNoDocumentHorizontalOverflow } from "../../helpers/layout-assertions";
import { SessionPage } from "../../pages/session-page";
import {
  createQueuedSessionOwnershipScenario,
  expectSessionMessagesUnchanged,
  sessionMessageIds,
  waitForLaunchQueueCleared,
  waitForSessionState,
} from "./queued-session-ownership-helpers";

test.describe("mobile: queued session ownership", () => {
  test("keeps queue status visible while inspecting the parked conversation", async ({
    testPage,
    apiClient,
    backend,
    seedData,
    prCapture,
  }) => {
    test.setTimeout(240_000);
    const releaseCeiling = await backend.useEnv({ KANDEV_MAX_CONCURRENT_SESSIONS: "1" });
    let fillerSessionId: string | undefined;

    try {
      const scenario = await createQueuedSessionOwnershipScenario(
        apiClient,
        seedData,
        "Mobile queued ownership",
      );
      fillerSessionId = scenario.fillerSessionId;
      const sourceMessagesBefore = await sessionMessageIds(apiClient, scenario.sourceSessionId);

      await testPage.goto(`/t/${scenario.taskId}`);
      const sessionPage = new SessionPage(testPage);
      await sessionPage.waitForLoad();

      const mobileLayout = testPage.locator('[data-testid="mobile-task-layout"]:visible');
      const queueStatus = mobileLayout.locator('[data-testid="task-launch-queue-status"]:visible');
      await expect(queueStatus).toBeVisible();
      await expect(queueStatus).toContainText("Queued");
      await expect(queueStatus).toContainText("Waiting for global session capacity");
      await expect(queueStatus).toContainText("1 of 1");
      await expect(queueStatus).toContainText(scenario.destinationProfileName);
      await assertNoDocumentHorizontalOverflow(testPage, "queued launch mobile detail");
      if (prCapture.capturing) {
        await prCapture.screenshot("queued-session-status-mobile", {
          caption: "The queued destination stays visible above the mobile conversation.",
        });
      }

      await openPhoneTaskSwitcher(testPage);
      const taskDrawer = testPage.getByRole("dialog", { name: "Tasks" });
      const taskRow = taskDrawer.getByTestId("sidebar-task-item").filter({
        hasText: scenario.taskTitle,
      });
      await expect(taskRow).toBeVisible();
      await expect(taskRow.getByTestId("sidebar-task-launch-queue")).toBeVisible();
      await assertNoDocumentHorizontalOverflow(testPage, "queued launch mobile task drawer");
      await testPage.keyboard.press("Escape");
      await expect(taskDrawer).not.toBeVisible();

      await openPhoneTaskContext(testPage);
      const sessionPicker = testPage.getByTestId("mobile-task-context-drawer");
      const sourceRow = sessionPicker.getByTestId(`mobile-session-row-${scenario.sourceSessionId}`);
      await expect(sourceRow).toBeVisible();
      await expect(
        sessionPicker.getByTestId(`mobile-session-row-${scenario.destinationSessionId}`),
      ).toBeVisible();
      const sourceRowBox = await sourceRow.boundingBox();
      expect(sourceRowBox).not.toBeNull();
      expect(sourceRowBox!.height).toBeGreaterThanOrEqual(44);
      await sourceRow.tap();
      await expect(sessionPicker).not.toBeVisible();

      await expect(queueStatus).toBeVisible();
      await expect(testPage.locator('[data-testid="task-parked-session-note"]')).toHaveCount(0);
      await expect(
        sessionPage.activeChat().locator(".tiptap.ProseMirror:visible").first(),
      ).toBeEditable();
      await expectSessionMessagesUnchanged(
        apiClient,
        scenario.sourceSessionId,
        sourceMessagesBefore,
      );

      await apiClient.stopSession({
        session_id: scenario.fillerSessionId,
        reason: "queued-session-ownership mobile e2e capacity release",
        force: true,
      });
      fillerSessionId = undefined;
      await waitForLaunchQueueCleared(apiClient, seedData.workspaceId, scenario.taskId);
      await waitForSessionState(
        apiClient,
        scenario.taskId,
        scenario.destinationSessionId,
        "WAITING_FOR_INPUT",
        60_000,
      );
      await expectSessionMessagesUnchanged(
        apiClient,
        scenario.sourceSessionId,
        sourceMessagesBefore,
      );
      await assertNoDocumentHorizontalOverflow(testPage, "queued launch mobile dispatched detail");
    } finally {
      if (fillerSessionId) {
        await apiClient
          .stopSession({
            session_id: fillerSessionId,
            reason: "queued-session-ownership mobile e2e cleanup",
            force: true,
          })
          .catch(() => undefined);
      }
      await releaseCeiling();
    }
  });
});
