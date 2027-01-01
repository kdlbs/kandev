import { expect, type Page } from "@playwright/test";
import path from "node:path";
import type { BackendContext } from "../fixtures/backend";
import type { SeedData } from "../fixtures/test-base";
import { SessionPage } from "../pages/session-page";
import type { ApiClient } from "./api-client";
import { assertNoDocumentHorizontalOverflow } from "./layout-assertions";
import { DatabaseSync } from "./node-sqlite";
import { checkRecoveryNoticeAction } from "./recovery-notice";

const PREPARE_OUTPUT_TEXT = "Installing backend dependencies...";
const ANSI_DEPENDENCIES = `\u001b[36m${PREPARE_OUTPUT_TEXT}\u001b[0m`;
const EXIT_137_ERROR = "prepare script failed: exit status 137 (killed by SIGKILL, possible OOM)";
export const CONTRIBUTION_FETCH_FAILURE = "contribution source fetch failed (HTTP 504)";

function updateSeededSessionRow(options: {
  backend: BackendContext;
  sessionId: string;
  executorId: string;
  executorProfileId: string;
  executorType: string;
}) {
  const { backend, sessionId, executorId, executorProfileId, executorType } = options;
  const database = new DatabaseSync(path.join(backend.tmpDir, "kandev.db"));
  try {
    database.exec("PRAGMA busy_timeout = 10000");
    database
      .prepare(
        `UPDATE task_sessions
         SET executor_id = ?, executor_profile_id = ?, executor_snapshot = ?
         WHERE id = ?`,
      )
      .run(
        executorId,
        executorProfileId,
        JSON.stringify({ executor_type: executorType, executor_name: "Sprites" }),
        sessionId,
      );
  } finally {
    database.close();
  }
}

export type FreshRemoteFailureFixture = {
  taskId: string;
  sessionId: string;
  siblingSessionId?: string;
  cleanup: () => Promise<void>;
};

export async function assertContributionFetchRecovery(
  page: Page,
  fixture: FreshRemoteFailureFixture,
  touch: boolean,
) {
  await page.goto(`/t/${fixture.taskId}?sessionId=${fixture.sessionId}`);
  await page.reload();
  const session = new SessionPage(page);
  await session.waitForLoad();
  const panel = session.activeChat().getByTestId("prepare-progress-panel");
  const details = panel.getByRole("button", { name: /show preparation details/i });
  if (touch) await details.tap();
  else await details.click();
  await expect(panel.getByText(CONTRIBUTION_FETCH_FAILURE, { exact: true })).toBeVisible();
  const card = session.activeChat().getByTestId("session-recovery-card");
  await checkRecoveryNoticeAction(page, card, "recovery-fresh-button", async (button) => {
    await expect(button).toContainText("Retry setup");
  });
  await assertNoDocumentHorizontalOverflow(page, "contribution fetch failure");
}

