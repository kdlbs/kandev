import { test, expect } from "../../fixtures/test-base";
import { waitForFiniteAnimations } from "../../helpers/pr-capture";
import { assertNoDocumentHorizontalOverflow } from "../../helpers/layout-assertions";
import { waitForLatestSessionDone } from "../../helpers/session";
import { ChangeWorkflowPage } from "../../pages/change-workflow-page";
import { KanbanPage } from "../../pages/kanban-page";
import { seedRemainingStepColors } from "./change-workflow-color-helpers";
import { ThreadActionsPage } from "./threads-task-actions-helpers";
import {
  seedWorkflowAgentOverrideFixture,
  waitForNewWorkflowProfileSession,
  waitForWorkflowMoveLifecycle,
  waitForWorkflowStep,
} from "./task-workflow-agent-overrides-helpers";

test.use({ trace: "retain-on-failure" });

// @covers AC-TASKS-CHANGE-WORKFLOW-001.9
test("shows step colors when selecting a destination on phone", async ({
  testPage,
  apiClient,
  seedData,
  prCapture,
}, testInfo) => {
  const destination = await apiClient.createWorkflow(seedData.workspaceId, "Phone colored steps");
  const analysis = await apiClient.createWorkflowStep(destination.id, "Analysis", 0);
  const implement = await apiClient.createWorkflowStep(destination.id, "Implement", 1);
  for (const [id, color] of [
    [analysis.id, "bg-blue-500"],
    [implement.id, "bg-green-500"],
  ]) {
    expect((await apiClient.rawRequest("PUT", `/api/v1/workflow/steps/${id}`, { color })).ok).toBe(
      true,
    );
  }
  const remainingColors = await seedRemainingStepColors(apiClient, destination.id);
  const other = await apiClient.createWorkflow(seedData.workspaceId, "Phone other destination");
  const incoming = await apiClient.createWorkflowStep(other.id, "Incoming", 0);
  const task = await apiClient.createTask(seedData.workspaceId, "Phone step color task", {
    workflow_id: seedData.workflowId,
    workflow_step_id: seedData.startStepId,
  });
  const kanban = new KanbanPage(testPage);
  await kanban.goto(seedData.workflowId);
  await kanban.taskCard(task.id).getByLabel("More options").tap();
  await testPage.getByTestId("task-context-move-to").tap();
  await testPage.getByTestId("task-context-change-workflow").tap();
  const form = new ChangeWorkflowPage(testPage, true);
  await expect(form.phoneDrawer).toBeVisible();
  await form.chooseWorkflow(destination.id);
  await form.expectStepOptionColor(analysis.id, "var(--color-blue-500)");
  await form.expectStepOptionColor(implement.id, "var(--color-green-500)");
  await assertNoDocumentHorizontalOverflow(testPage, "phone step options");
  await testPage.screenshot({
    path: testInfo.outputPath("phone-step-colors.png"),
    animations: "disabled",
  });
  if (prCapture.capturing) {
    await waitForFiniteAnimations(testPage.locator("body"));
    await prCapture.screenshot("phone-step-colors", {
      caption: "Destination step colors in the phone Change workflow picker",
    });
  }
  // Reviewer-requested coverage of the existing palette and fallback CSS.
  for (const step of remainingColors) {
    await form.expectStepOptionColor(step.id, step.cssColor);
    await form.chooseStep(step.id);
    await form.expectSelectedStepColor(step.cssColor);
  }
  await form.chooseStep(analysis.id);
  await form.expectSelectedStepColor("var(--color-blue-500)");
  await form.expectStepOptionColor(implement.id, "var(--color-green-500)");
  await testPage.getByPlaceholder("Search steps...").fill("Implement");
  await expect(testPage.getByRole("option", { name: "Analysis", exact: true })).toBeHidden();
  await form.chooseStep(implement.id);
  await form.expectSelectedStepColor("var(--color-green-500)");
  const stepTrigger = form.form.getByTestId("change-workflow-step");
  const control = await stepTrigger.boundingBox();
  expect(control?.height).toBeGreaterThanOrEqual(44);
  const drawer = await form.phoneDrawer.boundingBox();
  expect(control!.x).toBeGreaterThanOrEqual(drawer!.x);
  expect(control!.x + control!.width).toBeLessThanOrEqual(drawer!.x + drawer!.width);
  await form.chooseWorkflow(other.id);
  await expect(stepTrigger).toContainText("Select a step");
  await expect(stepTrigger.locator(".rounded-full")).toHaveCount(0);
  await form.chooseStep(incoming.id);
  await form.submit();
  await expect(form.phoneDrawer).toBeHidden();
  await waitForWorkflowStep(apiClient, task.id, incoming.id);
  expect((await apiClient.getTask(task.id)).workflow_id).toBe(other.id);
});

