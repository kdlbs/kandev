import fs from "node:fs";
import path from "node:path";
import { expect, test } from "../../fixtures/test-base";
import {
  createMockRemoteProfile,
  setupSnapshotWithOpenRevision,
} from "../../helpers/environment-setup";
import { waitForAnimations } from "../../helpers/layout-assertions";
import { waitForLatestSessionDone } from "../../helpers/session";
import { SessionPage } from "../../pages/session-page";

const FAILURE_LINE = "visible prepare failure";
const ASK_PROMPT =
  "A setup step failed. Please diagnose its output, fix the script for that exact step, and propose only that script change for my review.";

test("shows a stopped launch once and opens saved setup scripts from their exact links", async ({
  testPage,
  apiClient,
  seedData,
}) => {
  test.setTimeout(120_000);
  await testPage.setViewportSize({ width: 1440, height: 900 });
  const profile = await createMockRemoteProfile(apiClient, "E2E Stopped Setup");
  try {
    const task = await apiClient.createTask(seedData.workspaceId, `Stopped setup ${Date.now()}`, {
      agent_profile_id: seedData.agentProfileId,
      workflow_id: seedData.workflowId,
      workflow_step_id: seedData.startStepId,
      repository_ids: [seedData.repositoryId],
      executor_profile_id: profile.profileId,
      start_agent: false,
    });
    await apiClient.seedTaskSession(task.id, {
      state: "FAILED",
      agentProfileId: seedData.agentProfileId,
      repositoryId: seedData.repositoryId,
      completedAt: new Date().toISOString(),
      errorMessage: "required environment steps failed: exit status 1",
      metadata: {
        prepare_result: {
          status: "failed",
          success: false,
          steps: [
            {
              name: "Finish required steps",
              kind: "prepare_script",
              status: "failed",
              output: "required step output",
              error: "exit status 1",
            },
          ],
        },
      },
    });
    await testPage.goto(`/t/${task.id}`);
    const stopped = testPage.getByTestId("prepare-script-failure-notice");
    await expect(stopped).toBeVisible({ timeout: 30_000 });
    await expect(stopped).toHaveAttribute("data-stopped", "true");
    await expect(stopped).toContainText("required step output");
    await expect(stopped).toContainText("exit status 1");
    await expect(stopped.getByTestId("prepare-failure-retry")).toBeVisible();
    await expect(stopped.getByTestId("prepare-failure-start-fresh")).toBeVisible();
    await expect(stopped.getByTestId("prepare-failure-script-link-0")).toBeVisible();
    const failureBlocks = testPage.locator(
      '[data-testid="prepare-script-failure-notice"], [data-testid="session-recovery-card"], [data-testid="session-stopped-banner"]',
    );
    await expect(failureBlocks).toHaveCount(1);
    await expect(testPage.getByText("Environment setup failed")).toHaveCount(0);
    fs.mkdirSync(path.resolve(process.cwd(), "../../tmp/executor-ui"), { recursive: true });
    await waitForAnimations(testPage);
    await testPage.screenshot({
      path: path.resolve(process.cwd(), "../../tmp/executor-ui/order-06-stopped-desktop.png"),
      fullPage: true,
    });

    await apiClient.rawRequest(
      "PATCH",
      `/api/v1/executors/${profile.executorId}/profiles/${profile.profileId}`,
      { prepare_script: "" },
    );
    await stopped.getByTestId("prepare-failure-retry").click();
    await expect(failureBlocks).toHaveCount(0, { timeout: 30_000 });

    const snapshot = {
      ...setupSnapshotWithOpenRevision(profile.profileId).snapshot,
      open_revision: undefined,
      active_revision: {
        id: "active-saved-setup",
        executor_profile_id: profile.profileId,
        status: "active",
        shared_script: "echo saved shared setup",
        repositories: [
          {
            repository_id: seedData.repositoryId,
            repository_name: "E2E Repo 1",
            base_branch: "main",
            script: "echo saved repository setup",
            check_command: "",
          },
        ],
        required_secrets: [],
        secret_bindings: [],
        summary: "Saved scripts for links testing.",
        digest: "digest-active",
      },
    };
    await testPage.route(
      `**/api/v1/executor-profiles/${profile.profileId}/environment-setup`,
      (route) =>
        route.fulfill({
          status: 200,
          contentType: "application/json",
          body: JSON.stringify(snapshot),
        }),
    );
    await testPage.goto(`/settings/executors/${profile.profileId}?setup_script=shared`);
    const editor = testPage.getByTestId("environment-setup-script-editor");
    await expect(editor).toBeVisible();
    await expect(editor.getByTestId("environment-setup-shared-script-input")).toHaveValue(
      "echo saved shared setup",
    );
    await waitForAnimations(testPage);
    await testPage.screenshot({
      path: path.resolve(process.cwd(), "../../tmp/executor-ui/order-06-links-desktop.png"),
      fullPage: true,
    });
    await testPage.goto(
      `/settings/executors/${profile.profileId}?setup_script=${encodeURIComponent(seedData.repositoryId)}`,
    );
    await expect(
      testPage.getByTestId(`environment-setup-editor-tab-${seedData.repositoryId}`),
    ).toHaveAttribute("aria-selected", "true");
    await expect(
      testPage.getByTestId("environment-setup-editor-repository").locator("textarea"),
    ).toHaveValue("echo saved repository setup");
    await testPage.goto(`/settings/executors/${profile.profileId}?setup_script=removed-repository`);
    await expect(testPage.getByTestId("environment-setup-removed-repository-notice")).toBeVisible();
    await expect(testPage.getByTestId("environment-setup-shared-script-input")).toHaveValue(
      "echo saved shared setup",
    );
  } finally {
    await profile.cleanup();
  }
});

