import crypto from "node:crypto";
import fs from "node:fs";
import path from "node:path";
import type { RecoverySummary } from "../../lib/types/http";
import type { BackendContext } from "../fixtures/backend";
import type { SeedData } from "../fixtures/test-base";
import type { ApiClient, QueueSessionIdentityInput } from "./api-client";
import { DatabaseSync } from "./node-sqlite";

export type ContinuityInventory = {
  sessionId: string;
  taskId: string;
  rows: Array<{ id: string; content: string }>;
};

export type ContinuitySessionFixture = {
  id: string;
  taskId: string;
  name: string;
  executionId: string;
  queueIdentity: QueueSessionIdentityInput;
  inventory: ContinuityInventory;
};

export type ContinuityRestartFixture = {
  suffix: string;
  executorId: string;
  profileId: string;
  taskId: string;
  opus: ContinuitySessionFixture;
  luna: ContinuitySessionFixture;
  originalFile: string;
  fileHashBefore: string;
  ownershipBefore: string;
  queueBefore: QueueState;
  quotaHistoryText: string;
};

type QueueState = Awaited<ReturnType<ApiClient["getQueueStatus"]>>;
type SeedSessionOptions = {
  apiClient: ApiClient;
  backend: BackendContext;
  seedData: SeedData;
  taskId: string;
  executorId: string;
  profileId: string;
  spriteName: string;
  suffix: string;
  label: "opus" | "luna";
  name: string;
  startedAt: string;
  primary: boolean;
  metadata?: Record<string, unknown>;
};

const LUNA_QUOTA_TEXT = "Previous turn hit usage limit";

export const LUNA_DRAFT = "Luna preserved draft";
export const OPUS_DRAFT = "Opus healthy draft";
export const LUNA_ATTACHMENT = "luna-recovery.txt";

export function healthySummary(): Partial<RecoverySummary> {
  return {
    connection: "connected",
    history_integrity: "verified",
    output_recovery: "journaled",
    offline_cancellation: "supported",
    turn_disposition: "completed",
    safe_action: "none",
    workspace_lost: false,
    send_blocked: false,
    stage: undefined,
    reason: undefined,
    last_progress_at: undefined,
    recheck_allowed: false,
  };
}

export function activeLunaSummary(overrides: Partial<RecoverySummary>): Partial<RecoverySummary> {
  return {
    connection: "reconnecting",
    history_integrity: "unverified",
    output_recovery: "journaled",
    offline_cancellation: "supported",
    turn_disposition: "unknown",
    safe_action: "none",
    workspace_lost: false,
    send_blocked: false,
    stage: "checking",
    reason: undefined,
    recheck_allowed: true,
    last_progress_at: new Date().toISOString(),
    ...overrides,
  };
}

export function stoppedResumeSummary(): Partial<RecoverySummary> {
  return {
    connection: "stopped",
    history_integrity: "verified",
    output_recovery: "journaled",
    offline_cancellation: "supported",
    turn_disposition: "stopped",
    safe_action: "resume",
    workspace_lost: false,
    send_blocked: false,
    stage: undefined,
    reason: undefined,
    last_progress_at: undefined,
    recheck_allowed: false,
  };
}

export function queueSnapshot(queue: {
  count: number;
  auto_run: boolean;
  entries: Array<{ id: string; position: number; content: string; queued_by: string }>;
}) {
  return {
    count: queue.count,
    auto_run: queue.auto_run,
    entries: queue.entries.map((entry) => ({
      id: entry.id,
      position: entry.position,
      content: entry.content,
      queued_by: entry.queued_by,
    })),
  };
}

function databasePath(backend: BackendContext): string {
  return path.join(backend.tmpDir, "kandev.db");
}

function openDatabase(backend: BackendContext, readOnly = false) {
  const database = new DatabaseSync(databasePath(backend), { readOnly });
  database.exec("PRAGMA busy_timeout = 10000");
  return database;
}

