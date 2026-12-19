import { test } from "../../fixtures/test-base";
import { runSettingsTouchRegistration } from "../../helpers/repository-picker-navigation";
import {
  addRemoteRepositoryFromSettings,
  addSelfManagedGitLabRepositoryFromSettings,
  expectRegisteredGitHubRepositoryPersisted,
} from "./repository-add-remote-helpers";

test.describe("Add remote repository from settings (phone)", () => {
  test("registers a pasted repository URL on a phone viewport", async ({
    testPage,
    apiClient,
    seedData,
  }) => {
    await addRemoteRepositoryFromSettings({
      page: testPage,
      apiClient,
      seedData,
      mobile: true,
      paste: true,
    });
  });

  test("scrolls to and registers the last provider repository on a phone viewport", async ({
    testPage,
    apiClient,
    seedData,
    prCapture,
  }) => {
    test.setTimeout(90_000);
    const result = await runSettingsTouchRegistration({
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
        mobile: true,
      });
    } finally {
      await apiClient
        .rawRequest("DELETE", `/api/v1/repositories/${result.repository.id}`)
        .catch(() => undefined);
    }
  });

  test("registers a pasted self-managed GitLab repository on a phone viewport", async ({
    testPage,
    apiClient,
    seedData,
  }) => {
    await addSelfManagedGitLabRepositoryFromSettings({
      page: testPage,
      apiClient,
      seedData,
      mobile: true,
    });
  });
});
