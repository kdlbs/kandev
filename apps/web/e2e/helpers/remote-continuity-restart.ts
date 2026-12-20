import { expect, type Page } from "@playwright/test";
import path from "node:path";
import type { BackendContext } from "../fixtures/backend";
import type { SeedData } from "../fixtures/test-base";
import type { ApiClient } from "./api-client";
import type { PrAssetCapture } from "./pr-asset-capture";
import { DatabaseSync } from "./node-sqlite";

type ContinuityInventory = {
  sessionId: string;
  taskId: string;
  rows: Array<{ id: string; content: string }>;
};

type SeededContinuitySession = {
  inventory: ContinuityInventory;
  executorId: string;
  profileId: string;
};

function databasePath(backend: BackendContext): string {
  return path.join(backend.tmpDir, "kandev.db");
}

function readInventory(tmpDir: string, sessionId: string): Array<{ id: string; content: string }> {
  const database = new DatabaseSync(path.join(tmpDir, "kandev.db"), { readOnly: true });
  try {
    database.exec("PRAGMA busy_timeout = 10000");
    return database
      .prepare(
        `SELECT id, content FROM task_session_messages
         WHERE task_session_id = ? AND type = 'message'
         ORDER BY rowid`,
      )
      .all(sessionId) as Array<{ id: string; content: string }>;
  } finally {
    database.close();
  }
}

function openWriter(backend: BackendContext) {
  const database = new DatabaseSync(databasePath(backend));
  database.exec("PRAGMA busy_timeout = 10000");
  return database;
}

async function seedRemoteContinuitySession(options: {
  apiClient: ApiClient;
  backend: BackendContext;
  seedData: SeedData;
  executorId: string;
  profileId: string;
  label: string;
  live: boolean;
  taskIds: string[];
}): Promise<SeededContinuitySession> {
  const { apiClient, backend, seedData, executorId, profileId, label, live } = options;
  const task = await apiClient.createTask(
    seedData.workspaceId,
    `Remote continuity ${label} ${Date.now()}`,
    {
      workflow_id: seedData.workflowId,
      workflow_step_id: seedData.startStepId,
      agent_profile_id: seedData.agentProfileId,
    },
  );
  options.taskIds.push(task.id);
  const { session_id: sessionId } = await apiClient.seedTaskSession(task.id, {
    state: "WAITING_FOR_INPUT",
    agentProfileId: seedData.agentProfileId,
  });
  for (let index = 1; index <= 5; index += 1) {
    await apiClient.seedSessionMessage(sessionId, {
      type: "message",
      content: `Continuity ${label} event ${index}`,
      authorType: "agent",
      createdAt: new Date(Date.UTC(2026, 11, 15, 18, 0, index)).toISOString(),
    });
  }
  const database = openWriter(backend);
  try {
    const sessionRow = database
      .prepare("SELECT queue_incarnation_id FROM task_sessions WHERE id = ?")
      .get(sessionId) as { queue_incarnation_id?: string } | undefined;
    const incarnationId = sessionRow?.queue_incarnation_id ?? "";
    database
      .prepare(
        `UPDATE task_sessions
         SET executor_id = ?, executor_profile_id = ?, execution_profile_id = agent_profile_id, state = ?
         WHERE id = ?`,
      )
      .run(executorId, profileId, live ? "IDLE" : "WAITING_FOR_INPUT", sessionId);
    if (live) {
      const now = new Date().toISOString();
      const streamId = `stream-${label}-${sessionId}`;
      const executionId = `execution-${label}-${sessionId}`;
      // Startup defers remote attachment for persisted remote rows in this fixture.
      database
        .prepare(
          `INSERT INTO executors_running
             (id, session_id, task_id, execution_profile_id, executor_id, runtime, status,
              resumable, agent_execution_id, metadata, created_at, updated_at)
           VALUES (?, ?, ?, ?, ?, 'sprites', 'ready', 1, ?, ?, ?, ?)
           ON CONFLICT(session_id) DO UPDATE SET
             executor_id = excluded.executor_id,
             execution_profile_id = excluded.execution_profile_id,
             runtime = excluded.runtime,
             status = excluded.status,
             agent_execution_id = excluded.agent_execution_id,
             metadata = excluded.metadata,
             updated_at = excluded.updated_at`,
        )
        .run(
          sessionId,
          sessionId,
          task.id,
          profileId,
          executorId,
          executionId,
          JSON.stringify({
            delivery_retention: "journaled",
            offline_budget_minutes: "15",
            delivery_stream_id: streamId,
            delivery_harness_generation: "1",
            durable_journal_path: `/home/sprite/.kandev/agentctl-journals/${sessionId}/delivery.bbolt`,
            durable_journal_owner_id: sessionId,
          }),
          now,
          now,
        );
      database
        .prepare(
          `INSERT INTO agent_delivery_cursors
             (stream_id, session_id, incarnation_id, harness_generation,
              received_sequence, projected_sequence, remote_high_water, updated_at)
           VALUES (?, ?, ?, 1, 12, 12, 12, ?)
           ON CONFLICT(stream_id) DO UPDATE SET
             received_sequence = excluded.received_sequence,
             projected_sequence = excluded.projected_sequence,
             remote_high_water = excluded.remote_high_water,
             updated_at = excluded.updated_at`,
        )
        .run(streamId, sessionId, incarnationId, now);
    }
  } finally {
    database.close();
  }
  return {
    executorId,
    profileId,
    inventory: { sessionId, taskId: task.id, rows: readInventory(backend.tmpDir, sessionId) },
  };
}

