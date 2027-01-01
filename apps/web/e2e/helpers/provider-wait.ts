import path from "node:path";
import type { Page } from "@playwright/test";
import type { BackendContext } from "../fixtures/backend";
import type { SeedData } from "../fixtures/test-base";
import { SessionPage } from "../pages/session-page";
import type { ApiClient } from "./api-client";
import { DatabaseSync } from "./node-sqlite";
import { waitForSessionDone } from "./session";

const REPLY = "This is a simple mock response for e2e testing.";
export const QUEUED_PROMPT = "/e2e:simple-message";

type ProviderWaitTask = { taskId: string; sessionId: string };

async function startTask(
  apiClient: ApiClient,
  seedData: SeedData,
  agentProfileId: string,
  title: string,
  prompt: string,
): Promise<ProviderWaitTask> {
  const created = await apiClient.createTaskWithAgent(seedData.workspaceId, title, agentProfileId, {
    description: prompt,
    workflow_id: seedData.workflowId,
    workflow_step_id: seedData.startStepId,
    repository_ids: [seedData.repositoryId],
  });
  if (!created.session_id) throw new Error(`task ${title} started no session`);
  return { taskId: created.id, sessionId: created.session_id };
}

/**
 * Two idle sessions on one profile whose shared resource reports a usage limit
 * that resets two hours ahead. The open circuit is written straight to the
 * database, which the backend reads when it starts.
 */
export async function seedProviderLimit(
  apiClient: ApiClient,
  seedData: SeedData,
  backend: BackendContext,
  label: string,
) {
  const start = (title: string) =>
    startTask(apiClient, seedData, seedData.agentProfileId, `${label} ${title}`, QUEUED_PROMPT);
  const first = await start("first");
  const second = await start("second");
  await waitForSessionDone(
    apiClient,
    first.taskId,
    first.sessionId,
    "first session should be idle",
  );
  await waitForSessionDone(
    apiClient,
    second.taskId,
    second.sessionId,
    "second session should be idle",
  );
  openCircuit(backend, first.sessionId);
  await backend.restart();
  return { first, second };
}

/** Opens the circuit of the resource the session's execution was launched on. */
function openCircuit(backend: BackendContext, sessionId: string): void {
  const timestamp = (offsetMs: number) =>
    new Date(Date.now() + offsetMs).toISOString().replace("T", " ").replace("Z", "+00:00");
  const db = new DatabaseSync(path.join(backend.tmpDir, "kandev.db"));
  db.exec("PRAGMA busy_timeout = 30000");
  try {
    const running = db
      .prepare(
        `SELECT json_extract(metadata, '$.resource_circuit_identity.key') AS key
         FROM executors_running WHERE session_id = ?`,
      )
      .get(sessionId) as { key: string | null } | undefined;
    if (!running?.key) throw new Error(`session ${sessionId} captured no resource key`);
    db.prepare(
      `INSERT OR REPLACE INTO dynamic_resource_circuits
         (resource_key, state, until_at, code, failure_count, updated_at)
       VALUES (?, 'open', ?, 'quota_limited', 1, ?)`,
    ).run(running.key, timestamp(2 * 60 * 60 * 1000), timestamp(0));
  } finally {
    db.close();
  }
}

/** Seeds a waiting session carrying a confirmed account hold (no reset time). */
export async function seedHeldProfileWait(apiClient: ApiClient, seedData: SeedData, label: string) {
  const task = await apiClient.seedTask(seedData.workspaceId, `${label} held account`, {
    workflow_id: seedData.workflowId,
    workflow_step_id: seedData.startStepId,
  });
  const session = await apiClient.seedTaskSession(task.task_id, {
    state: "WAITING_FOR_INPUT",
    agentProfileId: seedData.agentProfileId,
    metadata: {
      fixed_profile_resource_wait: {
        incarnation_id: "held-e2e-incarnation",
        since: new Date().toISOString(),
        scope: "account_block",
        code: "account_blocked",
        provider_name: "Claude",
      },
    },
  });
  return { taskId: task.task_id, sessionId: session.session_id };
}

export async function openSession(page: Page, taskId: string): Promise<SessionPage> {
  await page.goto(`/t/${taskId}`);
  const session = new SessionPage(page);
  await session.waitForLoad();
  return session;
}

export async function replyCount(apiClient: ApiClient, sessionId: string): Promise<number> {
  const { messages } = await apiClient.listSessionMessages(sessionId);
  return messages.filter((message) => message.content.includes(REPLY)).length;
}
