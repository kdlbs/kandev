import { test } from "../../fixtures/test-base";
import { verifyRemoteContinuityRestart } from "../../helpers/remote-continuity-restart";

test("remote continuity restart reattaches live sessions and previews stopped controls", async ({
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