async function renderedMessageIds(page: Page): Promise<string[]> {
  return page
    .locator("[data-message-id]")
    .evaluateAll((elements) =>
      elements
        .map((element) => element.getAttribute("data-message-id") ?? "")
        .filter((value) => value.length > 0),
    );
}

async function expectRenderedInventory(page: Page, inventory: ContinuityInventory): Promise<void> {
  await expect(page.getByTestId("chat-input-area")).toBeVisible({ timeout: 30_000 });
  const expectedIds = inventory.rows.map((row) => row.id);
  await expect.poll(() => renderedMessageIds(page), { timeout: 20_000 }).toEqual(expectedIds);
  for (const row of inventory.rows) {
    await expect(page.locator(`[data-message-id="${row.id}"]`)).toContainText(row.content);
  }
}

async function verifySessionAfterRestart(options: {
  page: Page;
  apiClient: ApiClient;
  backend: BackendContext;
  inventory: ContinuityInventory;
  live: boolean;
  prCapture: PrAssetCapture;
}): Promise<void> {
  const { page, apiClient, backend, inventory, live, prCapture } = options;
  const sqlRows = readInventory(backend.tmpDir, inventory.sessionId);
  expect(sqlRows).toEqual(inventory.rows);
  const messages = await apiClient.listSessionMessages(inventory.sessionId);
  const projected = messages.messages
    .filter((message) => message.type === "message")
    .map((message) => ({ id: message.id, content: message.content }));
  expect(projected).toEqual(inventory.rows);

  await page.goto(`/t/${inventory.taskId}`);
  await expectRenderedInventory(page, inventory);
  const summary = page.getByTestId("remote-continuity-summary");
  await expect(summary).toBeVisible();
  if (live) {
    await expect(summary).toHaveAttribute("data-state", "reconnecting");
    await expect(summary).toContainText("Reconnecting");
    const mobile = (page.viewportSize()?.width ?? 0) < 600;
    const details = summary.getByTestId("remote-continuity-details");
    if (mobile) await details.tap();
    else await details.click();
    const detailsPanel = page.getByTestId("remote-continuity-details-panel");
    await expect(detailsPanel.getByTestId("remote-continuity-detail-connection")).toHaveText(
      "Reconnecting",
    );
    await prCapture.screenshot("live-reconnecting-details", {
      caption: "Persisted remote session stays visibly reconnecting after backend restart",
    });
    if (mobile) await detailsPanel.getByRole("button", { name: "Close", exact: true }).tap();
    else await page.keyboard.press("Escape");
    await expect(detailsPanel).toBeHidden();
  } else {
    await expect(summary).toHaveAttribute("data-state", "stopped");
    await expect(summary.getByTestId("remote-continuity-warning")).toHaveText(
      "Saved messages haven't been checked. Check recent changes before continuing.",
    );
    await expect(summary.getByRole("status")).toHaveCount(1);
    await expect(page.getByTestId("remote-continuity-resume")).toBeVisible();
    const mobile = (page.viewportSize()?.width ?? 0) < 600;
    const details = summary.getByTestId("remote-continuity-details");
    if (mobile) await details.tap();
    else await details.click();
    const detailsPanel = page.getByTestId("remote-continuity-details-panel");
    await expect(detailsPanel.getByTestId("remote-continuity-detail-connection")).toHaveText(
      "Stopped",
    );
    await prCapture.screenshot("stopped-session-details", {
      caption: "Stopped remote session keeps recovery details available after backend restart",
    });
    if (mobile) await detailsPanel.getByRole("button", { name: "Close", exact: true }).tap();
    else await page.keyboard.press("Escape");
    await expect(detailsPanel).toBeHidden();
  }
  expect(await renderedMessageIds(page)).toEqual(inventory.rows.map((row) => row.id));
}

