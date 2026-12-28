import fs from "node:fs";
import { test, expect } from "../../fixtures/test-base";
import { dwell } from "../../helpers/causal-waits";
import { openTaskSession } from "../../helpers/session";
import { SessionPage } from "../../pages/session-page";
import {
  captureEnvironmentSurface,
  collectBrowserErrors,
  cleanupEnvironmentTask,
  cleanupInventoryFixture,
  cleanupVisibilityFixture,
  deferFirstAgentProfileRead,
  hideSecretMetadata,
  monitorEnvironmentFileRequests,
  openDesktopEnvironmentPanel,
  requireCompleteInventoryFixture,
  repositoryBindingKeys,
  seedEnvironmentTask,
  seedInventoryFixture,
  seedPreparedTask,
  seedVisibilityFixture,
  switchDesktopWorkspaceTask,
  type EnvironmentFixture,
  type InventoryFixture,
  type VisibilityFixture,
} from "./task-environment-panel-helpers";
import { runBindingScopeJourney } from "./task-environment-bindings-helpers";
import {
  runPartialBindingJourney,
  runSelectionBindingJourney,
  runStaleBindingJourney,
} from "./task-environment-binding-journeys";
import {
  runFreshnessCompareJourney,
  runFreshnessIdentityJourney,
  runFreshnessRefreshJourney,
  runFreshnessWarningJourney,
} from "./task-environment-freshness-flows";
import { runFreshnessSlotJourney } from "./task-environment-slot-freshness";
import { runDynamicProfileEnvironmentJourney } from "./task-environment-dynamic-journey";
import {
  runFreshnessRevertAfterResumeJourney,
  runFreshnessSavedNoticeJourney,
} from "./task-environment-saved-notice-flows";

test.use({ trace: "off", screenshot: "off", video: "off" });

