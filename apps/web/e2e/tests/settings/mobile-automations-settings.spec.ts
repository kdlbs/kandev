import { test, expect } from "../../fixtures/test-base";
import { waitForFiniteAnimations } from "../../helpers/animations";
import { assertNoDocumentHorizontalOverflow } from "../../helpers/layout-assertions";

test.describe("Automation deletion confirmation on mobile", () => {
  test("keeps cancellation safe and confirms deletion from the editor", async ({
    testPage,
    seedData,
    apiClient,
    prCapture,
  }) => {
    const automation = await apiClient.seedAutomation({
      workspaceId: seedData.workspaceId,
      name: "Mobile Delete Automation",
      workflowId: seedData.workflowId,
      workflowStepId: seedData.startStepId,
    });

    await testPage.setViewportSize({ width: 320, height: 760 });
    await testPage.goto(`/settings/workspaces/${seedData.workspaceId}/automations`);
    const row = testPage.getByTestId(`automation-row-${automation.id}`);
    const toggle = row.getByRole("switch");
    await expect(toggle).toBeChecked();
    await toggle.tap();
    await expect(toggle).not.toBeChecked();
    await row.getByRole("button", { name: "More actions" }).tap();
    const remove = testPage.getByTestId(`automation-delete-button-${automation.id}`);
    await expect(remove).toBeVisible();
    await expect(testPage.getByText("Trigger manually", { exact: true })).toHaveCount(0);
    await remove.tap();
    const prompt = testPage.getByTestId("automation-delete-confirm-dialog");
    await expect(prompt).toContainText(automation.name);
    await prompt.getByRole("button", { name: "Cancel" }).tap();
    await expect(prompt).toBeHidden();
    await toggle.tap();
    await expect(toggle).toBeChecked();
    const edit = row.getByRole("button", { name: /Mobile Delete Automation/ });
    const box = (await edit.boundingBox())!;
    await edit.tap({ position: { x: box.width - 2, y: box.height / 2 } });
    await expect(testPage).toHaveURL(new RegExp(`/automations/${automation.id}$`));
    await expect(testPage.getByTestId("automation-editor")).toBeVisible({ timeout: 15_000 });

    await testPage.getByTestId("topbar-crumb-overflow").tap();
    await testPage.getByRole("menuitem", { name: "Automations", exact: true }).tap();
    await expect(row).toBeVisible();
    await expect(toggle).toBeChecked();
    await edit.tap();
    await testPage.setViewportSize({ width: 1280, height: 760 });
    await expect(
      testPage
        .locator('[data-slot="breadcrumb"]')
        .getByRole("link", { name: "Automations", exact: true }),
    ).toBeVisible();
    await testPage.setViewportSize({ width: 320, height: 760 });

    const deleteButton = testPage.getByTestId("automation-delete-button");
    await deleteButton.tap();

    const confirmation = testPage.getByTestId("automation-delete-confirm-dialog");
    await expect(confirmation).toBeVisible();
    await waitForFiniteAnimations(confirmation);
    await expect(confirmation).toContainText(
      "This will permanently delete Mobile Delete Automation. This action cannot be undone.",
    );
    await expect(testPage.getByRole("alertdialog")).toHaveCount(1);

    const viewport = testPage.viewportSize();
    const dialogBox = await confirmation.boundingBox();
    expect(viewport).not.toBeNull();
    expect(dialogBox).not.toBeNull();
    expect(dialogBox!.x).toBeGreaterThanOrEqual(0);
    expect(dialogBox!.x + dialogBox!.width).toBeLessThanOrEqual(viewport!.width);
    expect(dialogBox!.y).toBeGreaterThanOrEqual(0);
    expect(dialogBox!.y + dialogBox!.height).toBeLessThanOrEqual(viewport!.height);

    for (const label of ["Cancel", "Delete"]) {
      const action = confirmation.getByRole("button", { name: label, exact: true });
      await expect(action).toBeVisible();
      const box = await action.boundingBox();
      expect(box).not.toBeNull();
      expect(box!.height).toBeGreaterThanOrEqual(44);
    }
    await assertNoDocumentHorizontalOverflow(testPage, "mobile automation deletion confirmation");
    await prCapture.screenshot("automation-delete-confirmation-mobile", {
      caption: "Mobile automation deletion confirmation",
    });

    await confirmation.getByRole("button", { name: "Cancel", exact: true }).tap();
    await expect(confirmation).not.toBeVisible();
    await expect(deleteButton).toBeVisible();

    await deleteButton.tap();
    await testPage
      .getByTestId("automation-delete-confirm-dialog")
      .getByTestId("automation-delete-confirm")
      .tap();

    await expect(testPage).toHaveURL(/\/settings\/workspaces\/[^/]+\/automations$/, {
      timeout: 15_000,
    });
    await expect(testPage.getByText("Mobile Delete Automation")).not.toBeVisible({
      timeout: 10_000,
    });
  });
  test("keeps retry controls usable on a phone", async ({ testPage, seedData, apiClient }) => {
    const automation = await apiClient.seedAutomation({
      workspaceId: seedData.workspaceId,
      name: "Mobile Retry Settings",
      workflowId: seedData.workflowId,
      workflowStepId: seedData.startStepId,
    });

    await testPage.goto(
      `/settings/workspaces/${seedData.workspaceId}/automations/${automation.id}`,
    );
    await expect(testPage.getByTestId("automation-editor")).toBeVisible({ timeout: 15_000 });

    const retryModes = testPage.getByRole("radiogroup", { name: "Automatic retries", exact: true });
    await expect(retryModes).toBeVisible();
    const finite = retryModes.getByRole("radio", { name: "Fixed number of times" });
    await finite.tap();
    await expect(finite).toBeChecked();
    // Phones stack the retry modes full width with touch-sized targets.
    const finiteBox = await finite.boundingBox();
    expect(finiteBox).not.toBeNull();
    expect(finiteBox!.height).toBeGreaterThanOrEqual(44);
    const modesBox = await testPage.getByTestId("automation-retry-modes").boundingBox();
    expect(modesBox).not.toBeNull();
    expect(finiteBox!.width).toBeGreaterThanOrEqual(modesBox!.width - 8);
    await testPage.locator("#automation-retry-max").fill("2");
    await testPage.getByRole("radio", { name: "Managed conversation" }).tap();
    await expect(testPage.locator("#automation-retry-finite")).toHaveCount(0);
    await testPage.getByRole("radio", { name: "Normal task" }).tap();
    await expect(testPage.getByRole("radio", { name: "Don't retry" })).toBeChecked();
    await assertNoDocumentHorizontalOverflow(testPage, "mobile managed retry settings");
  });
});
