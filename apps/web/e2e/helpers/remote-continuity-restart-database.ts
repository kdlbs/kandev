import path from "node:path";
import type { BackendContext } from "../fixtures/backend";
import { DatabaseSync } from "./node-sqlite";

export type ContinuitySessionSeed = {
  id: string;
  name: string;
  agentProfileId: string;
  executionId: string;
  instanceId: string;
  streamId: string;
  nativeId: string;
  startedAt: string;
  primary: boolean;
};

export type ContinuitySessionPersistence = ContinuitySessionSeed & {
  incarnationId: string;
  submissionId: string;
  harnessGeneration: number;
  highWater: number;
};

export type ContinuityRestartDatabaseState = {
  environmentId: string;
  sessions: ContinuitySessionPersistence[];
};

export type ContinuityRestartDatabaseSeed = {
  backend: BackendContext;
  taskId: string;
  environmentId: string;
  executorId: string;
  profileId: string;
  secretId: string;
  spriteName: string;
  workspacePath: string;
  sessions: ContinuitySessionSeed[];
};

type WorkspaceBinding = {
  environmentId: string;
  taskId: string;
  executorId: string;
  profileId: string;
  executorType: string;
  workspacePath: string;
  runtime: string;
  runningExecutorId: string;
  runningProfileId: string;
  sessionWorkspacePath: string;
  spriteName: string;
  spriteBackend: string;
};

const HARNESS_GENERATION = 2;
const HIGH_WATER = 1;

type ContinuityDatabase = ReturnType<typeof openDatabase>;

type SessionWriteContext = Pick<
  ContinuityRestartDatabaseSeed,
  | "taskId"
  | "environmentId"
  | "executorId"
  | "profileId"
  | "secretId"
  | "spriteName"
  | "workspacePath"
>;

function databasePath(backend: BackendContext): string {
  return path.join(backend.tmpDir, "kandev.db");
}

function openDatabase(backend: BackendContext, readOnly = false) {
  const database = new DatabaseSync(databasePath(backend), { readOnly });
  database.exec("PRAGMA busy_timeout = 10000");
  return database;
}

