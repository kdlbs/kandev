import { test } from "../../fixtures/test-base";
import { checkSSHStatus } from "./ssh-task-status-helpers";

// @covers AC-EXECUTORS-TASK-STATUS-001.5 AC-EXECUTORS-TASK-STATUS-001.6
test("SSH status recovers in place after an incomplete launch and timeout", async ({
  apiClient,
  backend,
  seedData,
  testPage,
}) => {
  await checkSSHStatus(testPage, apiClient, seedData, backend.tmpDir, false);
});
