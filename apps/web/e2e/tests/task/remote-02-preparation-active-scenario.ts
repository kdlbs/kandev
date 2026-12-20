import path from "node:path";
import { expect, type Page, type TestInfo } from "@playwright/test";
import type { BackendContext } from "../../fixtures/backend";
import type { SeedData } from "../../fixtures/test-base";
import type { ApiClient } from "../../helpers/api-client";
import type { PrAssetCapture } from "../../helpers/pr-asset-capture";
import { DatabaseSync } from "../../helpers/node-sqlite";
import { SessionPage } from "../../pages/session-page";

type ScenarioOptions = {
  page: Page;
  apiClient: ApiClient;
  backend: BackendContext;
  seedData: SeedData;
  testInfo: TestInfo;
  prCapture: PrAssetCapture;
};

type PreparationMarker = {
  preparation_id: string;
  preparation_started_at: string;
};

function seedActivePreparation(options: {
  backend: BackendContext;
  sessionId: string;
  executorId: string;
  profileId: string;
  tagged: boolean;
}): PreparationMarker {
  const { backend, sessionId, executorId, profileId, tagged } = options;
  const database = new DatabaseSync(path.join(backend.tmpDir, "kandev.db"));
  try {
    database.exec("PRAGMA busy_timeout = 10000");
    const row = database
      .prepare("SELECT metadata FROM task_sessions WHERE id = ?")
      .get(sessionId) as { metadata?: string } | undefined;
    if (!row) throw new Error(`Missing seeded session ${sessionId}`);
    const metadata = JSON.parse(row.metadata || "{}") as Record<string, unknown>;
    const startedAt = new Date().toISOString();
    const marker = {
      preparation_id: `active-preparation-${sessionId}`,
      preparation_started_at: startedAt,
    };
    const previousMarker = {
      preparation_id: `previous-preparation-${sessionId}`,
      preparation_started_at: new Date(Date.now() - 60_000).toISOString(),
    };
    metadata.prepare_attempt = marker;
    metadata.prepare_result = {
      ...previousMarker,
      status: "preparing",
      steps: [{ name: "Uploading agent controller", status: "running" }],
    };
    if (tagged) metadata.agent_start_attempt_id = `start-${sessionId}`;
    else delete metadata.agent_start_attempt_id;

    database.exec("BEGIN IMMEDIATE");
    database
      .prepare(
        `UPDATE task_sessions
         SET executor_id = ?, executor_profile_id = ?, execution_profile_id = agent_profile_id,
             state = 'CREATED', error_message = '', metadata = ?
         WHERE id = ?`,
      )
      .run(executorId, profileId, JSON.stringify(metadata), sessionId);
    database.prepare("DELETE FROM executors_running WHERE session_id = ?").run(sessionId);
    database.exec("COMMIT");
    return marker;
  } catch (error) {
    try {
      database.exec("ROLLBACK");
    } catch {
      // Preserve the fixture error if SQLite already ended the transaction.
    }
    throw error;
  } finally {
    database.close();
  }
}

function completeActivePreparation(options: {
  backend: BackendContext;
  sessionId: string;
  taskId: string;
  executorId: string;
  profileId: string;
  marker: PreparationMarker;
}) {
  const { backend, sessionId, taskId, executorId, profileId, marker } = options;
  const database = new DatabaseSync(path.join(backend.tmpDir, "kandev.db"));
  try {
    database.exec("PRAGMA busy_timeout = 10000");
    const row = database
      .prepare("SELECT metadata FROM task_sessions WHERE id = ?")
      .get(sessionId) as { metadata?: string } | undefined;
    if (!row) throw new Error(`Missing seeded session ${sessionId}`);
    const metadata = JSON.parse(row.metadata || "{}") as Record<string, unknown>;
    metadata.prepare_result = {
      ...marker,
      status: "completed",
      steps: [{ name: "Uploading agent controller", status: "completed" }],
    };
    const now = new Date().toISOString();
    const executionId = `execution-${sessionId}`;

    database.exec("BEGIN IMMEDIATE");
    database
      .prepare("UPDATE task_sessions SET state = 'RUNNING', metadata = ? WHERE id = ?")
      .run(JSON.stringify(metadata), sessionId);
    database
      .prepare(
        `INSERT INTO executors_running
           (id, session_id, task_id, execution_profile_id, executor_id, runtime, status,
            resumable, agent_execution_id, metadata, created_at, updated_at)
         VALUES (?, ?, ?, ?, ?, 'sprites', 'ready', 1, ?, '{}', ?, ?)
         ON CONFLICT(session_id) DO UPDATE SET
           execution_profile_id = excluded.execution_profile_id,
           executor_id = excluded.executor_id,
           runtime = excluded.runtime,
           status = excluded.status,
           agent_execution_id = excluded.agent_execution_id,
           metadata = excluded.metadata,
           updated_at = excluded.updated_at`,
      )
      .run(sessionId, sessionId, taskId, profileId, executorId, executionId, now, now);
    database.exec("COMMIT");
  } catch (error) {
    try {
      database.exec("ROLLBACK");
    } catch {
      // Preserve the fixture error if SQLite already ended the transaction.
    }
    throw error;
  } finally {
    database.close();
  }
}