export function readContinuityInventory(
  backend: BackendContext,
  sessionId: string,
): Array<{ id: string; content: string }> {
  const database = openDatabase(backend, true);
  try {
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

export function readContinuityOwnership(backend: BackendContext, taskId: string): string {
  const database = openDatabase(backend, true);
  try {
    const sessions = database
      .prepare(
        `SELECT id, task_id, executor_id, executor_profile_id, execution_profile_id,
                task_environment_id, queue_incarnation_id, name, is_primary
         FROM task_sessions WHERE task_id = ? ORDER BY id`,
      )
      .all(taskId);
    const running = database
      .prepare(
        `SELECT session_id, task_id, agent_execution_id, executor_id, execution_profile_id,
                runtime, resumable
         FROM executors_running WHERE task_id = ? ORDER BY session_id`,
      )
      .all(taskId);
    return JSON.stringify({ sessions, running });
  } finally {
    database.close();
  }
}

export function sha256File(filePath: string): string {
  return crypto.createHash("sha256").update(fs.readFileSync(filePath)).digest("hex");
}

async function seedSession(options: SeedSessionOptions): Promise<ContinuitySessionFixture> {
  const { apiClient, backend, seedData, taskId, label, name, startedAt, suffix } = options;
  const { session_id: sessionId } = await apiClient.seedTaskSession(taskId, {
    sessionId: `${label}-${suffix}`,
    state: "WAITING_FOR_INPUT",
    agentProfileId: seedData.agentProfileId,
    startedAt,
    metadata: options.metadata,
  });
  for (let index = 1; index <= 5; index += 1) {
    await apiClient.seedSessionMessage(sessionId, {
      type: "message",
      content:
        index === 1 ? `${name} original conversation message` : `Continuity ${name} event ${index}`,
      authorType: "agent",
      createdAt: new Date(Date.parse(startedAt) + index * 2_000).toISOString(),
    });
  }
  const streamId = `stream-${label}-${sessionId}`;
  const executionId = `execution-${label}-${sessionId}`;
  const database = openDatabase(backend);
  try {
    const sessionRow = database
      .prepare("SELECT queue_incarnation_id FROM task_sessions WHERE id = ?")
      .get(sessionId) as { queue_incarnation_id?: string } | undefined;
    const incarnationId = sessionRow?.queue_incarnation_id ?? "";
    database
      .prepare(
        `UPDATE task_sessions
         SET executor_id = ?, executor_profile_id = ?, execution_profile_id = agent_profile_id,
             state = 'IDLE', name = ?, is_primary = 0
         WHERE id = ?`,
      )
      .run(options.executorId, options.profileId, name, sessionId);
    const now = new Date().toISOString();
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
        taskId,
        options.profileId,
        options.executorId,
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
  } finally {
    database.close();
  }
  const queueIdentity = await apiClient.getQueueSessionIdentity(taskId, sessionId);
  return {
    id: sessionId,
    taskId,
    name,
    executionId,
    queueIdentity,
    inventory: { sessionId, taskId, rows: readContinuityInventory(backend, sessionId) },
  };
}

function seedSharedTaskEnvironment(options: {
  backend: BackendContext;
  taskId: string;
  executorId: string;
  profileId: string;
  sessionIds: string[];
}) {
  const { backend, taskId, executorId, profileId, sessionIds } = options;
  const database = openDatabase(backend);
  try {
    database.exec("BEGIN IMMEDIATE");
    const environmentId = `environment-${taskId}`;
    database
      .prepare(
        `INSERT INTO task_environments (
           id, task_id, executor_type, executor_id, executor_profile_id,
           control_port, status, workspace_path, container_id, sandbox_id,
           task_dir_name, created_at, updated_at
         ) VALUES (?, ?, 'sprites', ?, ?, 8765, 'ready', '', '', '', '', CURRENT_TIMESTAMP, CURRENT_TIMESTAMP)
         ON CONFLICT(task_id) WHERE retired_at IS NULL DO UPDATE SET
           executor_type = excluded.executor_type,
           executor_id = excluded.executor_id,
           executor_profile_id = excluded.executor_profile_id,
           control_port = excluded.control_port,
           status = excluded.status,
           workspace_path = excluded.workspace_path,
           container_id = excluded.container_id,
           sandbox_id = excluded.sandbox_id,
           task_dir_name = excluded.task_dir_name,
           updated_at = CURRENT_TIMESTAMP
         RETURNING id`,
      )
      .get(environmentId, taskId, executorId, profileId);
    const update = database.prepare(
      "UPDATE task_sessions SET task_environment_id = ? WHERE id = ?",
    );
    for (const sessionId of sessionIds) update.run(environmentId, sessionId);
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

async function seedLunaHistory(apiClient: ApiClient, sessionId: string): Promise<void> {
  await apiClient.seedSessionMessage(sessionId, {
    type: "message",
    content: LUNA_QUOTA_TEXT,
    authorType: "agent",
    createdAt: "2026-12-15T18:11:00.000Z",
  });
}

async function createOrUpdateResources(
  options: Omit<SeedSessionOptions, "taskId" | "label" | "name" | "startedAt" | "primary">,
): Promise<{ executorId: string; profileId: string; spriteName: string }> {
  const { apiClient, suffix } = options;
  const executor = await apiClient.createExecutor(`Continuity restart ${suffix}`, "sprites");
  try {
    const profile = await apiClient.createExecutorProfile(executor.id, {
      name: `Continuity restart ${suffix}`,
      config: { offline_budget_minutes: "15" },
      env_vars: [{ key: "SPRITES_API_TOKEN", value: "e2e-token" }],
      prepare_script: "",
      cleanup_script: "",
    });
    return {
      executorId: executor.id,
      profileId: profile.id,
      spriteName: `kandev-e2e-cold-${suffix}`,
    };
  } catch (error) {
    await apiClient.deleteExecutor(executor.id).catch(() => undefined);
    throw error;
  }
}

export async function seedContinuityRestartFixture(options: {
  apiClient: ApiClient;
  backend: BackendContext;
  seedData: SeedData;
}): Promise<ContinuityRestartFixture> {
  const { apiClient, backend, seedData } = options;
  const suffix = `${Date.now()}-${Math.random().toString(36).slice(2, 7)}`;
  let executorId = "";
  let profileId = "";
  let taskId = "";
  try {
    const resources = await createOrUpdateResources({
      apiClient,
      backend,
      seedData,
      executorId: "",
      profileId: "",
      spriteName: "",
      suffix,
    });
    executorId = resources.executorId;
    profileId = resources.profileId;
    const task = await apiClient.createTask(
      seedData.workspaceId,
      `Remote continuity restart ${suffix}`,
      {
        workflow_id: seedData.workflowId,
        workflow_step_id: seedData.startStepId,
        agent_profile_id: seedData.agentProfileId,
      },
    );
    taskId = task.id;
    const shared = {
      apiClient,
      backend,
      seedData,
      taskId,
      executorId,
      profileId,
      spriteName: resources.spriteName,
      suffix,
    };
    const opus = await seedSession({
      ...shared,
      label: "opus",
      name: "Opus",
      startedAt: "2026-12-15T18:00:00.000Z",
      primary: false,
    });
    const luna = await seedSession({
      ...shared,
      label: "luna",
      name: "Luna",
      startedAt: "2026-12-15T18:01:00.000Z",
      primary: true,
    });
    seedSharedTaskEnvironment({
      backend,
      taskId,
      executorId,
      profileId,
      sessionIds: [opus.id, luna.id],
    });
    await seedLunaHistory(apiClient, luna.id);
    luna.inventory = {
      sessionId: luna.id,
      taskId,
      rows: readContinuityInventory(backend, luna.id),
    };
    await apiClient.setQueueAutoRun(luna.queueIdentity, false);
    await apiClient.queueMessage(luna.queueIdentity, "Queued work waits for Luna");
    const queueBefore = await apiClient.getQueueStatus(luna.queueIdentity);
    const originalFile = path.join(backend.tmpDir, "continuity-workspace", "luna-original.txt");
    fs.mkdirSync(path.dirname(originalFile), { recursive: true });
    fs.writeFileSync(originalFile, "preserved workspace bytes\n", "utf8");
    return {
      suffix,
      executorId,
      profileId,
      taskId,
      opus,
      luna,
      originalFile,
      fileHashBefore: sha256File(originalFile),
      ownershipBefore: readContinuityOwnership(backend, taskId),
      queueBefore,
      quotaHistoryText: LUNA_QUOTA_TEXT,
    };
  } catch (error) {
    if (taskId) await apiClient.deleteTask(taskId).catch(() => undefined);
    if (profileId) await apiClient.deleteExecutorProfile(profileId).catch(() => undefined);
    if (executorId) await apiClient.deleteExecutor(executorId).catch(() => undefined);
    throw error;
  }
}

export async function cleanupContinuityRestartFixture(
  apiClient: ApiClient,
  fixture: ContinuityRestartFixture | null,
  partial: { taskId?: string; profileId?: string; executorId?: string; originalFile?: string },
): Promise<void> {
  const taskId = fixture?.taskId ?? partial.taskId;
  const profileId = fixture?.profileId ?? partial.profileId;
  const executorId = fixture?.executorId ?? partial.executorId;
  const originalFile = fixture?.originalFile ?? partial.originalFile;
  if (originalFile) fs.rmSync(originalFile, { force: true });
  if (taskId) await apiClient.deleteTask(taskId).catch(() => undefined);
  if (profileId) await apiClient.deleteExecutorProfile(profileId).catch(() => undefined);
  if (executorId) await apiClient.deleteExecutor(executorId).catch(() => undefined);
}
