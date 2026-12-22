import { expect, test } from "../../fixtures/test-base";
import { runArchiveResumeScenario } from "../../helpers/archive-resume-scenario";

test.use({ trace: "retain-on-failure" });

test("mobile archive cleanup wins a held resume and keeps genuine failure visible", async ({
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
    mobile: true,
  });
  await expect(testPage.getByTestId("toast-message")).toHaveCount(1);
});
