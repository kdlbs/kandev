import path from "node:path";
import type { Locator, Page } from "@playwright/test";
import type { BackendContext } from "../../fixtures/backend";
import type { SeedData } from "../../fixtures/test-base";
import type { ApiClient } from "../../helpers/api-client";
import { DatabaseSync } from "../../helpers/node-sqlite";
import { SessionPage } from "../../pages/session-page";

const MINUTE = 60_000;

function withDatabase<T>(backend: BackendContext, run: (database: DatabaseSync) => T): T {
  const database = new DatabaseSync(path.join(backend.tmpDir, "kandev.db"));
  try {
    database.exec("PRAGMA busy_timeout = 10000");
    return run(database);
  } finally {
    database.close();
  }
}

export type WorkflowUsageTask = {
  taskId: string;
  sessionId: string;
  workflowId: string;
  steps: { analysis: string; implement: string; review: string };
};

async function createUsageWorkflow(apiClient: ApiClient, seedData: SeedData, name: string) {
  const workflow = await apiClient.createWorkflow(seedData.workspaceId, name);
  const step = async (title: string, position: number) =>
    (await apiClient.createWorkflowStep(workflow.id, title, position)).id;
  return {
    workflowId: workflow.id,
    steps: {
      analysis: await step("Analysis", 0),
      implement: await step("Implement", 1),
      review: await step("Review", 2),
    },
  };
}

type Visit = { minutes: number; turns: number; centsPerTurn: number };

/** Oldest first: Analysis, Implement, Review without turns, Implement again. */
const VISITS: Visit[] = [
  { minutes: 10, turns: 1, centsPerTurn: 100 },
  { minutes: 38, turns: 2, centsPerTurn: 150 },
  { minutes: 25, turns: 0, centsPerTurn: 0 },
  { minutes: 5, turns: 1, centsPerTurn: 50 },
];

/** Replaces the run's turns and usage with deterministic evidence per visit. */
function seedEvidence(backend: BackendContext, taskId: string, sessionId: string) {
  withDatabase(backend, (database) => {
    const visits = database
      .prepare(
        "SELECT id, to_workflow_step_id AS step FROM task_step_transitions WHERE task_id = ? ORDER BY id",
      )
      .all(taskId) as { id: number; step: string }[];
    if (visits.length !== VISITS.length) {
      throw new Error(`expected ${VISITS.length} visits, found ${visits.length}`);
    }
    database.exec("BEGIN IMMEDIATE");
    database.prepare("DELETE FROM task_usage_events WHERE task_id = ?").run(taskId);
    database.prepare("DELETE FROM task_session_turns WHERE task_id = ?").run(taskId);
    let at = Date.now() - VISITS.reduce((sum, visit) => sum + visit.minutes * MINUTE, 0);
    visits.forEach((transition, index) => {
      const visit = VISITS[index];
      database
        .prepare("UPDATE task_step_transitions SET occurred_at = ? WHERE id = ?")
        .run(new Date(at).toISOString(), transition.id);
      for (let turn = 0; turn < visit.turns; turn += 1) {
        insertTurn(database, {
          id: `usage-${taskId}-${index}-${turn}`,
          taskId,
          sessionId,
          step: transition.step,
          transition: transition.id,
          startedAt: at + turn * MINUTE,
          cents: visit.centsPerTurn,
        });
      }
      at += visit.minutes * MINUTE;
    });
    database.exec("COMMIT");
  });
}

type SeededTurn = {
  id: string;
  taskId: string;
  sessionId: string;
  step: string;
  transition: number;
  startedAt: number;
  cents: number;
};

