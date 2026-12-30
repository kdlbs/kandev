import { expect } from "@playwright/test";
import { test } from "../../fixtures/test-base";
import { SessionPage } from "../../pages/session-page";
import { expectContentSizedBottomConfirmation } from "../../helpers/mobile-confirmations";

const DONE_STATES = ["COMPLETED", "WAITING_FOR_INPUT"];

test.describe("mobile: session deletion", () => {
  for (const behavior of ["delete_session", "hide_panel"] as const) {
    test(`deletes a session from the native session actions sheet with ${behavior}`, async ({
      testPage,
      apiClient,
      seedData,
    }) => {
      test.setTimeout(120_000);

      const baselineBehavior = (await apiClient.getUserSettings()).settings
        .agent_tab_close_behavior;
      try {
        await apiClient.saveUserSettings({ agent_tab_close_behavior: behavior });
        const task = await apiClient.createTaskWithAgent(
          seedData.workspaceId,
          "Mobile session deletion",
          seedData.agentProfileId,
          {
            description: "/e2e:simple-message",
            workflow_id: seedData.workflowId,
            workflow_step_id: seedData.startStepId,
            repository_ids: [seedData.repositoryId],
          },
        );

        await expect
          .poll(
            async () => {
              const { sessions } = await apiClient.listTaskSessions(task.id);
              return DONE_STATES.includes(sessions[0]?.state ?? "");
            },
            { timeout: 30_000, message: "Waiting for the primary session to finish" },
          )
          .toBe(true);

        const { sessions: initialSessions } = await apiClient.listTaskSessions(task.id);
        const primarySessionId = initialSessions[0]?.id;
        if (!primarySessionId) throw new Error("task did not create a primary session");

        const secondarySession = await apiClient.seedTaskSession(task.id, {
          state: "WAITING_FOR_INPUT",
          agentProfileId: seedData.agentProfileId,
          repositoryId: seedData.repositoryId,
          sessionId: `mobile-delete-${task.id}`,
          startedAt: "2026-01-01T00:01:00Z",
        });

        await testPage.goto(`/t/${task.id}`);
        const session = new SessionPage(testPage);
        await session.waitForLoad();

        const layout = testPage.locator("[data-testid='mobile-task-layout']:visible");
        const contextTrigger = layout.getByTestId("mobile-task-picker-trigger");
        await expect(contextTrigger).toBeVisible({ timeout: 30_000 });
        await contextTrigger.tap();

        const sheet = testPage.getByTestId("mobile-task-context-drawer");
        await expect(sheet).toBeVisible({ timeout: 5_000 });
        const sheetId = await sheet.getAttribute("id");
        const secondaryRow = sheet.getByTestId(`mobile-session-row-${secondarySession.session_id}`);
        await expect(secondaryRow).toBeVisible();

        // Radix's dropdown trigger is a mouse/click surface even inside the
        // touch-sized mobile sheet; the surrounding picker and row remain touch-tested.
        await secondaryRow.getByRole("button", { name: "Session actions" }).click();
        const actionsMenu = testPage.getByRole("menu");
        await expect(actionsMenu).toBeVisible({ timeout: 5_000 });
        await actionsMenu.getByRole("menuitem", { name: "Delete" }).tap();

        const confirmation = testPage.getByTestId("mobile-session-delete-confirmation");
        await expect(confirmation).toBeVisible();
        await expectContentSizedBottomConfirmation(
          testPage.getByRole("dialog", { name: "Delete session?" }),
          confirmation,
        );
        await expect(testPage.getByRole("alertdialog")).toHaveCount(0);
        await expect(testPage.getByRole("dialog", { name: "Delete session?" })).toHaveAttribute(
          "id",
          sheetId!,
        );
        await expect(testPage.locator('[data-slot="drawer-content"]')).toHaveCount(1);
        await expect(
          testPage.getByTestId(`mobile-session-row-${secondarySession.session_id}`),
        ).toBeAttached();
        // The focused step retains the existing conversation-deletion contract.
        await expect(confirmation).toContainText("permanently delete the conversation history");
        await expect(confirmation).toContainText("task workspace and its files are kept");

        await confirmation.getByRole("button", { name: "Cancel" }).tap();
        await expect(confirmation).not.toBeVisible();
        await expect(secondaryRow).toBeVisible();

        await secondaryRow.getByRole("button", { name: "Session actions" }).click();
        const reopenedActionsMenu = testPage.getByRole("menu");
        await expect(reopenedActionsMenu).toBeVisible({ timeout: 5_000 });
        await reopenedActionsMenu.getByRole("menuitem", { name: "Delete" }).tap();
        await testPage.getByTestId("mobile-session-delete-confirm").tap();

        await expect(secondaryRow).not.toBeVisible({ timeout: 15_000 });
        await expect(sheet.getByTestId(`mobile-session-row-${primarySessionId}`)).toBeVisible();

        const { sessions } = await apiClient.listTaskSessions(task.id);
        expect(sessions.map((item) => item.id)).toEqual([primarySessionId]);
      } finally {
        await apiClient.saveUserSettings({ agent_tab_close_behavior: baselineBehavior });
      }
    });
  }
});
