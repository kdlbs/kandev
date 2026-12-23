import { test } from "../../fixtures/test-base";
import { verifyRemoteContinuityRestart } from "../../helpers/remote-continuity-restart";

test("remote continuity restart recovers live and stopped sessions from the same database", async ({
  testPage,
  apiClient,
  backend,
  seedData,
  prCapture,
}, testInfo) => {
  test.setTimeout(180_000);
  await verifyRemoteContinuityRestart({
    page: testPage,
    apiClient,
    backend,
    seedData,
    prCapture,
    testInfo,
  });
});
