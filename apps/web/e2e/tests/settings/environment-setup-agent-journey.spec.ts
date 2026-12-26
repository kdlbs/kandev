import { expect, test } from "../../fixtures/test-base";
import { switchMobileTaskView } from "../../helpers/mobile-task-views";
import {
  createMockRemoteProfile,
  enableEnvironmentSetup,
  getSetupSnapshot,
  openEnvironmentSetupProfile,
  pickSetupRepository,
  setupSnapshotWithCheck,
} from "../../helpers/environment-setup";

test.describe("Environment setup agent journey", () => {
  let releaseEnv: (() => Promise<void>) | undefined;
  test.beforeAll(async ({ backend }) => {
    releaseEnv = await enableEnvironmentSetup(backend);
  });
  test.afterAll(async () => {
    await releaseEnv?.();
  });

  test("offers a retry after a cancelled check", async ({ testPage, apiClient, prCapture }) => {
    const profile = await createMockRemoteProfile(apiClient, "E2E Stopped Check");
    const basePath = `/api/v1/executor-profiles/${encodeURIComponent(profile.profileId)}/environment-setup`;
    const snapshot = setupSnapshotWithCheck(profile.profileId);
    snapshot.open_revision = { ...snapshot.open_revision, status: "proposed" };
    snapshot.latest_check = { ...snapshot.latest_check, status: "cancelled" };
    try {
      await testPage.route(`**${basePath}`, (route) =>
        route.fulfill({ status: 200, json: snapshot }),
      );
      await testPage.route(`**${basePath}/revisions`, (route) =>
        route.fulfill({ status: 200, json: { revisions: [snapshot.open_revision] } }),
      );
      await openEnvironmentSetupProfile(testPage, profile.profileId);

      const retry = testPage.getByTestId("environment-setup-check-again");
      await expect(retry).toBeVisible();
      await prCapture.screenshot("setup-cancelled-check-retry", {
        caption: "Retry action after a cancelled setup check",
        locator: testPage.getByTestId("environment-setup-check-progress"),
      });
    } finally {
      await profile.cleanup();
    }
  });

  test("agent proposes, clean check fails with output, agent corrects, setup saves and run finishes", async ({
    testPage,
    apiClient,
    seedData,
    prCapture,
  }) => {
    test.setTimeout(240_000);
    await testPage.setViewportSize({ width: 1440, height: 900 });
    const profile = await createMockRemoteProfile(apiClient, "E2E Agent Setup Journey");
    try {
      await openEnvironmentSetupProfile(testPage, profile.profileId);
      await expect(testPage.getByTestId("environment-setup-status")).toContainText("Not set up");
      await testPage.getByTestId("environment-setup-start-with-agent").click();
      const dialog = testPage.getByTestId("environment-setup-start-dialog");
      await expect(dialog).toBeVisible();
      await pickSetupRepository(testPage, seedData.repositoryId);
      await prCapture.screenshot("setup-start-dialog", { caption: "Start setup dialog" });
      const submit = dialog.getByTestId("environment-setup-start-submit");
      await expect(submit).toBeEnabled({ timeout: 30_000 });
      await submit.click();
      await expect
        .poll(
          async () => (await getSetupSnapshot(apiClient, profile.profileId)).open_revision?.summary,
          {
            timeout: 60_000,
            message: "the setup agent should submit its first proposal",
          },
        )
        .toBe("First setup proposal");
      const started = await getSetupSnapshot(apiClient, profile.profileId);
      const setupTaskId = started.active_run?.task_id as string | undefined;
      expect(setupTaskId).toBeTruthy();
      await testPage.goto(`/t/${setupTaskId}`);
      const panel = testPage.getByTestId("environment-setup-panel");
      const setupTab = testPage.getByTestId("environment-setup-tab");
      await expect(setupTab).toBeVisible({ timeout: 30_000 });
      const centerGroup = testPage.locator(".dv-groupview", { has: setupTab });
      const sessionTab = centerGroup.locator("[data-testid^='session-tab-']").first();
      await expect(sessionTab).toBeVisible();
      await expect(panel).toBeHidden();
      await expect(setupTab.getByTestId("environment-setup-tab-indicator")).toBeVisible();
      await prCapture.screenshot("setup-tab-needs-review", {
        caption: "Setup tab beside the agent session while a proposal waits for review",
      });
      await setupTab.click();
      await expect(panel).toBeVisible();
      await expect(setupTab.getByTestId("environment-setup-tab-indicator")).toHaveCount(0);
      await expect(panel.getByTestId("environment-setup-approve")).toBeVisible();
      await panel.getByTestId("environment-setup-approve").click();
      await expect
        .poll(
          async () => (await getSetupSnapshot(apiClient, profile.profileId)).latest_check?.status,
          {
            timeout: 90_000,
            message: "the first clean check should fail",
          },
        )
        .toBe("failed");
      await expect(panel.getByTestId("environment-setup-check-progress")).toContainText(
        "SETUP_FIRST_TRY_FAILURE",
      );
      await prCapture.screenshot("setup-panel-failed-check", {
        caption: "Setup panel after a failed clean check",
      });
      await expect
        .poll(
          async () => (await getSetupSnapshot(apiClient, profile.profileId)).open_revision?.summary,
          {
            timeout: 60_000,
            message: "the setup agent should propose a corrected setup",
          },
        )
        .toBe("Corrected setup proposal");
      await expect(testPage.getByText(/^Quick Chat, /)).toHaveCount(0);
      const correctedApprove = panel.getByTestId("environment-setup-approve");
      await expect(correctedApprove).toBeVisible({ timeout: 30_000 });
      await expect(correctedApprove).toBeEnabled();
      await correctedApprove.click();
      await expect
        .poll(
          async () => {
            const snapshot = await getSetupSnapshot(apiClient, profile.profileId);
            return {
              activeRunTaskId: snapshot.active_run?.task_id,
              latestRunStatus: snapshot.latest_run?.status,
              latestRunTaskId: snapshot.latest_run?.task_id,
            };
          },
          {
            timeout: 120_000,
            message: "the corrected setup should finish cleanup after a passing clean check",
          },
        )
        .toEqual({
          activeRunTaskId: undefined,
          latestRunStatus: "finished",
          latestRunTaskId: setupTaskId,
        });
      const saved = await getSetupSnapshot(apiClient, profile.profileId);
      expect(saved.open_revision).toBeUndefined();
      expect(saved.active_run).toBeUndefined();
      expect(saved.latest_run?.task_id).toBe(setupTaskId);
      expect(saved.latest_run?.status).toBe("finished");
      await expect(panel.getByTestId("environment-setup-panel-saved")).toBeVisible({
        timeout: 30_000,
      });
      await sessionTab.click();
      const completedBanner = testPage.getByTestId("completed-session-banner");
      await expect(completedBanner).toBeVisible({ timeout: 30_000 });
      await expect(completedBanner).toContainText("This session is complete.");
      await expect(testPage.getByText("environment setup saved")).toHaveCount(0);
      await setupTab.click();
      const profileLink = panel.getByTestId("environment-setup-open-profile");
      await expect(profileLink).toBeVisible();
      await expect(profileLink).toHaveAttribute(
        "href",
        `/settings/executors/${encodeURIComponent(profile.profileId)}`,
      );
      await testPage.reload();
      await setupTab.click();
      await expect(panel).toBeVisible({ timeout: 30_000 });
      await expect(panel.getByTestId("environment-setup-panel-saved")).toBeVisible();
      await sessionTab.click();
      await expect(completedBanner).toBeVisible({ timeout: 30_000 });
      const filesPanel = testPage.getByTestId("files-panel");
      await expect(filesPanel.getByTestId("file-tree-ended")).toBeVisible({ timeout: 30_000 });
      await expect(filesPanel.getByTestId("file-tree-ended")).toContainText(
        "This workspace has ended; files are unavailable.",
      );
      await expect(filesPanel.getByTestId("file-tree-waiting")).toHaveCount(0);
      await prCapture.screenshot("setup-files-ended", {
        caption: "Setup task Files state after its sandbox is released",
      });
      await testPage.setViewportSize({ width: 390, height: 844 });
      await switchMobileTaskView(testPage, "Files");
      await expect(testPage.getByTestId("file-tree-ended")).toBeVisible();
      await prCapture.screenshot("setup-files-ended-phone", {
        caption: "Phone setup task Files state after its sandbox is released",
      });
      await testPage.setViewportSize({ width: 1440, height: 900 });
      await expect(testPage.getByText("Corrected setup proposal").first()).toBeVisible();
      await setupTab.click();
      await expect(panel).toBeVisible();
      await panel.getByTestId("environment-setup-open-profile").click();
      await expect(testPage).toHaveURL(
        new RegExp(`/settings/executors/${encodeURIComponent(profile.profileId)}$`),
      );
      await expect(testPage.getByTestId("environment-setup-status")).toContainText("Verified");
      const savedSetup = testPage.getByTestId("environment-setup-active");
      await expect(savedSetup).toContainText("Corrected setup proposal");
      await expect(savedSetup.getByTestId("environment-setup-saved-scripts")).toHaveCount(0);
      const section = testPage.getByTestId("environment-setup-section");
      await prCapture.screenshot("setup-card-saved", {
        caption: "Saved environment setup with its script folded away",
        locator: section,
      });
      await savedSetup.getByTestId("environment-setup-script-toggle").click();
      await expect(savedSetup.getByTestId("environment-setup-saved-scripts")).toBeVisible();
      await prCapture.screenshot("setup-card-saved-script", {
        caption: "Saved environment setup with its script shown",
        locator: section,
      });
      await savedSetup.getByTestId("environment-setup-write-manually").click();
      const editor = testPage.getByTestId("environment-setup-script-editor");
      await expect(editor.getByTestId("environment-setup-shared-script-input")).toBeVisible();
      await prCapture.screenshot("setup-script-editor", { caption: "Edit script dialog" });
      await editor.getByTestId(`environment-setup-editor-tab-${seedData.repositoryId}`).click();
      await expect(editor.getByTestId("environment-setup-editor-repository")).toBeVisible();
      await prCapture.screenshot("setup-script-editor-repository", {
        caption: "Edit script dialog on a repository script",
      });
    } finally {
      await profile.cleanup();
    }
  });

  test("shows the persisted starting state while the setup launcher is pending", async ({
    testPage,
    apiClient,
    prCapture,
  }) => {
    const profile = await createMockRemoteProfile(apiClient, "E2E Starting Setup");
    const basePath = `/api/v1/executor-profiles/${encodeURIComponent(profile.profileId)}/environment-setup`;
    const snapshot = {
      enabled: true,
      eligible: true,
      executor_profile_id: profile.profileId,
      active_run: {
        id: "run-starting",
        executor_profile_id: profile.profileId,
        workspace_id: "workspace-starting",
        task_id: "task-starting",
        session_id: "",
        agent_profile_ids: [],
        status: "starting",
        created_at: "2026-12-23T10:00:00Z",
        updated_at: "2026-12-23T10:00:00Z",
      },
      agent_results: [],
      history_count: 0,
    };
    try {
      await testPage.route(`**${basePath}`, (route) =>
        route.fulfill({ status: 200, json: snapshot }),
      );
      await testPage.route(`**${basePath}/revisions`, (route) =>
        route.fulfill({ status: 200, json: { revisions: [] } }),
      );
      await openEnvironmentSetupProfile(testPage, profile.profileId);
      const notice = testPage.getByTestId("environment-setup-active-run");
      await expect(notice).toContainText("Agent is starting");
      await expect(notice.getByTestId("environment-setup-open-run-task")).toBeVisible();
      await notice.scrollIntoViewIfNeeded();
      await prCapture.screenshot("setup-run-starting", {
        caption: "Setup profile while its saved run is starting",
      });
      await testPage.setViewportSize({ width: 390, height: 844 });
      await expect(notice).toContainText("Agent is starting");
      await notice.scrollIntoViewIfNeeded();
      await prCapture.screenshot("setup-run-starting-phone", {
        caption: "Phone setup profile while its saved run is starting",
      });
    } finally {
      await profile.cleanup();
    }
  });

  test("shows a saved setup cleanup error with one retry action", async ({
    testPage,
    apiClient,
    prCapture,
  }) => {
    const profile = await createMockRemoteProfile(apiClient, "E2E Cleanup Retry Setup");
    const basePath = `/api/v1/executor-profiles/${encodeURIComponent(profile.profileId)}/environment-setup`;
    const snapshot = {
      enabled: true,
      eligible: true,
      executor_profile_id: profile.profileId,
      latest_run: {
        id: "run-cleanup-error",
        executor_profile_id: profile.profileId,
        workspace_id: "workspace-cleanup-error",
        task_id: "task-cleanup-error",
        session_id: "session-cleanup-error",
        agent_profile_ids: [],
        status: "finished",
        cleanup_error: "provider timed out",
        created_at: "2026-12-23T10:00:00Z",
        updated_at: "2026-12-23T10:01:00Z",
      },
      agent_results: [],
      history_count: 1,
    };
    try {
      await testPage.route(`**${basePath}`, (route) =>
        route.fulfill({ status: 200, json: snapshot }),
      );
      await testPage.route(`**${basePath}/revisions`, (route) =>
        route.fulfill({ status: 200, json: { revisions: [] } }),
      );
      await openEnvironmentSetupProfile(testPage, profile.profileId);
      const notice = testPage.getByTestId("environment-setup-run-cleanup-error");
      await expect(notice).toContainText("Could not remove the setup environment.");
      await expect(notice).not.toContainText("provider timed out");
      await expect(notice.getByTestId("environment-setup-run-retry-cleanup")).toHaveText(
        "Retry removal",
      );
      await notice.scrollIntoViewIfNeeded();
      await prCapture.screenshot("setup-cleanup-retry", {
        caption: "Saved setup with a visible environment cleanup retry",
      });
      await testPage.setViewportSize({ width: 390, height: 844 });
      await notice.scrollIntoViewIfNeeded();
      await prCapture.screenshot("setup-cleanup-retry-phone", {
        caption: "Phone saved setup with a visible environment cleanup retry",
      });
    } finally {
      await profile.cleanup();
    }
  });
});
