import type { Locator } from "@playwright/test";
import { expect, test } from "../../fixtures/test-base";
import { useRegularMode } from "../../helpers/regular-mode";
import { MobileKanbanPage } from "../../pages/mobile-kanban-page";
import { expectTaskDescription } from "../../pages/task-description-editor";

useRegularMode();

const createdWorkflowIds: string[] = [];

test.afterEach(async ({ apiClient }) => {
  await Promise.all(
    createdWorkflowIds.splice(0).map((workflowId) => apiClient.deleteWorkflow(workflowId)),
  );
});

type ControlRect = { x: number; y: number; width: number; height: number; bottom: number };

type MobileCreateLayout = {
  body: ControlRect | null;
  primaryChoices: ControlRect | null;
  repositoryChoice: ControlRect | null;
  workflowChoice: ControlRect | null;
  taskTitle: ControlRect | null;
  agent: ControlRect | null;
  executor: ControlRect | null;
  footer: ControlRect | null;
};

async function readMobileCreateLayout(dialog: Locator): Promise<MobileCreateLayout> {
  return dialog.evaluate((root) => {
    const box = (selector: string): ControlRect | null => {
      const element = root.querySelector<HTMLElement>(selector);
      if (!element) return null;
      const { x, y, width, height, bottom } = element.getBoundingClientRect();
      return { x, y, width, height, bottom };
    };
    return {
      body: box('[data-testid="task-create-form-body"]'),
      primaryChoices: box('[data-testid="task-create-mobile-primary-choices"]'),
      repositoryChoice: box('[data-testid="mobile-repository-manager"]'),
      workflowChoice: box('[data-testid="workflow-selector-trigger"]'),
      taskTitle: box('[data-testid="task-title-input"]'),
      agent: box('[data-testid="agent-profile-selector"]'),
      executor: box('[data-testid="executor-profile-selector"]'),
      footer: box('[data-testid="task-create-dialog-footer"]'),
    };
  });
}

function requireControl(layout: MobileCreateLayout, key: keyof MobileCreateLayout): ControlRect {
  const control = layout[key];
  if (!control) throw new Error(`Missing mobile task creation control: ${key}`);
  return control;
}

function expectPhoneSelectorLayout(layout: MobileCreateLayout) {
  const repository = requireControl(layout, "repositoryChoice");
  const workflow = requireControl(layout, "workflowChoice");
  const agent = requireControl(layout, "agent");
  const footer = requireControl(layout, "footer");

  expect(repository.bottom).toBeLessThanOrEqual(footer.y);
  expect(agent.bottom).toBeLessThanOrEqual(footer.y);
  expect(Math.abs(repository.width - workflow.width)).toBeLessThanOrEqual(8);
  expect(Math.abs(repository.y - workflow.y)).toBeLessThanOrEqual(1);
  expect(agent.width).toBeGreaterThanOrEqual(repository.width * 1.8);
  expect(Math.abs(repository.bottom - agent.y)).toBeLessThanOrEqual(17);
  expect(Math.abs(workflow.bottom - agent.y)).toBeLessThanOrEqual(17);
}

test("keeps Create Task open after hardware-keyboard Escape on mobile", async ({
  testPage,
  prCapture,
}) => {
  const mobile = new MobileKanbanPage(testPage);
  await mobile.goto();
  await mobile.mobileFab.tap();

  const dialog = testPage.getByTestId("create-task-dialog");
  const textarea = dialog.getByTestId("task-description-input");
  await expect(dialog).toHaveAttribute("data-state", "open");
  await textarea.fill("Keep this mobile draft");

  await textarea.press("Escape");

  await expect(dialog).toHaveAttribute("data-state", "open");
  await expectTaskDescription(textarea, "Keep this mobile draft");
  await expect(textarea).toBeFocused();
  await prCapture.screenshot("create-task-dialog-after-escape-mobile", {
    caption: "Create Task stays open with the draft after Escape on mobile.",
  });
});

