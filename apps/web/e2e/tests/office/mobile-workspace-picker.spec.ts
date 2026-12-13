import { test, expect } from "../../fixtures/office-fixture";

test.describe("Office mobile workspace picker", () => {
  let createdWorkspace: { id: string; name: string } | undefined;

  test.afterEach(async ({ apiClient }) => {
    if (createdWorkspace)
      await apiClient.deleteWorkspace(createdWorkspace.id, createdWorkspace.name);
    createdWorkspace = undefined;
  });

  test("opens and submits the Kanban workspace form from phone navigation", async ({
    testPage,
    officeSeed: _,
  }) => {
    const workspaceName = `Phone created workspace ${Date.now()}`;

    await testPage.goto("/office");
    await expect(testPage.getByText("Agents Enabled")).toBeVisible({ timeout: 10_000 });

    await testPage.getByTestId("app-nav-trigger").tap();
    const sheet = testPage.getByTestId("app-nav-sheet");
    await expect(sheet).toBeVisible();
    await sheet.getByTestId("mobile-workspace-trigger").tap();
    await testPage.getByRole("menuitem", { name: "New kanban workspace" }).tap();

    await expect(sheet).not.toBeVisible();
    await expect(testPage).toHaveURL(/\/settings\/workspaces$/, { timeout: 10_000 });
    const nameField = testPage.getByLabel("Workspace Name", { exact: true });
    await expect(nameField).toBeVisible({ timeout: 10_000 });

    await nameField.fill(workspaceName);
    const workspaceResponse = testPage.waitForResponse(
      (response) =>
        response.url().endsWith("/api/v1/workspaces") && response.request().method() === "POST",
    );
    await testPage
      .locator("form")
      .filter({ has: nameField })
      .getByRole("button", { name: "Add Workspace", exact: true })
      .tap();
    const response = await workspaceResponse;
    expect(response.status()).toBe(200);
    createdWorkspace = await response.json();

    await expect(nameField).toHaveCount(0);
    const workspaceCard = testPage
      .getByTestId("workspace-list-item")
      .filter({ has: testPage.getByRole("heading", { name: workspaceName, exact: true }) });
    await expect(workspaceCard).toBeVisible();

    await testPage.reload();
    await expect(nameField).toHaveCount(0);
    await expect(workspaceCard).toBeVisible();
  });
});
