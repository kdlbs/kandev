import fs from "node:fs";
import { expect, test } from "../../fixtures/test-base";
import { dwell } from "../../helpers/causal-waits";
import { switchMobileTaskView } from "../../helpers/mobile-task-views";
import { openTaskSession } from "../../helpers/session";
import {
  captureEnvironmentSurface,
  chooseBindingSecret,
  cleanupEnvironmentTask,
  cleanupInventoryFixture,
  cleanupVisibilityFixture,
  deferFirstAgentProfileRead,
  expectNoHorizontalOverflow,
  hideSecretMetadata,
  monitorEnvironmentFileRequests,
  openPhoneEnvironmentPanel,
  requireCompleteInventoryFixture,
  repositoryBindingKeys,
  seedEnvironmentTask,
  seedInventoryFixture,
  seedVisibilityFixture,
  switchPhoneWorkspaceTask,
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

test.describe("Task Environment panel on a phone", () => {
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
      await seedInventoryFixture(apiClient, seedData, backend, "Phone inventory", fixture);
      requireCompleteInventoryFixture(fixture);
      const {
        taskA,
        taskB,
        repositoryA2,
        repositoryB,
        workspaceAName,
        workspaceB,
        agentProfileA: sourceAgent,
        executorProfileA: sourceExecutor,
        secretA: sourceSecret,
        agentProfileB: targetAgent,
        executorProfileB: targetExecutor,
        boundSecretB: boundSecret,
        unrelatedSecretB: unrelatedSecret,
      } = fixture;

      await openTaskSession(testPage, taskA.taskId);
      delayedRead = await deferFirstAgentProfileRead(testPage);
      const panelA = await openPhoneEnvironmentPanel(testPage);
      await delayedRead.started;
      await captureEnvironmentSurface(
        testPage,
        "phone/inventory",
        "The previous task panel is open on the phone while its selected-agent metadata request is held.",
        { suffix: "previous-session-loading" },
      );
      await expect(
        panelA.getByTestId(`env-binding-${repositoryA2.id}-E2E_SOURCE_REPOSITORY_KEY`),
      ).toBeVisible();
      await expect(panelA.getByTestId("env-group-agent-profile")).toContainText("Loading");

      await switchPhoneWorkspaceTask(testPage, workspaceAName, workspaceB.name, taskB.taskId);
      const panelB = await openPhoneEnvironmentPanel(testPage);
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
      await expectNoHorizontalOverflow(testPage);
      await captureEnvironmentSurface(
        testPage,
        "phone/inventory",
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
      await seedVisibilityFixture(apiClient, seedData, backend, "Phone metadata recovery", fixture);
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

      const panel = await openPhoneEnvironmentPanel(testPage);
      const emptyRepository = panel.getByTestId(`env-group-repository-${seedData.repositoryId}`);
      const missingGroup = panel.getByTestId(`env-group-repository-${missingRepository.id}`);
      const executorGroup = panel.getByTestId("env-group-executor-profile");
      const agentGroup = panel.getByTestId("env-group-agent-profile");
      await captureEnvironmentSurface(
        testPage,
        "phone/retry",
        "The Environment panel has opened on the phone with empty and unavailable metadata sources for the recovery scenario.",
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
        "phone/retry",
        "Empty repository bindings, a generic missing reference, and generic unavailable profile groups remain distinct on the phone.",
        { suffix: "unavailable" },
      );

      failExecutorReads = false;
      await executorGroup.getByTestId("env-retry-executor_profile").tap();
      await expect(executorGroup).toContainText(expectedExecutorName);
      await expect(agentGroup).toContainText("You cannot view this source.");
      await expect(missingGroup.getByTestId("env-row-missing")).toBeVisible();
      await expect(emptyRepository).toContainText("No environment bindings.");
      await expect(panel).not.toContainText("UNAUTHORIZED_PROFILE_SENTINEL");
      await expect(panel).not.toContainText("EXECUTOR_METADATA_TEMPORARILY_UNAVAILABLE");
      expect(executorReads).toBeGreaterThanOrEqual(2);
      await captureEnvironmentSurface(
        testPage,
        "phone/retry",
        "Touch retry recovers the selected executor profile while the denied agent, empty repository, and missing reference states stay intact.",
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
    try {
      fixture = await seedEnvironmentTask(apiClient, seedData, "Phone no files", {
        createEnvFile: true,
      });
      const repository = await apiClient.getRepository(seedData.repositoryId);
      const missingSecret = await apiClient.createSecret(
        "Phone no files unavailable metadata",
        "phone-no-files-secret-value",
        { scope: "workspace", workspaceId: seedData.workspaceId },
      );
      fixture.additionalSecretIds = [missingSecret.id];
      await apiClient.updateRepository(seedData.repositoryId, {
        secret_bindings: [
          ...(repository.secret_bindings ?? []),
          { key: "E2E_FILE_FILTER_MISSING", secret_id: missingSecret.id },
        ],
      });
      const monitor = monitorEnvironmentFileRequests(testPage);
      await openTaskSession(testPage, fixture.taskId);
      await hideSecretMetadata(testPage, missingSecret.id);
      const panel = await openPhoneEnvironmentPanel(testPage);
      await captureEnvironmentSurface(
        testPage,
        "phone/no-files",
        "The Environment panel is open on a session with a sentinel workspace file; file-specific sections and controls are absent.",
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
      await missingChip.tap();
      await expect(panel.getByTestId("env-filter-status")).toBeVisible();
      await expect(panel.getByTestId("env-row-missing")).toBeVisible();
      await panel.getByTestId("env-filter-show-all").tap();
      await expect(panel.getByTestId("env-filter-status")).toHaveCount(0);
      await expectNoHorizontalOverflow(testPage);

      await switchMobileTaskView(testPage, "Files");
      await expect(testPage.getByTestId("files-panel")).toBeVisible();
      await expect(testPage.getByTestId("file-tree-scroll")).toBeVisible();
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
      await switchMobileTaskView(testPage, "Environment");
      const verifiedPanel = testPage.getByTestId("environment-panel");
      await expect(verifiedPanel).toBeVisible();
      await expect(verifiedPanel.getByTestId("env-section-files")).toHaveCount(0);
      await expect(verifiedPanel.getByTestId("env-section-stores")).toHaveCount(0);
      await captureEnvironmentSurface(
        testPage,
        "phone/no-files",
        "After browsing Files and returning to Environment, the panel stays free of file sections and controls; no environment-file request or action occurred and the sentinel stayed unchanged.",
        { suffix: testInfo.retry ? `retry-${testInfo.retry}` : undefined },
      );
      expect(monitor.actions).toEqual([]);
      expect(monitor.httpPaths).toEqual([]);
      expect(fs.readFileSync(fixture.envFilePath, "utf8")).toBe(
        "# panel sentinel\nPANEL_SENTINEL=keep-this-file\n",
      );
    } finally {
      await cleanupEnvironmentTask(apiClient, seedData, fixture);
    }
  });

  // @covers AC-WORKSPACES-TASK-ENV-MANAGER-008.4
  test("keeps the phone editor reachable after resize and restores focus on cancel", async ({
    testPage,
    apiClient,
    seedData,
  }, testInfo) => {
    test.setTimeout(90_000);
    const longKey = `E2E_PHONE_LONG_${"A".repeat(220)}`;
    let fixture: EnvironmentFixture | undefined;
    try {
      fixture = await seedEnvironmentTask(apiClient, seedData, "Phone navigation", {
        bindKeys: Array.from({ length: 18 }, (_, index) => `E2E_PHONE_SCROLL_${index}`),
      });
      await openTaskSession(testPage, fixture.taskId);
      const panel = await openPhoneEnvironmentPanel(testPage);
      const scroll = panel.getByTestId("env-panel-scroll");
      await expect(scroll).toHaveCSS("overflow-y", "auto");
      const scrollingRegions = await panel.evaluate(
        (root) =>
          Array.from(root.querySelectorAll<HTMLElement>("*")).filter((element) => {
            const style = getComputedStyle(element);
            return (
              (style.overflowY === "auto" || style.overflowY === "scroll") &&
              element.scrollHeight > element.clientHeight + 1
            );
          }).length,
      );
      expect(scrollingRegions).toBe(1);

      const lastRow = panel.getByTestId(`env-binding-${seedData.repositoryId}-E2E_PHONE_SCROLL_17`);
      await lastRow.scrollIntoViewIfNeeded();
      await expect.poll(() => scroll.evaluate((element) => element.scrollTop)).toBeGreaterThan(0);
      await scroll.evaluate((element) => {
        element.scrollTop = 0;
      });

      const opener = panel.getByTestId(`env-binding-add-${seedData.repositoryId}`);
      await opener.tap();
      const editor = testPage.getByTestId("env-binding-editor");
      const keyInput = testPage.getByTestId("env-binding-key");
      const save = testPage.getByTestId("env-binding-save");
      await expect(editor).toBeVisible();
      await captureEnvironmentSurface(
        testPage,
        "phone/drawer",
        "The binding editor drawer is open on the phone before filling its long key.",
        { suffix: "editor-open" },
      );
      await keyInput.fill(longKey);
      await chooseBindingSecret(testPage, fixture.secretName, true);
      await expect(keyInput).toHaveValue(longKey);
      await expect(save).toBeInViewport();
      await expectNoHorizontalOverflow(testPage);
      await captureEnvironmentSurface(
        testPage,
        "phone/drawer",
        "Touch opens the binding drawer from Views; a long key and the save action remain reachable before resizing.",
        { suffix: testInfo.retry ? `retry-${testInfo.retry}` : undefined },
      );

      await testPage.setViewportSize({ width: 320, height: 640 });
      await expectNoHorizontalOverflow(testPage);
      await keyInput.tap();
      await expect(keyInput).toBeFocused();
      await testPage.setViewportSize({ width: 320, height: 420 });
      await expectNoHorizontalOverflow(testPage);
      await expect(save).toBeInViewport();
      const saveHitTargetWorks = await save.evaluate((element) => {
        const rect = element.getBoundingClientRect();
        const target = document.elementFromPoint(rect.x + rect.width / 2, rect.y + rect.height / 2);
        return Boolean(target && (target === element || element.contains(target)));
      });
      expect(saveHitTargetWorks).toBe(true);
      const saveBox = await save.boundingBox();
      expect(saveBox).not.toBeNull();
      expect(saveBox!.x).toBeGreaterThanOrEqual(0);
      expect(saveBox!.x + saveBox!.width).toBeLessThanOrEqual(320);
      expect(saveBox!.y).toBeGreaterThanOrEqual(0);
      expect(saveBox!.y + saveBox!.height).toBeLessThanOrEqual(420);
      await captureEnvironmentSurface(
        testPage,
        "phone/resized",
        "With the key input focused in a simulated keyboard-height 320 by 420 CSS-pixel viewport, the drawer action stays inside the visible area and receives a real hit target; automation does not render a physical soft keyboard.",
        { suffix: testInfo.retry ? `retry-${testInfo.retry}` : undefined },
      );

      await testPage.keyboard.press("Escape");
      await expect(editor).toHaveCount(0);
      await expect(opener).toBeFocused();
      expect(await repositoryBindingKeys(apiClient, seedData.repositoryId)).not.toContain(longKey);
      await expectNoHorizontalOverflow(testPage);
    } finally {
      await cleanupEnvironmentTask(apiClient, seedData, fixture);
    }
  });
});

test.describe("Task Environment binding changes on a phone", () => {
  // @covers AC-WORKSPACES-TASK-ENV-MANAGER-009.2
  test("rejects stale targets, merges unrelated changes, and reloads after a late conflict", async ({
    testPage,
    apiClient,
    seedData,
  }) => {
    test.setTimeout(180_000);
    await runStaleBindingJourney(testPage, apiClient, seedData, true);
  });

  // @covers AC-WORKSPACES-TASK-ENV-MANAGER-009.3
  test("retains one created secret and retries only the failed binding", async ({
    testPage,
    apiClient,
    seedData,
  }) => {
    test.setTimeout(120_000);
    await runPartialBindingJourney(testPage, apiClient, seedData, true);
  });

  // @covers AC-WORKSPACES-TASK-ENV-MANAGER-009.4
  test("reviews preview dispositions and blocks a save until preview retry", async ({
    testPage,
    apiClient,
    seedData,
  }) => {
    test.setTimeout(180_000);
    await runSelectionBindingJourney(testPage, apiClient, seedData, true);
  });
});

test.describe.serial("Task Environment binding scope on a phone", () => {
  // @covers AC-WORKSPACES-TASK-ENV-MANAGER-009.1
  test("binds existing and newly created Workspace secrets and denies viewer writes", async ({
    backend,
    browser,
  }) => {
    test.setTimeout(120_000);
    await runBindingScopeJourney(backend, browser, true, "task-environment-bindings-phone");
  });
});

test.describe("Task Environment freshness on a phone", () => {
  // @covers AC-WORKSPACES-TASK-ENV-MANAGER-010.1
  test("compares selected changes after reload and ignores stable or shadowed inputs", async ({
    testPage,
    apiClient,
    seedData,
  }, testInfo) => {
    test.setTimeout(180_000);
    await runFreshnessCompareJourney(testPage, apiClient, seedData, true, testInfo.retry);
  });

  // @covers AC-WORKSPACES-TASK-ENV-MANAGER-010.2
  test("keeps the generic chat warning and key details after a warm resume", async ({
    testPage,
    apiClient,
    seedData,
  }, testInfo) => {
    test.setTimeout(180_000);
    await runFreshnessWarningJourney(testPage, apiClient, seedData, true, testInfo.retry);
  });

  // @covers AC-WORKSPACES-TASK-ENV-MANAGER-010.3, AC-WORKSPACES-TASK-ENV-MANAGER-010.5, AC-WORKSPACES-TASK-ENV-MANAGER-008.5
  test("explains an untracked launch and distinguishes no environment", async ({
    testPage,
    apiClient,
    seedData,
  }, testInfo) => {
    test.setTimeout(120_000);
    await runFreshnessIdentityJourney(testPage, apiClient, seedData, true, testInfo.retry);
  });

  // @covers AC-WORKSPACES-TASK-ENV-MANAGER-010.4
  test("recovers missed changes on return to the active session", async ({
    testPage,
    apiClient,
    seedData,
  }, testInfo) => {
    test.setTimeout(180_000);
    await runFreshnessRefreshJourney(testPage, apiClient, seedData, true, testInfo.retry);
  });

  // @covers AC-WORKSPACES-TASK-ENV-MANAGER-010.1 AC-WORKSPACES-TASK-ENV-MANAGER-010.2 AC-WORKSPACES-TASK-ENV-MANAGER-010.3 AC-WORKSPACES-TASK-ENV-MANAGER-010.4
  test("workspace slot freshness follows definition, rotation, unbind and fresh launch", async ({
    backend,
    browser,
  }, testInfo) => {
    test.setTimeout(300_000);
    await runFreshnessSlotJourney(backend, browser, true, testInfo.retry);
  });

  // @covers AC-WORKSPACES-TASK-ENV-MANAGER-010.6
  test("describes an unverified save in chat and lets the user dismiss it", async ({
    testPage,
    apiClient,
    seedData,
  }, testInfo) => {
    test.setTimeout(180_000);
    await runFreshnessSavedNoticeJourney(testPage, apiClient, seedData, true, testInfo.retry);
  });

  // @covers AC-WORKSPACES-TASK-ENV-MANAGER-010.5 AC-WORKSPACES-TASK-ENV-MANAGER-010.6
  test("clears the chat warning when a change is undone after a resume", async ({
    testPage,
    apiClient,
    seedData,
  }) => {
    test.setTimeout(180_000);
    await runFreshnessRevertAfterResumeJourney(testPage, apiClient, seedData, true);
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
    await runDynamicProfileEnvironmentJourney(testPage, apiClient, backend, seedData, true);
  });
});
