import { test } from "../../fixtures/test-base";
import { verifyCoordinatorLevelFlow } from "./coordinator-level-helpers";

test("saves, restarts, resets and locks the coordinator level on desktop", async ({
  testPage,
  backend,
  apiClient,
  seedData,
  prCapture,
}) => {
  test.setTimeout(120_000);
  await verifyCoordinatorLevelFlow({ testPage, backend, apiClient, seedData, prCapture }, false);
});
