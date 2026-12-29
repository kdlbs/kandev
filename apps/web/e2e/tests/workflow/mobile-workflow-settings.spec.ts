import type { Locator, Page } from "@playwright/test";
import { test, expect } from "../../fixtures/test-base";
import { WorkflowSettingsPage } from "../../pages/workflow-settings-page";
import { waitForFiniteAnimations } from "../../helpers/animations";
import { exerciseRestoreEditorRoundTrip } from "./workflow-restore-editor-helpers";
import { assertWorkflowStepPhoneLayout } from "../../helpers/workflow-step-layout";

async function assertCompletionDrawerContained(
  page: Page,
  drawer: Locator,
  width: number,
  height: number,
): Promise<void> {
  await expect(drawer).toBeVisible();
  await expect
    .poll(async () => {
      const bounds = await drawer.boundingBox();
      return bounds !== null && bounds.y + bounds.height <= height;
    })
    .toBe(true);
  const bounds = await drawer.boundingBox();
  expect(bounds).not.toBeNull();
  expect(bounds!.x).toBeGreaterThanOrEqual(0);
  expect(bounds!.x + bounds!.width).toBeLessThanOrEqual(width);
  expect(bounds!.y).toBeGreaterThanOrEqual(0);
  expect(bounds!.y + bounds!.height).toBeLessThanOrEqual(height);
  expect(await page.evaluate(() => document.documentElement.scrollWidth > window.innerWidth)).toBe(
    false,
  );
}

