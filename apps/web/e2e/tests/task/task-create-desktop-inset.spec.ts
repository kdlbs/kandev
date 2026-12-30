import { expect, test } from "../../fixtures/test-base";
import { openCreateTaskDialog } from "../../helpers/create-task-dialog";

test("keeps desktop task creation centered at 900px", async ({ testPage, prCapture }) => {
  await testPage.setViewportSize({ width: 1280, height: 840 });
  await testPage.goto("/tasks");
  await openCreateTaskDialog(testPage);

  const dialog = testPage.getByTestId("create-task-dialog");
  await expect(dialog).toBeVisible();
  const box = await dialog.boundingBox();
  expect(box).not.toBeNull();
  if (!box) return;
  expect(Math.abs(box.width - 900)).toBeLessThanOrEqual(4);
  expect(Math.abs(box.x - (1280 - box.width) / 2)).toBeLessThanOrEqual(1);
  expect(box.height).toBeLessThanOrEqual(840 * 0.85 + 1);
  await prCapture.screenshot("task-create-desktop-inset", {
    caption: "Desktop task creation retains its centered 900px dialog.",
  });
});
