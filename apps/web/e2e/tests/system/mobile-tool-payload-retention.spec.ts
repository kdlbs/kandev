import { test, expect } from "../../fixtures/test-base";
import { waitForActiveTaskSession } from "../../helpers/session-store";
import {
  activateRetention,
  analyzeRetention,
  cleanupStatus,
  expectTouchTarget,
  readRetentionMessage,
  resetRetention,
  RETENTION_ROUTE,
  seedRetentionTask,
  TOOL_COMMAND,
} from "../../helpers/tool-payload-retention";

test.describe("Database cleanup on phones", () => {
  for (const width of [320, 390]) {
    test(`completes touch analysis and one-time cleanup at ${width}px without clipping`, async ({
      testPage: page,
      backend,
      apiClient,
      seedData,
    }) => {
      await page.setViewportSize({ width, height: 844 });
      await resetRetention(page);
      const old = await seedRetentionTask(backend.tmpDir, apiClient, seedData, false);
      const recent = await seedRetentionTask(backend.tmpDir, apiClient, seedData, true);
      const protectedOriginal = readRetentionMessage(backend.tmpDir, recent.messageId);
      try {
        await page.goto(RETENTION_ROUTE);
        await expect(page.getByTestId("database-cleanup-card")).toBeVisible();
        for (const id of ["database-cleanup-period", "database-cleanup-scope"]) {
          await expectTouchTarget(page.getByTestId(id));
        }
        const status = await cleanupStatus(page);
        const analyze = page.getByTestId(
          status.last ? "cleanup-run-retry-analysis" : "database-cleanup-analyze",
        );
        if (status.last) await expect(analyze).toBeVisible();
        else await expectTouchTarget(analyze);
        await analyzeRetention(page, true);
        await expectTouchTarget(page.getByTestId("database-cleanup-review"));
        const details = page.getByTestId("database-cleanup-analysis-details");
        await expect(details).not.toHaveAttribute("open");
        await details.locator("summary").tap();
        await expect(details).toHaveAttribute("open");
        await activateRetention(page, "skip", true);

        const reduced = readRetentionMessage(backend.tmpDir, old.messageId);
        expect(reduced.metadata.payload_retention.version).toBe(1);
        expect(reduced.metadata.normalized.shell_exec.output).not.toHaveProperty("stdout");
        expect(reduced.metadata.normalized.shell_exec.command).toBe(TOOL_COMMAND);
        expect(readRetentionMessage(backend.tmpDir, recent.messageId)).toEqual(protectedOriginal);
        const analyzeAgain = page.getByTestId("cleanup-run-retry-analysis");
        await expect(analyzeAgain).toBeVisible();
        await expect(analyzeAgain).toHaveText(/Analyze again/);
        await expect(analyzeAgain).toBeEnabled();
        await expect(page.getByTestId("database-cleanup-review")).toHaveCount(0);
        await expect
          .poll(() => page.evaluate(() => document.documentElement.scrollWidth <= innerWidth))
          .toBe(true);
        await page.reload();
        await expect(page.getByTestId("cleanup-run-receipt")).toBeVisible();
        await expect(analyzeAgain).toBeVisible();
        await expect(analyzeAgain).toHaveText(/Analyze again/);
        await expect(analyzeAgain).toBeEnabled();
        await expect(page.getByTestId("database-cleanup-review")).toHaveCount(0);
        await expect
          .poll(() => page.evaluate(() => document.documentElement.scrollWidth <= innerWidth))
          .toBe(true);
        await page.goto(`/t/${old.taskId}?sessionId=${old.sessionId}`);
        await waitForActiveTaskSession(page, old.taskId, old.sessionId);
        await page.getByTestId("activity-toggle").tap();
        await expect(page.getByTestId("tool-execute-command")).toHaveText(TOOL_COMMAND);
        await expect(page.getByText(/^Tool details removed on /)).toBeVisible();
        await page.reload();
        await waitForActiveTaskSession(page, old.taskId, old.sessionId);
        await page.getByTestId("activity-toggle").tap();
        await expect(page.getByText(/^Tool details removed on /)).toBeVisible();
      } finally {
        await resetRetention(page);
        await apiClient.deleteTask(old.taskId);
        await apiClient.deleteTask(recent.taskId);
      }
    });
  }
});
