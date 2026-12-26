import { verifyQueuedHandoffRecovery } from "../../helpers/queued-handoff-recovery";
import { test } from "../../fixtures/test-base";

test("uncertain queued delivery requires explicit resume", async ({
  testPage,
  apiClient,
  seedData,
  backend,
}) => {
  test.setTimeout(150000);
  await verifyQueuedHandoffRecovery(testPage, apiClient, seedData, backend, true);
});