test.describe("Task Environment panel", () => {
  // @covers AC-WORKSPACES-TASK-ENV-MANAGER-008.1
  test("keeps only the active task inventory after a delayed profile read", async ({
    testPage,
    apiClient,
    seedData,
    backend,
  }, testInfo) => {
    test.setTimeout(120_000);
    const fixture: InventoryFixture = {};
    let delayedRead: Awaited<ReturnType<typeof deferFirstAgentProfileRead>> | undefined;
    try {
      await seedInventoryFixture(apiClient, seedData, backend, "Desktop inventory", fixture);
      requireCompleteInventoryFixture(fixture);
      const {
        taskA,
        taskB,
        repositoryA2,
        repositoryB,
        workspaceB,
        agentProfileA: sourceAgent,
        executorProfileA: sourceExecutor,
        secretA: sourceSecret,
        agentProfileB: targetAgent,
        executorProfileB: targetExecutor,
        boundSecretB: boundSecret,
        unrelatedSecretB: unrelatedSecret,
      } = fixture;

      const browserErrors = collectBrowserErrors(testPage);
      await openTaskSession(testPage, taskA.taskId);
      delayedRead = await deferFirstAgentProfileRead(testPage);
      const panelA = await openDesktopEnvironmentPanel(testPage, browserErrors);
      await delayedRead.started;
      await captureEnvironmentSurface(
        testPage,
        "desktop/inventory",
        "The previous task panel is open while its selected-agent metadata request is held.",
        { suffix: "previous-session-loading" },
      );
      await expect(
        panelA.getByTestId(`env-binding-${repositoryA2.id}-E2E_SOURCE_REPOSITORY_KEY`),
      ).toBeVisible();
      await expect(panelA.getByTestId("env-group-agent-profile")).toContainText("Loading");

      await switchDesktopWorkspaceTask(testPage, workspaceB.id, taskB.taskId);
      const panelB = await openDesktopEnvironmentPanel(testPage);
      const targetRepositoryRow = panelB.getByTestId(
        `env-binding-${repositoryB.id}-E2E_TARGET_REPOSITORY_KEY`,
      );
      const targetAgentRow = panelB.getByTestId("env-agent_profile-E2E_TARGET_AGENT_KEY");
      const targetExecutorRow = panelB.getByTestId("env-executor_profile-E2E_TARGET_EXECUTOR_KEY");
      await expect(targetRepositoryRow).toBeVisible();
      await expect(targetAgentRow).toBeVisible();
      await expect(targetExecutorRow).toBeVisible();
      await expect(targetRepositoryRow).toContainText(boundSecret.name);
      await expect(targetAgentRow).toContainText("••••••");
      await expect(targetExecutorRow).toContainText("••••••");

      await delayedRead.finish();
      await delayedRead.remove();
      delayedRead = undefined;

      await expect(targetRepositoryRow).toBeVisible();
      await expect(targetAgentRow).toBeVisible();
      await expect(targetExecutorRow).toBeVisible();
      await expect(panelB.getByTestId(`env-group-repository-${repositoryB.id}`)).toContainText(
        "Repository",
      );
      await expect(panelB.getByTestId("env-group-executor-profile")).toContainText(
        targetExecutor.name,
      );
      await expect(panelB.getByTestId("env-group-agent-profile")).toContainText(targetAgent.name);
      await expect(panelB).not.toContainText("E2E_SOURCE_REPOSITORY_KEY");
      await expect(panelB).not.toContainText("E2E_SOURCE_AGENT_KEY");
      await expect(panelB).not.toContainText("E2E_SOURCE_EXECUTOR_KEY");
      await expect(panelB).not.toContainText(sourceAgent.name);
      await expect(panelB).not.toContainText(sourceExecutor.name);
      await expect(panelB).not.toContainText(sourceSecret.name);
      await expect(panelB).not.toContainText(unrelatedSecret.name);
      for (const value of [
        "source-secret-value",
        "source-agent-secret-value",
        "source-executor-secret-value",
        "target-repository-secret-value",
        "target-agent-secret-value",
        "target-executor-secret-value",
        "unrelated-secret-value",
      ]) {
        await expect(panelB).not.toContainText(value);
      }

      await captureEnvironmentSurface(
        testPage,
        "desktop/inventory",
        "After switching workspaces and releasing the prior lookup, only attached repository and selected profile rows remain; secret values stay masked.",
        { suffix: testInfo.retry ? `retry-${testInfo.retry}` : undefined },
      );
    } finally {
      if (delayedRead) {
        await delayedRead.finish().catch(() => undefined);
        await delayedRead.remove().catch(() => undefined);
      }
      await cleanupInventoryFixture(apiClient, seedData, fixture);
    }
  });

  // @covers AC-WORKSPACES-TASK-ENV-MANAGER-008.2
  test("separates empty, missing, denied, and failed metadata states and retries", async ({
    testPage,
    apiClient,
    seedData,
    backend,
  }, testInfo) => {
    test.setTimeout(90_000);
    const fixture: VisibilityFixture = {};
    let failExecutorReads = true;
    let executorReads = 0;
    try {
      await seedVisibilityFixture(
        apiClient,
        seedData,
        backend,
        "Desktop metadata recovery",
        fixture,
      );
      const task = fixture.task;
      const missingRepository = fixture.missingRepository;
      const missingSecret = fixture.missingSecret;
      if (!task || !missingRepository || !missingSecret) {
        throw new Error("visibility fixture was incomplete");
      }
      const { executors } = await apiClient.listExecutors();
      const worktree = executors.find((executor) => executor.type === "worktree");
      if (!worktree) throw new Error("worktree executor was not found");
      const expectedExecutorName = (
        await apiClient.getExecutorProfile(worktree.id, seedData.worktreeExecutorProfileId)
      ).name;

      await openTaskSession(testPage, task.taskId);
      await hideSecretMetadata(testPage, missingSecret.id);
      await testPage.route("**/api/v1/agents**", async (route) => {
        const requestPath = new URL(route.request().url()).pathname;
        if (route.request().method() === "GET" && requestPath === "/api/v1/agents") {
          await route.fulfill({
            status: 403,
            contentType: "application/json",
            body: JSON.stringify({ message: "UNAUTHORIZED_PROFILE_SENTINEL" }),
          });
          return;
        }
        await route.continue();
      });
      await testPage.route("**/api/v1/executor-profiles**", async (route) => {
        if (
          route.request().method() === "GET" &&
          new URL(route.request().url()).pathname === "/api/v1/executor-profiles"
        ) {
          executorReads += 1;
          if (failExecutorReads) {
            await route.fulfill({
              status: 503,
              contentType: "application/json",
              body: JSON.stringify({ message: "EXECUTOR_METADATA_TEMPORARILY_UNAVAILABLE" }),
            });
            return;
          }
        }
        await route.continue();
      });

      const panel = await openDesktopEnvironmentPanel(testPage);
      const emptyRepository = panel.getByTestId(`env-group-repository-${seedData.repositoryId}`);
      const missingGroup = panel.getByTestId(`env-group-repository-${missingRepository.id}`);
      const executorGroup = panel.getByTestId("env-group-executor-profile");
      const agentGroup = panel.getByTestId("env-group-agent-profile");
      await captureEnvironmentSurface(
        testPage,
        "desktop/retry",
        "The Environment panel has opened with empty and unavailable metadata sources for the recovery scenario.",
        { suffix: "unavailable" },
      );
      await expect(emptyRepository).toContainText("No environment bindings.");
      await expect(missingGroup.getByTestId("env-row-missing")).toBeVisible();
      await expect(missingGroup).toContainText("E2E_MISSING_REFERENCE");
      await expect(missingGroup).not.toContainText("missing-environment-secret");
      await expect(executorGroup).toContainText("You cannot view this source.");
      await expect(agentGroup).toContainText("You cannot view this source.");
      await expect(panel).not.toContainText("UNAUTHORIZED_PROFILE_SENTINEL");
      await expect(panel).not.toContainText("EXECUTOR_METADATA_TEMPORARILY_UNAVAILABLE");
      await expect(panel).not.toContainText("missing-environment-secret");
      await captureEnvironmentSurface(
        testPage,
        "desktop/retry",
        "Empty repository bindings, a generic missing reference, and generic unavailable profile groups remain distinct.",
        { suffix: "unavailable" },
      );

      failExecutorReads = false;
      await executorGroup.getByTestId("env-retry-executor_profile").click();
      await expect(executorGroup).toContainText(expectedExecutorName);
      await expect(agentGroup).toContainText("You cannot view this source.");
      await expect(missingGroup.getByTestId("env-row-missing")).toBeVisible();
      await expect(emptyRepository).toContainText("No environment bindings.");
      await expect(panel).not.toContainText("UNAUTHORIZED_PROFILE_SENTINEL");
      await expect(panel).not.toContainText("EXECUTOR_METADATA_TEMPORARILY_UNAVAILABLE");
      expect(executorReads).toBeGreaterThanOrEqual(2);
      await captureEnvironmentSurface(
        testPage,
        "desktop/retry",
        "Retry recovers the selected executor profile while the denied agent, empty repository, and missing reference states stay intact.",
        { suffix: testInfo.retry ? `retry-${testInfo.retry}` : undefined },
      );
    } finally {
      await cleanupVisibilityFixture(apiClient, seedData, fixture);
    }
  });

  // @covers AC-WORKSPACES-TASK-ENV-MANAGER-008.3
  test("opens the inventory without reading or editing workspace files", async ({
    testPage,
    apiClient,
    seedData,
  }, testInfo) => {
    test.setTimeout(90_000);
    let fixture: EnvironmentFixture | undefined;
    let secondTask: Awaited<ReturnType<typeof seedPreparedTask>> | undefined;
    try {
      fixture = await seedEnvironmentTask(apiClient, seedData, "Desktop no files", {
        createEnvFile: true,
      });
      const repository = await apiClient.getRepository(seedData.repositoryId);
      const missingSecret = await apiClient.createSecret(
        "Desktop no files unavailable metadata",
        "desktop-no-files-secret-value",
        { scope: "workspace", workspaceId: seedData.workspaceId },
      );
      fixture.additionalSecretIds = [missingSecret.id];
      await apiClient.updateRepository(seedData.repositoryId, {
        secret_bindings: [
          ...(repository.secret_bindings ?? []),
          { key: "E2E_FILE_FILTER_MISSING", secret_id: missingSecret.id },
        ],
      });
      secondTask = await seedPreparedTask(apiClient, seedData, "Desktop no files second session");

      const monitor = monitorEnvironmentFileRequests(testPage);
      await openTaskSession(testPage, fixture.taskId);
      await hideSecretMetadata(testPage, missingSecret.id);
      const panel = await openDesktopEnvironmentPanel(testPage);
      await captureEnvironmentSurface(
        testPage,
        "desktop/no-files",
        "The Environment panel is open on the session with a sentinel workspace file; file-specific sections and controls are absent.",
        { suffix: "initial" },
      );
      await expect(
        panel.getByTestId(`env-group-repository-${seedData.repositoryId}`),
      ).toBeVisible();
      await expect(panel.getByTestId("env-section-files")).toHaveCount(0);
      await expect(panel.getByTestId("env-section-stores")).toHaveCount(0);
      await expect(panel.locator('[data-testid^="env-file-"]')).toHaveCount(0);

      const missingChip = panel.getByTestId("env-chip-missing");
      await expect(missingChip).toBeVisible();
      await missingChip.click();
      await expect(panel.getByTestId("env-filter-status")).toBeVisible();
      await expect(panel.getByTestId("env-row-missing")).toBeVisible();
      await panel.getByTestId("env-filter-show-all").click();
      await expect(panel.getByTestId("env-filter-status")).toHaveCount(0);

      await switchDesktopWorkspaceTask(testPage, seedData.workspaceId, secondTask.taskId);
      const switchedPanel = await openDesktopEnvironmentPanel(testPage);
      await expect(switchedPanel).toBeVisible();
      await expect(switchedPanel.getByTestId("env-section-files")).toHaveCount(0);
      await expect(switchedPanel.getByTestId("env-section-stores")).toHaveCount(0);

      const session = new SessionPage(testPage);
      await session.clickTab("Files");
      await expect(session.files.getByTestId("file-tree-scroll")).toBeVisible();
      await dwell(
        500,
        "negative-assertion",
        "allowing file browsing and the session switch to reveal any accidental environment-file request",
      );
      expect(monitor.actions).toEqual([]);
      expect(monitor.httpPaths).toEqual([]);
      expect(fs.readFileSync(fixture.envFilePath, "utf8")).toBe(
        "# panel sentinel\nPANEL_SENTINEL=keep-this-file\n",
      );
      expect(await repositoryBindingKeys(apiClient, seedData.repositoryId)).toContain(
        "E2E_FILE_FILTER_MISSING",
      );
      await session.clickTab("Environment");
      const verifiedPanel = testPage.getByTestId("environment-panel");
      await expect(verifiedPanel).toBeVisible();
      await expect(verifiedPanel.getByTestId("env-section-files")).toHaveCount(0);
      await expect(verifiedPanel.getByTestId("env-section-stores")).toHaveCount(0);
      await captureEnvironmentSurface(
        testPage,
        "desktop/no-files",
        "After browsing Files and switching sessions, Environment stays free of file sections and controls; no environment-file request or action occurred and the sentinel stayed unchanged.",
        { suffix: testInfo.retry ? `retry-${testInfo.retry}` : undefined },
      );
      expect(monitor.actions).toEqual([]);
      expect(monitor.httpPaths).toEqual([]);
      expect(fs.readFileSync(fixture.envFilePath, "utf8")).toBe(
        "# panel sentinel\nPANEL_SENTINEL=keep-this-file\n",
      );
    } finally {
      if (fixture) {
        await cleanupEnvironmentTask(apiClient, seedData, fixture);
      }
      if (secondTask) {
        await apiClient.deleteTask(secondTask.taskId, { discardWorktreeChanges: true });
      }
    }
  });

  // @covers AC-WORKSPACES-TASK-ENV-MANAGER-008.4
  test("keeps the editor keyboard reachable and returns focus on cancel", async ({
    testPage,
    apiClient,
    seedData,
  }, testInfo) => {
    test.setTimeout(90_000);
    const longKey = `E2E_LONG_${"A".repeat(220)}`;
    let fixture: EnvironmentFixture | undefined;
    try {
      fixture = await seedEnvironmentTask(apiClient, seedData, "Desktop keyboard", {
        bindKeys: Array.from({ length: 24 }, (_, index) => `E2E_SCROLL_${index}`),
      });
      const expectedKeys = Array.from({ length: 24 }, (_, index) => `E2E_SCROLL_${index}`);
      expect(await repositoryBindingKeys(apiClient, seedData.repositoryId)).toEqual(
        expect.arrayContaining(expectedKeys),
      );
      await openTaskSession(testPage, fixture.taskId);
      const panel = await openDesktopEnvironmentPanel(testPage);
      await captureEnvironmentSurface(
        testPage,
        "desktop/keyboard",
        "The repository environment panel is open before the keyboard and scroll journey begins.",
        { suffix: "initial" },
      );
      const scroll = panel.getByTestId("env-panel-scroll");
      await expect(scroll).toHaveCSS("overflow-y", "auto");
      const lastRow = panel
        .locator(`[data-testid^="env-binding-${seedData.repositoryId}-E2E_SCROLL_"]`)
        .last();
      await lastRow.scrollIntoViewIfNeeded();
      await expect.poll(() => scroll.evaluate((element) => element.scrollTop)).toBeGreaterThan(0);
      await scroll.evaluate((element) => {
        element.scrollTop = 0;
      });

      const opener = panel.getByTestId(`env-binding-add-${seedData.repositoryId}`);
      await opener.click();
      const editor = testPage.getByTestId("env-binding-editor");
      const keyInput = testPage.getByTestId("env-binding-key");
      await expect(editor).toBeVisible();
      await captureEnvironmentSurface(
        testPage,
        "desktop/keyboard",
        "The repository binding editor is open for keyboard reachability checks.",
        { suffix: "editor-open" },
      );
      await expect(keyInput).toBeFocused();
      await keyInput.fill(longKey);
      await expect(testPage.getByTestId("env-binding-save")).toBeDisabled();
      await testPage.keyboard.press("Tab");
      await expect(editor.locator(":focus")).toHaveCount(1);
      await captureEnvironmentSurface(
        testPage,
        "desktop/keyboard",
        "A long binding key fits the editor, keyboard focus stays inside it, and cancel returns focus to the visible opener.",
        { suffix: testInfo.retry ? `retry-${testInfo.retry}` : undefined },
      );
      await testPage.keyboard.press("Escape");
      await expect(editor).toHaveCount(0);
      await expect(opener).toBeFocused();
      expect(await repositoryBindingKeys(apiClient, seedData.repositoryId)).not.toContain(longKey);
    } finally {
      await cleanupEnvironmentTask(apiClient, seedData, fixture);
    }
  });
});

