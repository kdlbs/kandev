import { expect, test } from "../../fixtures/test-base";
import { openPhoneList } from "./mobile-list-helpers";

test("keeps the task draft full screen while rotating between phone layouts", async ({
  testPage,
  prCapture,
}) => {
  await openPhoneList(testPage);
  await testPage.setViewportSize({ width: 390, height: 844 });
  await testPage.getByTestId("mobile-fab").tap();

  const dialog = testPage.getByTestId("create-task-dialog");
  const title = dialog.getByTestId("task-title-input");
  const description = dialog.getByTestId("task-description-input");
  await expect(dialog).toBeVisible();
  await title.fill("Rotate a task draft");
  await description.fill("Keep this description while the phone rotates.");
  await expect(dialog.getByRole("button", { name: "Options", exact: true })).toBeVisible();

  for (const viewport of [
    { width: 390, height: 844 },
    { width: 951, height: 669 },
    { width: 844, height: 390 },
  ]) {
    await testPage.setViewportSize(viewport);
    await expect
      .poll(async () => {
        const box = await dialog.boundingBox();
        if (!box) return null;
        return {
          x: Math.round(box.x),
          y: Math.round(box.y),
          width: Math.round(box.width),
          height: Math.round(box.height),
        };
      })
      .toEqual({ x: 0, y: 0, width: viewport.width, height: viewport.height });
    await expect(title).toHaveValue("Rotate a task draft");
    await expect(description).toContainText("Keep this description while the phone rotates.");
    await prCapture.screenshot(`task-create-${viewport.width}x${viewport.height}`, {
      caption: `Task creation draft fills the ${viewport.width} by ${viewport.height} phone viewport.`,
    });
  }
});
