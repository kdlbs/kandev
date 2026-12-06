import { test, expect } from "../../fixtures/office-fixture";
import type { ApiClient } from "../../helpers/api-client";
import { waitForHttp, watchWs } from "../../helpers/causal-waits";
import { officeTopbarTitle } from "../../helpers/office-topbar";

const first = { name: "Orchard Survey", description: "Map the orchard paths." };
const second = { name: "Harbor Survey", description: "Map the harbor approaches." };

async function createProject(apiClient: ApiClient, workspaceId: string, project: typeof first) {
  const response = await apiClient.rawRequest(
    "POST",
    `/api/v1/office/workspaces/${workspaceId}/projects`,
    project,
  );
  expect(response.ok).toBe(true);
  const body = (await response.json()) as { project?: { id: string }; id?: string };
  return body.project?.id ?? body.id;
}

test("sidebar project switches show the selected project's details and discard its previous draft", async ({
  apiClient,
  officeSeed,
  testPage,
}) => {
  const firstId = await createProject(apiClient, officeSeed.workspaceId, first);
  const secondId = await createProject(apiClient, officeSeed.workspaceId, second);
  watchWs(testPage);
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

for (const editAfterReturn of [false, true]) {
  const caseName = editAfterReturn ? "preserves a new edit" : "refreshes an untouched form";
  test(`save finishing after a project round-trip ${caseName}`, async ({
    apiClient,
    officeSeed,
    testPage,
  }) => {
    const orchard = { ...first, name: `Orchard Survey (${caseName})` };
    const harbor = { ...second, name: `Harbor Survey (${caseName})` };
    const firstId = await createProject(apiClient, officeSeed.workspaceId, orchard);
    await createProject(apiClient, officeSeed.workspaceId, harbor);
    watchWs(testPage);
    await testPage.goto(`/office/projects/${firstId}`);

    const name = testPage.locator("input").and(testPage.getByRole("textbox"));
    const description = testPage.getByPlaceholder("Add a description...");
    const save = testPage.getByRole("button", { name: "Save", exact: true });
    const newName = "Updated Orchard Survey";
    const newDescription = "Record the orchard trail markers.";
    const projectPath = new RegExp(`/api/v1/office/projects/${firstId}$`);
    const saveStarted = Promise.withResolvers<void>();
    const releaseSave = Promise.withResolvers<void>();

    await testPage.route(projectPath, async (route) => {
      if (route.request().method() === "PATCH") {
        saveStarted.resolve();
        await releaseSave.promise;
      }
      await route.continue();
    });

    try {
      await name.fill(newName);
      await save.click();
      await saveStarted.promise;
      await testPage.getByRole("button", { name: harbor.name, exact: true }).click();
      await expect(officeTopbarTitle(testPage)).toHaveText(harbor.name);
      await testPage.getByRole("button", { name: orchard.name, exact: true }).click();
      await expect(name).toHaveValue(orchard.name);
      if (editAfterReturn) await description.fill(newDescription);

      const saved = waitForHttp(testPage, "PATCH", projectPath);
      releaseSave.resolve();
      expect((await saved).ok()).toBe(true);
      await expect(officeTopbarTitle(testPage)).toHaveText(newName);
      await expect(name).toHaveValue(newName);
      await expect(description).toHaveValue(editAfterReturn ? newDescription : orchard.description);

      if (editAfterReturn) {
        const descriptionSaved = waitForHttp(testPage, "PATCH", projectPath);
        await save.click();
        const response = await descriptionSaved;
        expect(response.ok()).toBe(true);
        expect(response.request().postDataJSON()).toEqual({ description: newDescription });
      }
      await expect(save).toBeHidden();
    } finally {
      releaseSave.resolve();
    }
  });
}
