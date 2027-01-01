import { test } from "../../fixtures/test-base";
import { useRegularMode } from "../../helpers/regular-mode";
import {
  runFailedSearchJourney,
  runFindAndSubmitJourney,
  seedRemoteRepositories,
  type SearchProvider,
} from "../../helpers/remote-repository-search";

useRegularMode();

test.describe("Remote repository search on phone", () => {
  for (const provider of ["github", "gitlab"] as const satisfies readonly SearchProvider[]) {
    test(`finds a quiet ${provider} repository in the phone sheet and saves it on the task`, async ({
      testPage,
      apiClient,
      seedData,
    }) => {
      test.setTimeout(120_000);
      await seedRemoteRepositories(apiClient, seedData.workspaceId, [provider]);
      await runFindAndSubmitJourney({
        page: testPage,
        apiClient,
        mobile: true,
        surface: "phone",
        provider,
      });
    });
  }

  test("shows the GitLab failure with Retry on the phone sheet and recovers", async ({
    testPage,
    apiClient,
    seedData,
  }) => {
    test.setTimeout(120_000);
    await seedRemoteRepositories(apiClient, seedData.workspaceId, ["github", "gitlab"]);
    await runFailedSearchJourney({
      page: testPage,
      apiClient,
      mobile: true,
      surface: "phone",
    });
  });
});
