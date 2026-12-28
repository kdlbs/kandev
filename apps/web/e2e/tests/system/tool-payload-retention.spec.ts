import path from "node:path";
import { type Page, test, expect } from "../../fixtures/test-base";
import { DatabaseSync } from "../../helpers/node-sqlite";
import { waitForActiveTaskSession } from "../../helpers/session-store";
import {
  analyzeAction,
  activateRetention,
  analyzeRetention,
  cleanupStatus,
  PAYLOAD_TEXT,
  readRetentionMessage,
  resetRetention,
  RETENTION_ROUTE,
  seedRetentionTask,
  TOOL_COMMAND,
} from "../../helpers/tool-payload-retention";

async function expectReviewUnavailable(page: Page) {
  const status = await cleanupStatus(page);
  const review = page.getByTestId("database-cleanup-review");
  if (status.run && status.run.state !== "running") {
    await expect(review).toHaveCount(0);
    return;
  }
  await expect(review).toBeDisabled();
}

async function listBackups(request: {
  get: (url: string) => Promise<{ ok: () => boolean; json: () => Promise<unknown> }>;
}) {
  const response = await request.get("/api/v1/system/backups");
  expect(response.ok()).toBe(true);
  return ((await response.json()) as { snapshots?: { name: string }[] }).snapshots ?? [];
}

