import { test, expect } from "../../fixtures/test-base";
import type { SeedData } from "../../fixtures/test-base";
import type { ApiClient } from "../../helpers/api-client";
import { assertNoDocumentHorizontalOverflow } from "../../helpers/layout-assertions";
import { refuseRecoveryWithGuard } from "../../helpers/session-error-recovery-ui";
import {
  createOtherProfile,
  PROVIDER_MESSAGE,
  seedUsageLimitSession,
} from "../../helpers/usage-limit";
import { SessionPage } from "../../pages/session-page";

async function seedProviderQuotaRecovery(apiClient: ApiClient, seedData: SeedData) {
  const task = await apiClient.createTask(seedData.workspaceId, "OpenCode quota recovery", {
    workflow_id: seedData.workflowId,
    workflow_step_id: seedData.startStepId,
  });
  const { session_id: sessionId } = await apiClient.seedTaskSession(task.id, {
    state: "FAILED",
    completedAt: "2026-08-02T15:15:44Z",
  });
  await apiClient.seedSessionMessage(sessionId, {
    type: "status",
    content: "OpenCode stopped responding after the provider rejected the stream.",
    metadata: {
      recovery_actions: true,
      failure_kind: "provider_quota_limited",
      provider_name: "OpenCode",
      model_id: "kimi-k3",
      reset_at: "2026-08-02T16:30:00Z",
      error_output: "5-hour usage limit reached. Resets in 4hr 19min.",
      actions: [
        {
          type: "archive_task",
          label: "Archive task",
          test_id: "provider-quota-archive-button",
        },
        {
          type: "delete_task",
          label: "Delete task",
          test_id: "provider-quota-delete-button",
          variant: "destructive",
        },
      ],
    },
  });
  return task;
}

test("renders a localized OpenCode quota recovery card", async ({
  testPage,
  apiClient,
  seedData,
  prCapture,
}, testInfo) => {
  const task = await seedProviderQuotaRecovery(apiClient, seedData);

  await testPage.goto(`/t/${task.id}`);
  const session = new SessionPage(testPage);
  await session.waitForLoad();

  const recovery = session.activeChat().getByTestId("session-recovery-card");
  await expect(recovery).toHaveCount(1);
  await expect(
    recovery.getByRole("heading", { name: "OpenCode usage limit reached" }),
  ).toBeVisible();
  await expect(recovery.getByTestId("quota-reset")).toHaveText("The limit should have reset.");
  await expect(session.activeChat().getByRole("status", { name: /Session failed/i })).toHaveCount(
    0,
  );

  const technicalOutput = recovery.locator("pre");
  await expect(technicalOutput).toHaveCount(0);
  await recovery.getByRole("button", { name: "More actions" }).click();
  await testPage.getByRole("menuitem", { name: "Technical details" }).click();
  await expect(technicalOutput).toBeVisible();
  await expect(recovery).toContainText("kimi-k3");
  await expect(technicalOutput).toContainText("5-hour usage limit reached");
  await expect(technicalOutput).not.toContainText("https://opencode.ai");
  await expect(technicalOutput).not.toContainText("wrk_");
  await expect(technicalOutput).not.toContainText("ses_");

  await expect(recovery.getByTestId("provider-quota-archive-button")).toHaveCount(0);
  await expect(recovery.getByTestId("provider-quota-delete-button")).toHaveCount(0);

  const menuScope = testPage;
  const taskRow = menuScope
    .getByTestId("sidebar-task-item")
    .filter({ hasText: "OpenCode quota recovery" });
  await taskRow.hover();
  await taskRow.getByRole("button", { name: "Task actions" }).click();
  await expect(testPage.getByRole("menuitem", { name: "Archive", exact: true })).toBeVisible();
  await expect(testPage.getByRole("menuitem", { name: "Delete", exact: true })).toBeVisible();
  await testPage.keyboard.press("Escape");
  await assertNoDocumentHorizontalOverflow(testPage, "provider quota recovery");
  await testPage.screenshot({
    path: testInfo.outputPath("provider-quota-recovery-desktop.png"),
    fullPage: true,
  });
  await prCapture.screenshot("provider-quota-recovery-desktop", {
    caption: "OpenCode quota recovery with model and reset guidance",
    fullPage: true,
  });
});

