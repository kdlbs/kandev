import { test } from "../../fixtures/test-base";
import {
  addRemoteRepositoryFromSettings,
  addSelfManagedGitLabRepositoryFromSettings,
} from "./repository-add-remote-helpers";

test.describe("Add remote repository from settings", () => {
  test("registers a pasted repository URL without creating a task", async ({
    testPage,
    apiClient,
    seedData,
  }) => {
    await addRemoteRepositoryFromSettings({ page: testPage, apiClient, seedData, paste: true });
  });

  test("registers a picked provider repository without creating a task", async ({
    testPage,
    apiClient,
    seedData,
  }) => {
    await addRemoteRepositoryFromSettings({ page: testPage, apiClient, seedData });
  });

  test("registers a pasted self-managed GitLab repository", async ({
    testPage,
    apiClient,
    seedData,
  }) => {
    await addSelfManagedGitLabRepositoryFromSettings({ page: testPage, apiClient, seedData });
  });
});
