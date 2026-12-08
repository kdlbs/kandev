import { expect, test } from "../../fixtures/office-fixture";

test.describe("Office task update permission on mobile", () => {
  test("selects and saves the task update level with touch-sized options", async ({
    testPage,
    officeApi,
    officeSeed,
  }) => {
    test.setTimeout(60_000);
    const path = `/office/agents/${officeSeed.agentId}/permissions`;
    const control = testPage.getByRole("combobox", { name: "Update tasks" });
    const save = testPage.getByRole("button", { name: "Save Permissions" });

    const chooseAndSave = async (label: string) => {
      await control.tap();
      await testPage.getByRole("option", { name: label, exact: true }).tap();
      await save.tap();
      await expect(save).toBeHidden();
    };

    try {
      await testPage.goto(path);
      await expect(control).toBeVisible();
      await control.tap();
      const options = testPage.getByRole("option");
      await expect(options).toHaveCount(3);
      await expect
        .poll(async () => (await options.first().boundingBox())?.height ?? 0)
        .toBeGreaterThanOrEqual(44);
      for (let index = 0; index < 3; index += 1) {
        const box = await options.nth(index).boundingBox();
        expect(box, `option ${index} should have a touch target`).not.toBeNull();
        expect(box!.height).toBeGreaterThanOrEqual(44);
      }

      await testPage.getByRole("option", { name: "Status and properties", exact: true }).tap();
      await save.tap();
      await expect(save).toBeHidden();
      await testPage.goto(path);
      await expect(control).toHaveText("Status and properties");
      const stored = await officeApi.getAgent(officeSeed.agentId);
      expect(JSON.parse(stored.permissions as string)).toMatchObject({ can_update_tasks: true });
    } finally {
      await testPage.goto(path);
      if ((await control.textContent()) !== "Status only") {
        await chooseAndSave("Status only");
      }
    }
  });
});
