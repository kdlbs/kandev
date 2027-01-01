import { test } from "../../fixtures/test-base";
import { runEnvironmentRepairJourney } from "../../helpers/environment-setup";

test("repairs a failed prepare script from an ordinary task on a phone", async ({
  testPage,
  apiClient,
  seedData,
}) => {
  test.setTimeout(300_000);
  await runEnvironmentRepairJourney(testPage, apiClient, seedData, "phone");
});
