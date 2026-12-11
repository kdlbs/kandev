import { test } from "../../fixtures/test-base";
import { useRegularMode } from "../../helpers/regular-mode";
import { MobileKanbanPage } from "../../pages/mobile-kanban-page";
import { expectOversizedAttachmentWarning } from "./create-task-attachment-warning-helpers";

useRegularMode();

// @covers AC-UI-TOAST-INTERACTION-001.8
test("warns when a pasted image is too large for a new task on a phone", async ({
  testPage,
  prCapture,
}) => {
  const mobile = new MobileKanbanPage(testPage);
  await mobile.goto();
  await mobile.mobileFab.tap();
  await expectOversizedAttachmentWarning(testPage.getByTestId("create-task-dialog"));
  await prCapture.screenshot("phone-inline-attachment-warning", {
    caption: "Start Task shows the attachment rejection beside the phone prompt.",
  });
});
