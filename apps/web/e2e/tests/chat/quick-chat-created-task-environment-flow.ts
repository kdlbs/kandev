import { expect, test } from "../../fixtures/test-base";
import { assertNoDocumentHorizontalOverflow } from "../../helpers/layout-assertions";
import { formatEnvironmentLabel } from "../../../lib/environment-label";
import {
  addQuickChatRepository,
  openQuickChatSetup,
  selectAgentIfNeeded,
  sendQuickChatMessage,
  startQuickChatFromSetup,
  waitForSessionSettledBaseline,
} from "./quick-chat-helpers";

async function selectWorktreeEnvironment(
  dialog: import("@playwright/test").Locator,
  page: import("@playwright/test").Page,
  profileId: string,
  mobile: boolean,
) {
  const trigger = dialog.getByTestId("quick-chat-environment");
  if (mobile) await trigger.tap();
  else await trigger.click();
  const option = page.locator(`[role="option"][data-value="${profileId}"]`);
  await expect(option).toBeVisible();
  if (mobile) await option.tap();
  else await option.click();
  await expect(trigger).toContainText("Worktree");
}

export function registerQuickChatCreatedTaskEnvironmentScenario(mobile: boolean) {
  test(`shows the inherited environment on a chat-created task${mobile ? " on phone" : ""}`, async ({
    testPage,
    apiClient,
    seedData,
    prCapture,
  }) => {
    test.setTimeout(150_000);
    await testPage.setViewportSize(
      mobile ? { width: 390, height: 844 } : { width: 1440, height: 900 },
    );

    const dialog = await openQuickChatSetup(testPage);
    await selectAgentIfNeeded(dialog, testPage, "Mock");
    await addQuickChatRepository(dialog, testPage, seedData.repositoryId, mobile);
    await selectWorktreeEnvironment(dialog, testPage, seedData.worktreeExecutorProfileId, mobile);

    const parent = await startQuickChatFromSetup(
      dialog,
      testPage,
      "Get ready to create a task from this chat.",
    );
    await waitForSessionSettledBaseline(apiClient, parent.task_id, parent.session_id);
    const { sessions: parentSessions } = await apiClient.listTaskSessionDetails(parent.task_id);
    const parentSession = parentSessions.find((session) => session.id === parent.session_id);
    expect(parentSession?.executor_profile_id).toBe(seedData.worktreeExecutorProfileId);
    const expectedEnvironment = formatEnvironmentLabel(
      parentSession?.executor_name,
      parentSession?.executor_profile_name,
    );
    expect(expectedEnvironment).toBeTruthy();

    const childTitle = `Quick Chat child ${Date.now()}`;
    const script = [
      `e2e:mcp:kandev:create_task_kandev(${JSON.stringify({
        title: childTitle,
        description: "Verify the environment inherited from Quick Chat.",
        start_agent: true,
      })})`,
      'e2e:message("Created the child task.")',
    ].join("\n");
    await sendQuickChatMessage(dialog, testPage, script);

    await expect(dialog.getByText("Created the child task.", { exact: true })).toBeVisible({
      timeout: 45_000,
    });
    const activity = dialog.getByTestId("activity-toggle").last();
    if (mobile) await activity.tap();
    else await activity.click();
    await expect(dialog.getByText("Kandev: Create Task", { exact: true })).toBeVisible({
      timeout: 45_000,
    });
    await expect(dialog).toContainText(childTitle, { timeout: 45_000 });
    await expect(dialog.getByText(`Runs on ${expectedEnvironment}`)).toBeVisible();
    await expect(dialog.getByText(/inherited from the creating session/)).toBeVisible();

    let childId: string | undefined;
    await expect
      .poll(
        async () => {
          const { tasks } = await apiClient.listTasks(seedData.workspaceId);
          childId = tasks.find((task) => task.title === childTitle)?.id;
          return childId;
        },
        { timeout: 30_000, message: "The task reported by the create-task card should exist" },
      )
      .toBeTruthy();
    await expect
      .poll(
        async () => {
          const { sessions } = await apiClient.listTaskSessions(childId!);
          return sessions[0]?.executor_profile_id;
        },
        { timeout: 45_000, message: "The child session should use the displayed environment" },
      )
      .toBe(parentSession?.executor_profile_id);

    await assertNoDocumentHorizontalOverflow(testPage);
    await prCapture.screenshot(
      mobile ? "quick-chat-created-task-phone" : "quick-chat-created-task-desktop",
      {
        caption: mobile
          ? "A task created in Quick Chat shows the environment inherited from its session on phone"
          : "A task created in Quick Chat shows the environment inherited from its session",
      },
    );
  });
}
