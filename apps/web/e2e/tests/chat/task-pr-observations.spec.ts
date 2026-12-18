import { test } from "../../fixtures/test-base";
import { verifyTaskPrObservations } from "./task-pr-observations-helpers";

test.describe("Task PR observations", () => {
  // @covers AC-INTEGRATIONS-CHAT-PR-002.1
  // @covers AC-INTEGRATIONS-CHAT-PR-002.2
  // @covers AC-INTEGRATIONS-CHAT-PR-002.3
  test("registers observed PRs in the task menu, keeps them after reload, and unlinks one", async ({
    testPage,
    apiClient,
    seedData,
    backend,
  }) => {
    test.setTimeout(150_000);
    await verifyTaskPrObservations({
      page: testPage,
      apiClient,
      seedData,
      tmpDir: backend.tmpDir,
      mobile: false,
    });
  });
});