test("shows one live prepare warning, allows a single fix request and opens its script", async ({
  testPage,
  apiClient,
  seedData,
}) => {
  test.setTimeout(180_000);
  await testPage.setViewportSize({ width: 1440, height: 900 });
  const profile = await createMockRemoteProfile(
    apiClient,
    "E2E Prepare Failure",
    `printf '${FAILURE_LINE}\\n'; exit 1`,
  );
  try {
    const task = await apiClient.createTaskWithAgent(
      seedData.workspaceId,
      `Prepare failure ${Date.now()}`,
      seedData.agentProfileId,
      {
        description: "/e2e:simple-message",
        workflow_id: seedData.workflowId,
        workflow_step_id: seedData.startStepId,
        repository_ids: [seedData.repositoryId],
        executor_profile_id: profile.profileId,
      },
    );
    await waitForLatestSessionDone(apiClient, task.id, 1, "waiting for the mock agent reply");
    await testPage.goto(`/t/${task.id}`);
    const session = new SessionPage(testPage);
    const notice = session.chat.getByTestId("prepare-script-failure-notice");
    await expect(notice).toBeVisible({ timeout: 30_000 });
    await expect(notice).toContainText(FAILURE_LINE);
    await expect(notice).toHaveCount(1);
    await expect(session.chat.getByTestId("composer-agent-start-hint")).toHaveCount(0);
    await expect(session.chat.getByTestId("chat-input-editor")).toBeVisible();
    fs.mkdirSync(path.resolve(process.cwd(), "../../tmp/executor-ui"), { recursive: true });
    await waitForAnimations(testPage);
    await testPage.screenshot({
      path: path.resolve(process.cwd(), "../../tmp/executor-ui/order-06-warning-desktop.png"),
      fullPage: true,
    });

    await testPage.reload();
    const reloadedNotice = testPage.getByTestId("prepare-script-failure-notice");
    await expect(reloadedNotice).toBeVisible({ timeout: 30_000 });
    await expect(reloadedNotice).toContainText(FAILURE_LINE);
    const ask = reloadedNotice.getByTestId("prepare-failure-ask-agent");
    await ask.dblclick();
    await expect
      .poll(async () => {
        const { messages } = await apiClient.listSessionMessages(
          (await apiClient.listTaskSessions(task.id)).sessions[0].id,
        );
        return messages.filter(
          (message) => message.author_type === "user" && message.content === ASK_PROMPT,
        ).length;
      })
      .toBe(1);

    await reloadedNotice.getByTestId("prepare-failure-script-link-0").click();
    await expect(testPage).toHaveURL(
      new RegExp(`setting-executor-profile-${profile.profileId}-prepare-script`),
    );
    await expect(testPage.getByText("Prepare Script", { exact: true }).first()).toBeVisible({
      timeout: 30_000,
    });
    await expect(testPage.locator(".monaco-editor .view-lines")).toContainText(FAILURE_LINE);
  } finally {
    await profile.cleanup();
  }
});
