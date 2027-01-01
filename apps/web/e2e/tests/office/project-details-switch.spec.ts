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
    const saving = testPage.getByRole("button", { name: "Saving...", exact: true });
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
      await expect(saving).toBeVisible();
      await expect(saving).toBeDisabled();
      if (editAfterReturn) await description.fill(newDescription);

      const saved = waitForHttp(testPage, "PATCH", projectPath);
      releaseSave.resolve();
      expect((await saved).ok()).toBe(true);
      await expect(officeTopbarTitle(testPage)).toHaveText(newName);
      await expect(name).toHaveValue(newName);
      await expect(description).toHaveValue(editAfterReturn ? newDescription : orchard.description);

      if (editAfterReturn) {
        await expect(save).toBeEnabled();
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

test("keeps a fetched project current after saving without its workspace list", async ({
  apiClient,
  officeSeed,
  testPage,
}) => {
  const projectId = await createProject(apiClient, officeSeed.workspaceId, first);
  const workspaceId = officeSeed.workspaceId;

  await testPage.addInitScript((activeWorkspaceId) => {
    let boot: unknown;
    Object.defineProperty(window, "__KANDEV_BOOT_PAYLOAD__", {
      configurable: true,
      get: () => boot,
      set: (payload: unknown) => {
        const office = (
          payload as {
            initialState?: {
              office?: { projectsByWorkspaceId?: Record<string, unknown[]> };
            };
          }
        ).initialState?.office;
        if (office?.projectsByWorkspaceId) {
          office.projectsByWorkspaceId[activeWorkspaceId] = [];
        }
        boot = payload;
      },
    });
  }, workspaceId);
  await testPage.route("**/api/v1/office/workspaces/*/projects", (route) =>
    route.fulfill({ json: { projects: [] } }),
  );
  watchWs(testPage);

  const projectPath = new RegExp(`/api/v1/office/projects/${projectId}$`);
  const projectLoaded = waitForHttp(testPage, "GET", projectPath);
  await testPage.goto(`/office/projects/${projectId}`);
  expect((await projectLoaded).ok()).toBe(true);

  const name = testPage.locator("input").and(testPage.getByRole("textbox"));
  const save = testPage.getByRole("button", { name: "Save", exact: true });
  const updatedName = "Orchard Survey saved from the detail route";
  await expect(name).toHaveValue(first.name);
  await name.fill(updatedName);

  const saved = waitForHttp(testPage, "PATCH", projectPath);
  await save.click();
  expect((await saved).ok()).toBe(true);
  await expect(name).toHaveValue(updatedName);
  await expect(officeTopbarTitle(testPage)).toHaveText(updatedName);
});