test("prioritizes the writing area and preserves the draft through mobile Options", async ({
  testPage,
  apiClient,
  seedData,
  prCapture,
}) => {
  await testPage.setViewportSize({ width: 390, height: 812 });
  const alternateWorkflow = await apiClient.createWorkflow(
    seedData.workspaceId,
    "Mobile creation alternate workflow",
    "simple",
  );
  createdWorkflowIds.push(alternateWorkflow.id);
  const mobile = new MobileKanbanPage(testPage);
  await mobile.goto();
  await mobile.mobileFab.tap();

  const dialog = testPage.getByTestId("create-task-dialog");
  const prompt = dialog.getByTestId("task-description-input");
  const options = dialog.getByRole("button", { name: "Options", exact: true });
  await expect(dialog).toHaveAttribute("data-state", "open");
  await expect(dialog.getByText("New task", { exact: true }).first()).toBeVisible();
  await expect(options).toBeVisible();

  // Polled: the dialog may still be scaling up when the prompt first appears.
  await expect
    .poll(async () => (await prompt.boundingBox())?.height)
    .toBeGreaterThanOrEqual((testPage.viewportSize()?.height ?? 0) / 3);
  // The prompt takes the leftover height, so the form needs no scrolling to show the choices.
  await expect
    .poll(() =>
      dialog
        .getByTestId("task-create-form-body")
        .evaluate((element) => element.scrollHeight - element.clientHeight),
    )
    .toBeLessThanOrEqual(1);
  const promptBounds = await prompt.boundingBox();
  await prompt.fill("Keep this description while changing options");
  const primaryChoices = dialog.getByTestId("task-create-mobile-primary-choices");
  const workflowTrigger = dialog.getByTestId("workflow-selector-trigger");
  const agentTrigger = dialog.getByTestId("agent-profile-selector");
  await expect(primaryChoices).toBeVisible();
  await expect(workflowTrigger).toBeVisible();
  await expect(agentTrigger).toBeVisible();
  const layout = await readMobileCreateLayout(dialog);
  await test.info().attach("create-phone-visible-control-geometry", {
    body: JSON.stringify(
      { viewport: testPage.viewportSize(), prompt: promptBounds, ...layout },
      null,
      2,
    ),
    contentType: "application/json",
  });
  // A required task name must be on screen, or Start stays disabled with no visible cause.
  await expect(dialog.getByTestId("task-title-input")).toBeInViewport({ ratio: 1 });
  // The prompt gets the initial space; selectors below it stay reachable by scrolling the form.
  await agentTrigger.scrollIntoViewIfNeeded();
  const scrolledLayout = await readMobileCreateLayout(dialog);
  expectPhoneSelectorLayout(scrolledLayout);
  await expect(agentTrigger).toBeInViewport({ ratio: 1 });
  await expectTaskDescription(prompt, "Keep this description while changing options");
  await prompt.scrollIntoViewIfNeeded();
  await prCapture.screenshot("create-task-phone-writing", {
    caption: "Description-first task creation keeps its Options control visible on a 390px phone.",
  });
  const attachmentName = "mobile-options-context.txt";
  await dialog.locator('input[type="file"]').setInputFiles({
    name: attachmentName,
    mimeType: "text/plain",
    buffer: Buffer.from("Keep this attachment through Options."),
  });
  const contextRow = dialog.getByTestId("composer-context-row");
  await expect(contextRow).toContainText(attachmentName);
  await options.tap();

  const optionsDrawer = testPage.getByTestId("task-create-mobile-options");
  await expect(optionsDrawer).toBeVisible();
  const priority = optionsDrawer.getByTestId("task-create-priority-select");
  await priority.tap();
  await testPage.getByTestId("task-create-priority-option-high").tap();
  await expect(priority).toContainText("High");
  await prCapture.screenshot("create-task-phone-options-saved", {
    caption: "The task Options drawer shows the saved High priority before returning to the draft.",
  });
  await optionsDrawer.getByRole("button", { name: "Done" }).tap();
  await expect(optionsDrawer).toHaveCount(0);
  await expectTaskDescription(prompt, "Keep this description while changing options");
  await expect(contextRow).toContainText(attachmentName);
  await options.tap();
  await expect(testPage.getByTestId("task-create-priority-select")).toContainText("High");
  await testPage
    .getByTestId("task-create-mobile-options")
    .getByRole("button", { name: "Done" })
    .tap();
  await prCapture.screenshot("create-task-phone-options-return", {
    caption: "Task creation returns from Options with the description and attachment retained.",
  });
});

test("closes prompt autocomplete and keeps focus after hardware-keyboard Escape on mobile", async ({
  testPage,
}) => {
  const mobile = new MobileKanbanPage(testPage);
  await mobile.goto();
  await mobile.mobileFab.tap();

  const dialog = testPage.getByTestId("create-task-dialog");
  const textarea = dialog.getByTestId("task-description-input");
  const menuTitle = testPage.getByText(/Mention tasks, files, prompts/i);
  await textarea.pressSequentially("@");
  await expect(menuTitle).toBeVisible();

  await testPage.keyboard.press("Escape");

  await expect(menuTitle).toHaveCount(0);
  await expect(dialog).toHaveAttribute("data-state", "open");
  await expect(textarea).toBeFocused();
  await textarea.pressSequentially("continued");
  await expectTaskDescription(textarea, "@continued");
});
