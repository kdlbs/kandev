import { expect, test } from "../../fixtures/test-base";
import { runArchiveResumeScenario } from "../../helpers/archive-resume-scenario";

test("archive cleanup wins a held automatic resume without hiding a real task failure", async ({
  testPage,
  apiClient,
  backend,
  seedData,
  prCapture,
}, testInfo) => {
  test.setTimeout(240_000);
  await runArchiveResumeScenario({
    page: testPage,
    apiClient,
    backend,
    seedData,
    prCapture,
    testInfo,
    mobile: false,
  });
  await expect(testPage.getByTestId("toast-message")).toHaveCount(1);
});
