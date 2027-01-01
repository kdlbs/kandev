import type { Locator } from "@playwright/test";
import { test, expect } from "../../fixtures/test-base";
import type { ApiClient } from "../../helpers/api-client";
import type { PrAssetCapture } from "../../helpers/pr-asset-capture";
import { promptEditorText, replacePromptEditor } from "../../helpers/settings-prompt-editor";
import { KanbanPage } from "../../pages/kanban-page";
import { WorkflowSettingsPage, seedWorkflowListView } from "../../pages/workflow-settings-page";
import { dwell } from "../../helpers/causal-waits";
import { exerciseRestoreEditorRoundTrip } from "./workflow-restore-editor-helpers";
import { assertWorkflowStepPhoneLayout } from "../../helpers/workflow-step-layout";

async function maxRingSpread(locator: Locator): Promise<number> {
  const boxShadow = await locator.evaluate((element) => getComputedStyle(element).boxShadow);
  const spreads = Array.from(boxShadow.matchAll(/0px 0px 0px ([\d.]+)px/g), (match) =>
    Number(match[1]),
  );
  return Math.max(0, ...spreads);
}

async function captureCompletionSettingsThemes(
  page: WorkflowSettingsPage,
  condition: Locator,
  prCapture: PrAssetCapture,
): Promise<void> {
  const { page: browserPage } = page;
  await browserPage.emulateMedia({ colorScheme: "light" });
  await expect(browserPage.locator("html")).not.toHaveClass(/dark/);
  await prCapture.screenshot("workflow-step-completion-desktop", {
    caption: "Desktop workflow step editor showing its completion sentence in the light theme.",
  });
  await browserPage.emulateMedia({ colorScheme: "dark" });
  await expect(browserPage.locator("html")).toHaveClass(/dark/);
  await prCapture.screenshot("workflow-step-completion-desktop-dark", {
    caption:
      "Desktop workflow step editor keeps its completion sentence readable in the dark theme.",
  });
  await browserPage.emulateMedia({ colorScheme: "light" });
  await expect(browserPage.locator("html")).not.toHaveClass(/dark/);

  await condition.press("Enter");
  await expect(
    browserPage.getByRole("menuitemradio", { name: "a PR is ready and checks pass" }),
  ).toBeVisible();
  const menu = browserPage.getByRole("menu");
  const selectedChoice = menu.getByRole("menuitemradio", {
    name: "the agent signals completion",
  });
  await expect(selectedChoice).toBeFocused();
  await browserPage.keyboard.press("ArrowDown");
  await expect(menu.getByRole("menuitemradio", { name: "an open PR exists" })).toBeFocused();
  await browserPage.keyboard.press("ArrowUp");
  await expect(selectedChoice).toBeFocused();
  await expect(page.floatingSave).toBeHidden();
  await prCapture.screenshot("workflow-step-completion-menu-desktop", {
    caption:
      "Desktop completion sentence choices in the light theme without changing the workflow.",
  });
  await browserPage.emulateMedia({ colorScheme: "dark" });
  await expect(browserPage.locator("html")).toHaveClass(/dark/);
  await prCapture.screenshot("workflow-step-completion-menu-desktop-dark", {
    caption: "Desktop completion sentence choices remain readable in the dark theme.",
  });
  await browserPage.emulateMedia({ colorScheme: "light" });
  await expect(browserPage.locator("html")).not.toHaveClass(/dark/);
  await browserPage.setViewportSize({ width: 625, height: 455 });
  const zoomDrawer = browserPage.getByRole("dialog", { name: "Completion rule" });
  await expect(zoomDrawer).toBeVisible();
  const zoomDrawerBox = await zoomDrawer.boundingBox();
  expect(zoomDrawerBox).not.toBeNull();
  expect(zoomDrawerBox!.x).toBeGreaterThanOrEqual(0);
  expect(zoomDrawerBox!.x + zoomDrawerBox!.width).toBeLessThanOrEqual(625);
  expect(
    await browserPage.evaluate(() => document.documentElement.scrollWidth > window.innerWidth),
  ).toBe(false);
  await browserPage.setViewportSize({ width: 1250, height: 910 });
  await expect(browserPage.getByRole("menu")).toBeVisible();
}

async function roundTripCompletionChoices(
  page: WorkflowSettingsPage,
  condition: Locator,
  apiClient: ApiClient,
  workflowId: string,
  stepId: string,
): Promise<void> {
  const choices = [
    { label: "the turn ends", conditions: null, waitForSignal: false },
    { label: "the agent signals completion", conditions: null, waitForSignal: true },
    {
      label: "an open PR exists",
      conditions: {
        version: 1,
        state: "open",
        required_ci: false,
        resolved_threads: false,
        human_approval: false,
      },
      waitForSignal: true,
    },
    {
      label: "a draft PR exists",
      conditions: {
        version: 1,
        state: "draft",
        required_ci: false,
        resolved_threads: false,
        human_approval: false,
      },
      waitForSignal: true,
    },
    {
      label: "a PR is ready for review",
      conditions: {
        version: 1,
        state: "ready",
        required_ci: false,
        resolved_threads: false,
        human_approval: false,
      },
      waitForSignal: true,
    },
    {
      label: "a PR is ready and checks pass",
      conditions: {
        version: 1,
        state: "ready",
        required_ci: true,
        resolved_threads: false,
        human_approval: false,
      },
      waitForSignal: true,
    },
  ] as const;

  for (const [index, choice] of choices.entries()) {
    if (index > 0) await condition.press("Enter");
    if (index === 0) {
      await page.page.keyboard.press("ArrowUp");
      await page.page.keyboard.press("Enter");
    } else {
      await page.page.getByRole("menuitemradio", { name: choice.label, exact: true }).click();
    }
    await page.saveChanges();
    const stored = (await apiClient.listWorkflowSteps(workflowId)).steps.find(
      (step) => step.id === stepId,
    );
    expect(stored?.completion_conditions ?? null).toEqual(choice.conditions);
    expect(stored?.auto_advance_requires_signal ?? false).toBe(choice.waitForSignal);
    expect(stored?.events?.on_turn_complete).toEqual([{ type: "move_to_next" }]);
  }
}

