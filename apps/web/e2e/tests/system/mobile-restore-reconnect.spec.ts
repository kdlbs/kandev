import { test } from "../../fixtures/test-base";
import { verifyRestoreReconnect } from "../../helpers/restore-reconnect";
import { verifyRemoteContinuityRestart } from "../../helpers/remote-continuity-restart";

test("confirms restore and restarts on a phone without a WebSocket notification", async ({
  testPage,
}) => {
  await verifyRestoreReconnect(testPage);
});

test("remote continuity restart recovers live and stopped sessions on a phone", async ({
  testPage,
  apiClient,
  backend,
  seedData,
}) => {
  await verifyRemoteContinuityRestart({ page: testPage, apiClient, backend, seedData });
});
