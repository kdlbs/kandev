import { test } from "../../fixtures/test-base";
import { useRegularMode } from "../../helpers/regular-mode";
import { KanbanPage } from "../../pages/kanban-page";
import { expectOversizedAttachmentWarning } from "./create-task-attachment-warning-helpers";

useRegularMode();

// @covers AC-UI-TOAST-INTERACTION-001.8
test("warns when a pasted image is too large for a new task", async ({ testPage, prCapture }) => {
  const kanban = new KanbanPage(testPage);
  await kanban.goto();
  await kanban.createTaskButton.first().click();
  await expectOversizedAttachmentWarning(testPage.getByTestId("create-task-dialog"));
  await prCapture.screenshot("desktop-inline-attachment-warning", {
    caption: "Start Task shows the attachment rejection beside the desktop prompt.",
  });
});
