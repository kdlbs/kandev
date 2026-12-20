import fs from "node:fs";
import path from "node:path";
import { test } from "../../fixtures/test-base";
import { expectClaudeNotificationRecovery } from "../../helpers/claude-notification-recovery";

test.describe("ACP v2 notification turn recovery (mobile)", () => {
  test.describe.configure({ retries: 0 });
  let releaseFile = "";

  test.beforeAll(async ({ backend }) => {
    releaseFile = path.join(backend.tmpDir, `acp-v2-notification-mobile-${Date.now()}.release`);
    fs.rmSync(releaseFile, { force: true });
    await backend.restart({
      KANDEV_FEATURES_ACP_V2: "true",
      KANDEV_MOCK_PROVIDERS: "claude-acp",
      E2E_MOCK_AGENT_CLAUDE_NOTIFICATION_RELEASE_FILE: releaseFile,
    });
  });

  test.afterAll(async ({ backend }) => {
    fs.rmSync(releaseFile, { force: true });
    await backend.restart();
  });

  test("v2 unsolicited notification settles once with mobile composer and queued follow-up", async ({
    testPage,
    apiClient,
    seedData,
    prCapture,
  }) => {
    test.setTimeout(240_000);
    await expectClaudeNotificationRecovery(testPage, apiClient, seedData, releaseFile, prCapture);
  });
});
