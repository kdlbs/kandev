import { test } from "../../fixtures/test-base";
import {
  runSettingsFilteredKeyboard,
  runSettingsWheelRegistration,
} from "../../helpers/repository-picker-navigation";
import {
  addRemoteRepositoryFromSettings,
  addSelfManagedGitLabRepositoryFromSettings,
  expectRegisteredGitHubRepositoryPersisted,
} from "./repository-add-remote-helpers";

test.describe("Add remote repository from settings", () => {
  test("registers a pasted repository URL without creating a task", async ({
    testPage,
    apiClient,
    seedData,
  }) => {
    await addRemoteRepositoryFromSettings({ page: testPage, apiClient, seedData, paste: true });
  });

  test("scrolls to and registers the last provider repository", async ({
    testPage,
    apiClient,
    seedData,
    prCapture,
  }) => {
    test.setTimeout(60_000);
    const result = await runSettingsWheelRegistration({
      page: testPage,
      apiClient,
      workspaceId: seedData.workspaceId,
      capture: (name, options) => prCapture.screenshot(name, options),
    });
    try {
      await expectRegisteredGitHubRepositoryPersisted({
        page: testPage,
        apiClient,
        seedData,
        savedRepository: result.repository,
        tasksBefore: result.tasksBefore,
        fullName: result.fullName,
      });
    } finally {
      await apiClient
        .rawRequest("DELETE", `/api/v1/repositories/${result.repository.id}`)
        .catch(() => undefined);
    }
  });

  test("selects the final filtered repository with the keyboard", async ({
    testPage,
    apiClient,
    seedData,
    prCapture,
  }) => {
    test.setTimeout(60_000);
    await runSettingsFilteredKeyboard(testPage, apiClient, seedData.workspaceId, (name, options) =>
      prCapture.screenshot(name, options),
    );
  });

  test("registers a pasted self-managed GitLab repository", async ({
    testPage,
    apiClient,
    seedData,
  }) => {
    await addSelfManagedGitLabRepositoryFromSettings({ page: testPage, apiClient, seedData });
  });
});
