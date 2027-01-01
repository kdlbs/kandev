import fs from "node:fs";
import path from "node:path";
import { expect, test } from "../../fixtures/test-base";
import {
  createMockRemoteProfile,
  setupSnapshotWithOpenRevision,
} from "../../helpers/environment-setup";
import { waitForLatestSessionDone } from "../../helpers/session";
import {
  assertNoDocumentHorizontalOverflow,
  assertPhoneControlFace,
  waitForAnimations,
} from "../../helpers/layout-assertions";

test("keeps the stopped setup block touch safe on a phone", async ({
  testPage,
  apiClient,
  seedData,
}) => {
  test.setTimeout(120_000);
  const profile = await createMockRemoteProfile(apiClient, "E2E Mobile Stopped Setup");
  try {
    const task = await apiClient.createTask(
      seedData.workspaceId,
      `Mobile stopped setup ${Date.now()}`,
      {
        agent_profile_id: seedData.agentProfileId,
        workflow_id: seedData.workflowId,
        workflow_step_id: seedData.startStepId,
        repository_ids: [seedData.repositoryId],
        executor_profile_id: profile.profileId,
        start_agent: false,
      },
    );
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
    const notice = testPage.getByTestId("prepare-script-failure-notice");
    await expect(notice).toBeVisible({ timeout: 30_000 });
    await expect(notice).toContainText("required step output");
    await expect(notice.getByTestId("prepare-failure-script-link-0")).toBeVisible();
    await expect(notice.getByTestId("prepare-failure-start-fresh")).toBeVisible();
    const failureBlocks = testPage.locator(
      '[data-testid="prepare-script-failure-notice"], [data-testid="session-recovery-card"], [data-testid="session-stopped-banner"]',
    );
    await expect(failureBlocks).toHaveCount(1);
    await expect(testPage.getByText("Environment setup failed")).toHaveCount(0);
    const retry = notice.getByTestId("prepare-failure-retry");
    const bounds = await retry.boundingBox();
    expect(bounds).not.toBeNull();
    expect(bounds!.height).toBeGreaterThanOrEqual(44);
    await assertPhoneControlFace(retry, "Retry setup");
    await assertNoDocumentHorizontalOverflow(testPage, "stopped setup on phone");
    fs.mkdirSync(path.resolve(process.cwd(), "../../tmp/executor-ui"), { recursive: true });
    await waitForAnimations(testPage);
    await testPage.screenshot({
      path: path.resolve(process.cwd(), "../../tmp/executor-ui/order-06-stopped-phone.png"),
      fullPage: true,
    });
  } finally {
    await profile.cleanup();
  }
});

test("opens the saved shared and repository script from phone links", async ({
  testPage,
  apiClient,
  seedData,
}) => {
  test.setTimeout(120_000);
  const profile = await createMockRemoteProfile(apiClient, "E2E Mobile Saved Setup");
  try {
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
    await assertNoDocumentHorizontalOverflow(testPage, "saved setup editor on phone");
    fs.mkdirSync(path.resolve(process.cwd(), "../../tmp/executor-ui"), { recursive: true });
    await waitForAnimations(testPage);
    await testPage.screenshot({
      path: path.resolve(process.cwd(), "../../tmp/executor-ui/order-06-links-phone.png"),
      fullPage: true,
    });
    await testPage.goto(
      `/settings/executors/${profile.profileId}?setup_script=${encodeURIComponent(seedData.repositoryId)}`,
    );
    await expect(
      testPage.getByTestId(`environment-setup-editor-tab-${seedData.repositoryId}`),
    ).toHaveAttribute("aria-selected", "true");
    await testPage.goto(`/settings/executors/${profile.profileId}?setup_script=removed-repository`);
    await expect(testPage.getByTestId("environment-setup-removed-repository-notice")).toBeVisible();
  } finally {
    await profile.cleanup();
  }
});

test("keeps the prepare failure and composer usable on a phone", async ({
  testPage,
  apiClient,
  seedData,
}) => {
  test.setTimeout(180_000);
  const profile = await createMockRemoteProfile(
    apiClient,
    "E2E Mobile Prepare Failure",
    "printf 'visible phone prepare failure\\n'; exit 1",
  );
  try {
    const task = await apiClient.createTaskWithAgent(
      seedData.workspaceId,
      `Mobile prepare failure ${Date.now()}`,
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
    const notice = testPage.getByTestId("prepare-script-failure-notice");
    await expect(notice).toBeVisible({ timeout: 30_000 });
    await expect(notice).toContainText("visible phone prepare failure");
    await expect(testPage.getByTestId("chat-input-editor")).toBeVisible();
    const button = notice.getByTestId("prepare-failure-ask-agent");
    const bounds = await button.boundingBox();
    expect(bounds).not.toBeNull();
    expect(bounds!.height).toBeGreaterThanOrEqual(44);
    expect(bounds!.width).toBeGreaterThanOrEqual(44);
    await assertPhoneControlFace(button, "Ask the agent to fix it");
    await assertPhoneControlFace(
      notice.getByTestId("prepare-failure-script-link-0"),
      "Prepare script link",
    );
    await assertNoDocumentHorizontalOverflow(testPage, "prepare failure notice on phone");
    fs.mkdirSync(path.resolve(process.cwd(), "../../tmp/executor-ui"), { recursive: true });
    await waitForAnimations(testPage);
    await testPage.screenshot({
      path: path.resolve(process.cwd(), "../../tmp/executor-ui/order-06-warning-phone.png"),
      fullPage: true,
    });
    await testPage.reload();
    const reloadedNotice = testPage.getByTestId("prepare-script-failure-notice");
    await expect(reloadedNotice).toBeVisible({ timeout: 30_000 });
    await reloadedNotice.getByTestId("prepare-failure-script-link-0").tap();
    await expect(testPage).toHaveURL(
      new RegExp(`setting-executor-profile-${profile.profileId}-prepare-script`),
    );
    await expect(testPage.locator(".monaco-editor .view-lines")).toContainText(
      "visible phone prepare failure",
    );
  } finally {
    await profile.cleanup();
  }
});
