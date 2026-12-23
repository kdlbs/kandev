import fs from "node:fs";
import path from "node:path";
import type { RecoverySummary } from "../../lib/types/http";
import type { BackendContext } from "../fixtures/backend";
import type { SeedData } from "../fixtures/test-base";
import type { ApiClient, QueueSessionIdentityInput } from "./api-client";
import {
  readContinuityInventory,
  readContinuityOwnership,
  seedContinuityRestartDatabase,
} from "./remote-continuity-restart-database";
import { seedContinuityWorkspace } from "./remote-continuity-restart-workspace";

export {
  readContinuityInventory,
  readContinuityOwnership,
} from "./remote-continuity-restart-database";
export { readRetainedWorkspaceHash, sha256File } from "./remote-continuity-restart-workspace";

export type ContinuityInventory = {
  sessionId: string;
  taskId: string;
  rows: Array<{ id: string; content: string }>;
};

export type ContinuitySessionFixture = {
  id: string;
  taskId: string;
  name: string;
  agentProfileId: string;
  executionId: string;
  instanceId: string;
  incarnationId: string;
  streamId: string;
  nativeId: string;
  submissionId: string;
  harnessGeneration: number;
  highWater: number;
  queueIdentity: QueueSessionIdentityInput;
  inventory: ContinuityInventory;
};

export type ContinuityRestartFixture = {
  suffix: string;
  executorId: string;
  profileId: string;
  secretId: string;
  taskId: string;
  environmentId: string;
  spriteName: string;
  opus: ContinuitySessionFixture;
  luna: ContinuitySessionFixture;
  workspacePath: string;
  originalFile: string;
  fileHashBefore: string;
  ownershipBefore: string;
  queueBefore: QueueState;
  quotaHistoryText: string;
};

