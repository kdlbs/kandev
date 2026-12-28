import { expect, test } from "../../fixtures/test-base";
import { openPhoneList } from "./mobile-list-helpers";

test("keeps the task draft full screen while rotating between phone layouts", async ({
  testPage,
  prCapture,
}) => {
  await testPage.emulateMedia({ colorScheme: "dark" });
  await openPhoneList(testPage);
  await testPage.setViewportSize({ width: 390, height: 844 });
  await testPage.getByTestId("mobile-fab").tap();

  const dialog = testPage.getByTestId("create-task-dialog");
  const title = dialog.getByTestId("task-title-input");
  const description = dialog.getByTestId("task-description-input");
  await expect(dialog).toBeVisible();
  const plan = dialog.getByRole("button", { name: "Start Plan Mode", exact: true });
  await expect(plan).toHaveCSS("border-left-color", "rgba(0, 0, 0, 0)");
  await expect(plan).toHaveCSS("border-right-color", "rgba(0, 0, 0, 0)");
  await prCapture.screenshot("task-create-plan-action-phone", {
    caption: "Start Plan Mode has one continuous button face.",
  });
  await title.fill("Rotate a task draft");
  await description.fill("Keep this description while the phone rotates.");
  const options = dialog.getByRole("button", { name: "Options", exact: true });
  const header = dialog.locator('[data-slot="dialog-header"]');
  await expect(options).toBeVisible();

  for (const viewport of [
    { width: 320, height: 740 },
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
    const start = dialog.getByTestId("submit-start-agent");
    await expect(start).toHaveCSS("border-left-color", "rgba(0, 0, 0, 0)");
    await expect(start).toHaveCSS("border-right-color", "rgba(0, 0, 0, 0)");
    expect(
      await start.evaluate((button) => parseFloat(getComputedStyle(button).borderTopRightRadius)),
    ).toBeGreaterThan(0);
    const headerBox = (await header.boundingBox())!;
    const optionsBox = (await options.boundingBox())!;
    const optionsFace = (await options.locator(":scope > span").boundingBox())!;
    expect(optionsBox.height).toBeGreaterThanOrEqual(44);
    expect(optionsFace.y - headerBox.y).toBeGreaterThanOrEqual(6);
    expect(
      headerBox.y + headerBox.height - optionsFace.y - optionsFace.height,
    ).toBeGreaterThanOrEqual(6);
    await prCapture.screenshot(`task-create-${viewport.width}x${viewport.height}`, {
      caption: `Task creation draft fills the ${viewport.width} by ${viewport.height} phone viewport.`,
    });
  }
});