export async function verifyRemoteContinuityRestart(options: {
  page: Page;
  apiClient: ApiClient;
  backend: BackendContext;
  seedData: SeedData;
  prCapture: PrAssetCapture;
}): Promise<void> {
  const { page, apiClient, backend, seedData, prCapture } = options;
  const suffix = `${Date.now()}-${Math.random().toString(36).slice(2, 7)}`;
  const executor = await apiClient.createExecutor(`Continuity restart ${suffix}`, "sprites");
  const taskIds: string[] = [];
  let profileId = "";
  try {
    const profile = await apiClient.createExecutorProfile(executor.id, {
      name: `Continuity restart ${suffix}`,
      config: { offline_budget_minutes: "15" },
      env_vars: [{ key: "SPRITES_API_TOKEN", value: "e2e-token" }],
      prepare_script: "",
      cleanup_script: "",
    });
    profileId = profile.id;
    const live = await seedRemoteContinuitySession({
      apiClient,
      backend,
      seedData,
      executorId: executor.id,
      profileId: profile.id,
      label: "live",
      live: true,
      taskIds,
    });
    const stopped = await seedRemoteContinuitySession({
      apiClient,
      backend,
      seedData,
      executorId: executor.id,
      profileId: profile.id,
      label: "stopped",
      live: false,
      taskIds,
    });

    const liveBefore = await apiClient.getTaskSession(live.inventory.sessionId);
    expect(liveBefore.session.recovery_summary?.connection).toBe("connected");
    expect(liveBefore.session.recovery_summary?.history_integrity).toBe("verified");
    const stoppedBefore = await apiClient.getTaskSession(stopped.inventory.sessionId);
    expect(stoppedBefore.session.recovery_summary?.connection).toBe("stopped");
    expect(stoppedBefore.session.recovery_summary?.history_integrity).toBe("unverified");

    await backend.restart();

    expect(readInventory(backend.tmpDir, live.inventory.sessionId)).toEqual(live.inventory.rows);
    expect(readInventory(backend.tmpDir, stopped.inventory.sessionId)).toEqual(
      stopped.inventory.rows,
    );
    await verifySessionAfterRestart({
      page,
      apiClient,
      backend,
      inventory: live.inventory,
      live: true,
      prCapture,
    });
    await verifySessionAfterRestart({
      page,
      apiClient,
      backend,
      inventory: stopped.inventory,
      live: false,
      prCapture,
    });
  } finally {
    for (const taskId of taskIds) await apiClient.deleteTask(taskId).catch(() => undefined);
    if (profileId) await apiClient.deleteExecutorProfile(profileId).catch(() => undefined);
    await apiClient.deleteExecutor(executor.id).catch(() => undefined);
  }
}