async function editCustomCompletionConditions({
  page,
  condition,
  apiClient,
  prCapture,
  workflowId,
  stepId,
}: {
  page: WorkflowSettingsPage;
  condition: Locator;
  apiClient: ApiClient;
  prCapture: PrAssetCapture;
  workflowId: string;
  stepId: string;
}): Promise<void> {
  const { page: browserPage } = page;
  await condition.press("Enter");
  await browserPage.getByRole("menuitem", { name: "Custom conditions…" }).click();
  await browserPage.getByRole("button", { name: "Back", exact: true }).click();
  await expect(browserPage.getByRole("menuitem", { name: "Custom conditions…" })).toBeVisible();
  await browserPage.getByRole("menuitem", { name: "Custom conditions…" }).click();
  await browserPage.getByRole("combobox", { name: "PR state" }).click();
  await browserPage.getByRole("option", { name: "PR is a draft" }).click();
  await browserPage.getByRole("checkbox", { name: "review threads are resolved" }).check();
  await prCapture.screenshot("workflow-step-custom-conditions-desktop", {
    caption: "Desktop custom completion conditions in the light theme.",
  });
  await browserPage.emulateMedia({ colorScheme: "dark" });
  await expect(browserPage.locator("html")).toHaveClass(/dark/);
  await prCapture.screenshot("workflow-step-custom-conditions-desktop-dark", {
    caption: "Desktop custom completion conditions remain readable in the dark theme.",
  });
  await browserPage.emulateMedia({ colorScheme: "light" });
  await browserPage.getByRole("button", { name: "Done", exact: true }).click();
  await page.saveChanges();

  const stored = (await apiClient.listWorkflowSteps(workflowId)).steps.find(
    (step) => step.id === stepId,
  );
  expect(stored?.completion_conditions ?? null).toEqual({
    version: 1,
    state: "draft",
    required_ci: true,
    resolved_threads: true,
    human_approval: false,
  });
  expect(stored?.auto_advance_requires_signal ?? false).toBe(true);
}

async function resetCustomCompletionConditions(
  page: WorkflowSettingsPage,
  condition: Locator,
  apiClient: ApiClient,
  workflowId: string,
  stepId: string,
): Promise<void> {
  const { page: browserPage } = page;
  await condition.press("Enter");
  await browserPage.getByRole("menuitem", { name: "Custom conditions…" }).click();
  await browserPage
    .getByTestId("workflow-completion-custom-conditions")
    .getByRole("button", { name: "Reset", exact: true })
    .click();
  await expect(condition).toContainText("the agent signals completion");
  await page.saveChanges();
  const stored = (await apiClient.listWorkflowSteps(workflowId)).steps.find(
    (step) => step.id === stepId,
  );
  expect(stored?.completion_conditions ?? null).toBeNull();
  expect(stored?.auto_advance_requires_signal ?? false).toBe(true);
  expect(stored?.events?.on_turn_complete).toEqual([{ type: "move_to_next" }]);
}

