import { test } from "../../fixtures/test-base";
import { runUnarchiveMultiRepoScenario } from "../../helpers/unarchive-multi-repo-scenario";

test("desktop archives and restores a parent across repositories, then resumes it", async ({
  testPage,
  apiClient,
  seedData,
  backend,
  prCapture,
}) => {
  test.setTimeout(300_000);
  await runUnarchiveMultiRepoScenario({
    page: testPage,
    apiClient,
    seedData,
    backend,
    prCapture,
    mobile: false,
    waitForCleanup: true,
  });
});
