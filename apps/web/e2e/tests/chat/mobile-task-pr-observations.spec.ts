import { test } from "../../fixtures/test-base";
import { verifyTaskPrObservations } from "./task-pr-observations-helpers";

test.describe("Mobile task PR observations", () => {
  // @covers AC-INTEGRATIONS-CHAT-PR-002.1
  // @covers AC-INTEGRATIONS-CHAT-PR-002.2
  // @covers AC-INTEGRATIONS-CHAT-PR-002.3
  test("shows observed PRs in the phone disclosure, keeps them after reload, and unlinks one", async ({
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
      mobile: true,
    });
  });
});
