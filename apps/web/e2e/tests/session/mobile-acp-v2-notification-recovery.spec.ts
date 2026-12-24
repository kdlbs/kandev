import fs from "node:fs";
import path from "node:path";
import { test } from "../../fixtures/test-base";
import {
  expectClaudeIdleCompactionRecovery,
  expectClaudeNotificationRecovery,
} from "../../helpers/claude-notification-recovery";
import { expectClaudeWakeRequests } from "../../helpers/claude-wake-requests";

test.describe("ACP v2 notification turn recovery (mobile)", () => {
  test.describe.configure({ retries: 0 });
  let releaseFile = "";

  test.beforeAll(async ({ backend }) => {
    releaseFile = path.join(backend.tmpDir, `acp-v2-notification-mobile-${Date.now()}.release`);
    fs.rmSync(releaseFile, { force: true });
    await backend.restart({
      KANDEV_MOCK_PROVIDERS: "claude-acp",
      AGENTCTL_AUTO_APPROVE_PERMISSIONS: "false",
      E2E_MOCK_AGENT_ACP_V2: "true",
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

  test("v2 wake-up permission and question routing on mobile", async ({
    testPage,
    apiClient,
    seedData,
    prCapture,
  }) => {
    test.setTimeout(360_000);
    await expectClaudeWakeRequests(testPage, apiClient, seedData, releaseFile, prCapture);
  });

  test("v2 idle compaction settles the turn and delivers a queued follow-up on mobile", async ({
    testPage,
    apiClient,
    seedData,
    prCapture,
  }) => {
    test.setTimeout(180000);
    await expectClaudeIdleCompactionRecovery(testPage, apiClient, seedData, releaseFile, prCapture);
  });
});
