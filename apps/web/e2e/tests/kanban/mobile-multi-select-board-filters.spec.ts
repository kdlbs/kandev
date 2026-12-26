import { expect, test } from "../../fixtures/test-base";
import { expandDisplaySettingsGroup } from "../../helpers/display-settings";

test.describe("Mobile multi-select workflow filters", () => {
  test.afterEach(async ({ apiClient, seedData }) => {
    await apiClient.saveUserSettings({
      workspace_id: seedData.workspaceId,
      workflow_filter_id: "",
    });
  });

  test("selects two workflows in the Threads display options sheet and persists them", async ({
    testPage,
    apiClient,
    seedData,
  }) => {
    const second = await apiClient.createWorkflow(seedData.workspaceId, "Mobile Second");
    // The phone Board uses its navigator; the multi-select lives on Threads.
    await testPage.goto("/threads");
    await testPage.getByTestId("mobile-topbar-page-context").tap();
    await testPage.getByTestId("mobile-home-menu-card").waitFor({ state: "visible" });
    await expandDisplaySettingsGroup(testPage, "filters", "mobile");

    const prefix = "mobile-display-workflow-filter";
    await expect(testPage.getByTestId(`${prefix}-option-${seedData.workflowId}`)).toBeChecked();
    await testPage.getByTestId(`${prefix}-option-${second.id}`).tap();
    await expect(testPage.getByTestId(`${prefix}-option-${second.id}`)).toBeChecked();
    await expect
      .poll(async () => {
        const { settings } = await apiClient.getUserSettings();
        return [...((settings.workflow_filter_ids as string[] | undefined) ?? [])].sort();
      })
      .toEqual([seedData.workflowId, second.id].sort());
  });
});
