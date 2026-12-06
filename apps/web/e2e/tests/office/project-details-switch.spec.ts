import { test, expect } from "../../fixtures/office-fixture";
import { officeTopbarTitle } from "../../helpers/office-topbar";

test("sidebar project switches show the selected project's details and discard its previous draft", async ({
  apiClient,
  officeSeed,
  testPage,
}) => {
  const first = { name: "Orchard Survey", description: "Map the orchard paths." };
  const second = { name: "Harbor Survey", description: "Map the harbor approaches." };

  async function createProject(project: typeof first) {
    const response = await apiClient.rawRequest(
      "POST",
      `/api/v1/office/workspaces/${officeSeed.workspaceId}/projects`,
      project,
    );
    expect(response.ok).toBe(true);
    const body = (await response.json()) as { project?: { id: string }; id?: string };
    return body.project?.id ?? body.id;
  }

  const firstId = await createProject(first);
  const secondId = await createProject(second);
  await testPage.goto(`/office/projects/${firstId}`);

  const name = testPage.locator("input").and(testPage.getByRole("textbox"));
  const description = testPage.getByPlaceholder("Add a description...");
  const save = testPage.getByRole("button", { name: "Save", exact: true });

  await expect(name).toHaveValue(first.name);
  await expect(description).toHaveValue(first.description);
  await name.fill("Unsubmitted orchard name");
  await description.fill("Unsubmitted orchard description");
  await expect(save).toBeVisible();

  await testPage.getByRole("button", { name: /^Harbor Survey\b/ }).click();
  await expect(testPage).toHaveURL(new RegExp(`/office/projects/${secondId}$`));
  await expect(officeTopbarTitle(testPage)).toHaveText(second.name);
  await expect(name).toHaveValue(second.name);
  await expect(description).toHaveValue(second.description);
  await expect(save).toBeHidden();

  await testPage.getByRole("button", { name: /^Orchard Survey\b/ }).click();
  await expect(testPage).toHaveURL(new RegExp(`/office/projects/${firstId}$`));
  await expect(name).toHaveValue(first.name);
  await expect(description).toHaveValue(first.description);
  await expect(save).toBeHidden();
});
