import { expect, test } from "../../fixtures/test-base";
import { expandDisplaySettingsGroup } from "../../helpers/display-settings";

async function openFilters(page: import("@playwright/test").Page) {
  await page.getByTestId("task-listing-filter-button").click();
  await expect(page.getByTestId("task-listing-filter-content")).toBeVisible();
  await expandDisplaySettingsGroup(page, "filters");
}

test.describe("Multi-select workflow filters", () => {
  test.afterEach(async ({ apiClient, seedData }) => {
    await apiClient.saveUserSettings({
      workspace_id: seedData.workspaceId,
      workflow_filter_id: "",
      repository_ids: [],
    });
  });

  test("selects two workflows, shows their lanes, persists and resets with All", async ({
    testPage,
    apiClient,
    seedData,
  }) => {
    const second = await apiClient.createWorkflow(seedData.workspaceId, "Second Board");
    const third = await apiClient.createWorkflow(seedData.workspaceId, "Third Board");
    await testPage.goto("/");
    await openFilters(testPage);

    const prefix = "display-workflow-filter";
    // The e2e fixture starts with the seed workflow as the sole selection.
    await expect(testPage.getByTestId(`${prefix}-option-${seedData.workflowId}`)).toBeChecked();
    await testPage.getByTestId(`${prefix}-option-${second.id}`).click();

    await expect(testPage.getByTestId(`workflow-lane-${seedData.workflowId}`)).toBeVisible();
    await expect(testPage.getByTestId(`workflow-lane-${second.id}`)).toBeVisible();
    await expect(testPage.getByTestId(`workflow-lane-${third.id}`)).toHaveCount(0);

    await expect
      .poll(async () => {
        const { settings } = await apiClient.getUserSettings();
        return [...((settings.workflow_filter_ids as string[] | undefined) ?? [])].sort();
      })
      .toEqual([seedData.workflowId, second.id].sort());

    await testPage.reload();
    await openFilters(testPage);
    await expect(testPage.getByTestId(`${prefix}-option-${second.id}`)).toBeChecked();
    await expect(testPage.getByTestId(`workflow-lane-${third.id}`)).toHaveCount(0);

    await testPage.getByTestId(`${prefix}-all`).click();
    await expect(testPage.getByTestId(`${prefix}-all`)).toBeChecked();
    await expect(testPage.getByTestId(`${prefix}-option-${second.id}`)).not.toBeChecked();
    await expect
      .poll(async () => {
        const { settings } = await apiClient.getUserSettings();
        return (settings.workflow_filter_ids as string[] | undefined) ?? [];
      })
      .toEqual([]);
  });

  test("a legacy single workflow value reads back as a one-element selection", async ({
    testPage,
    apiClient,
    seedData,
  }) => {
    const second = await apiClient.createWorkflow(seedData.workspaceId, "Legacy Board");
    await apiClient.saveUserSettings({
      workspace_id: seedData.workspaceId,
      workflow_filter_id: second.id,
    });
    await testPage.goto("/");
    await openFilters(testPage);
    await expect(testPage.getByTestId(`display-workflow-filter-option-${second.id}`)).toBeChecked();
    await expect(
      testPage.getByTestId(`display-workflow-filter-option-${seedData.workflowId}`),
    ).not.toBeChecked();
  });

  test("a toggle with a route workflowId override ends the override and shows both workflows", async ({
    testPage,
    apiClient,
    seedData,
  }) => {
    const second = await apiClient.createWorkflow(seedData.workspaceId, "Override Board");
    await apiClient.saveUserSettings({
      workspace_id: seedData.workspaceId,
      workflow_filter_ids: [],
    });
    await testPage.goto(`/?workflowId=${seedData.workflowId}`);
    await expect(testPage.getByTestId(`workflow-lane-${second.id}`)).toHaveCount(0);
    await openFilters(testPage);
    await testPage.getByTestId(`display-workflow-filter-option-${second.id}`).click();

    await expect(testPage.getByTestId(`workflow-lane-${seedData.workflowId}`)).toBeVisible();
    await expect(testPage.getByTestId(`workflow-lane-${second.id}`)).toBeVisible();
    await expect(testPage).not.toHaveURL(/workflowId=/);
  });

  test("a repository selection persists and the All row resets it", async ({
    testPage,
    apiClient,
    seedData,
  }) => {
    await testPage.goto("/");
    await openFilters(testPage);
    const option = testPage.getByTestId(
      `display-repository-filter-option-${seedData.repositoryId}`,
    );
    await option.click();
    await expect
      .poll(async () => {
        const { settings } = await apiClient.getUserSettings();
        return (settings.repository_ids as string[] | undefined) ?? [];
      })
      .toEqual([seedData.repositoryId]);
    await testPage.reload();
    await openFilters(testPage);
    await expect(option).toBeChecked();
    await testPage.getByTestId("display-repository-filter-all").click();
    await expect
      .poll(async () => {
        const { settings } = await apiClient.getUserSettings();
        return (settings.repository_ids as string[] | undefined) ?? [];
      })
      .toEqual([]);
  });
});
