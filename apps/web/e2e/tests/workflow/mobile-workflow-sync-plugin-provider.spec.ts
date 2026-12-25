import { test, expect } from "../../fixtures/test-base";
import { WorkflowSettingsPage } from "../../pages/workflow-settings-page";
import { installFixturePlugin, uninstallFixturePlugin } from "../../helpers/plugin-fixture";
import { waitForHttp } from "../../helpers/causal-waits";

// Phone surface of the plugin-contributed sync source: the catalog picker
// offers the provider by touch, the config captures only the Git remote, and
// saving works from the phone dialog.
// @covers AC-INTEGRATIONS-PLUGIN-SYNC-001.1 .2
const REMOTE = "https://bitbucket.example.test/scm/TEAM/denied.git";

test.describe("workflow sync plugin-contributed provider on a phone", () => {
  test.afterEach(async ({ apiClient, seedData }) => {
    await apiClient.rawRequest(
      "DELETE",
      `/api/v1/workflow-sync/config?workspace_id=${encodeURIComponent(seedData.workspaceId)}`,
    );
    await uninstallFixturePlugin(apiClient);
  });

  test("picker, Git remote field, and save work by touch", async ({ testPage, seedData }) => {
    test.setTimeout(180_000);
    const workspaceId = seedData.workspaceId;
    await installFixturePlugin(testPage);

    const page = new WorkflowSettingsPage(testPage);
    await page.goto(workspaceId);
    const providersResponse = waitForHttp(testPage, "GET", /^\/api\/v1\/workflow-sync\/providers$/);
    await testPage.getByTestId("workflow-sync-open").tap();
    await providersResponse;
    const dialog = testPage.getByTestId("workflow-sync-dialog");
    await expect(dialog).toBeVisible();

    const pluginTab = dialog.getByRole("tab", { name: "Bitbucket. Contributed by a plugin" });
    await expect(pluginTab).toBeVisible();
    await pluginTab.tap();

    // The Git remote field replaces the built-in coordinate fields; there is
    // no credential input anywhere in the dialog.
    await expect(dialog.getByText("Git remote URL")).toBeVisible();
    await expect(dialog.locator('input[type="password"]')).toHaveCount(0);
    await expect(dialog.getByTestId("workflow-sync-resolved")).toHaveCount(0);

    await dialog.getByTestId("workflow-sync-url-input").fill(REMOTE);
    const saveResponse = waitForHttp(testPage, "POST", /^\/api\/v1\/workflow-sync\/config$/);
    await dialog.getByTestId("workflow-sync-save").tap();
    expect((await saveResponse).ok()).toBe(true);
    await expect(testPage.getByTestId("workflow-sync-section")).toBeVisible();
    await expect(testPage.getByTestId("workflow-sync-status")).toContainText(REMOTE);
  });
});
