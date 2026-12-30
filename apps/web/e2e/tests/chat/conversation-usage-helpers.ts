import type { Page } from "@playwright/test";
import type { SeedData } from "../../fixtures/test-base";
import type { ApiClient } from "../../helpers/api-client";
import { watchWs, type WsWatcher } from "../../helpers/causal-waits";
import { SessionPage } from "../../pages/session-page";

const TURN_ID = "e2e-usage-turn";
const USAGE_EVENT_ID = "e2e-usage-response";

const breakdown = {
  input_tokens: 400,
  cached_read_tokens: 600,
  cached_write_tokens: 0,
  output_tokens: 200,
  thought_tokens: 0,
  total_tokens: 1200,
  output_complete: true,
  event_count: 1,
  unpriced_count: 0,
  cost_subcents: "12345",
  overflow: false,
};

const response = {
  usage_event_id: USAGE_EVENT_ID,
  provider_response_id: "e2e-provider-response",
  provider_thread_id: "e2e-provider-thread",
  provider_turn_id: "e2e-provider-turn",
  scope: "direct",
  source: "response",
  completeness: "exact",
  model: "gpt-5.6-sol",
  provider: "openai",
  input_tokens: 400,
  cached_read_tokens: 600,
  cached_write_tokens: 0,
  output_tokens: 200,
  thought_tokens: 0,
  reasoning_output_tokens: 80,
  reported_total_tokens: 1200,
  total_tokens: 1200,
  cost_subcents: "12345",
  cost_source: "models_dev_list",
  estimated: true,
  occurred_at: "2026-09-24T10:00:00Z",
};

const turn = {
  turn_id: TURN_ID,
  completeness: "exact",
  direct: breakdown,
  child: {
    input_tokens: 0,
    cached_read_tokens: 0,
    cached_write_tokens: 0,
    output_tokens: 0,
    thought_tokens: 0,
    total_tokens: 0,
    output_complete: true,
    event_count: 0,
    unpriced_count: 0,
    overflow: false,
  },
  total: breakdown,
  cost_sources: ["models_dev_list"],
  last_response: response,
};

/** Older turns behind the last one, newest first, up to the 12 the chart shows. */
const recentTurns = [
  turn,
  ...[900, 2400, 1500, 600, 3100, 2000, 800, 1700, 1100, 500, 700].map((tokens, index) => ({
    ...turn,
    turn_id: `${TURN_ID}-${index}`,
    total: { ...breakdown, total_tokens: tokens },
  })),
];

const responseDetails = {
  ...turn,
  responses: [response],
};

export function totals(sessionId: string) {
  return {
    scope: "session",
    scope_id: sessionId,
    tokens_in: 400,
    tokens_cached_read: 600,
    tokens_cached_write: 0,
    tokens_out: 200,
    tokens_thought: 0,
    tokens_total: 1200,
    cost_subcents: 12345,
    cost_subcents_decimal: "12345",
    event_count: 1,
    estimated_event_count: 1,
    unpriced_event_count: 0,
    output_tokens_complete: true,
    first_event_at: response.occurred_at,
    last_event_at: response.occurred_at,
  };
}

async function installUsageRoutes(page: Page, taskId: string, sessionId: string) {
  const root = `/api/v1/tasks/${taskId}/sessions/${sessionId}/usage`;
  await page.route(
    (url) => url.pathname.startsWith(root),
    async (route) => {
      const pathname = new URL(route.request().url()).pathname;
      let payload: unknown = null;
      switch (pathname) {
        case root:
          payload = totals(sessionId);
          break;
        case `${root}/turns`:
          payload = { session_id: sessionId, turns: recentTurns };
          break;
        case `${root}/turns/${TURN_ID}`:
          payload = responseDetails;
          break;
      }
      if (!payload) {
        await route.fulfill({ status: 404, contentType: "application/json", body: "{}" });
        return;
      }
      await route.fulfill({
        status: 200,
        contentType: "application/json",
        body: JSON.stringify(payload),
      });
    },
  );
}

