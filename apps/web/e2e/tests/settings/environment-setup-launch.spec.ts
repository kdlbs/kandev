import fs from "node:fs";
import path from "node:path";
import { expect, test } from "../../fixtures/test-base";
import { openRecoveryTechnicalDetails } from "../../helpers/recovery-notice";
import {
  createMockRemoteProfile,
  getSetupSnapshot,
  openEnvironmentSetupProfile,
  pickSetupRepository,
  submitAgentSetup,
} from "../../helpers/environment-setup";

const EMPTY_CHAT = "No messages yet. Start the conversation!";

test.describe("Environment setup launch", () => {
  test("shows the task while its environment is being prepared", async ({
    testPage,
    apiClient,
    backend,
    seedData,
    prCapture,
  }) => {
    test.setTimeout(120_000);
    await testPage.setViewportSize({ width: 1440, height: 900 });
    const releaseFile = path.join(backend.tmpDir, `setup-launch-release-${Date.now()}`);
    const profile = await createMockRemoteProfile(
      apiClient,
      "sprites",
      `while [ ! -f '${releaseFile}' ]; do sleep 0.1; done`,
    );
    try {
      await submitAgentSetup(testPage, apiClient, profile.profileId, seedData.repositoryId);
      const activeRun = async () =>
        (await getSetupSnapshot(apiClient, profile.profileId)).active_run;
      await expect.poll(async () => (await activeRun())?.task_id).toBeTruthy();
      const taskId = (await activeRun())?.task_id as string;
      await testPage.goto(`/t/${taskId}`);
      const link = testPage
        .getByTestId("app-sidebar")
        .getByTestId(`environment-setup-task-link-${taskId}`);
      await expect(link).toBeVisible();
      const chat = testPage.getByTestId("session-chat");
      await expect(chat.getByTestId("prepare-progress-panel")).toBeVisible({ timeout: 30_000 });
      await expect(chat.getByText(EMPTY_CHAT)).toHaveCount(0);
      expect((await activeRun())?.status).toBe("starting");
      await prCapture.screenshot("setup-task-starting", {
        caption: "Setup task while its environment is being prepared",
      });

      await apiClient.deleteExecutorProfile(profile.profileId);
      await expect(link).toHaveCount(0);
    } finally {
      fs.writeFileSync(releaseFile, "");
      await profile.cleanup();
    }
  });

  test("keeps the task of a failed launch until the next setup", async ({
    testPage,
    apiClient,
    seedData,
    prCapture,
  }) => {
    test.setTimeout(120_000);
    await testPage.setViewportSize({ width: 1440, height: 900 });
    const profile = await createMockRemoteProfile(apiClient, "sprites");
    const start = async (branch: string) => {
      await pickSetupRepository(testPage, seedData.repositoryId);
      await testPage.getByTestId(`environment-setup-branch-${seedData.repositoryId}`).fill(branch);
      const submit = testPage.getByTestId("environment-setup-start-submit");
      await expect(submit).toBeEnabled({ timeout: 30_000 });
      await submit.click();
    };
    try {
      await openEnvironmentSetupProfile(testPage, profile.profileId);
      await testPage.getByTestId("environment-setup-start-with-agent").click();
      await start("missing-branch");
      const section = testPage.getByTestId("environment-setup-section");
      const failure = section.getByTestId("environment-setup-run-launch-error");
      await expect(failure).toBeVisible({ timeout: 60_000 });
      await expect(section.getByTestId("environment-setup-run-cleanup-error")).toHaveCount(0);
      const taskId = (await getSetupSnapshot(apiClient, profile.profileId)).latest_run
        ?.task_id as string;
      await prCapture.screenshot("setup-card-launch-failed", {
        caption: "Failed setup launch with a link to its task",
        locator: section,
      });

      await failure.getByTestId("environment-setup-open-run-task").click();
      await expect(testPage).toHaveURL(new RegExp(`/t/${taskId}`));
      const chat = testPage.getByTestId("session-chat");
      const recoveryCard = chat.getByTestId("session-recovery-card");
      await expect(recoveryCard).toBeVisible({ timeout: 30_000 });
      await openRecoveryTechnicalDetails(testPage, recoveryCard);
      await expect(chat).toContainText("missing-branch");
      await expect(chat.getByText(EMPTY_CHAT)).toHaveCount(0);
      await expect(testPage.getByTestId("setup-recovery-open-profile")).toBeVisible();
      await expect(chat.getByRole("button", { name: "Retry setup" })).toHaveCount(0);
      const links = await apiClient.rawRequest(
        "GET",
        `/api/v1/workspaces/${seedData.workspaceId}/environment-setup-tasks`,
      );
      expect(((await links.json()) as { tasks: unknown[] }).tasks).toEqual([]);
      await prCapture.screenshot("setup-task-launch-failed", {
        caption: "Conversation of a setup that could not start",
      });
      await testPage.getByTestId("environment-setup-tab").click();
      const panel = testPage.getByTestId("environment-setup-panel");
      await expect(panel.getByTestId("environment-setup-panel-launch-error")).toBeVisible();
      await expect(panel.getByTestId("environment-setup-panel-stop-run")).toHaveCount(0);
      await prCapture.screenshot("setup-panel-launch-failed", {
        caption: "Setup panel after a failed launch",
      });

      await panel.getByTestId("environment-setup-open-profile").click();
      await testPage.getByRole("tab", { name: "Environment" }).click();
      await testPage.getByTestId("environment-setup-run-retry").click();
      await start("main");
      await expect
        .poll(async () => (await apiClient.rawRequest("GET", `/api/v1/tasks/${taskId}`)).status, {
          message: "the next setup should delete the failed setup task",
          timeout: 30_000,
        })
        .toBe(404);
    } finally {
      await profile.cleanup();
    }
  });
});
