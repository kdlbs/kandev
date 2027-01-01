import path from "node:path";
import { randomUUID } from "node:crypto";
import { expect, type Locator, type Page } from "@playwright/test";
import { DatabaseSync } from "./node-sqlite";
import type { ApiClient } from "./api-client";
import type { SeedData } from "../fixtures/test-base";
import type { CleanupSelection, DatabaseCleanupStatus } from "../../lib/types/database-cleanup";

export const CLEANUP_API = "/api/v1/system/database/cleanup";
/** Kept for callers that still name the retired compatibility endpoint. */
export const RETENTION_API = "/api/v1/system/database/tool-payload-retention";
export const RETENTION_ROUTE = "/settings/system/data-storage?tab=database";
export const PAYLOAD_TEXT = "retention fixture output\n".repeat(1024);
export const TOOL_COMMAND = "printf retention-fixture";

export function defaultCleanupSelection(): CleanupSelection {
  return {
    scope: "finished_or_archived",
    age: { value: 30, unit: "days" },
    categories: [
      { id: "tool_payloads", enabled: true },
      { id: "historical_diffs", enabled: true },
      { id: "cleanup_jobs", enabled: true },
    ],
  };
}

function fixtureDatabase(tmpDir: string) {
  if (!/^kandev-e2e-\d+-/.test(path.basename(tmpDir))) {
    throw new Error("retention seeding requires a disposable E2E worker directory");
  }
  return path.join(tmpDir, "kandev.db");
}

type RetentionFixture = { taskId: string; sessionId: string; messageId: string; turnId: string };

/** Only the worker's disposable database is opened, never an operator database. */
export async function seedRetentionTask(
  tmpDir: string,
  api: ApiClient,
  seed: SeedData,
  recent: boolean,
): Promise<RetentionFixture> {
  const task = await api.createTask(
    seed.workspaceId,
    recent ? "Recent retention task" : "Old retention task",
    {
      workflow_id: seed.workflowId,
      workflow_step_id: seed.startStepId,
    },
  );
  const fixture = {
    taskId: task.id,
    sessionId: randomUUID(),
    messageId: randomUUID(),
    turnId: randomUUID(),
  };
  const old = new Date(Date.now() - 400 * 86400000).toISOString();
  const activity = recent ? new Date().toISOString() : old;
  const metadata = JSON.stringify({
    tool_call_id: randomUUID(),
    status: "complete",
    retained_fixture: true,
    normalized: {
      kind: "shell_exec",
      shell_exec: {
        command: TOOL_COMMAND,
        work_dir: "/tmp",
        output: { stdout: PAYLOAD_TEXT, stderr: "", exit_code: 0 },
      },
    },
  });
  const db = new DatabaseSync(fixtureDatabase(tmpDir));
  try {
    db.exec("PRAGMA busy_timeout=5000; PRAGMA foreign_keys=ON; BEGIN IMMEDIATE");
    db.prepare("UPDATE tasks SET state='COMPLETED', created_at=?, updated_at=? WHERE id=?").run(
      old,
      old,
      task.id,
    );
    db.prepare(
      `INSERT INTO task_sessions (id,task_id,state,started_at,completed_at,updated_at,is_primary)
      VALUES (?,?,'COMPLETED',?,?,?,1)`,
    ).run(fixture.sessionId, task.id, old, old, old);
    db.prepare(
      `INSERT INTO task_session_turns (id,task_session_id,task_id,started_at,completed_at,created_at,updated_at)
      VALUES (?,?,?,?,?,?,?)`,
    ).run(fixture.turnId, fixture.sessionId, task.id, old, old, old, old);
    db.prepare(
      `INSERT INTO task_session_messages (id,task_session_id,task_id,turn_id,author_type,content,type,metadata,created_at,updated_at)
      VALUES (?,?,?,?,'agent',?,'tool_execute',?,?,?)`,
    ).run(
      fixture.messageId,
      fixture.sessionId,
      task.id,
      fixture.turnId,
      TOOL_COMMAND,
      metadata,
      old,
      activity,
    );
    db.exec("COMMIT");
  } catch (error) {
    db.exec("ROLLBACK");
    throw error;
  } finally {
    db.close();
  }
  return fixture;
}

