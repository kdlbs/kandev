import { test } from "../../fixtures/test-base";
import { verifyRemoteContinuityRestart } from "../../helpers/remote-continuity-restart";

test("remote continuity restart recovers live and stopped sessions from the same database", async ({
  testPage,
  apiClient,
  backend,
  seedData,
  prCapture,
}) => {
  await verifyRemoteContinuityRestart({ page: testPage, apiClient, backend, seedData, prCapture });
});
