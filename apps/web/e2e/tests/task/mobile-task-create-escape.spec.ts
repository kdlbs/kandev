import { expect, test } from "../../fixtures/test-base";
import { useRegularMode } from "../../helpers/regular-mode";
import { MobileKanbanPage } from "../../pages/mobile-kanban-page";
import { expectTaskDescription } from "../../pages/task-description-editor";

useRegularMode();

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
}) => {
  await testPage.setViewportSize({ width: 390, height: 812 });
  const mobile = new MobileKanbanPage(testPage);
  await mobile.goto();
  await mobile.mobileFab.tap();

  const dialog = testPage.getByTestId("create-task-dialog");
  const prompt = dialog.getByTestId("task-description-input");
  const options = dialog.getByRole("button", { name: "Options" });
  await expect(dialog).toHaveAttribute("data-state", "open");
  await expect(dialog.getByText("New task", { exact: true }).first()).toBeVisible();
  await expect(options).toBeVisible();

  const promptBounds = await prompt.boundingBox();
  expect(promptBounds).not.toBeNull();
  expect(promptBounds!.height).toBeGreaterThanOrEqual(
    (testPage.viewportSize()?.height ?? 0) / 2 - 2,
  );
  await prompt.fill("Keep this description while changing options");
  await options.tap();

  const optionsDrawer = testPage.getByTestId("task-create-mobile-options");
  await expect(optionsDrawer).toBeVisible();
  await expect(optionsDrawer.getByTestId("task-create-priority-select")).toBeVisible();
  await optionsDrawer.getByRole("button", { name: "Done" }).tap();
  await expect(optionsDrawer).toHaveCount(0);
  await expectTaskDescription(prompt, "Keep this description while changing options");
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