test.describe("Database cleanup one-time flow", () => {
  test("keeps legacy retention writes read-only after adoption", async ({ testPage: page }) => {
    await page.goto(RETENTION_ROUTE);
    await expect.poll(async () => (await cleanupStatus(page)).adoption?.adopted).toBe(true);
    const legacy = await page.request.put("/api/v1/system/database/tool-payload-retention", {
      data: {
        enabled: true,
        age: { value: 3, unit: "months" },
        revision: 0,
        backup_choice: "skip",
      },
    });
    expect(legacy.status()).toBe(409);
    expect(await legacy.json()).toEqual({
      code: "cleanup_policy_adopted",
      settings_path: "/settings/system/data-storage?tab=database#system-database-cleanup",
    });
    const archived = await page.request.put("/api/v1/system/database/archived-data-retention", {
      data: {
        cleanup_snapshots: { enabled: true, age: { days: 7 } },
        message_metadata: { enabled: true, age: { days: 14 } },
        revision: 0,
      },
    });
    expect(archived.status()).toBe(409);
    expect((await archived.json()).code).toBe("cleanup_policy_adopted");
  });

  for (const choice of ["backup", "skip"] as const) {
    test(`analyzes old details and cleans old payloads after explicit ${choice}`, async ({
      testPage: page,
      backend,
      apiClient,
      seedData,
    }) => {
      await resetRetention(page);
      const old = await seedRetentionTask(backend.tmpDir, apiClient, seedData, false);
      const recent = await seedRetentionTask(backend.tmpDir, apiClient, seedData, true);
      const original = readRetentionMessage(backend.tmpDir, old.messageId);
      const protectedOriginal = readRetentionMessage(backend.tmpDir, recent.messageId);
      const before = await listBackups(page.request);
      try {
        await page.goto(RETENTION_ROUTE);
        const card = page.getByTestId("database-cleanup-card");
        await expect(card).toBeVisible();
        const analyze = await analyzeAction(page);
        await expect(analyze).toBeEnabled();
        await expectReviewUnavailable(page);
        await expect(page.getByTestId("tool-payload-retention-card")).toHaveCount(0);

        const analysisId = await analyzeRetention(page);
        const analyzed = await cleanupStatus(page);
        expect(analyzed.last?.id).toBe(analysisId);
        expect(analyzed.last?.state).toBe("succeeded");
        expect(analyzed.last?.scope).toBe("finished_or_archived");
        const toolEstimate = analyzed.last?.categories?.find(
          (category) => category.id === "tool_payloads",
        );
        expect(toolEstimate?.rows ?? 0).toBeGreaterThanOrEqual(1);
        expect(toolEstimate?.logical_removal_bytes ?? 0).toBeGreaterThan(1024);
        expect(readRetentionMessage(backend.tmpDir, old.messageId)).toEqual(original);
        expect(readRetentionMessage(backend.tmpDir, recent.messageId)).toEqual(protectedOriginal);

        const run = await activateRetention(page, choice);
        expect(run.state).toBe("succeeded");
        expect(run.backup?.choice).toBe(choice);
        expect(run.cleanup?.state).toBe("succeeded");
        expect(run.applied_rows ?? 0).toBeGreaterThanOrEqual(1);
        await expect(page.getByTestId("cleanup-run-receipt")).toContainText("Cleanup: Removed");
        await expect(page.getByTestId("cleanup-run-saved")).toContainText("Cleanup saved");

        const after = await listBackups(page.request);
        const added = after.filter(
          (snapshot) => !before.some((item) => item.name === snapshot.name),
        );
        if (choice === "backup") {
          expect(added.length).toBeGreaterThan(0);
          const snapshot = new DatabaseSync(path.join(backend.tmpDir, "backups", added[0].name), {
            readOnly: true,
          });
          try {
            const row = snapshot
              .prepare("SELECT metadata FROM task_session_messages WHERE id=?")
              .get(old.messageId) as { metadata: string };
            expect(JSON.parse(row.metadata)).toEqual(original.metadata);
          } finally {
            snapshot.close();
          }
        } else {
          expect(added).toHaveLength(0);
        }

        const reduced = readRetentionMessage(backend.tmpDir, old.messageId);
        expect(reduced).toMatchObject({
          id: old.messageId,
          task_session_id: old.sessionId,
          turn_id: old.turnId,
          type: "tool_execute",
          content: TOOL_COMMAND,
          metadata: {
            status: "complete",
            retained_fixture: true,
            tool_call_id: original.metadata.tool_call_id,
            payload_retention: { version: 1 },
            normalized: {
              kind: "shell_exec",
              shell_exec: { command: TOOL_COMMAND, output: { exit_code: 0 } },
            },
          },
        });
        expect(reduced.metadata.normalized.shell_exec.output).not.toHaveProperty("stdout");
        expect(reduced.metadata.normalized.shell_exec.output).not.toHaveProperty("stderr");
        expect(readRetentionMessage(backend.tmpDir, recent.messageId)).toEqual(protectedOriginal);

        await page.goto(`/t/${old.taskId}?sessionId=${old.sessionId}`);
        await waitForActiveTaskSession(page, old.taskId, old.sessionId);
        await page.getByTestId("activity-toggle").click();
        await expect(page.getByTestId("tool-execute-command")).toHaveText(TOOL_COMMAND);
        await expect(page.getByText(/^Tool details removed on /)).toBeVisible();
        await expect(page.getByLabel("Command succeeded", { exact: true })).toBeVisible();
        await expect(page.getByText(PAYLOAD_TEXT.trim(), { exact: true })).toHaveCount(0);
        await page.reload();
        await waitForActiveTaskSession(page, old.taskId, old.sessionId);
        await page.getByTestId("activity-toggle").click();
        await expect(page.getByText(/^Tool details removed on /)).toBeVisible();
        await expect(page.getByTestId("tool-execute-command")).toHaveText(TOOL_COMMAND);
      } finally {
        await resetRetention(page);
        const snapshots = await listBackups(page.request);
        for (const snapshot of snapshots.filter(
          (item) => !before.some((saved) => saved.name === item.name),
        )) {
          const removed = await page.request.delete(
            `/api/v1/system/backups/${encodeURIComponent(snapshot.name)}`,
          );
          expect(removed.ok(), await removed.text()).toBe(true);
        }
        await apiClient.deleteTask(old.taskId);
        await apiClient.deleteTask(recent.taskId);
      }
    });
  }
});