test.describe("Workflow settings on mobile", () => {
  test("keeps the workflow reorder handle inside the card with a touch-sized target", async ({
    testPage,
    seedData,
  }) => {
    const page = new WorkflowSettingsPage(testPage);
    await page.goto(seedData.workspaceId);

    const card = await page.findWorkflowCard("E2E Workflow");
    const handle = page.dragHandle(seedData.workflowId);
    const list = testPage.getByTestId("workflow-order-list");
    await expect(handle).toBeVisible();
    await expect(handle).toHaveAccessibleName("Reorder E2E Workflow");

    const [cardBox, handleBox, listBox] = await Promise.all([
      card.boundingBox(),
      handle.boundingBox(),
      list.boundingBox(),
    ]);
    expect(cardBox).not.toBeNull();
    expect(handleBox).not.toBeNull();
    expect(listBox).not.toBeNull();
    expect(handleBox!.width).toBeGreaterThanOrEqual(43.5);
    expect(handleBox!.height).toBeGreaterThanOrEqual(43.5);
    expect(handleBox!.x).toBeGreaterThanOrEqual(cardBox!.x);
    expect(handleBox!.x + handleBox!.width).toBeLessThanOrEqual(cardBox!.x + cardBox!.width);
    expect(handleBox!.x).toBeGreaterThan(cardBox!.x + cardBox!.width / 2);
    expect(Math.abs(cardBox!.x - listBox!.x)).toBeLessThanOrEqual(1);
    expect(
      await testPage.evaluate(() => document.documentElement.scrollWidth > window.innerWidth),
    ).toBe(false);
  });

  test("keeps the long step header and completion phrase inside the phone card", async ({
    testPage,
    apiClient,
    seedData,
  }) => {
    const workflow = await apiClient.createWorkflow(seedData.workspaceId, "Mobile Header Layout");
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
    const card = await page.findWorkflowCard("Mobile Header Layout", { waitForName: true });
    const panel = await page.selectStep(card, "In Progress", true);
    await panel
      .getByTestId("workflow-step-completion-condition")
      .evaluate((element) => element.scrollIntoView({ block: "center", inline: "nearest" }));
    await assertWorkflowStepPhoneLayout(testPage, panel, "In Progress");
  });

  // @covers AC-UI-PROMPT-EDITOR-RESIZE-001.3, AC-UI-PROMPT-EDITOR-RESIZE-001.5
  test("resizes the step instructions editor by touch drag", async ({
    testPage,
    apiClient,
    seedData,
  }) => {
    const workflow = await apiClient.createWorkflow(seedData.workspaceId, "Mobile Instructions");
    const step = await apiClient.createWorkflowStep(workflow.id, "Working", 0, {
      is_start_step: true,
    });
    const updated = await apiClient.rawRequest("PUT", `/api/v1/workflow/steps/${step.id}`, {
      id: step.id,
      prompt: "Check high-risk assumptions early.\n".repeat(8).trimEnd(),
    });
    expect(updated.ok, await updated.text()).toBe(true);

    const page = new WorkflowSettingsPage(testPage);
    await page.goto(seedData.workspaceId);
    const card = await page.findWorkflowCard("Mobile Instructions");
    const panel = await page.selectStep(card, "Working", true);
    const editor = panel.getByTestId(`workflow-step-prompt-${step.id}`);
    const monaco = editor.locator(".monaco-editor");
    const handle = editor.getByTestId("prompt-editor-resize-handle");
    await expect(monaco).toBeVisible({ timeout: 10_000 });
    const monacoHeight = async () => (await monaco.boundingBox())?.height ?? 0;
    await expect.poll(monacoHeight).toBeGreaterThan(100);
    const fitted = await monacoHeight();

    await handle.evaluate((element) => element.scrollIntoView({ block: "center" }));
    const box = (await handle.boundingBox())!;
    expect(box.height).toBeGreaterThanOrEqual(43.5);
    const x = box.x + box.width / 2;
    const y = box.y + box.height / 2;
    const touch = await testPage.context().newCDPSession(testPage);
    await touch.send("Input.dispatchTouchEvent", { type: "touchStart", touchPoints: [{ x, y }] });
    for (const offset of [40, 80, 120]) {
      await touch.send("Input.dispatchTouchEvent", {
        type: "touchMove",
        touchPoints: [{ x, y: y + offset }],
      });
    }
    await touch.send("Input.dispatchTouchEvent", { type: "touchEnd", touchPoints: [] });

    await expect.poll(monacoHeight).toBeCloseTo(fitted + 120, 0);
    await expect(page.floatingSave).toBeHidden();
    expect(
      await testPage.evaluate(() => document.documentElement.scrollWidth > window.innerWidth),
    ).toBe(false);
  });

  test("edits the completion sentence in a contained touch sheet", async ({
    testPage,
    apiClient,
    seedData,
    prCapture,
  }) => {
    const workflow = await apiClient.createWorkflow(
      seedData.workspaceId,
      "Mobile Completion Sentence",
    );
    const working = await apiClient.createWorkflowStep(workflow.id, "Working", 0, {
      is_start_step: true,
      events: { on_turn_complete: [{ type: "move_to_next" }] },
    });
    await apiClient.createWorkflowStep(workflow.id, "Review", 1);

    const page = new WorkflowSettingsPage(testPage);
    await testPage.setViewportSize({ width: 390, height: 844 });
    await page.goto(seedData.workspaceId);
    const card = await page.findWorkflowCard("Mobile Completion Sentence");
    const panel = await page.selectStep(card, "Working", true);
    await expect(panel.getByTestId("workflow-step-prompt-section")).toBeVisible({
      timeout: 10_000,
    });
    const condition = panel.getByTestId("workflow-step-completion-condition");
    await condition.evaluate((element) =>
      element.scrollIntoView({ block: "center", inline: "nearest" }),
    );
    await expect(condition).toContainText("the turn ends");
    const touchControls = [
      ["step color", panel.getByRole("combobox", { name: "Color" }), true],
      ["rename step", panel.getByTestId("workflow-step-name"), true],
      ["step actions", panel.getByTestId("workflow-step-actions"), true],
      ["start mode", panel.getByRole("combobox", { name: "Start mode" }), false],
      ["completion condition", condition, false],
    ] as const;
    for (const [name, control, isSquare] of touchControls) {
      const box = await control.boundingBox();
      expect(box, `${name} target is rendered`).not.toBeNull();
      expect(box!.height, `${name} target height`).toBeGreaterThanOrEqual(43.5);
      if (isSquare) expect(box!.width, `${name} target width`).toBeGreaterThanOrEqual(43.5);
    }
    await expect(page.floatingSave).toBeHidden();
    await testPage.emulateMedia({ colorScheme: "light" });
    await expect(testPage.locator("html")).not.toHaveClass(/dark/);
    await prCapture.screenshot("workflow-step-completion-phone", {
      caption: "Phone workflow step editor showing its completion sentence in the light theme.",
    });
    await testPage.emulateMedia({ colorScheme: "dark" });
    await expect(testPage.locator("html")).toHaveClass(/dark/);
    await prCapture.screenshot("workflow-step-completion-phone-dark", {
      caption:
        "Phone workflow step editor keeps the completion sentence readable in the dark theme.",
    });
    await testPage.emulateMedia({ colorScheme: "light" });
    await expect(testPage.locator("html")).not.toHaveClass(/dark/);

    const conditionBox = await condition.boundingBox();
    expect(conditionBox).not.toBeNull();
    expect(conditionBox!.height).toBeGreaterThanOrEqual(43.5);
    await condition.tap();
    const drawer = testPage.getByRole("dialog", { name: "Completion rule" });
    await expect(drawer).toBeVisible();
    const readyWithChecks = testPage.getByRole("menuitemradio", {
      name: "a PR is ready and checks pass",
      exact: true,
    });
    await expect(readyWithChecks).toBeVisible();
    const menu = drawer.getByRole("menu");
    const turnEnds = menu.getByRole("menuitemradio", { name: "the turn ends" });
    await expect(turnEnds).toBeFocused();
    await testPage.keyboard.press("ArrowDown");
    await expect(
      menu.getByRole("menuitemradio", { name: "the agent signals completion" }),
    ).toBeFocused();
    await testPage.keyboard.press("ArrowUp");
    await expect(turnEnds).toBeFocused();
    const [drawerBox, choiceBox] = await Promise.all([
      drawer.boundingBox(),
      readyWithChecks.boundingBox(),
    ]);
    expect(drawerBox).not.toBeNull();
    expect(choiceBox).not.toBeNull();
    expect(drawerBox!.x).toBeGreaterThanOrEqual(0);
    expect(drawerBox!.x + drawerBox!.width).toBeLessThanOrEqual(390);
    expect(choiceBox!.height).toBeGreaterThanOrEqual(43.5);
    expect(
      await testPage.evaluate(() => document.documentElement.scrollWidth > window.innerWidth),
    ).toBe(false);
    await expect(page.floatingSave).toBeHidden();
    await prCapture.screenshot("workflow-step-completion-menu-phone", {
      caption: "Phone completion choices in a contained bottom sheet in the light theme.",
    });
    await testPage.emulateMedia({ colorScheme: "dark" });
    await expect(testPage.locator("html")).toHaveClass(/dark/);
    await prCapture.screenshot("workflow-step-completion-menu-phone-dark", {
      caption: "Phone completion choices remain readable in the dark theme.",
    });
    await testPage.emulateMedia({ colorScheme: "light" });
    await expect(testPage.locator("html")).not.toHaveClass(/dark/);

    for (const width of [320, 639, 640, 767, 768]) {
      await testPage.setViewportSize({ width, height: 640 });
      await assertCompletionDrawerContained(testPage, drawer, width, 640);
    }
    await testPage.setViewportSize({ width: 768, height: 852 });
    await expect(drawer).toBeHidden();
    const breakpointMenu = testPage.getByRole("menu");
    await expect(breakpointMenu).toBeVisible();
    const breakpointMenuBox = await breakpointMenu.boundingBox();
    expect(breakpointMenuBox).not.toBeNull();
    expect(breakpointMenuBox!.x).toBeGreaterThanOrEqual(0);
    expect(breakpointMenuBox!.x + breakpointMenuBox!.width).toBeLessThanOrEqual(768);
    expect(
      await testPage.evaluate(() => document.documentElement.scrollWidth > window.innerWidth),
    ).toBe(false);
    await testPage.setViewportSize({ width: 767, height: 640 });
    await assertCompletionDrawerContained(testPage, drawer, 767, 640);
    await testPage.setViewportSize({ width: 568, height: 320 });

    const shortDrawerBox = await drawer.boundingBox();
    expect(shortDrawerBox).not.toBeNull();
    expect(shortDrawerBox!.y).toBeGreaterThanOrEqual(0);
    expect(shortDrawerBox!.y + shortDrawerBox!.height).toBeLessThanOrEqual(320);
    expect(
      await testPage.evaluate(() => document.documentElement.scrollWidth > window.innerWidth),
    ).toBe(false);
    const customConditions = drawer.getByRole("menuitem", {
      name: "Custom conditions…",
      exact: true,
    });
    await customConditions.scrollIntoViewIfNeeded();
    const customConditionsBox = await customConditions.boundingBox();
    expect(customConditionsBox).not.toBeNull();
    expect(customConditionsBox!.y).toBeGreaterThanOrEqual(shortDrawerBox!.y);
    expect(customConditionsBox!.y + customConditionsBox!.height).toBeLessThanOrEqual(
      shortDrawerBox!.y + shortDrawerBox!.height,
    );
    const shortViewHitTarget = await customConditions.evaluate((button) => {
      const bounds = button.getBoundingClientRect();
      const hit = document.elementFromPoint(
        bounds.x + bounds.width / 2,
        bounds.y + bounds.height / 2,
      );
      const hitStack = document
        .elementsFromPoint(bounds.x + bounds.width / 2, bounds.y + bounds.height / 2)
        .slice(0, 5)
        .map((element) => ({
          id: element.id,
          tag: element.tagName,
          role: element.getAttribute("role"),
          slot: element.getAttribute("data-slot"),
          drawer: element.getAttribute("data-vaul-drawer"),
          className: element.getAttribute("class"),
        }));
      return {
        buttonHit: hit === button || (hit !== null && button.contains(hit)),
        hitStack,
      };
    });
    expect(shortViewHitTarget.buttonHit, JSON.stringify(shortViewHitTarget)).toBe(true);
    await prCapture.screenshot("workflow-step-completion-short-phone-menu", {
      caption: "Short landscape phone sheet scrolls to the final completion choice.",
    });
    await customConditions.tap({ timeout: 3000 });
    await expect(drawer.getByTestId("workflow-completion-custom-conditions")).toBeVisible();
    await drawer.getByRole("button", { name: "Reset" }).tap();
    await expect(drawer).not.toBeVisible();
    await expect(page.floatingSave).toBeHidden();
    await expect(condition).toContainText("the turn ends");
    await testPage.setViewportSize({ width: 390, height: 844 });

    await condition.tap();
    await expect(drawer).toBeVisible();
    await testPage.keyboard.press("Escape");
    await expect(drawer).not.toBeVisible();
    await expect(condition).toBeFocused();
    await expect(page.floatingSave).toBeHidden();
    await condition.tap();
    await readyWithChecks.tap();
    await expect(drawer).not.toBeVisible();
    await expect(condition).toContainText("required checks pass");
    await page.saveChanges(true);

    const stored = (await apiClient.listWorkflowSteps(workflow.id)).steps.find(
      (step) => step.id === working.id,
    );
    expect(stored?.completion_conditions).toEqual({
      version: 1,
      state: "ready",
      required_ci: true,
      resolved_threads: false,
      human_approval: false,
    });
    expect(stored?.events?.on_turn_complete).toEqual([{ type: "move_to_next" }]);
    await page.goto(seedData.workspaceId);
    const reloadedCard = await page.findWorkflowCard("Mobile Completion Sentence");
    const reloadedPanel = await page.selectStep(reloadedCard, "Working", true);
    await expect(reloadedPanel.getByTestId("workflow-step-completion-condition")).toContainText(
      "required checks pass",
    );
  });

  test("remove sync confirmation keeps 44px inline actions", async ({
    testPage,
    apiClient,
    seedData,
  }) => {
    await apiClient.configureGitLab(seedData.workspaceId);
    const configResponse = await apiClient.rawRequest(
      "POST",
      `/api/v1/workflow-sync/config?workspace_id=${encodeURIComponent(seedData.workspaceId)}`,
      {
        provider: "gitlab",
        project_path: "platform/kandev",
        branch: "main",
        path: ".kandev/workflows",
        interval_seconds: 300,
        poll_enabled: true,
      },
    );
    expect(configResponse.ok).toBe(true);

    const page = new WorkflowSettingsPage(testPage);
    await page.goto(seedData.workspaceId);

    const dialog = testPage.getByTestId("workflow-sync-dialog");
    await testPage.getByTestId("workflow-sync-open").tap();
    await expect(dialog).toBeVisible();
    await dialog.getByTestId("workflow-sync-remove").tap();
    const confirmation = dialog.getByTestId("workflow-sync-remove-confirmation");
    await expect(confirmation).toBeVisible();

    for (const control of [
      confirmation.getByRole("button", { name: "Cancel" }),
      confirmation.getByTestId("workflow-sync-remove-confirm"),
    ]) {
      const box = await control.boundingBox();
      expect(box).not.toBeNull();
      expect(box!.height).toBeGreaterThanOrEqual(43.5);
      expect(box!.x).toBeGreaterThanOrEqual(0);
      expect(box!.x + box!.width).toBeLessThanOrEqual(
        await testPage.evaluate(() => window.innerWidth),
      );
    }
    expect(
      await testPage.evaluate(() => document.documentElement.scrollWidth > window.innerWidth),
    ).toBe(false);

    await testPage.keyboard.press("Escape");
    await expect(confirmation).not.toBeVisible();
    await expect(dialog.getByTestId("workflow-sync-remove")).toBeVisible();

    await dialog.getByTestId("workflow-sync-remove").tap();
    await dialog.getByTestId("workflow-sync-remove-confirm").tap();
    await expect(dialog).not.toBeVisible();
    expect(
      (
        await apiClient.rawRequest(
          "GET",
          `/api/v1/workflow-sync/config?workspace_id=${encodeURIComponent(seedData.workspaceId)}`,
        )
      ).status,
    ).toBe(204);
  });

  test("configures original-session rules with touch-sized controls", async ({
    testPage,
    apiClient,
    seedData,
    prCapture,
  }) => {
    const workflow = await apiClient.createWorkflow(
      seedData.workspaceId,
      "Mobile Session Settings",
    );
    const workStep = await apiClient.createWorkflowStep(workflow.id, "Work", 0, {
      is_start_step: true,
    });

    const page = new WorkflowSettingsPage(testPage);
    await page.goto(seedData.workspaceId);
    const card = await page.findWorkflowCard("Mobile Session Settings");
    await expect(card).toBeVisible();
    await page.addStepOption(card, "Work", "agent-overrides", true);
    const editor = card.getByTestId(`${workStep.id}-session-config-editor`);
    const rule = editor.getByTestId("session-config-rule-0");
    await expect(rule).toBeVisible();

    const settings = rule.getByRole("button", { name: /Settings for/ });
    await settings.tap();
    await testPage.getByText("Mock Smart", { exact: true }).tap();
    await testPage.getByTestId("config-option-trigger-effort").tap();
    await testPage.getByRole("button", { name: "Max", exact: true }).tap();
    await testPage.keyboard.press("Escape");
    await prCapture.screenshot("mobile-original-session-editor", {
      caption: "Mobile workflow step editor with touch-sized original-session controls.",
    });

    const viewportWidth = await testPage.evaluate(() => window.innerWidth);
    for (const control of [editor, rule, settings]) {
      const box = await control.boundingBox();
      expect(box).not.toBeNull();
      expect(box!.height).toBeGreaterThanOrEqual(43.5);
      expect(box!.x).toBeGreaterThanOrEqual(0);
      expect(box!.x + box!.width).toBeLessThanOrEqual(viewportWidth);
    }
    expect(
      await testPage.evaluate(() => document.documentElement.scrollWidth > window.innerWidth),
    ).toBe(false);

    await page.saveChanges(true);
    const { steps } = await apiClient.listWorkflowSteps(workflow.id);
    expect(steps.find((step) => step.id === workStep.id)?.events?.on_enter?.[0]).toMatchObject({
      type: "configure_session",
      config: {
        rules: [
          {
            operation: "set",
            model: "mock-smart",
            config_options: { effort: "max" },
          },
        ],
      },
    });

    const operationTrigger = rule.getByTestId("session-config-operation-0");
    await expect(rule.getByRole("combobox", { name: "Agent family" })).toBeVisible();
    await expect(rule.getByRole("combobox", { name: "Operation" })).toBeVisible();
    await expect(operationTrigger).toHaveAccessibleName("Operation");
    await operationTrigger.tap();
    await expect(
      testPage.getByRole("option", { name: "Restore original", exact: true }),
    ).toBeVisible();
    await expect(
      testPage.getByRole("option", { name: "Restore user settings", exact: true }),
    ).toBeVisible();
    await testPage
      .getByRole("option")
      .first()
      .evaluate(async () => {
        const finite = document
          .getAnimations()
          .filter((animation) => Number.isFinite(animation.effect?.getComputedTiming().iterations));
        await Promise.all(finite.map((animation) => animation.finished.catch(() => undefined)));
      });
    const mobileOptionHeights = await testPage
      .getByRole("option")
      .evaluateAll((options) => options.map((option) => option.getBoundingClientRect().height));
    expect(mobileOptionHeights).toHaveLength(4);
    expect(Math.min(...mobileOptionHeights)).toBeGreaterThanOrEqual(43.5);
    await prCapture.screenshot("mobile-operation-options", {
      caption:
        "Phone workflow step operation menu with 44px touch targets for both restore choices.",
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
    await testPage.getByRole("option", { name: "Restore user settings", exact: true }).tap();
    const restoreHelp = rule.getByTestId("session-config-restore-help-0");
    await expect(restoreHelp).toContainText(
      "Use your latest chat choices. Other settings return to their starting values.",
    );
    const restoreHelpBox = await restoreHelp.boundingBox();
    expect(restoreHelpBox).not.toBeNull();
    expect(restoreHelpBox!.x).toBeGreaterThanOrEqual(0);
    expect(restoreHelpBox!.x + restoreHelpBox!.width).toBeLessThanOrEqual(viewportWidth);
    expect(
      await testPage.evaluate(() => document.documentElement.scrollWidth > window.innerWidth),
    ).toBe(false);
    await prCapture.screenshot("mobile-restore-user-settings", {
      caption: "Mobile workflow step editor with Restore user settings selected and fallback help.",
    });

    await page.saveChanges(true);
    const restoredSteps = await apiClient.listWorkflowSteps(workflow.id);
    expect(
      restoredSteps.steps.find((step) => step.id === workStep.id)?.events?.on_enter?.[0],
    ).toMatchObject({
      type: "configure_session",
      config: { rules: [{ agent_name: "mock-agent", operation: "restore_user_settings" }] },
    });
  });

  test("configures an all child tasks complete transition", async ({
    testPage,
    apiClient,
    seedData,
  }) => {
    const workflow = await apiClient.createWorkflow(
      seedData.workspaceId,
      "Mobile Child Completion Settings",
    );
    const waitStep = await apiClient.createWorkflowStep(workflow.id, "Waiting", 0);
    await apiClient.createWorkflowStep(workflow.id, "Done", 1);

    const page = new WorkflowSettingsPage(testPage);
    await page.goto(seedData.workspaceId);

    const card = await page.findWorkflowCard("Mobile Child Completion Settings");
    await expect(card).toBeVisible();
    const panel = await page.selectStep(card, "Waiting", true);
    const childCompletionSelect = await page.addEventRule(panel, "all child tasks finish", true);

    const childrenCompletedHelp = card.getByTestId(`${waitStep.id}-children-completed-help`);
    await expect(childrenCompletedHelp).toBeVisible();
    await childrenCompletedHelp.tap();
    const childrenCompletedDrawer = testPage.getByRole("dialog", {
      name: "How child task completion transitions work",
    });
    await expect(childrenCompletedDrawer).toContainText(
      "Runs after every active direct child succeeds.",
    );
    await expect(childrenCompletedDrawer).toContainText(
      "At least one counted active direct child is required.",
    );
    await expect(childrenCompletedDrawer).toContainText(
      "Archived, ephemeral, and automation-run children are ignored; grandchildren do not count.",
    );
    await expect(childrenCompletedDrawer).toContainText(
      "Failed or cancelled children keep the parent waiting.",
    );
    await testPage.keyboard.press("Escape");
    await expect(childrenCompletedDrawer).toHaveCount(0);

    await expect(childCompletionSelect).toContainText("next step");

    const floatingSave = page.floatingSave;
    await expect(floatingSave).toBeVisible();
    const saveButton = floatingSave.getByRole("button", { name: "Save changes" });
    const saveBox = await saveButton.boundingBox();
    expect(saveBox).not.toBeNull();
    expect(saveBox!.height).toBeGreaterThanOrEqual(43.5);
    await page.saveChanges();
    const afterSave = await apiClient.listWorkflowSteps(workflow.id);
    expect(
      afterSave.steps.find((step) => step.id === waitStep.id)?.events?.on_children_completed,
    ).toEqual([{ type: "move_to_next" }]);

    const viewportWidth = await testPage.evaluate(() => window.innerWidth);
    const editorControls = [
      panel.getByTestId("workflow-step-name"),
      childCompletionSelect,
      panel.getByTestId("workflow-step-actions"),
    ];
    for (const control of editorControls) {
      const box = await control.boundingBox();
      expect(box).not.toBeNull();
      expect(box!.x).toBeGreaterThanOrEqual(0);
      expect(box!.x + box!.width).toBeLessThanOrEqual(viewportWidth);
    }
    expect(
      await testPage.evaluate(() => document.documentElement.scrollWidth > window.innerWidth),
    ).toBe(false);
  });

  test("stacks the step cards, lists other moves as text and shows the selected step", async ({
    testPage,
    apiClient,
    seedData,
  }) => {
    const workflow = await apiClient.createWorkflow(seedData.workspaceId, "Mobile Step Flow");
    const plan = await apiClient.createWorkflowStep(workflow.id, "Plan", 0, {
      is_start_step: true,
    });
    const review = await apiClient.createWorkflowStep(workflow.id, "Review", 1);
    await apiClient.updateWorkflowStep(plan.id, {
      events: { on_turn_complete: [{ type: "move_to_next" }] },
    });
    await apiClient.updateWorkflowStep(review.id, {
      events: { on_turn_start: [{ type: "move_to_step", config: { step_id: plan.id } }] },
    });

    const page = new WorkflowSettingsPage(testPage);
    await page.goto(seedData.workspaceId);
    const card = await page.findWorkflowCard("Mobile Step Flow");
    const planCard = page.stepNodeByName(card, "Plan");
    const reviewCard = page.stepNodeByName(card, "Review");
    const [planBox, reviewBox] = await Promise.all([
      planCard.boundingBox(),
      reviewCard.boundingBox(),
    ]);
    expect(reviewBox!.y).toBeGreaterThan(planBox!.y + planBox!.height);
    expect(reviewBox!.x).toBe(planBox!.x);
    await expect(card.getByTestId("workflow-step-connector")).toHaveText("turn ends");
    await expect(reviewCard.getByTestId("workflow-step-card-move")).toHaveText(
      "message sent: Plan",
    );
    const gripBox = await reviewCard.getByTestId("workflow-step-card-grip").boundingBox();
    expect(gripBox!.height).toBeGreaterThanOrEqual(44);

    const panel = await page.selectStep(card, "Review", true);
    await expect(panel.getByTestId("workflow-step-name")).toBeInViewport();
    const labelBox = await panel.locator("label").filter({ hasText: "Start step" }).boundingBox();
    expect(labelBox!.height).toBeGreaterThanOrEqual(44);
    expect(
      await testPage.evaluate(() => document.documentElement.scrollWidth > window.innerWidth),
    ).toBe(false);
  });

  test("keeps workflow controls within the mobile viewport", async ({ testPage, seedData }) => {
    const page = new WorkflowSettingsPage(testPage);
    await page.goto(seedData.workspaceId);

    const card = await page.findWorkflowCard("E2E Workflow");
    const nameInput = card.locator("input").first();
    await nameInput.fill("Mobile Workflow Draft");
    await expect(page.floatingSave).toBeVisible();
    await expect(nameInput).toHaveAttribute("data-settings-dirty", "true");
    await expect(card).toHaveAttribute("data-settings-dirty", "true");

    const viewportWidth = await testPage.evaluate(() => window.innerWidth);
    const controls = [
      page.addWorkflowButton,
      card.locator("input").first(),
      page.workflowAgentProfileSelect(card),
      page.deleteWorkflowButton(card),
      page.floatingSave.getByRole("button", { name: "Save changes" }),
    ];
    for (const control of controls) {
      const box = await control.boundingBox();
      expect(box).not.toBeNull();
      expect(box!.x).toBeGreaterThanOrEqual(0);
      expect(box!.x + box!.width).toBeLessThanOrEqual(viewportWidth);
    }

    const hasDocumentOverflow = await testPage.evaluate(
      () => document.documentElement.scrollWidth > window.innerWidth,
    );
    expect(hasDocumentOverflow).toBe(false);
  });

  test("changes both profile session lifecycle settings with touch-sized controls", async ({
    testPage,
    apiClient,
    seedData,
  }) => {
    const page = new WorkflowSettingsPage(testPage);
    await page.goto(seedData.workspaceId);

    const card = page.workflowCard(seedData.workflowId);
    const policySelect = await page
      .selectStep(card, seedData.steps[0]!.name, true)
      .then(() => page.stepAgentProfileSelect(card));
    await expect(policySelect).toBeVisible();
    const viewportWidth = await testPage.evaluate(() => window.innerWidth);
    const policyBox = await policySelect.boundingBox();
    expect(policyBox, "profile trigger").not.toBeNull();
    expect(policyBox!.height, "profile trigger").toBeGreaterThanOrEqual(43.5);
    expect(policyBox!.x, "profile trigger").toBeGreaterThanOrEqual(0);
    expect(policyBox!.x + policyBox!.width, "profile trigger").toBeLessThanOrEqual(viewportWidth);
    await policySelect.tap();

    const lifecycleNavigation = page.stepProfileSessionLifecycleSelect();
    await expect(lifecycleNavigation).toBeVisible();
    await lifecycleNavigation.tap();
    const stepId = seedData.steps[0]!.id;
    const startOption = testPage.getByTestId(`${stepId}-profile-session-start-new`);
    const endOption = testPage.getByTestId(`${stepId}-profile-session-end-park`);
    await expect(startOption).toBeVisible();
    await expect(endOption).toBeVisible();

    await waitForFiniteAnimations(testPage.locator("body"));
    for (const [name, control] of [
      ["session start option", startOption],
      ["session end option", endOption],
    ] as const) {
      const box = await control.boundingBox();
      expect(box, name).not.toBeNull();
      expect(box!.height, name).toBeGreaterThanOrEqual(43.5);
      expect(box!.x, name).toBeGreaterThanOrEqual(0);
      expect(box!.x + box!.width, name).toBeLessThanOrEqual(viewportWidth);
    }

    await startOption.tap();
    await endOption.tap();
    await testPage.keyboard.press("Escape");
    await page.saveChanges(true);

    const savedStep = (await apiClient.listWorkflowSteps(seedData.workflowId)).steps.find(
      (step) => step.id === stepId,
    );
    expect(savedStep?.profile_session_start_policy).toBe("new");
    expect(savedStep?.profile_session_end_policy).toBe("park");

    await page.goto(seedData.workspaceId);
    const reloadedCard = page.workflowCard(seedData.workflowId);
    await page.selectStep(reloadedCard, seedData.steps[0]!.name, true);
    await page.stepAgentProfileSelect(reloadedCard).tap();
    await page.stepProfileSessionLifecycleSelect().tap();
    await expect(testPage.getByTestId(`${stepId}-profile-session-start-new`)).toHaveAttribute(
      "data-selected",
      "true",
    );
    await expect(testPage.getByTestId(`${stepId}-profile-session-end-park`)).toHaveAttribute(
      "data-selected",
      "true",
    );
    await testPage.keyboard.press("Escape");
    expect(
      await testPage.evaluate(() => document.documentElement.scrollWidth > window.innerWidth),
    ).toBe(false);
  });

  test("shows optional feeder guidance in a touch drawer", async ({
    testPage,
    apiClient,
    seedData,
    prCapture,
  }) => {
    const workflow = await apiClient.createWorkflow(seedData.workspaceId, "Mobile WIP Guidance");
    await apiClient.createWorkflowStep(workflow.id, "Backlog", 0, { is_start_step: true });
    const reviewStep = await apiClient.createWorkflowStep(workflow.id, "Review", 1);

    const page = new WorkflowSettingsPage(testPage);
    await page.goto(seedData.workspaceId);
    const card = await page.findWorkflowCard("Mobile WIP Guidance");
    await page.addStepOption(card, "Review", "pull-from", true);

    const guidanceHelp = card.getByTestId(`${reviewStep.id}-pull-from-guidance-help`);
    await expect(guidanceHelp).toBeVisible();
    const helpBox = await guidanceHelp.boundingBox();
    expect(helpBox?.width ?? 0).toBeGreaterThanOrEqual(43.5);
    expect(helpBox?.height ?? 0).toBeGreaterThanOrEqual(43.5);
    await guidanceHelp.tap();
    const guidanceDrawer = testPage.getByRole("dialog", { name: "More information" });
    await expect(guidanceDrawer).toContainText(
      "Optional automatic feeder intake. Destination-queued tasks are admitted first",
    );
    await expect(guidanceDrawer).toContainText(
      "Direct moves and automatic transitions queue in the destination",
    );
    await expect(guidanceDrawer).toContainText(
      "WIP limits active work, not visibility. Overflow remains on the board until capacity opens",
    );
    await testPage.keyboard.press("Escape");
    await expect(guidanceDrawer).toHaveCount(0);
    await expect(guidanceHelp).toBeFocused();

    const feeder = card.getByTestId(`${reviewStep.id}-pull-from-step-select`);
    await expect(feeder).toContainText("Backlog");
    expect((await feeder.boundingBox())?.height ?? 0).toBeGreaterThanOrEqual(43.5);
    expect(
      await testPage.evaluate(() => document.documentElement.scrollWidth <= window.innerWidth),
    ).toBe(true);
    await guidanceHelp.tap();
    await expect(guidanceDrawer).toBeVisible();
    await prCapture.screenshot("mobile-wip-guidance-drawer", {
      caption: "WIP feeder guidance stays open in a readable touch drawer.",
    });
  });

  test("saves fork CI approval with a touch-sized control", async ({
    testPage,
    apiClient,
    seedData,
    prCapture,
  }) => {
    const workflow = await apiClient.createWorkflow(
      seedData.workspaceId,
      "Mobile Fork CI Approval",
    );

    const page = new WorkflowSettingsPage(testPage);
    await page.goto(seedData.workspaceId);
    const card = await page.findWorkflowCard("Mobile Fork CI Approval", { waitForName: true });
    await expect(card).toBeVisible();
    await card.getByTestId("workflow-advanced-settings-trigger").tap();
    const toggle = card.getByTestId("workflow-auto-approve-fork-ci");
    const target = card.getByTestId("workflow-auto-approve-fork-ci-target");
    const box = await target.boundingBox();
    expect(box).not.toBeNull();
    expect(box!.height).toBeGreaterThanOrEqual(43.5);
    expect(box!.width).toBeGreaterThanOrEqual(43.5);
    await target.tap();
    await expect(toggle).toBeChecked();
    await prCapture.screenshot("fork-ci-approval-mobile", {
      caption: "Auto-approve CI with a touch-sized switch on a phone.",
    });

    await page.saveChanges(true);
    const saved = (await apiClient.listWorkflows(seedData.workspaceId)) as {
      workflows: Array<{ id: string; auto_approve_fork_ci?: boolean }>;
    };
    expect(saved.workflows.find((item) => item.id === workflow.id)?.auto_approve_fork_ci).toBe(
      true,
    );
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
      touch: true,
      prefix: "mobile",
      prCapture,
    });
  });
});
