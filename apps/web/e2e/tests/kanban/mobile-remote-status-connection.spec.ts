import { test } from "../../fixtures/test-base";
import { checkStatusAfterConnection } from "./remote-status-connection-helpers";

// @covers AC-EXECUTORS-TASK-STATUS-001.8
test("Remote Docker status updates on the start page once the connection opens", async ({
  apiClient,
  seedData,
  testPage,
}) => {
  await checkStatusAfterConnection(testPage, apiClient, seedData);
});
