import fs from "node:fs";
import path from "node:path";
import { test } from "../../fixtures/test-base";
import { expectClaudeNotificationRecovery } from "../../helpers/claude-notification-recovery";

test.use({ trace: "retain-on-failure" });

test.describe("Claude notification turn recovery (mobile)", () => {
  test.describe.configure({ retries: 0 });
  let releaseFile = "";

  test.beforeAll(async ({ backend }) => {
    releaseFile = path.join(backend.tmpDir, `claude-notification-mobile-${Date.now()}.release`);
    fs.rmSync(releaseFile, { force: true });
    await backend.restart({
      KANDEV_MOCK_PROVIDERS: "claude-acp",
      E2E_MOCK_AGENT_CLAUDE_BRIDGE_VERSION: "0.109.0",
      E2E_MOCK_AGENT_CLAUDE_NOTIFICATION_RELEASE_FILE: releaseFile,
    });
  });

  test.afterAll(async ({ backend }) => {
    fs.rmSync(releaseFile, { force: true });
    await backend.restart();
  });

  test("boundaries, idle fallback and queued follow-up settle once", async ({
    testPage,
    apiClient,
    seedData,
    prCapture,
  }) => {
    test.setTimeout(240_000);
    await expectClaudeNotificationRecovery(testPage, apiClient, seedData, releaseFile, prCapture);
  });
});