test.describe("Task Environment binding changes", () => {
  // @covers AC-WORKSPACES-TASK-ENV-MANAGER-009.2
  test("rejects stale targets, merges unrelated changes, and reloads after a late conflict", async ({
    testPage,
    apiClient,
    seedData,
  }) => {
    test.setTimeout(180_000);
    await runStaleBindingJourney(testPage, apiClient, seedData, false);
  });

  // @covers AC-WORKSPACES-TASK-ENV-MANAGER-009.3
  test("retains one created secret and retries only the failed binding", async ({
    testPage,
    apiClient,
    seedData,
  }) => {
    test.setTimeout(120_000);
    await runPartialBindingJourney(testPage, apiClient, seedData, false);
  });

  // @covers AC-WORKSPACES-TASK-ENV-MANAGER-009.4
  test("reviews preview dispositions and blocks a save until preview retry", async ({
    testPage,
    apiClient,
    seedData,
  }) => {
    test.setTimeout(180_000);
    await runSelectionBindingJourney(testPage, apiClient, seedData, false);
  });
});

test.describe.serial("Task Environment binding scope on desktop", () => {
  // @covers AC-WORKSPACES-TASK-ENV-MANAGER-009.1
  test("binds existing and newly created Workspace secrets with owner permissions", async ({
    backend,
    browser,
  }) => {
    test.setTimeout(120_000);
    await runBindingScopeJourney(backend, browser, false, "task-environment-bindings-desktop");
  });
});