type OpenConversationUsageTaskOptions = {
  description?: string;
  beforeNavigate?: (sessionId: string, watcher: WsWatcher) => Promise<unknown> | undefined;
};

export async function openConversationUsageTask(
  page: Page,
  apiClient: ApiClient,
  seedData: SeedData,
  title: string,
  options: OpenConversationUsageTaskOptions = {},
) {
  const { description = "/e2e:simple-message", beforeNavigate } = options;
  const task = await apiClient.createTaskWithAgent(
    seedData.workspaceId,
    title,
    seedData.agentProfileId,
    {
      description,
      workflow_id: seedData.workflowId,
      workflow_step_id: seedData.startStepId,
      repository_ids: [seedData.repositoryId],
    },
  );
  const sessionId = task.session_id ?? task.primary_session_id;
  if (!sessionId) throw new Error("The usage scenario task has no session");
  await installUsageRoutes(page, task.id, sessionId);
  const beforeNavigation = beforeNavigate?.(sessionId, watchWs(page));
  await page.goto(`/t/${task.id}`);
  await beforeNavigation;
  const session = new SessionPage(page);
  await session.waitForLoad();
  await session.waitForChatIdle({ timeout: 30_000 });
  return { taskId: task.id, sessionId, session };
}

export type LiveUsageStage = "loading" | "partial" | "refreshed";

export type LiveUsageController = {
  setStage: (stage: LiveUsageStage) => void;
  releaseLoading: () => void;
};

function livePartialTotals(sessionId: string) {
  return {
    ...totals(sessionId),
    unpriced_event_count: 1,
  };
}

function livePartialTurn() {
  return {
    ...turn,
    completeness: "partial",
    cost_sources: ["unpriced"],
  };
}

/**
 * Opens an isolated conversation whose usage fetch can be held in the existing
 * loading state, released as known partial pricing, then reloaded as refreshed
 * totals. Only synthetic route payloads are used.
 */
export async function openLiveUsageRecoveryTask(
  page: Page,
  apiClient: ApiClient,
  seedData: SeedData,
  title: string,
): Promise<{
  taskId: string;
  sessionId: string;
  session: SessionPage;
  controller: LiveUsageController;
}> {
  const task = await apiClient.createTaskWithAgent(
    seedData.workspaceId,
    title,
    seedData.agentProfileId,
    {
      description: "/e2e:simple-message",
      workflow_id: seedData.workflowId,
      workflow_step_id: seedData.startStepId,
      repository_ids: [seedData.repositoryId],
    },
  );
  const sessionId = task.session_id ?? task.primary_session_id;
  if (!sessionId) throw new Error("The live usage scenario task has no session");
  let stage: LiveUsageStage = "loading";
  let releaseLoading!: () => void;
  const gate = new Promise<void>((resolve) => {
    releaseLoading = resolve;
  });
  const root = `/api/v1/tasks/${task.id}/sessions/${sessionId}/usage`;
  await page.route(
    (url) => url.pathname.startsWith(root),
    async (route) => {
      await gate;
      const pathname = new URL(route.request().url()).pathname;
      let payload: unknown = null;
      if (pathname === root) {
        payload = stage === "refreshed" ? totals(sessionId) : livePartialTotals(sessionId);
      } else if (pathname === `${root}/turns`) {
        payload = {
          session_id: sessionId,
          turns: [stage === "refreshed" ? turn : livePartialTurn()],
        };
      } else if (pathname === `${root}/turns/${TURN_ID}`) {
        payload = responseDetails;
      }
      if (!payload) {
        await route.fulfill({ status: 404, contentType: "application/json", body: "{}" });
        return;
      }
      await route.fulfill({
        status: 200,
        contentType: "application/json",
        body: JSON.stringify(payload),
      });
    },
  );
  await page.goto(`/t/${task.id}`);
  const session = new SessionPage(page);
  await session.waitForLoad();
  await session.waitForChatIdle({ timeout: 30_000 });
  return {
    taskId: task.id,
    sessionId,
    session,
    controller: {
      setStage: (next) => {
        stage = next;
      },
      releaseLoading,
    },
  };
}