export async function seedFreshRemoteFailureTask(options: {
  apiClient: ApiClient;
  backend: BackendContext;
  seedData: SeedData;
  title: string;
  withSiblingSession?: boolean;
  prepareError?: string;
}): Promise<FreshRemoteFailureFixture> {
  const { apiClient, backend, seedData, title, withSiblingSession = false } = options;
  const prepareError = options.prepareError ?? EXIT_137_ERROR;
  const suffix = `${Date.now()}-${Math.random().toString(36).slice(2, 8)}`;
  const executor = await apiClient.createExecutor(`Remote failure ${suffix}`, "sprites");
  const profile = await apiClient.createExecutorProfile(executor.id, {
    name: `Remote failure profile ${suffix}`,
    config: { offline_budget_minutes: "15" },
    env_vars: [{ key: "SPRITES_API_TOKEN", value: "e2e-token" }],
    prepare_script: "",
    cleanup_script: "",
  });
  const task = await apiClient.createTask(seedData.workspaceId, title, {
    workflow_id: seedData.workflowId,
    workflow_step_id: seedData.startStepId,
    executor_profile_id: profile.id,
    repository_ids: [seedData.repositoryId],
  });
  const occurredAt = new Date().toISOString();
  const stamp = `fresh-remote-failure-${suffix}`;
  const sessionId = `fresh-remote-failure-session-${suffix}`;
  await apiClient.seedTaskSession(task.id, {
    state: "FAILED",
    sessionId,
    agentProfileId: seedData.agentProfileId,
    completedAt: occurredAt,
    errorMessage: "Environment setup failed before the agent started.",
    metadata: {
      prepare_result: {
        status: "failed",
        error_message: prepareError,
        steps: [
          { name: "Validate repository", status: "completed" },
          {
            name: "Running prepare script",
            status: "failed",
            output: `cloning repository\n${ANSI_DEPENDENCIES}\nDownloading dependencies...`,
            error: prepareError,
          },
        ],
      },
      last_agent_error: {
        message: "The agent could not start.",
        ...(options.prepareError ? { details: prepareError } : {}),
        occurred_at: occurredAt,
        phase: "bootstrap",
        scope: "session",
        stamp,
      },
    },
  });
  updateSeededSessionRow({
    backend,
    sessionId,
    executorId: executor.id,
    executorProfileId: profile.id,
    executorType: "sprites",
  });
  await apiClient.seedSessionMessage(sessionId, {
    type: "status",
    content: "Agent startup failed: The agent could not start.",
    createdAt: occurredAt,
    metadata: {
      recovery_actions: true,
      scope: "session",
      error_stamp: stamp,
      phase: "bootstrap",
      workspace_restorable: false,
      has_resume_token: false,
      actions: [
        {
          type: "ws_request",
          label: "Start fresh session",
          icon: "player-play",
          test_id: "recovery-fresh-button",
          tooltip: "Starting fresh uses the same workspace without previous conversation context.",
          params: {
            method: "session.recover",
            payload: { task_id: task.id, session_id: sessionId, action: "fresh_start" },
          },
        },
      ],
    },
  });
  await apiClient.setPrimarySession(sessionId);
  let siblingSessionId: string | undefined;
  if (withSiblingSession) {
    siblingSessionId = `fresh-remote-sibling-${suffix}`;
    await apiClient.seedTaskSession(task.id, {
      state: "WAITING_FOR_INPUT",
      sessionId: siblingSessionId,
      agentProfileId: seedData.agentProfileId,
      startedAt: new Date(Date.parse(occurredAt) + 1000).toISOString(),
    });
    updateSeededSessionRow({
      backend,
      sessionId: siblingSessionId,
      executorId: executor.id,
      executorProfileId: profile.id,
      executorType: "sprites",
    });
  }
  return {
    taskId: task.id,
    sessionId,
    siblingSessionId,
    cleanup: async () => {
      await apiClient.deleteTask(task.id).catch(() => undefined);
      await apiClient.deleteExecutorProfile(profile.id).catch(() => undefined);
      await apiClient.deleteExecutor(executor.id).catch(() => undefined);
    },
  };
}

export async function seedFailedSiblingSession(options: {
  apiClient: ApiClient;
  backend: BackendContext;
  seedData: SeedData;
  taskId: string;
  environmentId: string;
  workspacePath: string;
}): Promise<string> {
  const { apiClient, backend, seedData, taskId, environmentId, workspacePath } = options;
  const now = new Date();
  const occurredAt = now.toISOString();
  const sessionId = `failed-sibling-${Date.now()}-${Math.random().toString(36).slice(2, 8)}`;
  await apiClient.seedTaskSession(taskId, {
    state: "FAILED",
    sessionId,
    agentProfileId: seedData.agentProfileId,
    startedAt: new Date(now.getTime() - 2000).toISOString(),
    completedAt: occurredAt,
    errorMessage: "Agent startup failed on the shared environment.",
    metadata: {
      last_agent_error: {
        message: "The agent could not start.",
        occurred_at: occurredAt,
        phase: "bootstrap",
        scope: "session",
        stamp: `failed-sibling-${sessionId}`,
      },
    },
  });
  const database = new DatabaseSync(path.join(backend.tmpDir, "kandev.db"));
  try {
    database.exec("PRAGMA busy_timeout = 10000");
    const sibling = database
      .prepare(
        `SELECT executor_id, executor_profile_id, executor_snapshot
         FROM task_sessions
         WHERE task_id = ? AND id <> ? AND executor_id <> ''
         ORDER BY is_primary DESC, updated_at DESC
         LIMIT 1`,
      )
      .get(taskId, sessionId) as
      | {
          executor_id?: string;
          executor_profile_id?: string;
          executor_snapshot?: string;
        }
      | undefined;
    database
      .prepare(
        `UPDATE task_sessions
         SET task_environment_id = ?, workspace_path = ?,
             executor_id = ?, executor_profile_id = ?, executor_snapshot = ?
         WHERE id = ?`,
      )
      .run(
        environmentId,
        workspacePath,
        sibling?.executor_id ?? "",
        sibling?.executor_profile_id ?? "",
        sibling?.executor_snapshot ?? "{}",
        sessionId,
      );
  } finally {
    database.close();
  }
  return sessionId;
}

export const FRESH_REMOTE_FAILURE_ERROR = EXIT_137_ERROR;
export const FRESH_REMOTE_FAILURE_PREPARE_OUTPUT = PREPARE_OUTPUT_TEXT;
