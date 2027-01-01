import { expect, test } from "../../fixtures/test-base";
import type { ApiClient } from "../../helpers/api-client";
import { previewWorkflowMove } from "../task/task-workflow-agent-overrides-helpers";
import { waitForIdleTask } from "./workflow-conditional-agent-helpers";

const AUTO_START = { type: "auto_start_agent" };

/** One profile per agent family, with rules that send each family to the other. */
async function reviewerPair(api: ApiClient) {
  const { agents } = await api.listAgents();
  const claude = agents.find((agent) => /claude/i.test(agent.name))!;
  const codex = agents.find((agent) => /codex/i.test(agent.name))!;
  const claudeProfile = await api.createAgentProfile(claude.id, "Claude work", {
    model: "mock-fast",
  });
  const codexProfile = await api.createAgentProfile(codex.id, "Codex work", { model: "mock-fast" });
  const rules = [
    { initial_agent_name: codex.name, agent_profile_id: claudeProfile.id },
    { initial_agent_name: claude.name, agent_profile_id: codexProfile.id },
  ];
  return {
    claudeProfile,
    codexProfile,
    reviewEvents: { on_enter: [AUTO_START, { type: "select_agent_profile", config: { rules } }] },
  };
}

test.describe("conditional reviewer across agent families", () => {
  test.beforeAll(async ({ backend }) => {
    await backend.restart({ KANDEV_MOCK_PROVIDERS: "claude-acp,codex-acp" });
  });
  test.afterAll(async ({ backend }) => {
    await backend.restart();
  });

  test("the agent that ran decides the reviewer until one is picked in the move", async ({
    apiClient: api,
    seedData: seed,
    backend,
  }) => {
    test.setTimeout(120_000);
    const { claudeProfile, codexProfile, reviewEvents } = await reviewerPair(api);
    const workflow = await api.createWorkflow(seed.workspaceId, "Opened before start");
    const backlog = await api.createWorkflowStep(workflow.id, "Backlog", 0);
    const analyse = await api.createWorkflowStep(workflow.id, "Analyse", 1);
    const review = await api.createWorkflowStep(workflow.id, "Review", 2);
    await api.updateWorkflowStep(analyse.id, {
      agent_profile_id: claudeProfile.id,
      events: { on_enter: [AUTO_START] },
    });
    await api.updateWorkflowStep(review.id, {
      agent_profile_id: claudeProfile.id,
      complete_task_on_enter: false,
      events: reviewEvents,
    });
    const task = await api.createTaskWithAgent(seed.workspaceId, "Opened first", codexProfile.id, {
      start_agent: false,
      workflow_id: workflow.id,
      workflow_step_id: backlog.id,
      repository_ids: [seed.repositoryId],
      executor_profile_id: seed.worktreeExecutorProfileId,
      description: "/e2e:simple-message",
    });
    const opened = await fetch(`${backend.baseUrl}/api/v1/tasks/${task.id}/sessions/ensure`, {
      method: "POST",
    });
    expect(opened.ok).toBe(true);
    await expect
      .poll(async () => (await api.getTaskEnvironment(task.id))?.status, { timeout: 30_000 })
      .toBe("ready");
    const { sessions } = await api.listTaskSessions(task.id);
    expect(sessions.map((session) => session.agent_profile_id)).toEqual([codexProfile.id]);

    await api.moveTask(task.id, workflow.id, analyse.id);
    const worker = await waitForIdleTask(api, task.id, claudeProfile.id);
    const preview = await previewWorkflowMove(api, task.id, workflow.id, review.id);
    expect(preview.recipient?.profile_id).toBe(codexProfile.id);

    await api.updateWorkflowStep(review.id, {
      prompt: 'e2e:message("review ready")',
      events: { on_enter: [AUTO_START] },
    });
    const pinned = await previewWorkflowMove(api, task.id, workflow.id, review.id);
    expect(pinned.recipient?.profile_id).toBe(codexProfile.id);

    const beforeReview = await api.listTaskSessions(task.id);
    const response = await api.rawRequest("POST", `/api/v1/tasks/${task.id}/move`, {
      workflow_id: workflow.id,
      workflow_step_id: review.id,
      step_agent_profile_id: claudeProfile.id,
    });
    expect(response.ok, await response.text()).toBe(true);
    await expect.poll(async () => (await api.getTask(task.id)).workflow_step_id).toBe(review.id);
    await expect
      .poll(async () =>
        (await api.listSessionMessages(worker)).messages.some(
          (message) => message.author_type === "agent" && message.content.includes("review ready"),
        ),
      )
      .toBe(true);
    await waitForIdleTask(api, task.id, claudeProfile.id);
    const entered = await api.listTaskSessions(task.id);
    const states = (rows: typeof sessions) =>
      rows.map(({ id, agent_profile_id, state, is_primary }) => ({
        id,
        agent_profile_id,
        state,
        is_primary,
      }));
    expect(states(entered.sessions)).toEqual(states(beforeReview.sessions));
  });

  test("moving to another workflow previews and uses the same reviewer", async ({
    apiClient: api,
    seedData: seed,
  }) => {
    test.setTimeout(120_000);
    const { claudeProfile, codexProfile, reviewEvents } = await reviewerPair(api);
    const source = await api.createWorkflow(seed.workspaceId, "Write elsewhere");
    const destination = await api.createWorkflow(seed.workspaceId, "Review elsewhere");
    const write = await api.createWorkflowStep(source.id, "Write", 0, { is_start_step: true });
    await api.updateWorkflowStep(write.id, { events: { on_enter: [AUTO_START] } });
    const review = await api.createWorkflowStep(destination.id, "Review", 0);
    await api.createWorkflowStep(destination.id, "Done", 1);
    await api.updateWorkflowStep(review.id, {
      agent_profile_id: codexProfile.id,
      complete_task_on_enter: false,
      events: reviewEvents,
    });
    const task = await api.createTaskWithAgent(seed.workspaceId, "Moves away", codexProfile.id, {
      workflow_id: source.id,
      workflow_step_id: write.id,
      repository_ids: [seed.repositoryId],
      description: "/e2e:simple-message",
    });
    await waitForIdleTask(api, task.id, codexProfile.id);
    const preview = await previewWorkflowMove(api, task.id, destination.id, review.id);
    expect(preview.recipient?.profile_id).toBe(claudeProfile.id);
    await api.moveTask(task.id, destination.id, review.id);
    await waitForIdleTask(api, task.id, claudeProfile.id);
  });
});