function seedTaskEnvironment(database: ContinuityDatabase, options: ContinuityRestartDatabaseSeed) {
  const row = database
    .prepare(
      `INSERT INTO task_environments (
         id, task_id, ownership_generation, executor_type, executor_id, executor_profile_id,
         control_port, status, workspace_path, container_id, sandbox_id, task_dir_name,
         created_at, updated_at
       ) VALUES (?, ?, 3, 'sprites', ?, ?, 8765, 'ready', ?, '', '', '', CURRENT_TIMESTAMP, CURRENT_TIMESTAMP)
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
    .get(
      options.environmentId,
      options.taskId,
      options.executorId,
      options.profileId,
      options.workspacePath,
    ) as { id?: string } | undefined;
  const environmentId = row?.id?.trim() ?? "";
  if (!environmentId) throw new Error(`task ${options.taskId} has no retained environment`);
  return environmentId;
}

function requireSessionIncarnation(
  database: ContinuityDatabase,
  taskId: string,
  sessionId: string,
) {
  const sessionRow = database
    .prepare("SELECT queue_incarnation_id FROM task_sessions WHERE id = ? AND task_id = ?")
    .get(sessionId, taskId) as { queue_incarnation_id?: string } | undefined;
  const incarnationId = sessionRow?.queue_incarnation_id?.trim() ?? "";
  if (!incarnationId) {
    throw new Error(`session ${sessionId} has no queue incarnation for restart recovery`);
  }
  return incarnationId;
}

function recoveryMetadata(
  session: ContinuitySessionSeed,
  incarnationId: string,
  submissionId: string,
) {
  const settledAt = new Date(Date.now() - 60_000).toISOString();
  return {
    settledAt,
    metadata: {
      phase: "settled",
      revision: 4,
      session_id: session.id,
      agent_execution_id: session.executionId,
      submission_id: submissionId,
      stream_id: session.streamId,
      incarnation_id: incarnationId,
      harness_generation: HARNESS_GENERATION,
      prompt_generation: 3,
      updated_at: settledAt,
    },
  };
}

function seedTaskSession(
  database: ContinuityDatabase,
  context: SessionWriteContext,
  session: ContinuitySessionSeed,
  incarnationId: string,
  recovery: Record<string, unknown>,
) {
  const executorSnapshot = JSON.stringify({
    executor_type: "sprites",
    executor_name: "Sprites",
    executor_id: context.executorId,
    executor_profile_id: context.profileId,
  });
  database
    .prepare(
      `UPDATE task_sessions
       SET executor_id = ?, executor_profile_id = ?,
           execution_profile_id = agent_profile_id, executor_snapshot = ?,
           task_environment_id = ?, workspace_path = ?, state = 'WAITING_FOR_INPUT',
           name = ?, is_primary = ?, queue_incarnation_id = ?, metadata = ?,
           updated_at = CURRENT_TIMESTAMP
       WHERE id = ? AND task_id = ?`,
    )
    .run(
      context.executorId,
      context.profileId,
      executorSnapshot,
      context.environmentId,
      context.workspacePath,
      session.name,
      session.primary ? 1 : 0,
      incarnationId,
      JSON.stringify({ agent_delivery_recovery: recovery }),
      session.id,
      context.taskId,
    );
}

function seedRunningExecutor(
  database: ContinuityDatabase,
  context: SessionWriteContext,
  session: ContinuitySessionSeed,
  now: string,
) {
  const metadata = JSON.stringify({
    delivery_retention: "journaled",
    offline_budget_minutes: "15",
    delivery_stream_id: session.streamId,
    delivery_harness_generation: String(HARNESS_GENERATION),
    durable_journal_path: `/home/sprite/.kandev/agentctl-journals/${session.id}/delivery.bbolt`,
    durable_journal_owner_id: session.id,
    env_secret_id_SPRITES_API_TOKEN: context.secretId,
    sprite_name: context.spriteName,
    sprite_backend: "sprites_1",
    sprite_state: "running",
    task_environment_id: context.environmentId,
  });
  database
    .prepare(
      `INSERT INTO executors_running
         (id, session_id, task_id, execution_profile_id, executor_id, runtime, status,
          resumable, agent_execution_id, worktree_path, metadata, created_at, updated_at)
       VALUES (?, ?, ?, ?, ?, 'sprites', 'running', 1, ?, ?, ?, ?, ?)
       ON CONFLICT(session_id) DO UPDATE SET
         task_id = excluded.task_id,
         execution_profile_id = excluded.execution_profile_id,
         executor_id = excluded.executor_id,
         runtime = excluded.runtime,
         status = excluded.status,
         resumable = excluded.resumable,
         agent_execution_id = excluded.agent_execution_id,
         worktree_path = excluded.worktree_path,
         metadata = excluded.metadata,
         updated_at = excluded.updated_at`,
    )
    .run(
      session.id,
      session.id,
      context.taskId,
      session.agentProfileId,
      context.executorId,
      session.executionId,
      context.workspacePath,
      metadata,
      now,
      now,
    );
}

function seedHarnessGeneration(
  database: ContinuityDatabase,
  context: SessionWriteContext,
  session: ContinuitySessionSeed,
  incarnationId: string,
  settledAt: string,
) {
  database
    .prepare(
      `INSERT INTO harness_session_generations
         (session_id, incarnation_id, generation, predecessor_generation, native_session_id,
          agent_type, adapter_version, original_workspace, current_workspace,
          native_state_reference, creation_reason, created_at, committed_at)
       VALUES (?, ?, ?, 0, ?, '', '', ?, ?, '', 'initial', ?, ?)
       ON CONFLICT(session_id, incarnation_id, generation) DO UPDATE SET
         native_session_id = excluded.native_session_id,
         original_workspace = excluded.original_workspace,
         current_workspace = excluded.current_workspace,
         creation_reason = excluded.creation_reason,
         committed_at = excluded.committed_at`,
    )
    .run(
      session.id,
      incarnationId,
      HARNESS_GENERATION,
      session.nativeId,
      context.workspacePath,
      context.workspacePath,
      settledAt,
      settledAt,
    );
}

function seedSettledSubmission(
  database: ContinuityDatabase,
  session: ContinuitySessionSeed,
  incarnationId: string,
  submissionId: string,
  settledAt: string,
) {
  const payload = Buffer.from(`Original settled submission for ${session.name}`, "utf8");
  database
    .prepare(
      `INSERT INTO agent_delivery_submissions
         (id, session_id, incarnation_id, harness_generation, owner_generation,
          payload_hash, payload, state, outcome, payload_bytes, created_at, updated_at)
       VALUES (?, ?, ?, ?, ?, ?, ?, 'completed', 'completed', ?, ?, ?)
       ON CONFLICT(id) DO UPDATE SET
         session_id = excluded.session_id,
         incarnation_id = excluded.incarnation_id,
         harness_generation = excluded.harness_generation,
         owner_generation = excluded.owner_generation,
         payload_hash = excluded.payload_hash,
         payload = excluded.payload,
         state = excluded.state,
         outcome = excluded.outcome,
         payload_bytes = excluded.payload_bytes,
         updated_at = excluded.updated_at`,
    )
    .run(
      submissionId,
      session.id,
      incarnationId,
      HARNESS_GENERATION,
      HARNESS_GENERATION,
      `settled-${session.id}`,
      payload,
      payload.byteLength,
      settledAt,
      settledAt,
    );
}

function seedDeliveryCursor(
  database: ContinuityDatabase,
  session: ContinuitySessionSeed,
  incarnationId: string,
  settledAt: string,
) {
  database
    .prepare(
      `INSERT INTO agent_delivery_cursors
         (stream_id, session_id, incarnation_id, harness_generation,
          received_sequence, projected_sequence, remote_high_water, updated_at)
       VALUES (?, ?, ?, ?, ?, ?, ?, ?)
       ON CONFLICT(stream_id) DO UPDATE SET
         session_id = excluded.session_id,
         incarnation_id = excluded.incarnation_id,
         harness_generation = excluded.harness_generation,
         received_sequence = excluded.received_sequence,
         projected_sequence = excluded.projected_sequence,
         remote_high_water = excluded.remote_high_water,
         updated_at = excluded.updated_at`,
    )
    .run(
      session.streamId,
      session.id,
      incarnationId,
      HARNESS_GENERATION,
      HIGH_WATER,
      HIGH_WATER,
      HIGH_WATER,
      settledAt,
    );
}

function seedContinuitySession(
  database: ContinuityDatabase,
  context: SessionWriteContext,
  session: ContinuitySessionSeed,
): ContinuitySessionPersistence {
  if (session.instanceId !== session.executionId) {
    throw new Error(`session ${session.id} instance and execution IDs must match`);
  }
  const incarnationId = requireSessionIncarnation(database, context.taskId, session.id);
  const submissionId = `submission-${session.id}`;
  const { settledAt, metadata } = recoveryMetadata(session, incarnationId, submissionId);
  seedTaskSession(database, context, session, incarnationId, metadata);
  // Seeding transcript messages opens a turn. These historical prompts already finished.
  database
    .prepare(
      "UPDATE task_session_turns SET completed_at = ? WHERE task_session_id = ? AND completed_at IS NULL",
    )
    .run(new Date().toISOString(), session.id);
  seedRunningExecutor(database, context, session, new Date().toISOString());
  seedHarnessGeneration(database, context, session, incarnationId, settledAt);
  seedSettledSubmission(database, session, incarnationId, submissionId, settledAt);
  seedDeliveryCursor(database, session, incarnationId, settledAt);
  return {
    ...session,
    incarnationId,
    submissionId,
    harnessGeneration: HARNESS_GENERATION,
    highWater: HIGH_WATER,
  };
}

export function seedContinuityRestartDatabase(
  options: ContinuityRestartDatabaseSeed,
): ContinuityRestartDatabaseState {
  const database = openDatabase(options.backend);
  try {
    database.exec("BEGIN IMMEDIATE");
    const environmentId = seedTaskEnvironment(database, options);
    const context: SessionWriteContext = { ...options, environmentId };
    const persisted = options.sessions.map((session) =>
      seedContinuitySession(database, context, session),
    );
    database.exec("COMMIT");
    return { environmentId, sessions: persisted };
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
    const environment = database
      .prepare(
        `SELECT id, task_id, ownership_generation, executor_type, executor_id,
                executor_profile_id, workspace_path
         FROM task_environments WHERE task_id = ? AND retired_at IS NULL`,
      )
      .all(taskId);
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
    return JSON.stringify({ environment, sessions, running });
  } finally {
    database.close();
  }
}

function matchesRetainedWorkspaceIdentity(
  row: {
    environment_id: string;
    task_id: string;
    executor_id: string;
    executor_profile_id: string;
    executor_type: string;
    workspace_path: string;
    session_workspace_path: string;
    running_executor_id: string;
    running_profile_id: string;
    runtime: string;
  },
  identity: {
    taskId: string;
    environmentId: string;
    executorId: string;
    profileId: string;
    spriteName: string;
  },
  metadata: Record<string, unknown>,
  workspacePath: string,
  backendRoot: string,
): boolean {
  const isWithinBackend =
    workspacePath === backendRoot || workspacePath.startsWith(`${backendRoot}${path.sep}`);
  const sameWorkspace = path.resolve(row.session_workspace_path) === workspacePath;
  const sameProvider =
    metadata.sprite_name === identity.spriteName &&
    metadata.task_environment_id === identity.environmentId;
  return (
    row.environment_id === identity.environmentId &&
    row.task_id === identity.taskId &&
    row.executor_id === identity.executorId &&
    row.executor_profile_id === identity.profileId &&
    row.executor_type === "sprites" &&
    row.running_executor_id === identity.executorId &&
    row.runtime === "sprites" &&
    sameWorkspace &&
    sameProvider &&
    isWithinBackend
  );
}

export function readContinuityWorkspaceBinding(
  backend: BackendContext,
  identity: {
    taskId: string;
    environmentId: string;
    executorId: string;
    profileId: string;
    spriteName: string;
    sessionId: string;
  },
): WorkspaceBinding {
  const database = openDatabase(backend, true);
  try {
    const row = database
      .prepare(
        `SELECT te.id AS environment_id, te.task_id, te.executor_id, te.executor_profile_id,
                te.executor_type, te.workspace_path, ts.workspace_path AS session_workspace_path,
                er.executor_id AS running_executor_id, er.execution_profile_id AS running_profile_id,
                er.runtime, er.metadata
         FROM task_environments te
         JOIN task_sessions ts ON ts.task_environment_id = te.id
         JOIN executors_running er ON er.session_id = ts.id AND er.execution_profile_id = ts.agent_profile_id
         WHERE te.id = ? AND te.task_id = ? AND ts.id = ? AND er.task_id = ?`,
      )
      .get(identity.environmentId, identity.taskId, identity.sessionId, identity.taskId) as
      | {
          environment_id: string;
          task_id: string;
          executor_id: string;
          executor_profile_id: string;
          executor_type: string;
          workspace_path: string;
          session_workspace_path: string;
          running_executor_id: string;
          running_profile_id: string;
          runtime: string;
          metadata: string;
        }
      | undefined;
    if (!row)
      throw new Error(
        `session ${identity.sessionId} is not bound to its retained task environment`,
      );
    const metadata = JSON.parse(row.metadata) as Record<string, unknown>;
    const workspacePath = path.resolve(row.workspace_path);
    const expectedRoot = path.resolve(backend.tmpDir);
    if (!matchesRetainedWorkspaceIdentity(row, identity, metadata, workspacePath, expectedRoot)) {
      throw new Error(
        `retained provider workspace identity changed for session ${identity.sessionId}`,
      );
    }
    return {
      environmentId: row.environment_id,
      taskId: row.task_id,
      executorId: row.executor_id,
      profileId: row.executor_profile_id,
      executorType: row.executor_type,
      workspacePath,
      runtime: row.runtime,
      runningExecutorId: row.running_executor_id,
      runningProfileId: row.running_profile_id,
      sessionWorkspacePath: path.resolve(row.session_workspace_path),
      spriteName: String(metadata.sprite_name),
      spriteBackend: String(metadata.sprite_backend ?? ""),
    };
  } finally {
    database.close();
  }
}