test("changes workflow from phone task actions with task-local agent routing", async ({
  testPage,
  apiClient,
  seedData,
  prCapture,
}, testInfo) => {
  test.setTimeout(180_000);
  await testPage.setViewportSize({ width: 360, height: 640 });
  const fixture = await seedWorkflowAgentOverrideFixture(
    apiClient,
    seedData,
    "Change Workflow Phone",
  );
  const task = await apiClient.createTaskWithAgent(
    seedData.workspaceId,
    "Phone change workflow task",
    fixture.profileA.id,
    {
      description: "/e2e:simple-message",
      workflow_id: seedData.workflowId,
      workflow_step_id: seedData.startStepId,
      repository_ids: [seedData.repositoryId],
      executor_profile_id: seedData.worktreeExecutorProfileId,
    },
  );
  await waitForLatestSessionDone(apiClient, task.id, 1, "phone change workflow source task");
  const originalSessionId = await waitForNewWorkflowProfileSession(
    apiClient,
    task.id,
    fixture.profileA.id,
  );
  const before = await apiClient.getTask(task.id);
  await testPage.goto(`/threads?workspace=${seedData.workspaceId}&taskId=${task.id}`);
  const actions = new ThreadActionsPage(testPage, true);
  await expect(actions.trigger(task.id)).toBeVisible();
  const updateToast = testPage
    .getByTestId("toast-message")
    .filter({ hasText: "Kandev update available" });
  if (await updateToast.isVisible()) {
    await updateToast.getByRole("button", { name: "Dismiss notification" }).tap();
  }
  await actions.expectHeaderActionAlignment(task.id);

  const openChangeForm = async () => {
    await actions.open(task.id);
    await actions.nested("Move to");
    await expect(actions.choice("Different workflow...")).toBeVisible();
    await actions.pick("Different workflow...");
  };
  const chooseDraft = async () => {
    const form = new ChangeWorkflowPage(testPage, true);
    await expect(form.phoneDrawer).toBeVisible();
    await form.chooseWorkflow(fixture.workflow.id);
    await form.chooseStep(fixture.prStep.id);
    await form.chooseProfile(fixture.profileA.id, fixture.profileB.name);
    return form;
  };

  await openChangeForm();
  const form = await chooseDraft();
  await actions.contained(form.phoneDrawer);
  const scroll = form.form.getByTestId("change-workflow-scroll");
  await expect(scroll).toHaveCSS("overflow-y", "auto");
  expect(
    await form.phoneDrawer.evaluate(
      (element) =>
        [element, ...element.querySelectorAll("*")].filter((node) => {
          const style = getComputedStyle(node);
          return /auto|scroll/.test(style.overflowY) && node.scrollHeight > node.clientHeight + 1;
        }).length,
    ),
  ).toBe(1);
  const footer = testPage.getByTestId("change-workflow-submit").locator("xpath=..");
  await expect(footer).toHaveClass(/safe-area-inset-bottom/);

  for (const selector of [
    form.form.getByTestId("change-workflow-destination"),
    form.form.getByTestId("change-workflow-step"),
    form.form.getByTestId(`change-workflow-profile-selector-${fixture.profileA.id}`),
    form.form.getByTestId("change-workflow-submit"),
  ]) {
    await selector.scrollIntoViewIfNeeded();
    const target = await selector.evaluate((element) => {
      const rect = element.getBoundingClientRect();
      return {
        width: rect.width,
        height: rect.height,
        receivesTouch: element.contains(
          document.elementFromPoint(rect.x + rect.width / 2, rect.y + rect.height / 2),
        ),
      };
    });
    expect(target.width).toBeGreaterThanOrEqual(44);
    expect(target.height).toBeGreaterThanOrEqual(44);
    expect(target.receivesTouch).toBe(true);
  }
  await assertNoDocumentHorizontalOverflow(testPage, "phone change workflow form");
  await scroll.evaluate((element) => element.scrollTo({ top: 0 }));
  await testPage.screenshot({ path: testInfo.outputPath("phone-change-workflow-form.png") });
  if (prCapture.capturing) {
    await testPage.evaluate(async () => {
      await Promise.all(
        document
          .getAnimations()
          .filter((animation) => animation.playState === "running")
          .map((animation) => animation.finished.catch(() => undefined)),
      );
    });
    await prCapture.screenshot("phone-change-workflow-form", {
      caption: "Phone Change workflow form with contained scrolling and a fixed submit action.",
    });
  }
  await actions.press(form.form.getByTestId("change-workflow-cancel"));
  await expect(form.phoneDrawer).toBeHidden();
  await expect(actions.trigger(task.id)).toBeFocused();

  await openChangeForm();
  const submitForm = await chooseDraft();
  await submitForm.submit();
  await expect(submitForm.phoneDrawer).toBeHidden();
  await waitForWorkflowStep(apiClient, task.id, fixture.prStep.id);
  await waitForNewWorkflowProfileSession(
    apiClient,
    task.id,
    fixture.profileB.id,
    [originalSessionId],
    { readiness: "launched" },
  );
  await waitForWorkflowMoveLifecycle(apiClient, task.id);
  await expect(actions.column(task.id)).toBeVisible();
  await actions.open(task.id);
  await actions.nested("Move to");
  await actions.nested("Workflow step");
  const currentDestinationStep = testPage.getByTestId(`task-context-step-${fixture.prStep.id}`);
  await expect(currentDestinationStep).toBeVisible();
  await expect(currentDestinationStep).toBeDisabled();
  if (prCapture.capturing) {
    await testPage.evaluate(async () => {
      await Promise.all(
        document
          .getAnimations()
          .filter((animation) => animation.playState === "running")
          .map((animation) => animation.finished.catch(() => undefined)),
      );
    });
    await prCapture.screenshot("phone-task-destination-step", {
      caption:
        "Phone task actions showing the task in its destination workflow step after migration.",
    });
  }

  const changed = await apiClient.getTask(task.id);
  expect(changed).toMatchObject({
    id: before.id,
    title: before.title,
    description: before.description,
    workflow_id: fixture.workflow.id,
    workflow_step_id: fixture.prStep.id,
    repositories: before.repositories,
    workflow_agent_overrides: {
      workflow_id: fixture.workflow.id,
      steps: [
        {
          step_id: fixture.implementStep.id,
          source_profile_id: fixture.profileA.id,
          replacement_profile_id: fixture.profileB.id,
        },
      ],
    },
  });
  const { sessions } = await apiClient.listTaskSessions(task.id);
  expect(sessions.some((session) => session.id === originalSessionId)).toBe(true);
});

