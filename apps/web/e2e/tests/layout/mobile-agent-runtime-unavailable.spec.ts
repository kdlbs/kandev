import { openMobileTaskViews } from "../../helpers/mobile-task-views";
import { expect, test } from "../../fixtures/test-base";
import {
  setAgentRuntimeAvailability,
  stubAgentRuntimeRestart,
} from "../../helpers/agent-runtime-availability";
import { setConnectionIssueSeverity } from "../../helpers/connection-issue";
import { assertNoDocumentHorizontalOverflow } from "../../helpers/layout-assertions";
import { MobileKanbanPage } from "../../pages/mobile-kanban-page";

test.describe("Mobile agent runtime availability", () => {
  test("keeps the task route safe with Views available", async ({
    testPage,
    apiClient,
    seedData,
    prCapture,
  }) => {
    const taskTitle = "Mobile runtime availability task";
    const task = await apiClient.createTaskWithAgent(
      seedData.workspaceId,
      taskTitle,
      seedData.agentProfileId,
      {
        description: 'e2e:message("mobile runtime availability")',
        workflow_id: seedData.workflowId,
        workflow_step_id: seedData.startStepId,
        repository_ids: [seedData.repositoryId],
        executor_profile_id: seedData.worktreeExecutorProfileId,
      },
    );
    if (!task.session_id) throw new Error("mobile runtime availability task has no session");

    await stubAgentRuntimeRestart(testPage);
    const mobile = new MobileKanbanPage(testPage);
    await mobile.goto();
    await expect(mobile.taskCard(task.id)).toBeVisible();
    await mobile.taskCard(task.id).tap();
    await expect(testPage).toHaveURL(new RegExp(`/t/${task.id}$`));
    await expect(testPage.getByTestId("mobile-task-layout")).toBeVisible();

    await setAgentRuntimeAvailability(testPage, {
      status: "unavailable",
      reason: "agentctl_exited",
      occurred_at: "2026-08-08T14:22:52Z",
    });

    const alert = testPage.getByTestId("agent-runtime-alert");
    await expect(alert).toBeVisible();
    await expect(alert).toContainText("Agents are stopped");
    await expect(testPage.getByTestId("mobile-task-layout")).toBeVisible();

    // The task header is fixed to the viewport, so it must start below the notice.
    const navigation = testPage.getByTestId("app-nav-trigger");
    await expect
      .poll(async () => {
        const notice = await alert.boundingBox();
        const trigger = await navigation.boundingBox();
        return notice && trigger ? trigger.y - (notice.y + notice.height) : null;
      })
      .toBeGreaterThanOrEqual(0);

    const action = alert.getByRole("button", { name: "Restart Kandev" });
    await action.tap({ trial: true });
    const actionBox = await action.boundingBox();
    expect(actionBox, "runtime recovery action has no rendered hitbox").not.toBeNull();
    expect(actionBox?.height ?? 0).toBeGreaterThanOrEqual(44);

    const views = testPage.getByTestId("mobile-task-views-trigger");
    await expect(views).toBeVisible();
    await openMobileTaskViews(testPage);
    await testPage.keyboard.press("Escape");

    await setConnectionIssueSeverity(testPage, "lost");
    const toggle = alert.getByRole("button", { name: "+1 more" });
    expect((await toggle.boundingBox())?.height).toBeGreaterThanOrEqual(44);
    await toggle.tap();
    await expect(testPage.getByTestId("connection-lost-notice")).toBeVisible();
    await testPage.setViewportSize({ width: 320, height: 727 });
    await assertNoDocumentHorizontalOverflow(testPage, "mobile agent runtime alert");
    await prCapture.screenshot("app-notices-expanded-mobile", {
      caption: "Two application problems on a phone, expanded",
    });
    await setConnectionIssueSeverity(testPage, "none");

    await setAgentRuntimeAvailability(testPage, { status: "available" });
    await expect(alert).toHaveCount(0);
    await expect(views).toBeVisible();
    await assertNoDocumentHorizontalOverflow(testPage, "mobile agent runtime recovery");
  });
});
