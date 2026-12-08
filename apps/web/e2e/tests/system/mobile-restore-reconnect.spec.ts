import { test } from "../../fixtures/test-base";
import { verifyRestoreReconnect } from "../../helpers/restore-reconnect";

test("confirms restore and restarts on a phone without a WebSocket notification", async ({
  testPage,
}) => {
  await verifyRestoreReconnect(testPage);
});