// @covers AC-TASKS-CHANGE-WORKFLOW-001.7/.10
for (const theme of ["light", "dark"] as const) {
  test(`shows editable selector fields on phone in ${theme}`, async ({
    testPage,
    apiClient,
    seedData,
  }, testInfo) => {
    test.setTimeout(180_000);
    const fixture = await seedWorkflowAgentOverrideFixture(
      apiClient,
      seedData,
      "Selector affordance with a deliberately long workflow name",
    );
    expect(
      (
        await apiClient.rawRequest("PUT", `/api/v1/workflow/steps/${fixture.analysisStep.id}`, {
          color: "bg-blue-500",
        })
      ).ok,
    ).toBe(true);
    const task = await apiClient.createTask(seedData.workspaceId, "Phone selector field task", {
      workflow_id: seedData.workflowId,
      workflow_step_id: seedData.startStepId,
    });
    await testPage.addInitScript((value) => localStorage.setItem("theme", value), theme);

    const kanban = new KanbanPage(testPage);
    await kanban.goto(seedData.workflowId);
    await expect(testPage.locator("html")).toHaveClass(new RegExp(`(^|\\s)${theme}(\\s|$)`));
    await kanban.taskCard(task.id).getByLabel("More options").tap();
    await testPage.getByTestId("task-context-move-to").tap();
    await testPage.getByTestId("task-context-change-workflow").tap();
    const form = new ChangeWorkflowPage(testPage, true);
    await expect(form.phoneDrawer).toBeVisible();
    await waitForFiniteAnimations(testPage.locator("body"));
    await form.chooseWorkflow(fixture.workflow.id);

    const drawerBox = (await form.phoneDrawer.boundingBox())!;
    const fields = [
      { id: "change-workflow-destination", label: "destination workflow" },
      { id: "change-workflow-step", label: "destination step" },
      {
        id: `change-workflow-profile-selector-${fixture.profileA.id}`,
        label: "replacement profile",
      },
    ];
    for (const field of fields) {
      const trigger = form.selectorField(field.id);
      await trigger.scrollIntoViewIfNeeded();
      const style = await form.readSelectorField(field.id);
      form.expectVisibleSelectorField(style, field.label);
      expect(style.height, `${field.label} phone target height`).toBeGreaterThanOrEqual(44);
      expect(style.width, `${field.label} phone target width`).toBeGreaterThanOrEqual(44);
      expect(style.x, `${field.label} left containment`).toBeGreaterThanOrEqual(drawerBox.x - 1);
      expect(
        style.x + style.width,
        `${field.label} right containment (x=${style.x}, width=${style.width}, drawerRight=${
          drawerBox.x + drawerBox.width
        })`,
      ).toBeLessThanOrEqual(drawerBox.x + drawerBox.width + 1);
    }

    const destination = form.selectorField("change-workflow-destination");
    const selectedLabel = destination.locator(".truncate").first();
    expect(
      await selectedLabel.evaluate((element) => element.scrollWidth > element.clientWidth),
      "a long destination name should truncate inside its field",
    ).toBe(true);
    const chevron = destination.locator("svg").last();
    await expect(chevron).toBeVisible();
    const destinationBox = (await destination.boundingBox())!;
    const chevronBox = (await chevron.boundingBox())!;
    expect(chevronBox.x + chevronBox.width).toBeLessThanOrEqual(
      destinationBox.x + destinationBox.width + 1,
    );

    await form.chooseStep(fixture.analysisStep.id);
    await form.expectSelectedStepColor("var(--color-blue-500)");
    form.expectVisibleSelectorField(
      await form.readSelectorField("change-workflow-step"),
      "selected destination step",
    );

    expect(
      await form.phoneDrawer.evaluate(
        (element) =>
          [element, ...element.querySelectorAll("*")].filter((node) => {
            const style = getComputedStyle(node);
            return /auto|scroll/.test(style.overflowY) && node.scrollHeight > node.clientHeight + 1;
          }).length,
      ),
      "the phone form should own one vertical scroller",
    ).toBe(1);
    await assertNoDocumentHorizontalOverflow(testPage, "phone selector fields");
    await form.form
      .getByTestId("change-workflow-scroll")
      .evaluate((element) => element.scrollTo({ top: 0 }));
    await testPage.screenshot({
      path: testInfo.outputPath(`phone-selector-fields-${theme}.png`),
      animations: "disabled",
    });
    await form.form.getByTestId("change-workflow-cancel").tap();
    await expect(form.phoneDrawer).toBeHidden();
  });
}