test.describe("Workflow settings", () => {
  test("hides system-only templates from the add workflow dialog", async ({
    testPage,
    seedData,
  }) => {
    const page = new WorkflowSettingsPage(testPage);
    await page.goto(seedData.workspaceId);

    await page.addWorkflowButton.click();
    await expect(page.createDialog).toBeVisible();
    await expect(page.createDialog.getByText("Office Default", { exact: true })).toHaveCount(0);
    await expect(page.createDialog.getByText("Routine", { exact: true })).toHaveCount(0);
  });

  test("displays existing workflows on the settings page", async ({ testPage, seedData }) => {
    const page = new WorkflowSettingsPage(testPage);
    await page.goto(seedData.workspaceId);

    // The seeded "E2E Workflow" should be visible
    const card = await page.findWorkflowCard("E2E Workflow");
    await expect(card).toBeVisible();

    // Should display workflow steps from the "simple" template
    for (const step of seedData.steps) {
      // Template data can contain the same step name more than once. The
      // workflow card is the scope under test; any matching rendered step is
      // sufficient and avoids a strict-mode race while the card hydrates.
      await expect(card.getByText(step.name, { exact: true }).first()).toBeVisible();
    }
  });

  // @covers AC-UI-PROMPT-EDITOR-RESIZE-001.1, AC-UI-PROMPT-EDITOR-RESIZE-001.2, AC-UI-PROMPT-EDITOR-RESIZE-001.3, AC-UI-PROMPT-EDITOR-RESIZE-001.4, AC-UI-PROMPT-EDITOR-RESIZE-001.7
  test("fits the step instructions editor to its text and lets the user resize it", async ({
    testPage,
    apiClient,
    seedData,
  }) => {
    const workflow = await apiClient.createWorkflow(seedData.workspaceId, "Instructions Size");
    const step = await apiClient.createWorkflowStep(workflow.id, "Working", 0, {
      is_start_step: true,
    });
    const prompt = "Check high-risk assumptions early and reuse valid evidence. ".repeat(16);
    const updated = await apiClient.rawRequest("PUT", `/api/v1/workflow/steps/${step.id}`, {
      id: step.id,
      prompt,
    });
    expect(updated.ok, await updated.text()).toBe(true);

    const page = new WorkflowSettingsPage(testPage);
    await testPage.setViewportSize({ width: 1250, height: 910 });
    await page.goto(seedData.workspaceId);
    const card = await page.findWorkflowCard("Instructions Size");
    const panel = await page.selectStep(card, "Working");
    const editor = panel.getByTestId(`workflow-step-prompt-${step.id}`);
    const monaco = editor.locator(".monaco-editor");
    const handle = editor.getByTestId("prompt-editor-resize-handle");
    await expect(monaco).toBeVisible({ timeout: 10_000 });
    const monacoHeight = async () => (await monaco.boundingBox())?.height ?? 0;

    // One logical line: only wrapping can make it taller than the minimum.
    await expect.poll(monacoHeight).toBeGreaterThan(110);
    const fitted = await monacoHeight();
    expect(fitted).toBeLessThanOrEqual(400);

    // A narrower editor wraps more, so the fitted height follows.
    await testPage.setViewportSize({ width: 900, height: 910 });
    await expect.poll(monacoHeight).toBeGreaterThan(fitted);
    await testPage.setViewportSize({ width: 1250, height: 910 });
    await expect.poll(monacoHeight).toBeCloseTo(fitted, 0);

    await handle.evaluate((element) => element.scrollIntoView({ block: "center" }));
    const box = (await handle.boundingBox())!;
    const x = box.x + box.width / 2;
    const y = box.y + box.height / 2;
    await testPage.mouse.move(x, y);
    await testPage.mouse.down();
    await testPage.mouse.move(x, y + 150, { steps: 5 });
    await testPage.mouse.up();
    await expect.poll(monacoHeight).toBeCloseTo(fitted + 150, 0);
    await expect(page.floatingSave).toBeHidden();

    await handle.dblclick();
    await expect.poll(monacoHeight).toBeCloseTo(fitted, 0);

    await replacePromptEditor(testPage, editor, "line");
    await expect.poll(monacoHeight).toBe(100);
    for (let line = 0; line < 30; line += 1) await testPage.keyboard.press("Enter");
    await expect.poll(monacoHeight).toBe(400);
  });

  test("round trips the completion sentence and repairs custom conditions", async ({
    testPage,
    apiClient,
    seedData,
    prCapture,
  }) => {
    const workflow = await apiClient.createWorkflow(seedData.workspaceId, "Completion Sentence");
    const working = await apiClient.createWorkflowStep(workflow.id, "Working", 0, {
      is_start_step: true,
      auto_advance_requires_signal: true,
      events: { on_turn_complete: [{ type: "move_to_next" }] },
    });
    await apiClient.createWorkflowStep(workflow.id, "Review", 1);
    await apiClient.createWorkflowStep(workflow.id, "Done", 2);

    const page = new WorkflowSettingsPage(testPage);
    await testPage.setViewportSize({ width: 1250, height: 910 });
    await page.goto(seedData.workspaceId);
    const card = await page.findWorkflowCard("Completion Sentence");
    const panel = await page.selectStep(card, "Working");
    await expect(panel.getByTestId("workflow-step-prompt-section")).toBeVisible({
      timeout: 10_000,
    });
    const condition = panel.getByTestId("workflow-step-completion-condition");
    await condition.evaluate((element) =>
      element.scrollIntoView({ block: "center", inline: "nearest" }),
    );
    await expect(condition).toContainText("the agent signals completion");
    await expect(page.floatingSave).toBeHidden();
    await captureCompletionSettingsThemes(page, condition, prCapture);
    await roundTripCompletionChoices(page, condition, apiClient, workflow.id, working.id);
    await editCustomCompletionConditions({
      page,
      condition,
      apiClient,
      prCapture,
      workflowId: workflow.id,
      stepId: working.id,
    });
    await resetCustomCompletionConditions(page, condition, apiClient, workflow.id, working.id);
  });

  test("adds, edits and removes step options from one list", async ({
    testPage,
    apiClient,
    seedData,
  }) => {
    const workflow = await apiClient.createWorkflow(seedData.workspaceId, "Step Options");
    await apiClient.createWorkflowStep(workflow.id, "Inbox", 0, { is_start_step: true });
    const working = await apiClient.createWorkflowStep(workflow.id, "Working", 1);
    const done = await apiClient.createWorkflowStep(workflow.id, "Done", 2);
    await apiClient.updateWorkflowStep(working.id, {
      allow_manual_move: true,
      events: {
        on_turn_complete: [{ type: "move_to_step", config: { step_id: done.id } }],
      },
    });

    const page = new WorkflowSettingsPage(testPage);
    await page.goto(seedData.workspaceId);
    const card = await page.findWorkflowCard("Step Options");
    const panel = await page.selectStep(card, "Working");
    const settings = panel.getByTestId("workflow-step-settings");
    await expect(settings).toContainText("All defaults");

    await page.openStepOptionMenu(card, "Working");
    await testPage.getByPlaceholder("Search options").fill("archive");
    await expect(page.stepOptionChoice("auto-archive")).toBeVisible();
    await expect(page.stepOptionChoice("plan-mode")).toHaveCount(0);
    await testPage.keyboard.press("Enter");
    await settings.getByRole("spinbutton", { name: "Hours before archiving" }).fill("48");
    await page.addStepOption(card, "Working", "plan-mode");
    await page.addStepOption(card, "Working", "continue-after-cancel");
    await expect(settings.getByRole("listitem")).toHaveCount(3);
    await expect(settings).not.toContainText("All defaults");
    const summary = page.stepNodeByName(card, "Working");
    await expect(summary).toContainText(/plan mode/i);
    await expect(summary).toContainText(/archives after 48 h/i);

    await page
      .stepOption(card, working.id, "plan-mode")
      .getByRole("button", { name: "Remove Plan mode" })
      .click();
    await page.saveChanges();
    const saved = (await apiClient.listWorkflowSteps(workflow.id)).steps.find(
      (step) => step.id === working.id,
    );
    expect(saved).toMatchObject({
      auto_archive_after_hours: 48,
      cancel_triggers_turn_complete: true,
    });
    expect(saved?.events?.on_enter ?? []).toEqual([]);
    expect(saved?.events?.on_exit ?? []).toEqual([]);
  });

  test("shows moves between the step cards and selects a step by keyboard", async ({
    testPage,
    apiClient,
    seedData,
  }) => {
    const workflow = await apiClient.createWorkflow(seedData.workspaceId, "Step Flow");
    const plan = await apiClient.createWorkflowStep(workflow.id, "Plan", 0, {
      is_start_step: true,
    });
    const review = await apiClient.createWorkflowStep(workflow.id, "Review", 1);
    await apiClient.createWorkflowStep(workflow.id, "Ship", 2);
    await apiClient.updateWorkflowStep(plan.id, {
      events: { on_turn_complete: [{ type: "move_to_next" }] },
    });
    await apiClient.updateWorkflowStep(review.id, {
      events: { on_turn_start: [{ type: "move_to_step", config: { step_id: plan.id } }] },
    });

    const page = new WorkflowSettingsPage(testPage);
    await page.goto(seedData.workspaceId);
    const card = await page.findWorkflowCard("Step Flow");
    const connectors = card.getByTestId("workflow-step-connector");
    await expect(connectors).toHaveText([/turn ends/, /manual/i]);
    await expect(card.getByTestId("workflow-step-flow-label")).toContainText(/message/);

    const select = page.stepNodeByName(card, "Review").getByTestId("workflow-step-card-select");
    await select.focus();
    await select.press("Enter");
    await expect(select).toHaveAttribute("aria-pressed", "true");
    const panel = card.getByTestId(`workflow-step-panel-${review.id}`);
    await expect(panel).toBeVisible();

    await panel.getByRole("checkbox", { name: "Start step" }).click();
    await expect(page.stepNodeByName(card, "Review")).toContainText("Start");
    await page.saveChanges();
    const { steps } = await apiClient.listWorkflowSteps(workflow.id);
    expect(steps.filter((step) => step.is_start_step).map((step) => step.id)).toEqual([review.id]);
  });

  test("configures the original session with the shared model settings picker", async ({
    testPage,
    backend,
    apiClient,
    seedData,
    prCapture,
  }) => {
    // The host-utility probe runs asynchronously during backend startup. Wait
    // for the deterministic mock provider used by this spec instead of
    // selecting whichever provider happens to be first in the response.
    await expect
      .poll(
        async () => {
          const available = await testPage.request.get(
            `${backend.baseUrl}/api/v1/agents/available`,
          );
          if (!available.ok()) return false;
          const payload = (await available.json()) as {
            agents?: Array<{
              name: string;
              model_config?: { config_options?: Array<{ id: string }> };
            }>;
          };
          const mock = payload.agents?.find((item) => item.name === "mock-agent");
          return Boolean(
            mock?.model_config?.config_options?.some((option) => option.id === "effort"),
          );
        },
        { timeout: 20_000, intervals: [250, 500, 1_000] },
      )
      .toBe(true);

    const available = await testPage.request.get(`${backend.baseUrl}/api/v1/agents/available`);
    expect(available.ok()).toBe(true);
    const availablePayload = (await available.json()) as {
      agents?: Array<{ name: string }>;
    };
    const agent = availablePayload.agents?.find((item) => item.name === "mock-agent");
    expect(agent).toBeDefined();

    const workflow = await apiClient.createWorkflow(
      seedData.workspaceId,
      "Conditional Session Settings",
    );
    const workStep = await apiClient.createWorkflowStep(workflow.id, "Work", 0, {
      is_start_step: true,
    });

    const page = new WorkflowSettingsPage(testPage);
    await page.goto(seedData.workspaceId);
    const card = await page.findWorkflowCard("Conditional Session Settings");
    await expect(card).toBeVisible();
    await page.addStepOption(card, "Work", "agent-overrides");
    const editor = card.getByTestId(`${workStep.id}-session-config-editor`);
    await expect(editor.getByTestId("session-config-rule-0")).toBeVisible();
    const profileSelector = page.stepAgentProfileSelect(card);
    await expect(profileSelector).toBeEnabled();
    await profileSelector.click();
    await expect(testPage.getByTestId(`${workStep.id}-profile-option-none`)).toHaveAttribute(
      "data-disabled",
      "true",
    );
    await expect(
      testPage.getByTestId(`${workStep.id}-profile-session-lifecycle-select`),
    ).toBeEnabled();
    await testPage.keyboard.press("Escape");
    await expect(profileSelector).toHaveAttribute("aria-expanded", "false");

    await expect(testPage.getByTestId("model-config-resolution-loading")).toBeHidden({
      timeout: 15_000,
    });
    const settings = editor.getByRole("button", { name: `Settings for ${agent!.name}` });
    await settings.click();
    await expect(testPage.getByRole("option", { name: /Mock Smart/ })).toBeVisible({
      timeout: 10_000,
    });
    await testPage.getByRole("option", { name: /Mock Smart/ }).click({ force: true });
    await expect(settings).toContainText("Mock Smart", { timeout: 15_000 });
    // The shared picker stays open when dependent options are available. Close
    // it explicitly so the next interaction starts from a deterministic state.
    if ((await settings.getAttribute("aria-expanded")) === "true") {
      await testPage.keyboard.press("Escape");
    }
    await expect(settings).toHaveAttribute("aria-expanded", "false");
    await settings.click();
    const effortTrigger = testPage.getByTestId("config-option-trigger-effort");
    await expect(effortTrigger).toBeVisible({ timeout: 10_000 });
    await effortTrigger.click();
    await testPage.getByRole("button", { name: "Max", exact: true }).click();
    await testPage.keyboard.press("Escape");
    await prCapture.screenshot("desktop-original-session-editor", {
      caption: "Workflow step editor with a conditional original-session model and effort rule.",
    });

    await page.saveChanges();
    const { steps } = await apiClient.listWorkflowSteps(workflow.id);
    expect(steps.find((step) => step.id === workStep.id)?.events?.on_enter).toEqual([
      {
        type: "configure_session",
        config: {
          rules: [
            {
              agent_name: agent!.name,
              operation: "set",
              model: "mock-smart",
              config_options: { effort: "max" },
            },
          ],
        },
      },
    ]);

    const operationTrigger = editor.getByTestId("session-config-operation-0");
    await expect(editor.getByRole("combobox", { name: "Agent family" })).toBeVisible();
    await expect(editor.getByRole("combobox", { name: "Operation" })).toBeVisible();
    await expect(operationTrigger).toHaveAccessibleName("Operation");
    await operationTrigger.click();
    await expect(
      testPage.getByRole("option", { name: "Restore original", exact: true }),
    ).toBeVisible();
    await expect(
      testPage.getByRole("option", { name: "Restore user settings", exact: true }),
    ).toBeVisible();
    const desktopOptionHeights = await testPage
      .getByRole("option")
      .evaluateAll((options) => options.map((option) => option.getBoundingClientRect().height));
    expect(desktopOptionHeights).toHaveLength(4);
    expect(Math.max(...desktopOptionHeights)).toBeLessThan(44);
    await prCapture.screenshot("desktop-operation-options", {
      caption:
        "Workflow step operation menu with distinct Set, Keep, Restore original and Restore user settings choices.",
    });
    await testPage.keyboard.press("Escape");
    await expect(operationTrigger).toBeFocused();
    await operationTrigger.press("Enter");
    await expect(testPage.getByRole("option", { name: "Set", exact: true })).toBeFocused();
    await testPage.keyboard.press("ArrowDown");
    await expect(testPage.getByRole("option", { name: "Keep", exact: true })).toBeFocused();
    await testPage.keyboard.press("ArrowDown");
    const restoreOriginalOption = testPage.getByRole("option", {
      name: "Restore original",
      exact: true,
    });
    await expect(restoreOriginalOption).toBeFocused();
    await testPage.keyboard.press("Enter");
    await expect(operationTrigger).toContainText("Restore original");
    await operationTrigger.press("Enter");
    await testPage.getByRole("option", { name: "Restore user settings", exact: true }).click();
    await expect(editor.getByTestId("session-config-restore-help-0")).toContainText(
      "Use your latest chat choices. Other settings return to their starting values.",
    );
    await prCapture.screenshot("desktop-restore-user-settings", {
      caption:
        "Workflow step editor offering Restore original and Restore user settings with fallback help.",
    });

    await page.saveChanges();
    const restored = await apiClient.listWorkflowSteps(workflow.id);
    expect(restored.steps.find((step) => step.id === workStep.id)?.events?.on_enter).toEqual([
      {
        type: "configure_session",
        config: {
          rules: [{ agent_name: agent!.name, operation: "restore_user_settings" }],
        },
      },
    ]);

    await page.goto(seedData.workspaceId);
    const reloadedCard = await page.findWorkflowCard("Conditional Session Settings");
    await page.selectStep(reloadedCard, "Work");
    const overrides = reloadedCard.getByTestId("session-override-summary");
    await expect(overrides).toContainText("Restores user settings");
    await overrides.getByTestId("session-override-edit").click();
    const reloadedEditor = reloadedCard.getByTestId(`${workStep.id}-session-config-editor`);
    await expect(reloadedEditor.getByTestId("session-config-operation-0")).toContainText(
      "Restore user settings",
    );
    await expect(reloadedEditor.getByTestId("session-config-restore-help-0")).toContainText(
      "Use your latest chat choices.",
    );
  });

  test("creates a workflow from template only after Save", async ({
    testPage,
    apiClient,
    seedData,
  }) => {
    const page = new WorkflowSettingsPage(testPage);
    await page.goto(seedData.workspaceId);

    // Select a known template so the step-level assertions do not depend on template ordering.
    await page.createWorkflow("Template Test Workflow", "Kanban");

    // Verify the new card appears
    const card = await page.findWorkflowCard("Template Test Workflow");
    await expect(card).toBeVisible();
    await expect(card).toHaveAttribute("data-settings-dirty", "true");
    await expect(card.locator("input").first()).toHaveAttribute("data-settings-dirty", "true");
    await expect(page.stepNodeByName(card, "Backlog")).toHaveAttribute(
      "data-settings-dirty",
      "true",
    );

    const beforeSave = await apiClient.listWorkflows(seedData.workspaceId);
    expect(
      beforeSave.workflows.some((workflow) => workflow.name === "Template Test Workflow"),
    ).toBe(false);
    await expect(page.floatingSave).toBeVisible();
    await page.saveChanges();

    const savedCard = await page.findWorkflowCard("Template Test Workflow");
    await expect(savedCard).toHaveAttribute("data-settings-dirty", "false");
    await expect(page.stepNodeByName(savedCard, "Backlog")).toHaveAttribute(
      "data-settings-dirty",
      "false",
    );

    await page.goto(seedData.workspaceId);
    const reloadedCard = await page.findWorkflowCard("Template Test Workflow");
    await expect(reloadedCard).toBeVisible();
  });

  test("preserves Feature Dev handoffs and publication gates through Save", async ({
    testPage,
    seedData,
    apiClient,
  }) => {
    const page = new WorkflowSettingsPage(testPage);
    await page.goto(seedData.workspaceId);
    await page.createWorkflow("Delivery starter", "Feature Dev");
    const card = await page.findWorkflowCard("Delivery starter");
    const panel = await page.selectStep(card, "Review");
    await expect(panel.getByTestId("workflow-step-completion-condition")).toContainText(
      "the agent signals completion",
    );
    await expect(panel.getByRole("combobox", { name: "Turn-complete destination" })).toContainText(
      "next step",
    );
    await expect(panel.getByTestId("workflow-step-settings").getByRole("combobox")).toHaveCount(0);
    await page.saveChanges();
    const workflow = (await apiClient.listWorkflows(seedData.workspaceId)).workflows.find(
      (item) => item.name === "Delivery starter",
    );
    const steps = (await apiClient.listWorkflowSteps(workflow!.id)).steps;
    expect(
      steps.filter((step) => step.auto_advance_requires_signal).map((step) => step.name),
    ).toEqual(["Work", "Review", "QA", "PR", "CI Fixup"]);
    expect(steps.find((step) => step.name === "PR")?.completion_conditions).toMatchObject({
      state: "draft",
    });
    expect(steps.find((step) => step.name === "CI Fixup")?.completion_conditions).toMatchObject({
      state: "ready",
      required_ci: true,
    });
  });

  test("creates a custom workflow without template", async ({ testPage, seedData }) => {
    const page = new WorkflowSettingsPage(testPage);
    await page.goto(seedData.workspaceId);

    await page.createWorkflow("Custom Test Workflow", "Custom");

    const card = await page.findWorkflowCard("Custom Test Workflow");
    await expect(card).toBeVisible();

    // Custom workflows get default steps (Todo, In Progress, Review, Done)
    for (const name of ["Todo", "In Progress", "Review", "Done"]) {
      await expect(page.stepNodeByName(card, name)).toBeVisible();
    }

    await page.saveChanges();
    await page.goto(seedData.workspaceId);
    const reloadedCard = await page.findWorkflowCard("Custom Test Workflow");
    await expect(reloadedCard).toBeVisible();
  });

  test("adds a step and persists it with Save", async ({ testPage, apiClient, seedData }) => {
    const page = new WorkflowSettingsPage(testPage);
    await page.goto(seedData.workspaceId);

    // Create workflow from template
    await page.createWorkflow("Step Add Test");

    const card = await page.findWorkflowCard("Step Add Test");
    await expect(card).toBeVisible();
    await page.saveChanges();

    const persistedCard = await page.findWorkflowCard("Step Add Test");
    const workflows = await apiClient.listWorkflows(seedData.workspaceId);
    const workflow = workflows.workflows.find((item) => item.name === "Step Add Test");
    expect(workflow).toBeDefined();

    await page.addStepButton(persistedCard).click();

    const newStepPanel = await page.selectStep(persistedCard, "New Step");
    await expect(newStepPanel.getByText("New Step", { exact: true })).toBeVisible();

    await page.saveChanges();

    await page.goto(seedData.workspaceId);
    const reloadedCard = await page.findWorkflowCard("Step Add Test");
    await expect(reloadedCard).toBeVisible();
    await expect(page.stepNodeByName(reloadedCard, "New Step")).toBeVisible();
  });

  test("configures an all child tasks complete transition", async ({
    testPage,
    apiClient,
    seedData,
  }) => {
    const workflow = await apiClient.createWorkflow(
      seedData.workspaceId,
      "Child Completion Settings",
    );
    const waitStep = await apiClient.createWorkflowStep(workflow.id, "Waiting for Children", 0);
    const doneStep = await apiClient.createWorkflowStep(workflow.id, "All Children Done", 1);

    const page = new WorkflowSettingsPage(testPage);
    await page.goto(seedData.workspaceId);

    const card = await page.findWorkflowCard("Child Completion Settings");
    await expect(card).toBeVisible();
    const panel = await page.selectStep(card, "Waiting for Children");
    const destination = await page.addEventRule(panel, "all child tasks finish");

    await card.getByTestId(`${waitStep.id}-children-completed-help`).hover();
    const childrenCompletedTooltip = testPage.getByRole("tooltip");
    await expect(childrenCompletedTooltip).toContainText(
      "Runs after every active direct child succeeds.",
    );
    await expect(childrenCompletedTooltip).toContainText(
      "At least one counted active direct child is required.",
    );
    await expect(childrenCompletedTooltip).toContainText(
      "Archived, ephemeral, and automation-run children are ignored; grandchildren do not count.",
    );
    await expect(childrenCompletedTooltip).toContainText(
      "Failed or cancelled children keep the parent waiting.",
    );

    await destination.click();
    await testPage.getByRole("option", { name: "All Children Done", exact: true }).click();
    await expect(destination).toContainText("All Children Done");

    await page.saveChanges();
    const afterSave = await apiClient.listWorkflowSteps(workflow.id);
    expect(
      afterSave.steps.find((step) => step.id === waitStep.id)?.events?.on_children_completed,
    ).toEqual([{ type: "move_to_step", config: { step_id: doneStep.id } }]);
  });

  test("configures WIP limit and feeder step", async ({ testPage, apiClient, seedData }) => {
    const workflow = await apiClient.createWorkflow(seedData.workspaceId, "WIP Settings");
    const backlogStep = await apiClient.createWorkflowStep(workflow.id, "Backlog", 0);
    const reviewStep = await apiClient.createWorkflowStep(workflow.id, "Review", 1);

    const page = new WorkflowSettingsPage(testPage);
    await page.goto(seedData.workspaceId);

    const card = await page.findWorkflowCard("WIP Settings");
    await expect(card).toBeVisible();
    await page.addStepOption(card, "Review", "task-limit");
    await card.getByTestId(`${reviewStep.id}-wip-limit-input`).fill("2");
    await page.addStepOption(card, "Review", "pull-from");
    await expect(card.getByTestId(`${reviewStep.id}-pull-from-step-select`)).toContainText(
      "Backlog",
    );
    await card.getByTestId(`${reviewStep.id}-pull-from-guidance-help`).hover();
    const guidanceTooltip = testPage.getByRole("tooltip");
    await expect(guidanceTooltip).toContainText(
      "Optional automatic feeder intake. Destination-queued tasks are admitted first",
    );
    await expect(guidanceTooltip).toContainText(
      "WIP limits active work, not visibility. Overflow remains on the board until capacity opens",
    );

    await page.saveChanges();
    expect(
      (await apiClient.listWorkflowSteps(workflow.id)).steps.find(
        (step) => step.id === reviewStep.id,
      ),
    ).toMatchObject({
      wip_limit: 2,
      pull_from_step_id: backlogStep.id,
    });
  });

  test("background-autosaves a step name while keeping dirty state until Save", async ({
    testPage,
    apiClient,
    seedData,
  }) => {
    const workflow = await apiClient.createWorkflow(seedData.workspaceId, "Step Rename Workflow");
    const step = await apiClient.createWorkflowStep(workflow.id, "Original Step", 0);
    const page = new WorkflowSettingsPage(testPage);
    await page.goto(seedData.workspaceId);

    const card = await page.findWorkflowCard(workflow.name);
    await expect(card).toBeVisible();

    const stepPanel = await page.selectStep(card, step.name);
    await stepPanel.getByTestId("workflow-step-name").click();
    const nameInput = stepPanel.getByPlaceholder("Step name");
    await nameInput.fill("Renamed Step");

    await expect(nameInput).toHaveAttribute("data-settings-dirty", "true");
    await expect(card).toHaveAttribute("data-settings-dirty", "true");
    const dirtyStepNode = card.getByTestId(`workflow-step-node-${step.id}`);

    await expect(stepPanel).toHaveAttribute("data-settings-dirty", "true");
    await expect(card).toHaveAttribute("data-settings-dirty-level", "card");
    await expect(stepPanel).toHaveAttribute("data-settings-dirty-level", "container");
    await expect(dirtyStepNode).toHaveAttribute("data-settings-dirty", "true");
    await expect(dirtyStepNode).toHaveAttribute("data-settings-dirty-level", "container");
    await nameInput.press("Enter");
    const renameTrigger = stepPanel.getByTestId("workflow-step-name");
    await expect(renameTrigger).toBeFocused();
    expect(await maxRingSpread(renameTrigger)).toBeGreaterThan(0);
    expect(await maxRingSpread(card)).toBe(0);
    expect(await maxRingSpread(stepPanel)).toBe(0);
    expect(await maxRingSpread(dirtyStepNode)).toBe(0);

    await expect
      .poll(
        async () =>
          (await apiClient.listWorkflowSteps(workflow.id)).steps.find(
            (candidate) => candidate.id === step.id,
          )?.name,
        { timeout: 5_000, message: "renamed step did not background-autosave" },
      )
      .toBe("Renamed Step");
    await expect(stepPanel).toHaveAttribute("data-settings-dirty", "true");
    await page.saveChanges();

    await expect(stepPanel).toHaveAttribute("data-settings-dirty", "false");
    await expect(card).toHaveAttribute("data-settings-dirty", "false");

    await page.goto(seedData.workspaceId);
    const reloadedCard = await page.findWorkflowCard(workflow.name);
    await expect(reloadedCard).toBeVisible();
    await expect(page.stepNodeByName(reloadedCard, "Renamed Step")).toBeVisible();
  });

  test("shows delete confirmation dialog when removing a persisted step", async ({
    testPage,
    apiClient,
    seedData,
  }) => {
    const workflow = await apiClient.createWorkflow(seedData.workspaceId, "Delete Step Test");
    await apiClient.createWorkflowStep(workflow.id, "Keep", 0);
    await apiClient.createWorkflowStep(workflow.id, "Review", 1);
    const page = new WorkflowSettingsPage(testPage);
    await page.goto(seedData.workspaceId);

    const card = await page.findWorkflowCard("Delete Step Test");
    await expect(card).toBeVisible();

    // Try to delete the "Review" step via hovering and clicking trash
    await page.clickDeleteStepButton(card, "Review");

    // Confirmation dialog should appear
    await expect(page.stepDeleteDialog).toBeVisible();
    await expect(page.stepDeleteDialog.getByText("Review")).toBeVisible();

    // Cancel — step should still exist
    await page.stepDeleteDialog.getByRole("button", { name: "Cancel" }).click();
    await expect(page.stepDeleteDialog).not.toBeVisible();
    await expect(page.stepNodeByName(card, "Review")).toBeVisible();

    // Delete again and confirm
    await page.clickDeleteStepButton(card, "Review");
    await expect(page.stepDeleteDialog).toBeVisible();
    await page.stepDeleteDialog.getByRole("button", { name: "Delete Step", exact: true }).click();
    await expect(page.stepDeleteDialog).not.toBeVisible();

    // Step should be removed
    await expect(page.stepNodeByName(card, "Review")).not.toBeVisible();
  });

  test("deletes a workflow", async ({ testPage, seedData }) => {
    const page = new WorkflowSettingsPage(testPage);
    await page.goto(seedData.workspaceId);

    await page.createWorkflow("To Delete Workflow", "Custom");
    await page.saveChanges();

    const card = await page.findWorkflowCard("To Delete Workflow");
    await expect(card).toBeVisible();

    // Click delete workflow
    await page.deleteWorkflowButton(card).click();

    // The delete dialog should appear — confirm deletion
    const deleteDialog = testPage.getByRole("dialog").filter({ hasText: "Delete" });
    await expect(deleteDialog).toBeVisible();
    // Click the delete button (it will say "Delete" or "Delete Workflow")
    await deleteDialog
      .getByRole("button", { name: /delete/i })
      .last()
      .click();

    // Workflow card should be removed
    const deletedCard = await page.findWorkflowCard("To Delete Workflow");
    await expect(deletedCard).not.toBeVisible();
  });

  test("background-autosaves workflow details while keeping Save visible", async ({
    testPage,
    apiClient,
    seedData,
  }) => {
    const workflow = await apiClient.createWorkflow(seedData.workspaceId, "Workflow Detail Save");
    const page = new WorkflowSettingsPage(testPage);
    await page.goto(seedData.workspaceId);

    const card = await page.findWorkflowCard(workflow.name);
    const nameInput = card.locator("input").first();
    await nameInput.fill("Manually Saved Workflow Name");

    await expect(nameInput).toHaveAttribute("data-settings-dirty", "true");
    await expect(card).toHaveAttribute("data-settings-dirty", "true");
    await expect
      .poll(
        async () =>
          (await apiClient.listWorkflows(seedData.workspaceId)).workflows.find(
            (candidate) => candidate.id === workflow.id,
          )?.name,
        { timeout: 5_000, message: "workflow details did not background-autosave" },
      )
      .toBe("Manually Saved Workflow Name");
    await expect(page.floatingSave).toBeVisible();
    await page.saveChanges();

    await expect(nameInput).toHaveAttribute("data-settings-dirty", "false");
    await expect(card).toHaveAttribute("data-settings-dirty", "false");

    await page.goto(seedData.workspaceId);
    await expect(await page.findWorkflowCard("Manually Saved Workflow Name")).toBeVisible();
  });

  test("edits and persists a workflow description", async ({ testPage, apiClient, seedData }) => {
    const workflow = await apiClient.createWorkflow(
      seedData.workspaceId,
      "Workflow Description Save",
    );
    const page = new WorkflowSettingsPage(testPage);
    await page.goto(seedData.workspaceId);

    const card = await page.findWorkflowCard(workflow.name);
    const descriptionInput = card.getByLabel("Description", { exact: true });
    await expect(descriptionInput).toBeVisible();
    await expect(descriptionInput).toBeEnabled();
    await descriptionInput.fill("rev 1 (2026-08-08) — test description");

    await expect(descriptionInput).toHaveAttribute("data-settings-dirty", "true");
    await page.saveChanges();

    await expect(descriptionInput).toHaveAttribute("data-settings-dirty", "false");

    await page.goto(seedData.workspaceId);
    const reloadedCard = await page.findWorkflowCard(workflow.name);
    await expect(reloadedCard.getByTestId("workflow-description-input")).toHaveValue(
      "rev 1 (2026-08-08) — test description",
    );
  });

  test("syncs a cross-tab description/prompt update live without clobbering an unsaved edit", async ({
    testPage,
    apiClient,
    seedData,
  }) => {
    // Regression coverage for the WS store-sync effect in use-workflow-settings.ts:
    // it used to only propagate `name` from workflow.updated events, leaving
    // description/prompt/agent_profile_id stale on an open settings page until a
    // full reload. Simulates "another tab" by mutating via the API (which fires the
    // real workflow.updated WS event) while this page stays open — no page.goto.
    const workflow = await apiClient.createWorkflow(seedData.workspaceId, "Cross-Tab Sync Test");
    await apiClient.updateWorkflow(workflow.id, { description: "Old description" });

    const page = new WorkflowSettingsPage(testPage);
    await page.goto(seedData.workspaceId);
    const card = await page.findWorkflowCard(workflow.name);
    const descriptionInput = card.getByLabel("Description", { exact: true });
    await expect(descriptionInput).toHaveValue("Old description");

    // Local, unsaved edit to a different field (name) — must survive the cross-tab sync below.
    const nameInput = card.locator("input").first();
    await nameInput.fill("Unsaved local name");
    await expect(nameInput).toHaveAttribute("data-settings-dirty", "true");

    // "Another tab" edits description and prompt via the API.
    await apiClient.updateWorkflow(workflow.id, {
      description: "New description from another tab",
      prompt: "New prompt from another tab",
    });

    // Description and prompt update live via WS, with no local draft on either field.
    await expect(descriptionInput).toHaveValue("New description from another tab");
    await expect(descriptionInput).toHaveAttribute("data-settings-dirty", "false");
    const promptInput = card.getByTestId("workflow-prompt-input");
    const promptEditor = promptInput.locator("..");
    await expect(promptInput).toBeVisible();
    await expect(promptEditorText(promptInput)).toContainText("New prompt from another tab");
    await expect(promptEditor).toHaveAttribute("data-settings-dirty", "false");

    // The unsaved local name edit was not clobbered by the cross-tab sync.
    await expect(nameInput).toHaveValue("Unsaved local name");
    await expect(nameInput).toHaveAttribute("data-settings-dirty", "true");

    // The saved-baseline is what future dirty checks compare against, so saving now
    // must persist the local name edit alongside the already-synced description/prompt.
    await page.saveChanges();
    const persisted = (await apiClient.listWorkflows(seedData.workspaceId)).workflows.find(
      (candidate) => candidate.id === workflow.id,
    );
    expect(persisted?.name).toBe("Unsaved local name");
    expect(persisted?.description).toBe("New description from another tab");
    expect(persisted?.prompt).toBe("New prompt from another tab");
  });

  test("keeps the workflow prompt when a step is saved after opening settings from the board", async ({
    testPage,
    apiClient,
    seedData,
  }) => {
    // Regression coverage for kdlbs/kandev#2761: the kanban route hydrated the
    // workflow store without `prompt`, the settings page read that as a cleared
    // prompt, and saving any step change then persisted an empty prompt. The bug
    // needs an in-app navigation from the board, so this test must not page.goto
    // the settings route.
    await testPage.setViewportSize({ width: 1280, height: 800 });
    const workflow = await apiClient.createWorkflow(
      seedData.workspaceId,
      "Prompt Hydration Test",
      "simple",
    );
    const sharedPrompt = "Shared step-entry instructions";
    await apiClient.updateWorkflow(workflow.id, { prompt: sharedPrompt });
    const { steps } = await apiClient.listWorkflowSteps(workflow.id);
    const firstStep = steps.sort((a, b) => a.position - b.position)[0];

    // The settings route is reached in-app, so seed the Detailed list view
    // that exposes the card's prompt editor without expanding a row.
    await seedWorkflowListView(testPage, "detailed");
    const kanban = new KanbanPage(testPage);
    await kanban.goto(workflow.id);
    const sidebar = testPage.getByTestId("app-sidebar");
    await sidebar.getByTestId("sidebar-settings-gear").click();
    const settingsMode = testPage.getByTestId("app-sidebar-settings-mode");
    await settingsMode.getByRole("searchbox", { name: "Search settings" }).fill("Workflows");
    await settingsMode
      .getByTestId(`settings-search-result-workspace:${seedData.workspaceId}:workflows`)
      .click();
    await expect(testPage).toHaveURL(
      new RegExp(`/settings/workspaces/${seedData.workspaceId}/workflows$`),
    );

    const page = new WorkflowSettingsPage(testPage);
    const card = page.workflowCard(workflow.id);
    const promptInput = card.getByTestId("workflow-prompt-input");
    await expect(promptInput).toBeVisible();
    await expect(promptEditorText(promptInput)).toContainText(sharedPrompt);

    // Any step edit sends the workflow details along with it.
    await page.setAutoStart(card, firstStep.name, true);
    await page.saveChanges();

    const persisted = (await apiClient.listWorkflows(seedData.workspaceId)).workflows.find(
      (candidate) => candidate.id === workflow.id,
    );
    expect(persisted?.prompt).toBe(sharedPrompt);
  });

  test("round-trips both restore actions and blocks conditional settings on a target", async ({
    testPage,
    apiClient,
    seedData,
    prCapture,
  }) => {
    test.setTimeout(120_000);
    await exerciseRestoreEditorRoundTrip({
      page: testPage,
      apiClient,
      seedData,
      touch: false,
      prefix: "desktop",
      prCapture,
    });
  });
});

