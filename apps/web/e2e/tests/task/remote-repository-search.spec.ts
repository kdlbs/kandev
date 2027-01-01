import { test } from "../../fixtures/test-base";
import { useRegularMode } from "../../helpers/regular-mode";
import {
  runFailedSearchJourney,
  runFindAndSubmitJourney,
  seedRemoteRepositories,
  type SearchProvider,
} from "../../helpers/remote-repository-search";

useRegularMode();

test.describe("Remote repository search on desktop", () => {
  for (const provider of ["github", "gitlab"] as const satisfies readonly SearchProvider[]) {
    test(`finds a quiet ${provider} repository by typing and saves it on the task`, async ({
      testPage,
      apiClient,
      seedData,
    }) => {
      test.setTimeout(120_000);
      await seedRemoteRepositories(apiClient, seedData.workspaceId, [provider]);
      await runFindAndSubmitJourney({
        page: testPage,
        apiClient,
        mobile: false,
        surface: "desktop",
        provider,
      });
    });
  }

  test("keeps GitHub matches visible when the GitLab search fails and recovers on Retry", async ({
    testPage,
    apiClient,
    seedData,
  }) => {
    test.setTimeout(120_000);
    await seedRemoteRepositories(apiClient, seedData.workspaceId, ["github", "gitlab"]);
    await runFailedSearchJourney({
      page: testPage,
      apiClient,
      mobile: false,
      surface: "desktop",
    });
  });
});