export function readRetentionMessage(tmpDir: string, messageId: string) {
  const db = new DatabaseSync(fixtureDatabase(tmpDir), { readOnly: true });
  try {
    const row = db
      .prepare(
        "SELECT id, task_session_id, turn_id, type, content, metadata FROM task_session_messages WHERE id=?",
      )
      .get(messageId) as {
      id: string;
      task_session_id: string;
      turn_id: string;
      type: string;
      content: string;
      metadata: string;
    };
    expect(row).toBeTruthy();
    return { ...row, metadata: JSON.parse(row.metadata) };
  } finally {
    db.close();
  }
}

export function resetCleanupFixtureState(tmpDir: string) {
  const db = new DatabaseSync(fixtureDatabase(tmpDir));
  try {
    db.exec("PRAGMA busy_timeout=5000");
    db.prepare("DELETE FROM settings WHERE key=? OR key LIKE ?").run(
      "database_cleanup",
      "database_cleanup_preview_%",
    );
  } finally {
    db.close();
  }
}

export async function cleanupStatus(page: Page): Promise<DatabaseCleanupStatus> {
  const response = await page.request.get(CLEANUP_API);
  expect(response.ok(), await response.text()).toBe(true);
  return response.json();
}

export async function analyzeAction(page: Page): Promise<Locator> {
  const analyze = page.getByTestId("database-cleanup-analyze");
  await expect(analyze).toBeVisible({ timeout: 15_000 });
  return analyze;
}

/** Task scope, categories and custom ages sit behind the Options control. */
export async function openCleanupOptions(page: Page, touch = false) {
  const toggle = page.getByTestId("database-cleanup-options-toggle");
  if ((await toggle.getAttribute("aria-expanded")) !== "true") await press(toggle, touch);
  await expect(page.getByTestId("database-cleanup-options")).toBeVisible();
}

/** Receipt measurements sit under the outcome line's Details disclosure. */
export async function openRunDetails(page: Page, touch = false) {
  const details = page.getByTestId("cleanup-run-details");
  await expect(details).toBeVisible({ timeout: 15_000 });
  if ((await details.getAttribute("open")) === null) {
    await press(page.getByTestId("cleanup-run-details-summary"), touch);
  }
  await expect(page.getByTestId("cleanup-run-receipt")).toBeVisible();
}

export async function resetRetention(page: Page) {
  const status = await cleanupStatus(page);
  if (status.active?.state === "running" && status.active.id) {
    const cancelled = await page.request.post(`${CLEANUP_API}/cancel`, {
      data: { operation_id: status.active.id },
    });
    if (!cancelled.ok()) {
      const body = (await cancelled.json().catch(() => null)) as { code?: string } | null;
      expect(cancelled.status()).toBe(409);
      expect(["shrink_in_progress", "conflict"]).toContain(body?.code);
    }
  }
  await expect
    .poll(
      async () => {
        const current = await cleanupStatus(page);
        if (current.active?.state === "running" || current.run?.state === "running") {
          return "running";
        }
        return "idle";
      },
      { timeout: 60_000, message: "Waiting for cleanup reset to settle" },
    )
    .toBe("idle");
  const current = await cleanupStatus(page);
  if (current.schedule?.enabled) {
    const response = await page.request.put(`${CLEANUP_API}/schedule`, {
      data: { revision: current.schedule.revision, enabled: false },
    });
    expect(response.ok(), await response.text()).toBe(true);
  }
}

export async function withRetentionPolicyRestore<T>(page: Page, operation: () => Promise<T>) {
  const before = (await cleanupStatus(page)).schedule;
  let operationFailed = false;
  let operationError: unknown;
  try {
    return await operation();
  } catch (error) {
    operationFailed = true;
    operationError = error;
    throw error;
  } finally {
    try {
      const current = await cleanupStatus(page);
      const revision = current.schedule?.revision ?? 0;
      const data = before?.enabled
        ? {
            revision,
            enabled: true,
            scope: before.scope,
            age: before.age,
            categories: before.categories,
            backup_choice: before.backup_choice,
          }
        : { revision, enabled: false };
      const restored = await page.request.put(`${CLEANUP_API}/schedule`, { data });
      expect(restored.ok(), await restored.text()).toBe(true);
    } catch (restorationError) {
      if (operationFailed) {
        throw new AggregateError(
          [operationError, restorationError],
          "Cleanup operation and schedule restoration failed",
        );
      }
      throw restorationError;
    }
  }
}