test.describe("Workflow settings narrow fine-pointer layout", () => {
  test("keeps the long step header and completion phrase inside the card", async ({
    testPage,
    apiClient,
    seedData,
  }) => {
    const workflow = await apiClient.createWorkflow(seedData.workspaceId, "Narrow Fine Header");
    const working = await apiClient.createWorkflowStep(workflow.id, "In Progress", 0, {
      is_start_step: true,
      events: {
        on_enter: [{ type: "auto_start_agent" }],
        on_turn_complete: [{ type: "move_to_next" }],
      },
    });
    await apiClient.createWorkflowStep(workflow.id, "Review", 1);
    const updated = await apiClient.rawRequest("PUT", `/api/v1/workflow/steps/${working.id}`, {
      id: working.id,
      completion_conditions: {
        version: 1,
        state: "ready",
        required_ci: true,
        resolved_threads: false,
        human_approval: false,
      },
    });
    expect(updated.ok, await updated.text()).toBe(true);

    await testPage.setViewportSize({ width: 390, height: 844 });
    const page = new WorkflowSettingsPage(testPage);
    await page.goto(seedData.workspaceId);
    const card = await page.findWorkflowCard("Narrow Fine Header", { waitForName: true });
    const panel = await page.selectStep(card, "In Progress");
    await panel
      .getByTestId("workflow-step-completion-condition")
      .evaluate((element) => element.scrollIntoView({ block: "center", inline: "nearest" }));
    await assertWorkflowStepPhoneLayout(testPage, panel, "In Progress");
  });
});

