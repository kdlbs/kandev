import { test, expect } from "../../fixtures/test-base";
import { WorkflowSettingsPage } from "../../pages/workflow-settings-page";
import { exerciseRestoreEditorRoundTrip } from "./workflow-restore-editor-helpers";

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
    expect(handleBox!.width).toBeGreaterThanOrEqual(44);
    expect(handleBox!.height).toBeGreaterThanOrEqual(44);
    expect(handleBox!.x).toBeGreaterThanOrEqual(cardBox!.x);
    expect(handleBox!.x + handleBox!.width).toBeLessThanOrEqual(cardBox!.x + cardBox!.width);
    expect(handleBox!.x).toBeGreaterThan(cardBox!.x + cardBox!.width / 2);
    expect(Math.abs(cardBox!.x - listBox!.x)).toBeLessThanOrEqual(1);
    expect(
      await testPage.evaluate(() => document.documentElement.scrollWidth > window.innerWidth),
    ).toBe(false);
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
      expect(box!.height).toBeGreaterThanOrEqual(44);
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
    await page.selectStep(card, "Work", true);

    const agentProfileHelpId = `${workStep.id}-agent-profile-help`;
    const originalSessionHelpId = `${workStep.id}-override-original-session-help`;
    const helpOrder = await card
      .locator(`[data-testid="${agentProfileHelpId}"], [data-testid="${originalSessionHelpId}"]`)
      .evaluateAll((elements) => elements.map((element) => element.getAttribute("data-testid")));
    expect(helpOrder).toEqual([agentProfileHelpId, originalSessionHelpId]);

    await card.getByLabel("Override session options").tap();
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
      expect(box!.height).toBeGreaterThanOrEqual(44);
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
    expect(Math.min(...mobileOptionHeights)).toBeGreaterThanOrEqual(44);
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
    await page.stepNodeByName(card, "Waiting").click();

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

    const childCompletionSelect = card.getByTestId(
      `${waitStep.id}-children-completed-transition-select`,
    );
    await expect(childCompletionSelect).toBeVisible();
    await childCompletionSelect.click();
    await testPage.getByRole("option", { name: "Move to next step" }).click();

    const beforeSave = await apiClient.listWorkflowSteps(workflow.id);
    expect(
      beforeSave.steps.find((step) => step.id === waitStep.id)?.events?.on_children_completed,
    ).toBeUndefined();

    const floatingSave = page.floatingSave;
    await expect(floatingSave).toBeVisible();
    const saveButton = floatingSave.getByRole("button", { name: "Save changes" });
    const saveBox = await saveButton.boundingBox();
    expect(saveBox).not.toBeNull();
    expect(saveBox!.height).toBeGreaterThanOrEqual(44);
    await page.saveChanges();
    const afterSave = await apiClient.listWorkflowSteps(workflow.id);
    expect(
      afterSave.steps.find((step) => step.id === waitStep.id)?.events?.on_children_completed,
    ).toEqual([{ type: "move_to_next" }]);

    const viewportWidth = await testPage.evaluate(() => window.innerWidth);
    const editorControls = [
      card.getByPlaceholder("Step name"),
      childCompletionSelect,
      card.getByRole("button", { name: "Delete", exact: true }),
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

    const card = await page.findWorkflowCard("E2E Workflow");
    const policySelect = await page
      .selectStep(card, seedData.steps[0]!.name, true)
      .then(() => page.stepAgentProfileSelect(card));
    await expect(policySelect).toBeVisible();
    await policySelect.tap();

    const lifecycleNavigation = page.stepProfileSessionLifecycleSelect();
    await expect(lifecycleNavigation).toBeVisible();
    await lifecycleNavigation.tap();
    const stepId = seedData.steps[0]!.id;
    const startOption = testPage.getByTestId(`${stepId}-profile-session-start-new`);
    const endOption = testPage.getByTestId(`${stepId}-profile-session-end-park`);
    await expect(startOption).toBeVisible();
    await expect(endOption).toBeVisible();

    const viewportWidth = await testPage.evaluate(() => window.innerWidth);
    for (const control of [policySelect, startOption, endOption]) {
      const box = await control.boundingBox();
      expect(box).not.toBeNull();
      expect(box!.height).toBeGreaterThanOrEqual(44);
      expect(box!.x).toBeGreaterThanOrEqual(0);
      expect(box!.x + box!.width).toBeLessThanOrEqual(viewportWidth);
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
    const reloadedCard = await page.findWorkflowCard("E2E Workflow");
    await page.selectStep(reloadedCard, seedData.steps[0]!.name, true);
    await expect(page.stepAgentProfileSelect(reloadedCard)).toContainText("New on start");
    await expect(page.stepAgentProfileSelect(reloadedCard)).toContainText("Park on end");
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
    await page.selectStep(card, "Review", true);

    const guidanceHelp = card.getByTestId(`${reviewStep.id}-pull-from-guidance-help`);
    await expect(guidanceHelp).toBeVisible();
    const helpBox = await guidanceHelp.boundingBox();
    expect(helpBox?.width ?? 0).toBeGreaterThanOrEqual(44);
    expect(helpBox?.height ?? 0).toBeGreaterThanOrEqual(44);
    await guidanceHelp.tap();
    const guidanceDrawer = testPage.getByRole("dialog", { name: "More information" });
    await expect(guidanceDrawer).toContainText(
      "No feeder is selected. Direct moves and automatic transitions queue in this destination",
    );
    await expect(guidanceDrawer).toContainText(
      "WIP limits active work, not visibility. Overflow remains on the board until capacity opens",
    );
    await testPage.keyboard.press("Escape");
    await expect(guidanceDrawer).toHaveCount(0);
    await expect(guidanceHelp).toBeFocused();

    await card.getByTestId(`${reviewStep.id}-pull-from-step-select`).tap();
    await testPage.getByRole("option", { name: "Backlog" }).tap();
    await guidanceHelp.tap();
    await expect(guidanceDrawer).toContainText(
      "Optional automatic feeder intake. Destination-queued tasks are admitted first",
    );
    await expect(guidanceDrawer).toContainText(
      "Direct moves and automatic transitions queue in the destination",
    );
    expect(
      await testPage.evaluate(() => document.documentElement.scrollWidth <= window.innerWidth),
    ).toBe(true);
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
    expect(box!.height).toBeGreaterThanOrEqual(44);
    expect(box!.width).toBeGreaterThanOrEqual(44);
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