export async function press(locator: Locator, touch = false) {
  if (touch) await locator.tap();
  else await locator.click();
}

export async function expectTouchTarget(locator: Locator) {
  await locator.evaluate((el) => el.scrollIntoView({ block: "center", behavior: "instant" }));
  const bounds = await locator.boundingBox();
  expect(bounds).not.toBeNull();
  expect(bounds!.height).toBeGreaterThanOrEqual(44);
  expect(bounds!.width).toBeGreaterThanOrEqual(44);
  expect(
    await locator.evaluate((el) => {
      const box = el.getBoundingClientRect();
      const hit = document.elementFromPoint(box.x + box.width / 2, box.y + box.height / 2);
      return box.left >= 0 && box.right <= innerWidth && (hit === el || el.contains(hit));
    }),
  ).toBe(true);
}

export async function analyzeRetention(page: Page, touch = false) {
  const analyze = await analyzeAction(page);
  await expect(analyze).toBeEnabled({ timeout: 15_000 });
  const accepted = page.waitForResponse(
    (response) =>
      new URL(response.url()).pathname === `${CLEANUP_API}/analyze` &&
      response.request().method() === "POST",
  );
  await press(analyze, touch);
  const response = await accepted;
  expect(response.status(), await response.text()).toBe(202);
  const { operation_id: id } = (await response.json()) as { operation_id: string };
  await expect
    .poll(
      async () => {
        const status = await cleanupStatus(page);
        if (status.last?.id === id) return status.last.state;
        if (status.active?.id === id) return status.active.state;
        return "pending";
      },
      { timeout: 30_000 },
    )
    .toMatch(/succeeded|partial/);
  await expect(page.getByTestId("database-cleanup-review")).toBeEnabled({ timeout: 15_000 });
  await expect(page.getByTestId("database-cleanup-selected-estimate")).toBeVisible();
  return id;
}

export async function activateRetention(page: Page, choice: "backup" | "skip", touch = false) {
  const review = page.getByTestId("database-cleanup-review");
  await expect(review).toBeEnabled({ timeout: 15_000 });
  await press(review, touch);
  const dialog = page
    .locator('[data-testid="cleanup-review-dialog"], [data-testid="cleanup-review-drawer"]')
    .first();
  await expect(dialog).toBeVisible();
  if (choice === "skip") {
    const backup = dialog.getByTestId("cleanup-review-backup");
    await expect(backup).toHaveAttribute("aria-checked", "true");
    await press(backup, touch);
    const acknowledgement = dialog.getByTestId("cleanup-review-skip-ack");
    await expect(acknowledgement).toBeVisible();
    await press(acknowledgement, touch);
  }
  const accepted = page.waitForResponse(
    (response) =>
      new URL(response.url()).pathname === `${CLEANUP_API}/runs` &&
      response.request().method() === "POST",
  );
  await press(dialog.getByTestId("cleanup-review-confirm"), touch);
  const response = await accepted;
  expect(response.status(), await response.text()).toBe(202);
  expect(response.request().postDataJSON()).toMatchObject({ backup_choice: choice });
  const body = (await response.json()) as { operation_id: string; run_id?: string };
  const runId = body.run_id ?? body.operation_id;
  await expect
    .poll(
      async () => {
        const status = await cleanupStatus(page);
        return status.run?.id === runId ? status.run.state : "pending";
      },
      { timeout: 60_000, message: "Waiting for one-time cleanup run" },
    )
    .toMatch(/succeeded|partial|failed/);
  await expect(page.getByTestId("cleanup-run-details")).toBeVisible({ timeout: 15_000 });
  const status = await cleanupStatus(page);
  expect(status.run?.id).toBe(runId);
  return status.run!;
}