type QueueState = Awaited<ReturnType<ApiClient["getQueueStatus"]>>;
type PendingContinuitySession = {
  id: string;
  taskId: string;
  name: string;
  agentProfileId: string;
  executionId: string;
  instanceId: string;
  streamId: string;
  nativeId: string;
  startedAt: string;
  primary: boolean;
  queueIdentity: QueueSessionIdentityInput;
};
type SeedSessionOptions = {
  apiClient: ApiClient;
  seedData: SeedData;
  taskId: string;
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

async function seedSession(options: SeedSessionOptions): Promise<PendingContinuitySession> {
  const { apiClient, seedData, taskId, label, name, startedAt, suffix } = options;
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
  const queueIdentity = await apiClient.getQueueSessionIdentity(taskId, sessionId);
  return {
    id: sessionId,
    taskId,
    name,
    agentProfileId: seedData.agentProfileId,
    executionId,
    instanceId: executionId,
    streamId,
    nativeId: `native-${label}-${sessionId}`,
    startedAt,
    primary: options.primary,
    queueIdentity,
  };
}

async function seedLunaHistory(apiClient: ApiClient, sessionId: string): Promise<void> {
  await apiClient.seedSessionMessage(sessionId, {
    type: "message",
    content: LUNA_QUOTA_TEXT,
    authorType: "agent",
    createdAt: "2026-12-15T18:11:00.000Z",
  });
}

async function createOrUpdateResources(options: {
  apiClient: ApiClient;
  suffix: string;
}): Promise<{ executorId: string; profileId: string; secretId: string; spriteName: string }> {
  const { apiClient, suffix } = options;
  const executor = await apiClient.createExecutor(`Continuity restart ${suffix}`, "sprites");
  let secretId = "";
  let profileId = "";
  try {
    const secret = await apiClient.createSecret(`Continuity restart ${suffix}`, "e2e-token");
    secretId = secret.id;
    const profile = await apiClient.createExecutorProfile(executor.id, {
      name: `Continuity restart ${suffix}`,
      config: { offline_budget_minutes: "15" },
      env_vars: [{ key: "SPRITES_API_TOKEN", secret_id: secretId }],
      prepare_script: "",
      cleanup_script: "",
    });
    profileId = profile.id;
    return {
      executorId: executor.id,
      profileId: profile.id,
      secretId,
      spriteName: `kandev-e2e-cold-${suffix}`,
    };
  } catch (error) {
    if (profileId) await apiClient.deleteExecutorProfile(profileId).catch(() => undefined);
    if (secretId) await apiClient.deleteSecretIfPresent(secretId).catch(() => undefined);
    await apiClient.deleteExecutor(executor.id).catch(() => undefined);
    throw error;
  }
}

function makeSessionFixture(
  backend: BackendContext,
  taskId: string,
  pending: PendingContinuitySession,
  persistedSessions: ReturnType<typeof seedContinuityRestartDatabase>["sessions"],
): ContinuitySessionFixture {
  const persisted = persistedSessions.find((session) => session.id === pending.id);
  if (!persisted)
    throw new Error(`session ${pending.id} was not persisted in the continuity fixture`);
  return {
    ...pending,
    ...persisted,
    taskId,
    queueIdentity: pending.queueIdentity,
    inventory: {
      sessionId: pending.id,
      taskId,
      rows: readContinuityInventory(backend, pending.id),
    },
  };
}

async function seedRestartSessions(options: {
  apiClient: ApiClient;
  backend: BackendContext;
  seedData: SeedData;
  taskId: string;
  environmentId: string;
  executorId: string;
  profileId: string;
  secretId: string;
  spriteName: string;
  workspacePath: string;
  suffix: string;
}): Promise<{
  environmentId: string;
  opus: ContinuitySessionFixture;
  luna: ContinuitySessionFixture;
}> {
  const pendingOpus = await seedSession({
    apiClient: options.apiClient,
    seedData: options.seedData,
    taskId: options.taskId,
    suffix: options.suffix,
    label: "opus",
    name: "Opus",
    startedAt: "2026-12-15T18:00:00.000Z",
    primary: false,
  });
  const pendingLuna = await seedSession({
    apiClient: options.apiClient,
    seedData: options.seedData,
    taskId: options.taskId,
    suffix: options.suffix,
    label: "luna",
    name: "Luna",
    startedAt: "2026-12-15T18:01:00.000Z",
    primary: true,
  });
  await seedLunaHistory(options.apiClient, pendingLuna.id);
  const persisted = seedContinuityRestartDatabase({
    backend: options.backend,
    taskId: options.taskId,
    environmentId: options.environmentId,
    executorId: options.executorId,
    profileId: options.profileId,
    secretId: options.secretId,
    spriteName: options.spriteName,
    workspacePath: options.workspacePath,
    sessions: [pendingOpus, pendingLuna].map(
      ({ queueIdentity: _queueIdentity, taskId: _taskId, ...session }) => session,
    ),
  });
  return {
    environmentId: persisted.environmentId,
    opus: makeSessionFixture(options.backend, options.taskId, pendingOpus, persisted.sessions),
    luna: makeSessionFixture(options.backend, options.taskId, pendingLuna, persisted.sessions),
  };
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
  let secretId = "";
  let taskId = "";
  let workspacePath = "";
  let originalFile = "";
  try {
    const resources = await createOrUpdateResources({ apiClient, suffix });
    executorId = resources.executorId;
    profileId = resources.profileId;
    secretId = resources.secretId;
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
    const requestedEnvironmentId = `environment-${taskId}`;
    const workspace = seedContinuityWorkspace({ backend, spriteName: resources.spriteName });
    workspacePath = workspace.workspacePath;
    originalFile = workspace.originalFile;
    const sessions = await seedRestartSessions({
      apiClient,
      backend,
      seedData,
      taskId,
      environmentId: requestedEnvironmentId,
      executorId,
      profileId,
      secretId,
      spriteName: resources.spriteName,
      workspacePath,
      suffix,
    });
    const { environmentId, opus, luna } = sessions;
    await apiClient.setQueueAutoRun(luna.queueIdentity, false);
    await apiClient.queueMessage(luna.queueIdentity, "Queued work waits for Luna");
    const queueBefore = await apiClient.getQueueStatus(luna.queueIdentity);
    return {
      suffix,
      executorId,
      profileId,
      secretId,
      taskId,
      environmentId,
      spriteName: resources.spriteName,
      opus,
      luna,
      workspacePath,
      originalFile,
      fileHashBefore: workspace.fileHashBefore,
      ownershipBefore: readContinuityOwnership(backend, taskId),
      queueBefore,
      quotaHistoryText: LUNA_QUOTA_TEXT,
    };
  } catch (error) {
    if (originalFile) fs.rmSync(path.dirname(originalFile), { recursive: true, force: true });
    if (taskId) await apiClient.deleteTask(taskId).catch(() => undefined);
    if (profileId) await apiClient.deleteExecutorProfile(profileId).catch(() => undefined);
    if (secretId) await apiClient.deleteSecretIfPresent(secretId).catch(() => undefined);
    if (executorId) await apiClient.deleteExecutor(executorId).catch(() => undefined);
    throw error;
  }
}

export async function cleanupContinuityRestartFixture(
  apiClient: ApiClient,
  fixture: ContinuityRestartFixture | null,
  partial: {
    taskId?: string;
    profileId?: string;
    executorId?: string;
    secretId?: string;
    originalFile?: string;
  },
): Promise<void> {
  const resources = fixture ?? partial;
  const { taskId, profileId, executorId, secretId, originalFile } = resources;
  if (originalFile) fs.rmSync(path.dirname(originalFile), { recursive: true, force: true });
  if (taskId) await apiClient.deleteTask(taskId).catch(() => undefined);
  if (profileId) await apiClient.deleteExecutorProfile(profileId).catch(() => undefined);
  if (secretId) await apiClient.deleteSecretIfPresent(secretId).catch(() => undefined);
  if (executorId) await apiClient.deleteExecutor(executorId).catch(() => undefined);
}
