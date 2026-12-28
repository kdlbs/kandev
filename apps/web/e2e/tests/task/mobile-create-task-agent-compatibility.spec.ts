import { expect, test } from "../../fixtures/test-base";
import { waitForFiniteAnimations } from "../../helpers/animations";
import { useRegularMode } from "../../helpers/regular-mode";
import { MobileKanbanPage } from "../../pages/mobile-kanban-page";
import { seedIncompatibleAgentScenario, seedLockedWorkflow } from "./agent-compatibility-helpers";

useRegularMode();

const MOBILE_WIDTH = 390;

test.describe("Task creation agent compatibility on mobile", () => {
  // @covers AC-TASKS-TASK-CREATE-AGENT-COMPATIBILITY-001.5
  // @covers AC-TASKS-TASK-CREATE-AGENT-COMPATIBILITY-001.9
  test("shows the workflow-locked note and keeps the credentials link reachable", async ({
    testPage,
    apiClient,
    backend,
    seedData,
    prCapture,
  }) => {
    await backend.restart({ KANDEV_MOCK_PROVIDERS: "codex-acp" });
    const scenario = await seedIncompatibleAgentScenario(
      apiClient,
      testPage,
      seedData.agentProfileId,
      {
        executor: "E2E Mobile Docker Locked Agent",
        dockerProfile: "Mobile Docker Locked Auth",
        compatibleProfile: "Mobile Codex Unlocked",
      },
    );
    const workflow = await seedLockedWorkflow(
      apiClient,
      seedData.workspaceId,
      seedData.workflowId,
      "Mobile Locked Agent",
      seedData.agentProfileId,
    );

    try {
      await testPage.setViewportSize({ width: MOBILE_WIDTH, height: 844 });
      const mobile = new MobileKanbanPage(testPage);
      await mobile.goto();
      await mobile.mobileFab.tap();
      const dialog = testPage.getByTestId("create-task-dialog");
      await expect(dialog).toBeVisible();
      await expect(dialog.getByTestId("workflow-selector-trigger")).toContainText(
        "Mobile Locked Agent",
      );
      await dialog.getByTestId("task-title-input").fill("Mobile locked agent task");
      await dialog.getByTestId("task-description-input").fill("workflow-locked on a phone");

      const executorSelector = dialog.getByTestId("executor-profile-selector");
      await expect(executorSelector).toBeVisible();
      await expect(executorSelector).toBeEnabled();
      await executorSelector.tap();
      const executorOption = testPage.getByRole("option", {
        name: /Mobile Docker Locked Auth/i,
      });
      await expect(executorOption).toBeVisible();
      await executorOption.tap();
      await expect(executorSelector).toContainText("Mobile Docker Locked Auth");

      const note = dialog.getByTestId("agent-profile-incompatible-note");
      await expect(note).toBeVisible();
      await expect(note).toContainText("Mobile Locked Agent");
      await expect(note).toContainText(scenario.seedProfileName);
      await expect(note).toContainText("Mobile Docker Locked Auth");
      await prCapture.screenshot("phone-agent-workflow-locked", {
        caption: "A workflow-locked phone agent explains the missing compatible profile.",
      });
      const link = dialog.getByRole("link", { name: "Configure credentials" });
      await expect(link).toBeVisible();
      await expect(link).toHaveAttribute("href", `/settings/executors/${scenario.dockerProfileId}`);
      await expect(dialog.getByTestId("agent-profile-empty-state")).toHaveCount(0);
      await expect(dialog.getByTestId("submit-start-agent")).toBeDisabled();
      expect(
        await testPage.evaluate(() => document.documentElement.scrollWidth),
      ).toBeLessThanOrEqual(MOBILE_WIDTH);
      await link.tap();
      await expect(testPage).toHaveURL(
        new RegExp(`/settings/executors/${scenario.dockerProfileId}(?:\\?.*)?$`),
      );
    } finally {
      await workflow.cleanup();
      await scenario.cleanup();
      await backend.restart();
    }
  });

  // @covers AC-TASKS-TASK-CREATE-AGENT-COMPATIBILITY-001.1
  // @covers AC-TASKS-TASK-CREATE-AGENT-COMPATIBILITY-001.2
  // @covers AC-TASKS-TASK-CREATE-AGENT-COMPATIBILITY-001.6
  // @covers AC-TASKS-TASK-CREATE-AGENT-COMPATIBILITY-001.9
  test("replaces an incompatible selection on a phone", async ({
    testPage,
    apiClient,
    backend,
    seedData,
    prCapture,
  }) => {
    await backend.restart({ KANDEV_MOCK_PROVIDERS: "codex-acp" });
    const scenario = await seedIncompatibleAgentScenario(
      apiClient,
      testPage,
      seedData.agentProfileId,
      {
        executor: "E2E Mobile Docker Replace Agent",
        dockerProfile: "Mobile Docker Codex Only",
        compatibleProfile: "Mobile Codex Compatible",
      },
    );

    try {
      await testPage.setViewportSize({ width: MOBILE_WIDTH, height: 844 });
      const mobile = new MobileKanbanPage(testPage);
      await mobile.goto();
      await mobile.mobileFab.tap();
      const dialog = testPage.getByTestId("create-task-dialog");
      await expect(dialog).toBeVisible();
      await dialog.getByTestId("task-title-input").fill("Mobile replacement task");
      await dialog.getByTestId("task-description-input").fill("executor switch on a phone");

      // This scenario verifies agent replacement. Remove the workspace's local
      // fixture repository so the remote Docker source policy does not add an
      // unrelated origin-eligibility constraint to the assertion.
      const repositoryManager = dialog.getByTestId("mobile-repository-manager");
      if (await repositoryManager.count()) {
        await repositoryManager.tap();
        await expect(testPage.getByTestId("mobile-repository-management")).toBeVisible();
      }
      const removeRepository = testPage.getByTestId("remove-repo-chip").first();
      await expect(removeRepository).toBeVisible();
      await removeRepository.tap();
      await testPage.getByTestId("mobile-repository-done").tap();

      const agentSelector = dialog.getByTestId("agent-profile-selector");
      await agentSelector.tap();
      const agentOptions = testPage.getByRole("option");
      await expect(agentOptions.first()).toBeVisible();
      await prCapture.screenshot("phone-agent-picker", {
        caption: "Eligible agent profiles open from the phone creation row.",
      });
      await testPage.keyboard.press("Escape");
      if (!(await agentSelector.textContent())?.includes(scenario.seedProfileName)) {
        await agentSelector.tap();
        const seedOption = testPage
          .getByRole("option", { name: new RegExp(scenario.seedProfileName) })
          .first();
        await expect(seedOption).toBeVisible();
        await seedOption.tap();
      }
      await expect(agentSelector).toContainText(scenario.seedProfileName);

      const agentBounds = await agentSelector.boundingBox();
      if (!agentBounds) throw new Error("Agent selector is not positioned");
      const openAndDismiss = async (fraction: number, pointer: "touch" | "mouse") => {
        const position = { x: agentBounds.width * fraction, y: agentBounds.height / 2 };
        if (pointer === "touch") await agentSelector.tap({ position });
        else await agentSelector.click({ position });
        await expect(agentSelector).toHaveAttribute("aria-expanded", "true");
        await expect(testPage.getByRole("option").first()).toBeVisible();
        await testPage.keyboard.press("Escape");
        await expect(agentSelector).toHaveAttribute("aria-expanded", "false");
      };
      for (const fraction of [0.08, 0.34, 0.66, 0.94]) {
        await openAndDismiss(fraction, "touch");
      }
      for (const fraction of [0.18, 0.9]) {
        await openAndDismiss(fraction, "mouse");
      }

      const executorSelector = dialog.getByTestId("executor-profile-selector");
      await expect(executorSelector).toBeVisible();
      await expect(executorSelector).toBeEnabled();
      await executorSelector.tap();
      const executorDrawer = testPage
        .getByRole("dialog")
        .filter({ has: testPage.getByTestId("executor-profile-selector-dropdown") });
      await expect(executorDrawer).toBeVisible();
      await waitForFiniteAnimations(executorDrawer);
      const executorOption = testPage.getByRole("option", {
        name: /Mobile Docker Codex Only/i,
      });
      await expect(executorOption).toBeVisible();
      await executorOption.tap();
      await expect(executorSelector).toHaveAttribute("aria-expanded", "false");
      await expect(executorSelector).toContainText("Mobile Docker Codex Only");

      await expect(agentSelector).toContainText(scenario.secondAgentDisplayName);
      await expect(agentSelector).not.toContainText(scenario.seedProfileName);
      await prCapture.screenshot("phone-agent-selected", {
        caption: "The phone task shows the compatible agent selected after the executor change.",
      });
      await expect(dialog.getByTestId("agent-profile-empty-state")).toHaveCount(0);
      await expect(dialog.getByTestId("agent-profile-incompatible-note")).toHaveCount(0);
      await expect(dialog.getByTestId("submit-start-agent")).toBeEnabled();
      expect(
        await testPage.evaluate(() => document.documentElement.scrollWidth),
      ).toBeLessThanOrEqual(MOBILE_WIDTH);
    } finally {
      await scenario.cleanup();
      await backend.restart();
    }
  });
});