function insertTurn(database: DatabaseSync, turn: SeededTurn) {
  const started = new Date(turn.startedAt).toISOString();
  const ended = new Date(turn.startedAt + MINUTE / 2).toISOString();
  database
    .prepare(
      `INSERT INTO task_session_turns
       (id, task_session_id, task_id, started_at, completed_at, metadata, created_at, updated_at)
       VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
    )
    .run(
      turn.id,
      turn.sessionId,
      turn.taskId,
      started,
      ended,
      JSON.stringify({
        workflow_step_id_at_start: turn.step,
        workflow_step_transition_id_at_start: turn.transition,
      }),
      started,
      ended,
    );
  if (turn.cents === 0) return;
  database
    .prepare(
      `INSERT INTO task_usage_events
       (usage_event_id, task_id, session_id, turn_id, agent_type, model, provider, tokens_in,
        tokens_out, tokens_total, cost_subcents, cost_source, contract_version,
        workflow_step_id, workflow_transition_id, occurred_at, created_at)
       VALUES (?, ?, ?, ?, 'mock', 'mock-model', 'mock', 1000, 200, 1200, ?, 'models_dev_list', 1,
        ?, ?, ?, ?)`,
    )
    .run(
      `event-${turn.id}`,
      turn.taskId,
      turn.sessionId,
      turn.id,
      turn.cents * 100,
      turn.step,
      turn.transition,
      started,
      started,
    );
}

/** Makes the task's recorded usage free, as a subscription agent may report it. */
export function removeUsageCosts(backend: BackendContext, task: WorkflowUsageTask) {
  withDatabase(backend, (database) => {
    database
      .prepare("UPDATE task_usage_events SET cost_subcents = 0 WHERE task_id = ?")
      .run(task.taskId);
  });
}

/** Adds one turn without usage to the newest visit, publishing no event. */
export function addTurnWithoutUsage(backend: BackendContext, task: WorkflowUsageTask) {
  withDatabase(backend, (database) => {
    const visit = database
      .prepare(
        "SELECT id, to_workflow_step_id AS step FROM task_step_transitions WHERE task_id = ? ORDER BY id DESC LIMIT 1",
      )
      .get(task.taskId) as { id: number; step: string };
    insertTurn(database, {
      id: `late-${task.taskId}`,
      taskId: task.taskId,
      sessionId: task.sessionId,
      step: visit.step,
      transition: visit.id,
      startedAt: Date.now() - MINUTE,
      cents: 0,
    });
  });
}

/**
 * A task with two Implement visits and usage in the running step, built from
 * real step moves. Total cost is $4.50 over 4 turns.
 */
export async function seedWorkflowUsageTask(
  apiClient: ApiClient,
  seedData: SeedData,
  backend: BackendContext,
  page: Page,
  title: string,
): Promise<WorkflowUsageTask> {
  const workflow = await createUsageWorkflow(apiClient, seedData, `${title} flow`);
  const task = await apiClient.createTaskWithAgent(
    seedData.workspaceId,
    title,
    seedData.agentProfileId,
    {
      description: "/e2e:simple-message",
      workflow_id: workflow.workflowId,
      workflow_step_id: workflow.steps.analysis,
      repository_ids: [seedData.repositoryId],
    },
  );
  const sessionId = task.session_id ?? task.primary_session_id;
  if (!sessionId) throw new Error("The workflow usage task has no session");
  await page.goto(`/t/${task.id}`);
  const session = new SessionPage(page);
  await session.waitForLoad();
  await session.waitForChatIdle({ timeout: 30_000 });
  const { implement, review } = workflow.steps;
  for (const step of [implement, review, implement]) {
    await apiClient.moveTask(task.id, workflow.workflowId, step);
  }
  seedEvidence(backend, task.id, sessionId);
  await page.reload();
  await session.waitForLoad();
  return { taskId: task.id, sessionId, ...workflow };
}

/** Gives the first Implement visit a child agent's usage and a permission pause. */
export function addChildUsageAndPause(backend: BackendContext, task: WorkflowUsageTask) {
  withDatabase(backend, (database) => {
    const turnId = `usage-${task.taskId}-1-0`;
    const turn = database
      .prepare("SELECT started_at FROM task_session_turns WHERE id = ?")
      .get(turnId) as { started_at: string };
    const startedAt = Date.parse(turn.started_at);
    database
      .prepare(
        `INSERT INTO task_usage_events
         (usage_event_id, task_id, session_id, turn_id, agent_type, model, provider, tokens_in,
          tokens_out, tokens_total, cost_subcents, cost_source, contract_version, native_scope,
          workflow_step_id, workflow_transition_id, occurred_at, created_at)
         SELECT ?, task_id, session_id, turn_id, agent_type, model, provider, 400, 100, 500, 2500,
          cost_source, contract_version, 'child', workflow_step_id, workflow_transition_id,
          occurred_at, created_at
         FROM task_usage_events WHERE usage_event_id = ?`,
      )
      .run(`child-${turnId}`, `event-${turnId}`);
    database
      .prepare(
        `INSERT INTO task_turn_pauses
         (turn_id, task_id, session_id, kind, pending_id, started_at, ended_at)
         VALUES (?, ?, ?, 'permission', 'seeded-pause', ?, ?)`,
      )
      .run(
        turnId,
        task.taskId,
        task.sessionId,
        new Date(startedAt + 10_000).toISOString(),
        new Date(startedAt + 25_000).toISOString(),
      );
  });
}

type HiddenPage = {
  hidden_visits: number;
  next_before?: string;
  steps: { key: string; visits: Record<string, unknown>[] }[];
};

/** Answers as a task with 40 older visits, one of which the next page returns. */
export async function routeHiddenVisits(page: Page, task: WorkflowUsageTask) {
  await page.route(`**/api/v1/tasks/${task.taskId}/usage/workflow*`, async (route) => {
    const before = new URL(route.request().url()).searchParams.get("before");
    const url = new URL(route.request().url());
    url.search = "";
    const response = await route.fetch({ url: url.toString() });
    const body = (await response.json()) as HiddenPage;
    if (before === null) {
      await route.fulfill({ response, json: { ...body, hidden_visits: 40, next_before: "1" } });
      return;
    }
    const steps = body.steps.map((step) => ({
      ...step,
      visits:
        step.key === task.steps.analysis
          ? [{ ...step.visits[0], id: "-1", number: 1, current: false }]
          : [],
    }));
    await route.fulfill({
      response,
      json: { ...body, steps, hidden_visits: 0, next_before: undefined },
    });
  });
}

/** Records the first Implement visit's $3.00 as another model's work. */
export function setImplementModel(backend: BackendContext, task: WorkflowUsageTask, model: string) {
  withDatabase(backend, (database) => {
    database
      .prepare("UPDATE task_usage_events SET model = ? WHERE task_id = ? AND turn_id LIKE ?")
      .run(model, task.taskId, `usage-${task.taskId}-1-%`);
  });
}

/** Scrolls the Usage surface to the end and measures the pinned header against its edges. */
export function scrolledHeaderInsets(scroller: Locator) {
  return scroller.evaluate((element) => {
    element.scrollTop = element.scrollHeight;
    const header = element.querySelector('[role="tablist"]')!.parentElement!;
    const outer = element.getBoundingClientRect();
    const inner = header.getBoundingClientRect();
    return {
      scrolled: element.scrollTop > 0,
      top: Math.round(inner.top - outer.top),
      left: Math.round(inner.left - outer.left),
      right: Math.round(outer.left + element.clientWidth - inner.right),
    };
  });
}
