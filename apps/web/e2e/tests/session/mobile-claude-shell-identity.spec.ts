import fs from "node:fs";
import path from "node:path";
import { test } from "../../fixtures/test-base";
import { expectClaudeShellIdentityFlow } from "../../helpers/claude-shell-identity";

test.describe("Claude shell identity reconciliation (mobile)", () => {
  test.describe.configure({ retries: 0 });
  let signalFile = "";

  test.beforeAll(async ({ backend }) => {
    signalFile = path.join(backend.tmpDir, `claude-shell-identity-mobile-${Date.now()}.signal`);
    fs.rmSync(signalFile, { force: true });
  });

  test.afterAll(async ({ backend }) => {
    fs.rmSync(signalFile, { force: true });
    await backend.restart();
  });

  test("one job converges across terminal exit, replay launch, reconnect and legacy recovery", async ({
    testPage,
    apiClient,
    backend,
    seedData,
    prCapture,
  }) => {
    test.setTimeout(180_000);
    await expectClaudeShellIdentityFlow({
      testPage,
      apiClient,
      backend,
      seedData,
      signalFile,
      prCapture,
    });
  });
});
