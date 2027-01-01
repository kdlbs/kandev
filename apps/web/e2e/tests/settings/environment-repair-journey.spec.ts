import { test } from "../../fixtures/test-base";
import { runEnvironmentRepairJourney } from "../../helpers/environment-setup";

test("repairs a failed prepare script from an ordinary task", async ({
  testPage,
  apiClient,
  seedData,
}) => {
  test.setTimeout(300_000);
  await testPage.setViewportSize({ width: 1440, height: 900 });
  await runEnvironmentRepairJourney(testPage, apiClient, seedData, "desktop");
});