test.describe("Task Environment freshness on desktop", () => {
  // @covers AC-WORKSPACES-TASK-ENV-MANAGER-010.1
  test("compares selected changes after reload and ignores stable or shadowed inputs", async ({
    testPage,
    apiClient,
    seedData,
  }, testInfo) => {
    test.setTimeout(180_000);
    await runFreshnessCompareJourney(testPage, apiClient, seedData, false, testInfo.retry);
  });

  // @covers AC-WORKSPACES-TASK-ENV-MANAGER-010.2
  test("keeps the generic chat warning and key details after a warm resume", async ({
    testPage,
    apiClient,
    seedData,
  }, testInfo) => {
    test.setTimeout(180_000);
    await runFreshnessWarningJourney(testPage, apiClient, seedData, false, testInfo.retry);
  });

  // @covers AC-WORKSPACES-TASK-ENV-MANAGER-010.3, AC-WORKSPACES-TASK-ENV-MANAGER-010.5, AC-WORKSPACES-TASK-ENV-MANAGER-008.5
  test("separates a failed check from an untracked launch until a refresh verifies it", async ({
    testPage,
    apiClient,
    seedData,
  }, testInfo) => {
    test.setTimeout(120_000);
    await runFreshnessIdentityJourney(testPage, apiClient, seedData, false, testInfo.retry);
  });

  // @covers AC-WORKSPACES-TASK-ENV-MANAGER-010.4
  test("recovers missed changes on return to the active session", async ({
    testPage,
    apiClient,
    seedData,
  }, testInfo) => {
    test.setTimeout(180_000);
    await runFreshnessRefreshJourney(testPage, apiClient, seedData, false, testInfo.retry);
  });

  // @covers AC-WORKSPACES-TASK-ENV-MANAGER-010.1 AC-WORKSPACES-TASK-ENV-MANAGER-010.2 AC-WORKSPACES-TASK-ENV-MANAGER-010.3 AC-WORKSPACES-TASK-ENV-MANAGER-010.4
  test("workspace slot freshness follows definition, rotation, unbind and fresh launch", async ({
    backend,
    browser,
  }, testInfo) => {
    test.setTimeout(300_000);
    await runFreshnessSlotJourney(backend, browser, false, testInfo.retry);
  });

  // @covers AC-WORKSPACES-TASK-ENV-MANAGER-010.6
  test("describes an unverified save in chat and lets the user dismiss it", async ({
    testPage,
    apiClient,
    seedData,
  }, testInfo) => {
    test.setTimeout(180_000);
    await runFreshnessSavedNoticeJourney(testPage, apiClient, seedData, false, testInfo.retry);
  });

  // @covers AC-WORKSPACES-TASK-ENV-MANAGER-010.5 AC-WORKSPACES-TASK-ENV-MANAGER-010.6
  test("clears the chat warning when a change is undone after a resume", async ({
    testPage,
    apiClient,
    seedData,
  }) => {
    test.setTimeout(180_000);
    await runFreshnessRevertAfterResumeJourney(testPage, apiClient, seedData, false);
  });

  // @covers AC-WORKSPACES-TASK-ENV-MANAGER-008.1 AC-WORKSPACES-TASK-ENV-MANAGER-010.1
  // @covers AC-WORKSPACES-TASK-ENV-MANAGER-010.4
  test("shows and refreshes the profile a dynamic profile selected", async ({
    testPage,
    apiClient,
    backend,
    seedData,
  }) => {
    test.setTimeout(180_000);
    await runDynamicProfileEnvironmentJourney(testPage, apiClient, backend, seedData, false);
  });
});