async function observeRecoveryActions(page: Page, key: string) {
  await page.addInitScript((storageKey) => {
    const selectors = [
      '[data-testid="remote-continuity-warning"]',
      '[data-testid="remote-continuity-details"]',
      '[data-testid="remote-continuity-resume"]',
      '[data-testid="remote-continuity-start-fresh"]',
    ];
    if (sessionStorage.getItem(storageKey) === null) sessionStorage.setItem(storageKey, "[]");
    const record = (element: Element) => {
      const target = element.matches(selectors.join(","))
        ? element
        : element.querySelector(selectors.join(","));
      if (!target) return;
      const events = JSON.parse(sessionStorage.getItem(storageKey) ?? "[]") as string[];
      events.push(target.getAttribute("data-testid") ?? "unknown");
      sessionStorage.setItem(storageKey, JSON.stringify(events));
    };
    const observer = new MutationObserver((records) => {
      for (const mutation of records) {
        for (const node of mutation.addedNodes) {
          if (node instanceof Element) record(node);
        }
      }
    });
    observer.observe(document, { childList: true, subtree: true });
  }, key);
}

async function assertNoRecoveryActions(page: Page, key: string) {
  await expect(page.getByTestId("remote-continuity-warning")).toHaveCount(0);
  await expect(page.getByTestId("remote-continuity-details")).toHaveCount(0);
  await expect(page.getByTestId("remote-continuity-resume")).toHaveCount(0);
  await expect(page.getByTestId("remote-continuity-start-fresh")).toHaveCount(0);
  const events = await page.evaluate(
    (storageKey) => JSON.parse(sessionStorage.getItem(storageKey) ?? "[]") as string[],
    key,
  );
  expect(events).toEqual([]);
}

async function runActivePreparationVariant(options: ScenarioOptions, tagged: boolean) {
  const { page, apiClient, backend, seedData, testInfo, prCapture } = options;
  const variant = tagged ? "tagged" : "untagged";
  const suffix = `${Date.now()}-${testInfo.project.name}-${variant}`;
  const observationKey = `remote-initial-preparation-actions-${suffix}`;
  const executor = await apiClient.createExecutor(`Initial preparation ${suffix}`, "sprites");
  let profileId = "";
  let taskId = "";
  try {
    const profile = await apiClient.createExecutorProfile(executor.id, {
      name: `Initial preparation profile ${suffix}`,
      config: { offline_budget_minutes: "15" },
      env_vars: [{ key: "SPRITES_API_TOKEN", value: "e2e-token" }],
      prepare_script: "",
      cleanup_script: "",
    });
    profileId = profile.id;
    const task = await apiClient.createTask(seedData.workspaceId, `Initial upload ${suffix}`, {
      workflow_id: seedData.workflowId,
      workflow_step_id: seedData.startStepId,
      agent_profile_id: seedData.agentProfileId,
      repository_ids: [seedData.repositoryId],
    });
    taskId = task.id;
    const { session_id: sessionId } = await apiClient.seedTaskSession(task.id, {
      state: "RUNNING",
      agentProfileId: seedData.agentProfileId,
    });
    const marker = seedActivePreparation({
      backend,
      sessionId,
      executorId: executor.id,
      profileId: profile.id,
      tagged,
    });
    await apiClient.setPrimarySession(sessionId);

    const initial = (await apiClient.getTaskSession(sessionId)).session;
    expect(initial.state).toBe("CREATED");
    expect(initial.agent_execution_id ?? "").toBe("");
    expect(initial.recovery_summary?.connection).toBe("preparing");
    expect(initial.recovery_summary?.safe_action).toBe("none");
    expect(initial.metadata?.agent_start_attempt_id ?? "").toBe(tagged ? `start-${sessionId}` : "");

    await observeRecoveryActions(page, observationKey);
    const session = new SessionPage(page);
    await page.goto(`/t/${task.id}`);
    await session.waitForLoad();
    await expect(session.activeChat()).toHaveAttribute("data-session-id", sessionId);
    const panel = session.activeChat().getByTestId("prepare-progress-panel");
    await expect(panel).toBeVisible();
    await expect(panel).toHaveAttribute("data-status", "preparing");
    await expect(panel).toContainText("Uploading agent controller");
    await assertNoRecoveryActions(page, observationKey);
    await prCapture.screenshot(`remote-initial-upload-${variant}-${testInfo.project.name}`, {
      caption: "A CREATED remote session shows the held upload step without recovery advice.",
    });

    const otherTab = await page.context().newPage();
    try {
      await otherTab.goto("about:blank");
      await otherTab.bringToFront();
      await page.bringToFront();
    } finally {
      await otherTab.close();
    }
    await page.reload();
    await session.waitForLoad();
    const reloaded = (await apiClient.getTaskSession(sessionId)).session;
    expect(reloaded.recovery_summary?.connection).toBe("preparing");
    await expect(session.activeChat().getByTestId("prepare-progress-panel")).toHaveAttribute(
      "data-status",
      "preparing",
    );
    await assertNoRecoveryActions(page, observationKey);
    await prCapture.screenshot(`remote-initial-upload-${variant}-${testInfo.project.name}-reload`, {
      caption: "Reload and a browser tab switch preserve preparation without a disconnect warning.",
    });

    completeActivePreparation({
      backend,
      sessionId,
      taskId: task.id,
      executorId: executor.id,
      profileId: profile.id,
      marker,
    });
    await page.reload();
    await session.waitForLoad();
    const attached = (await apiClient.getTaskSession(sessionId)).session;
    expect(attached.state).toBe("RUNNING");
    expect(attached.recovery_summary?.connection).toBe("connected");
  } finally {
    if (taskId) await apiClient.deleteTask(taskId).catch(() => undefined);
    if (profileId) await apiClient.deleteExecutorProfile(profileId).catch(() => undefined);
    await apiClient.deleteExecutor(executor.id).catch(() => undefined);
  }
}

export async function remoteContinuityInitialPreparationScenario(options: ScenarioOptions) {
  await runActivePreparationVariant(options, false);
  await runActivePreparationVariant(options, true);
}