test.describe("Seed protection", () => {
  // Backend restart can be flaky
  test.describe.configure({ retries: 1 });

  test("backend restart preserves user-customized workflows visible in UI", async ({
    testPage,
    apiClient,
    seedData,
    backend,
  }) => {
    // 1. Create workflows from templates via API
    const kanbanWf = await apiClient.createWorkflow(seedData.workspaceId, "My Kanban", "simple");
    const prReviewWf = await apiClient.createWorkflow(
      seedData.workspaceId,
      "My PR Review",
      "pr-review",
    );

    // 2. Customize via API — set custom prompts
    const { steps: kanbanSteps } = await apiClient.listWorkflowSteps(kanbanWf.id);
    const reviewStep = kanbanSteps.find((s) => s.name === "Review");
    expect(reviewStep).toBeDefined();
    await apiClient.updateWorkflowStep(reviewStep!.id, {
      prompt: "Custom QA review prompt",
    });

    const { steps: prSteps } = await apiClient.listWorkflowSteps(prReviewWf.id);
    const prReviewStep = prSteps.find((s) => s.name === "Review");
    expect(prReviewStep).toBeDefined();
    await apiClient.updateWorkflowStep(prReviewStep!.id, {
      prompt: "My custom PR review instructions",
    });

    // 3. Verify workflows are visible in UI before restart
    const page = new WorkflowSettingsPage(testPage);
    await page.goto(seedData.workspaceId);
    await expect(await page.findWorkflowCard("My Kanban")).toBeVisible();
    await expect(await page.findWorkflowCard("My PR Review")).toBeVisible();

    // 4. Restart the backend — triggers seed/init again
    await backend.restart();

    // 5. Reload the page and verify workflows still visible with correct steps
    await page.goto(seedData.workspaceId);
    const kanbanCard = await page.findWorkflowCard("My Kanban");
    await expect(kanbanCard).toBeVisible();
    await expect(page.stepNodeByName(kanbanCard, "Backlog")).toBeVisible();
    await expect(page.stepNodeByName(kanbanCard, "Review")).toBeVisible();

    const prCard = await page.findWorkflowCard("My PR Review");
    await expect(prCard).toBeVisible();

    // 6. Verify customizations survived via API
    const { steps: postKanban } = await apiClient.listWorkflowSteps(kanbanWf.id);
    const postReview = postKanban.find((s) => s.id === reviewStep!.id);
    expect(postReview).toBeDefined();
    expect(postReview!.prompt).toBe("Custom QA review prompt");

    const { steps: postPR } = await apiClient.listWorkflowSteps(prReviewWf.id);
    const postPRReview = postPR.find((s) => s.id === prReviewStep!.id);
    expect(postPRReview).toBeDefined();
    expect(postPRReview!.prompt).toBe("My custom PR review instructions");

    // 7. Same number of steps (no duplication or loss)
    expect(postKanban).toHaveLength(kanbanSteps.length);
    expect(postPR).toHaveLength(prSteps.length);
  });

  test("hidden system workflows do not appear in the settings list", async ({
    testPage,
    seedData,
    apiClient,
  }) => {
    // Reproduces the original "Improve Kandev" leak: while the user is on
    // the workspace workflow settings page, a hidden system workflow gets
    // created (e.g. via the Improve Kandev dialog). The backend fires a
    // `workflow.created` WS event with hidden=true; the frontend receives
    // it and previously surfaced the entry as a manageable card in the
    // settings list. Verify the new hidden entry never appears as a card.
    const hiddenName = "Improve Kandev";
    const visibleName = `Hidden filter sentinel ${Date.now()}`;
    const visibleWorkflow = await apiClient.createWorkflow(
      seedData.workspaceId,
      visibleName,
      "simple",
    );

    const page = new WorkflowSettingsPage(testPage);
    await page.goto(seedData.workspaceId);

    // Establish a visible control in this test instead of depending on a seed
    // that an earlier restart test may still be restoring.
    const visibleCard = page.workflowCard(visibleWorkflow.id);
    await expect(visibleCard).toBeVisible();
    const baselineCount = await testPage.locator('[data-testid^="workflow-card-"]').count();

    // Trigger the leak path: a hidden workflow is created and the
    // `workflow.created` WS event arrives at the open settings page.
    await apiClient.e2eCreateHiddenWorkflow(seedData.workspaceId, hiddenName);

    await dwell(
      testPage,
      500,
      "negative-assertion",
      "gives the workflow.created frame and the useWorkflowSettings effect a chance to incorrectly add a card; the assertion is that no card appears, which publishes nothing to wait on",
    );

    // No new card appeared and the hidden entry is not in the list.
    const allCards = testPage.locator('[data-testid^="workflow-card-"]');
    const newCount = await allCards.count();
    const cardNames: string[] = [];
    for (let i = 0; i < newCount; i++) {
      const value = await allCards
        .nth(i)
        .locator("input")
        .first()
        .inputValue({ timeout: 500 })
        .catch(() => "");
      cardNames.push(value);
    }
    expect(cardNames).not.toContain(hiddenName);
    expect(newCount).toBe(baselineCount);
  });

  test("saves fork CI approval on one workflow only", async ({
    testPage,
    apiClient,
    seedData,
    prCapture,
  }) => {
    const first = await apiClient.createWorkflow(seedData.workspaceId, "Fork CI Approval");
    await apiClient.createWorkflow(seedData.workspaceId, "Fork CI Approval Other");

    const page = new WorkflowSettingsPage(testPage);
    await page.goto(seedData.workspaceId);
    const card = await page.findWorkflowCard("Fork CI Approval", { waitForName: true });
    const trigger = card.getByTestId("workflow-advanced-settings-trigger");
    await expect(trigger).toHaveAttribute("aria-expanded", "false");
    await trigger.click();
    const toggle = card.getByTestId("workflow-auto-approve-fork-ci");
    await expect(toggle).not.toBeChecked();
    await toggle.click();
    await expect(toggle).toBeChecked();
    await prCapture.screenshot("fork-ci-approval-desktop", {
      caption: "Auto-approve CI under the workflow Advanced settings.",
    });

    await page.saveChanges();
    const saved = (await apiClient.listWorkflows(seedData.workspaceId)) as {
      workflows: Array<{ id: string; auto_approve_fork_ci?: boolean }>;
    };
    expect(saved.workflows.find((workflow) => workflow.id === first.id)?.auto_approve_fork_ci).toBe(
      true,
    );
    expect(
      saved.workflows.find((workflow) => workflow.name === "Fork CI Approval Other")
        ?.auto_approve_fork_ci,
    ).toBe(false);

    await page.goto(seedData.workspaceId);
    const reloaded = await page.findWorkflowCard("Fork CI Approval", { waitForName: true });
    const reloadedTrigger = reloaded.getByTestId("workflow-advanced-settings-trigger");
    await expect(reloadedTrigger).toHaveAttribute("aria-expanded", "false");
    await reloadedTrigger.click();
    await expect(reloaded.getByTestId("workflow-auto-approve-fork-ci")).toBeChecked();
  });
});