// @covers AC-AGENTS-CLAUDE-SESSION-LIMIT-001.13
// @covers AC-AGENTS-CLAUDE-SESSION-LIMIT-001.14
test("offers another agent while the usage limit is active", async ({
  testPage,
  apiClient,
  seedData,
}, testInfo) => {
  const other = await createOtherProfile(apiClient);
  const { task } = await seedUsageLimitSession(apiClient, seedData, 130);
  await testPage.goto(`/t/${task.id}`);
  const session = new SessionPage(testPage);
  await session.waitForLoad();
  const bar = session.activeChat().getByTestId("provider-quota-bar");
  await expect(bar.getByRole("heading", { name: "Claude usage limit reached" })).toBeVisible();
  await expect(bar.getByTestId("quota-reset")).toContainText(/Resets .+, in 2 hr (9|10) min$/);
  const resume = bar.getByTestId("recovery-resume-button");
  const useAnother = bar.getByTestId("quota-use-another-agent");
  await expect(resume).toHaveAttribute("data-variant", "outline");
  await expect(useAnother).toHaveAttribute("data-variant", "default");
  await testPage.screenshot({ path: testInfo.outputPath("quota-bar-desktop.png") });

  await bar.getByRole("button", { name: "More actions" }).click();
  await expect(testPage.getByRole("menuitem", { name: "Start fresh session" })).toBeVisible();
  await testPage.keyboard.press("Escape");

  await useAnother.click();
  await expect(session.handoffProfileItem(seedData.agentProfileId)).toHaveCount(0);
  await session.handoffProfileItem(other.id).click();
  await expect(session.handoffDialog()).toContainText("Another Agent");
  await assertNoDocumentHorizontalOverflow(testPage, "usage limit bar");
});

// @covers AC-AGENTS-CLAUDE-SESSION-LIMIT-001.14
// @covers AC-AGENTS-CLAUDE-SESSION-LIMIT-001.15
test("puts Resume first after the reset and explains a failed resume", async ({
  testPage,
  apiClient,
  seedData,
}, testInfo) => {
  const { task, sessionId } = await seedUsageLimitSession(apiClient, seedData, -5);
  await refuseRecoveryWithGuard(testPage, sessionId, [
    "executor_plugin_unavailable",
    "remote_recovery_failed",
  ]);
  await testPage.goto(`/t/${task.id}`);
  const session = new SessionPage(testPage);
  await session.waitForLoad();
  const chat = session.activeChat();
  await expect(chat.getByTestId("quota-reset")).toHaveText("The limit should have reset.");
  const resume = chat.getByTestId("recovery-resume-button");
  await expect(resume).toHaveAttribute("data-variant", "default");
  await expect(chat.getByTestId("quota-use-another-agent")).toHaveAttribute(
    "data-variant",
    "outline",
  );
  await resume.click();
  const bar = chat.getByTestId("provider-quota-bar");
  await expect(bar.getByRole("heading", { name: "Couldn't resume the session" })).toBeVisible();
  await expect(bar.getByTestId("session-recovery-error")).toHaveText(
    "The executor plugin is unavailable.",
  );
  await expect(resume).toHaveText("Try again");
  await expect(resume).toBeEnabled();
  await expect(chat.getByTestId("quota-use-another-agent")).toBeEnabled();
  await testPage.screenshot({ path: testInfo.outputPath("quota-failed-desktop.png") });

  await bar.getByRole("button", { name: "More actions" }).click();
  await testPage.getByRole("menuitem", { name: "Technical details" }).click();
  await expect(bar).toContainText("Claude usage limit reached");
  await expect(bar).toContainText(PROVIDER_MESSAGE);
  await resume.click();
  await expect(bar.getByTestId("session-recovery-error")).toHaveText(
    "The last recovery attempt failed.",
  );
});
