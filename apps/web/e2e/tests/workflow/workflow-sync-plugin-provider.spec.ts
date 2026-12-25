import { test, expect } from "../../fixtures/test-base";
import { WorkflowSettingsPage } from "../../pages/workflow-settings-page";
import { installFixturePlugin, uninstallFixturePlugin } from "../../helpers/plugin-fixture";
import { waitForHttp } from "../../helpers/causal-waits";

// A plugin-contributed sync source appears in the catalog picker marked as
// plugin-contributed, captures only the Git remote (the workspace's provider
// connection supplies the credential), and a sync without a usable connection
// records an actionable failure instead of killing the poller.
//
// The fixture plugin contributes the "fixture-source-control" provider and
// resolves credentials only for its exact repository scope, so this remote
// exercises the rejected-credential path without network access.
// @covers AC-INTEGRATIONS-PLUGIN-SYNC-001.1 .2 .5
const REMOTE = "https://bitbucket.example.test/scm/TEAM/denied.git";

test.describe("workflow sync plugin-contributed provider", () => {
  test.afterEach(async ({ apiClient, seedData }) => {
    await apiClient.rawRequest(
      "DELETE",
      `/api/v1/workflow-sync/config?workspace_id=${encodeURIComponent(seedData.workspaceId)}`,
    );
    await uninstallFixturePlugin(apiClient);
  });

  test("picker offers the plugin provider and a connection-less sync fails actionably", async ({
    testPage,
    apiClient,
    seedData,
  }) => {
    test.setTimeout(180_000);
    const workspaceId = seedData.workspaceId;
    await installFixturePlugin(testPage);

    const page = new WorkflowSettingsPage(testPage);
    await page.goto(workspaceId);
    const providersResponse = waitForHttp(testPage, "GET", /^\/api\/v1\/workflow-sync\/providers$/);
    await testPage.getByTestId("workflow-sync-open").click();
    await providersResponse;
    const dialog = testPage.getByTestId("workflow-sync-dialog");
    await expect(dialog).toBeVisible();

    // The catalog picker lists the plugin-contributed provider next to the
    // built-ins, marked as plugin-contributed.
    const pluginTab = dialog.getByRole("tab", { name: "Bitbucket. Contributed by a plugin" });
    await expect(pluginTab).toBeVisible();
    await expect(dialog.getByRole("tab", { name: "GitHub" })).toBeVisible();
    await expect(dialog.getByRole("tab", { name: "GitLab" })).toBeVisible();

    await pluginTab.click();

    // The plugin source captures the Git remote only: no credential field,
    // and the built-in owner/repo coordinate fields are gone.
    await expect(dialog.getByText("Git remote URL")).toBeVisible();
    await expect(
      dialog.getByText(
        "Paste the repository's Git HTTPS URL. Sync uses the workspace's provider connection.",
      ),
    ).toBeVisible();
    await expect(dialog.locator('input[type="password"]')).toHaveCount(0);
    await expect(dialog.getByTestId("workflow-sync-resolved")).toHaveCount(0);

    await dialog.getByTestId("workflow-sync-url-input").fill(REMOTE);
    const saveResponse = waitForHttp(testPage, "POST", /^\/api\/v1\/workflow-sync\/config$/);
    await dialog.getByTestId("workflow-sync-save").click();
    expect((await saveResponse).ok()).toBe(true);
    await expect(testPage.getByTestId("workflow-sync-section")).toBeVisible();

    // The saved config addresses the repository by Git remote only.
    const configured = await apiClient.rawRequest(
      "GET",
      `/api/v1/workflow-sync/config?workspace_id=${encodeURIComponent(workspaceId)}`,
    );
    expect(configured.ok).toBe(true);
    const config = await configured.json();
    expect(config.provider).toBe("fixture-source-control");
    expect(config.git_remote).toBe(REMOTE);

    // The status card names the Git remote as the sync source.
    const status = testPage.getByTestId("workflow-sync-status");
    await expect(status).toContainText(REMOTE);

    // Sync fails actionably: the contributing plugin has no connection for
    // this repository, and the failure is recorded on the config.
    const response = waitForHttp(testPage, "POST", /^\/api\/v1\/workflow-sync\/sync$/);
    await status.getByTestId("workflow-sync-now").click();
    const res = await response;
    expect(res.ok()).toBe(true);
    const body = await res.json();
    expect(body.error).toMatch(/provider connection is not configured/i);

    await expect(status).toHaveAttribute("data-state", "failed");
    await expect(status).toContainText(/provider connection is not configured/i);

    // The failure survives a reload: it is persisted on the config row.
    await testPage.reload();
    await expect(testPage.getByTestId("workflow-sync-status")).toContainText(
      /provider connection is not configured/i,
    );
  });
});
