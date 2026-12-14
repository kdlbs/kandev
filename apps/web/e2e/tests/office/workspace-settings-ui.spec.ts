import { test, expect } from "../../fixtures/office-fixture";
import { waitForHttp } from "../../helpers/causal-waits";
import { officeTopbarTitle } from "../../helpers/office-topbar";

test.describe("Workspace settings UI", () => {
  test("groups configuration actions under one Configuration and sync heading", async ({
    testPage,
  }) => {
    await testPage.goto("/office/workspace/settings");

    await expect(
      testPage.getByRole("heading", { name: "Configuration and sync", exact: true }),
    ).toBeVisible();
    await expect(testPage.getByText("Configuration", { exact: true })).toHaveCount(0);
    for (const label of ["Local files", "Repository operations", "Scheduled sync"]) {
      await expect(testPage.getByText(label, { exact: true })).toBeVisible();
    }
    await expect(testPage.getByRole("button", { name: "Export", exact: true })).toBeVisible();
  });

  test("opens routing overrides in a focused desktop dialog", async ({ testPage }) => {
    await testPage.goto("/office/workspace/routing");

    const openOverrides = testPage.getByRole("button", { name: "Open overrides", exact: true });
    await expect(openOverrides).toBeVisible();
    await expect(testPage.getByRole("combobox", { name: "CEO", exact: true })).toHaveCount(0);
    await openOverrides.click();

    const overrides = testPage.getByTestId("routing-overrides-surface");
    await expect(overrides).toBeVisible();
    await expect(
      overrides.getByRole("heading", { name: "Role and event overrides", exact: true }),
    ).toBeVisible();
    await expect(overrides.getByRole("combobox", { name: "CEO", exact: true })).toBeVisible();
    await overrides.getByRole("button", { name: "Close", exact: true }).click();
    await expect(overrides).not.toBeVisible();
  });

  test("renaming the workspace persists and updates the sidebar", async ({
    testPage,
    apiClient,
    officeSeed,
  }) => {
    const renamed = "E2E Workspace Renamed";
    let originalName: string | undefined;
    try {
      await testPage.goto("/office/workspace/settings");
      await expect(officeTopbarTitle(testPage)).toHaveText(/preferences/i, { timeout: 10_000 });
      await expect(testPage.getByText(/danger zone/i)).toBeVisible();
      const nameInput = testPage.getByPlaceholder("Workspace name");
      await expect(nameInput).toBeVisible({ timeout: 10_000 });
      originalName = await nameInput.inputValue();
      await nameInput.fill(renamed);
      const saveBar = testPage.getByTestId("settings-floating-save");
      const saveButton = saveBar.getByRole("button", { name: "Save changes" });
      await expect(saveBar).toBeVisible();

      const workspaceSaved = waitForHttp(
        testPage,
        "PATCH",
        new RegExp(`/api/v1/workspaces/${officeSeed.workspaceId}$`),
      );
      await saveButton.click();
      await workspaceSaved;

      await expect(saveBar).toHaveAttribute("data-status", "saved");
      await expect(testPage.getByTestId("sidebar-workspace-trigger")).toContainText(renamed);

      await testPage.reload();
      await expect(nameInput).toHaveValue(renamed);
    } finally {
      await apiClient.updateWorkspace(officeSeed.workspaceId, {
        name: originalName ?? "E2E Workspace",
      });
    }
  });
});
