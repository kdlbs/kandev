import { readFile, writeFile } from "node:fs/promises";
import type { Page } from "@playwright/test";
import { expect } from "../../fixtures/test-base";
import type { SeedData } from "../../fixtures/test-base";
import type { ApiClient } from "../../helpers/api-client";
import { SessionPage } from "../../pages/session-page";
import {
  createWorkflowAgentProfiles,
  waitForWorkflowProfileSession,
} from "./workflow-agent-switch-helpers";

export type LoadOnlyMoveScenario = {
  taskId: string;
  planSessionId: string;
  reviewSessionId: string;
  implementationSessionId: string;
  implementationStepId: string;
  reviewStepId: string;
  doneStepId: string;
  implementationDone: string;
  reviewOwnerReady: string;
  peerSignalMarker: string;
  reviewReleaseFile: string;
};

export type LoadOnlyWorkScenario = {
  taskId: string;
  sessionId: string;
  doneStepId: string;
  releaseFile: string;
  workloadPid: number;
  firstProcessId: number;
  bMarker: string;
  cMarker: string;
  dMarker: string;
};

async function waitForAgentMarker(apiClient: ApiClient, sessionId: string, marker: string) {
  await expect
    .poll(
      async () => {
        const { messages } = await apiClient.listSessionMessages(sessionId);
        return messages.some(
          (message) => message.author_type === "agent" && message.content.includes(marker),
        );
      },
      { timeout: 60_000, message: `session ${sessionId} did not emit ${marker}` },
    )
    .toBe(true);
}

async function waitForAgentMarkerProcessId(
  apiClient: ApiClient,
  sessionId: string,
  marker: string,
): Promise<number> {
  let processId = 0;
  await expect
    .poll(
      async () => {
        const { messages } = await apiClient.listSessionMessages(sessionId);
        const markerIndex = messages.findIndex(
          (message) => message.author_type === "agent" && message.content.includes(marker),
        );
        if (markerIndex < 0) return 0;
        for (let index = markerIndex; index >= 0; index -= 1) {
          const match = messages[index].content.match(/Mock agent process ID: (\d+)/);
          if (match) {
            processId = Number(match[1]);
            return processId;
          }
        }
        return 0;
      },
      { timeout: 60_000, message: `session ${sessionId} did not emit process ID before ${marker}` },
    )
    .toBeGreaterThan(0);
  return processId;
}

async function waitForTaskStep(
  apiClient: ApiClient,
  taskId: string,
  stepId: string,
  options: { sessionId?: string; timeoutMs?: number } = {},
) {
  try {
    await expect
      .poll(async () => (await apiClient.getTask(taskId)).workflow_step_id, {
        timeout: options.timeoutMs ?? 60_000,
        message: `task ${taskId} did not move to step ${stepId}`,
      })
      .toBe(stepId);
  } catch (error) {
    if (!options.sessionId) throw error;
    const [{ messages }, { turns }] = await Promise.all([
      apiClient.listSessionMessages(options.sessionId),
      apiClient.listSessionTurns(options.sessionId),
    ]);
    const recent = messages.slice(-8).map((message) => ({
      author: message.author_type,
      type: message.type,
      turnId: message.turn_id,
      content: message.content.slice(0, 500),
      metadata: message.metadata,
    }));
    throw new Error(
      `${error instanceof Error ? error.message : String(error)}; recent messages=${JSON.stringify(recent)}; turns=${JSON.stringify(turns.slice(-4))}`,
    );
  }
}

async function waitForProfileSessionCreated(
  apiClient: ApiClient,
  taskId: string,
  profileId: string,
  excludedSessionId = "",
) {
  let sessionId = "";
  await expect
    .poll(
      async () => {
        const { sessions } = await apiClient.listTaskSessions(taskId);
        sessionId =
          sessions.find(
            (item) => item.agent_profile_id === profileId && item.id !== excludedSessionId,
          )?.id ?? "";
        return sessionId;
      },
      { timeout: 30_000, message: `profile ${profileId} session did not start` },
    )
    .not.toBe("");
  return sessionId;
}

async function createMoveWorkflow(apiClient: ApiClient, seedData: SeedData) {
  const { profileA, profileB } = await createWorkflowAgentProfiles(
    apiClient,
    seedData.agentProfileId,
    { connectDuringLoad: true },
  );
  const workflow = await apiClient.createWorkflow(seedData.workspaceId, "Load-only completion");
  const shared = {
    auto_advance_requires_signal: true,
    profile_session_end_policy: "park" as const,
    events: {
      on_enter: [{ type: "auto_start_agent" }],
      on_turn_complete: [{ type: "move_to_next" }],
    },
  };
  const backlog = await apiClient.createWorkflowStep(workflow.id, "Backlog", 0, {
    is_start_step: true,
  });
  const plan = await apiClient.createWorkflowStep(workflow.id, "Plan", 1, {
    ...shared,
    agent_profile_id: profileA.id,
    profile_session_start_policy: "new",
  });
  const implementation = await apiClient.createWorkflowStep(workflow.id, "Implement", 2, {
    ...shared,
    agent_profile_id: profileB.id,
    profile_session_start_policy: "new",
  });
  const review = await apiClient.createWorkflowStep(workflow.id, "Review", 3, {
    ...shared,
    session_target: { kind: "initial" },
  });
  const done = await apiClient.createWorkflowStep(workflow.id, "Done", 4);
  return { profileA, profileB, workflow, backlog, plan, implementation, review, done };
}

export async function startLoadOnlyMoveScenario(
  apiClient: ApiClient,
  seedData: SeedData,
  page: Page,
  releaseFiles: { implementation: string; review: string },
): Promise<LoadOnlyMoveScenario> {
  const setup = await createMoveWorkflow(apiClient, seedData);
  const planReady = "Load-only Plan initial turn ready";
  const implementationDone = "Load-only Implement signal sent";
  const reviewOwnerReady = "Load-only Review owner running";
  const peerSignalMarker = "Load-only peer completion attempted";
  await apiClient.updateWorkflowStep(setup.plan.id, {
    prompt: `e2e:message(${JSON.stringify(planReady)})`,
  });
  await apiClient.updateWorkflowStep(setup.implementation.id, {
    prompt: [
      `e2e:await_file(${JSON.stringify(releaseFiles.implementation)})`,
      `e2e:message(${JSON.stringify(implementationDone)})`,
      'e2e:mcp:kandev:step_complete_kandev({"summary":"Implementation complete"})',
    ].join("\n"),
  });
  const task = await apiClient.createTaskWithAgent(
    seedData.workspaceId,
    "Load-only workflow completion task",
    setup.profileA.id,
    {
      description: 'e2e:message("Backlog conversation established")',
      workflow_id: setup.workflow.id,
      workflow_step_id: setup.backlog.id,
      repository_ids: [seedData.repositoryId],
    },
  );
  const initialSessionId = await waitForWorkflowProfileSession(
    apiClient,
    task.id,
    setup.profileA.id,
  );
  // Review reuses this conversation. Finish the Backlog turn before parking it.
  await waitForAgentMarker(apiClient, initialSessionId, "Backlog conversation established");
  await expect
    .poll(async () => {
      const { turns } = await apiClient.listSessionTurns(initialSessionId);
      return turns.length > 0 && turns.every((turn) => Boolean(turn.completed_at));
    })
    .toBe(true);
  await apiClient.moveTask(task.id, setup.workflow.id, setup.plan.id);
  const ownerSessionId = await waitForProfileSessionCreated(
    apiClient,
    task.id,
    setup.profileA.id,
    initialSessionId,
  );
  await waitForAgentMarker(apiClient, ownerSessionId, planReady);

  const session = new SessionPage(page);
  await page.goto(`/t/${task.id}`);
  await session.waitForLoad();
  await session.waitForChatIdle({ timeout: 30_000, requireEditable: true });
  await session.sendMessage('e2e:mcp:kandev:step_complete_kandev({"summary":"Plan complete"})');
  await waitForTaskStep(apiClient, task.id, setup.implementation.id, {
    sessionId: ownerSessionId,
    timeoutMs: 20_000,
  });
  const implementationSessionId = await waitForProfileSessionCreated(
    apiClient,
    task.id,
    setup.profileB.id,
  );

  const peerPrompt = [
    `e2e:message(${JSON.stringify(peerSignalMarker)})`,
    'e2e:mcp:kandev:step_complete_kandev({"summary":"Stale Implement completion"})',
  ].join("\n");
  const reviewPrompt = [
    `e2e:mcp:kandev:message_task_kandev(${JSON.stringify({
      task_id: task.id,
      session_id: implementationSessionId,
      prompt: peerPrompt,
    })})`,
    `e2e:message(${JSON.stringify(reviewOwnerReady)})`,
    `e2e:await_file(${JSON.stringify(releaseFiles.review)})`,
    'e2e:mcp:kandev:step_complete_kandev({"summary":"Review complete"})',
  ].join("\n");
  await apiClient.updateWorkflowStep(setup.review.id, { prompt: reviewPrompt });
  await writeFile(releaseFiles.implementation, "release", "utf8");

  return {
    taskId: task.id,
    planSessionId: ownerSessionId,
    reviewSessionId: initialSessionId,
    implementationSessionId,
    implementationStepId: setup.implementation.id,
    reviewStepId: setup.review.id,
    doneStepId: setup.done.id,
    implementationDone,
    reviewOwnerReady,
    peerSignalMarker,
    reviewReleaseFile: releaseFiles.review,
  };
}

export async function finishLoadOnlyMoveScenario(
  apiClient: ApiClient,
  scenario: LoadOnlyMoveScenario,
) {
  await waitForTaskStep(apiClient, scenario.taskId, scenario.reviewStepId);
  await waitForAgentMarker(
    apiClient,
    scenario.implementationSessionId,
    scenario.implementationDone,
  );
  await waitForAgentMarker(apiClient, scenario.reviewSessionId, scenario.reviewOwnerReady);
  await waitForAgentMarker(apiClient, scenario.implementationSessionId, scenario.peerSignalMarker);
  let peerTurnId = "";
  await expect
    .poll(
      async () => {
        const { messages } = await apiClient.listSessionMessages(scenario.implementationSessionId);
        peerTurnId =
          messages.find(
            (message) =>
              message.author_type === "agent" &&
              message.content.includes(scenario.peerSignalMarker),
          )?.turn_id ?? "";
        return peerTurnId;
      },
      { timeout: 30_000, message: "peer completion attempt did not finish" },
    )
    .not.toBe("");
  await expect
    .poll(
      async () => {
        const { turns } = await apiClient.listSessionTurns(scenario.implementationSessionId);
        return Boolean(turns.find((turn) => turn.id === peerTurnId)?.completed_at);
      },
      { timeout: 30_000, message: "peer completion attempt did not finish" },
    )
    .toBe(true);
  expect((await apiClient.getTask(scenario.taskId)).workflow_step_id).toBe(scenario.reviewStepId);
  await writeFile(scenario.reviewReleaseFile, "release", "utf8");
  await waitForTaskStep(apiClient, scenario.taskId, scenario.doneStepId);

  const [planHistory, reviewHistory, implementationHistory] = await Promise.all([
    apiClient.listWorkflowHistory(scenario.planSessionId),
    apiClient.listWorkflowHistory(scenario.reviewSessionId),
    apiClient.listWorkflowHistory(scenario.implementationSessionId),
  ]);
  const destinations = [
    ...(planHistory.history ?? []),
    ...(reviewHistory.history ?? []),
    ...(implementationHistory.history ?? []),
  ].map((item) => item.to_step_id);
  expect(destinations.filter((stepId) => stepId === scenario.implementationStepId)).toHaveLength(1);
  expect(destinations.filter((stepId) => stepId === scenario.reviewStepId)).toHaveLength(1);
  expect(destinations.filter((stepId) => stepId === scenario.doneStepId)).toHaveLength(1);
}

function processIsRunning(pid: number): boolean {
  try {
    process.kill(pid, 0);
    return true;
  } catch (error) {
    if ((error as NodeJS.ErrnoException).code === "ESRCH") return false;
    throw error;
  }
}

async function readPositiveInteger(path: string): Promise<number> {
  try {
    const value = Number(await readFile(path, "utf8"));
    return Number.isInteger(value) && value > 0 ? value : 0;
  } catch {
    return 0;
  }
}

async function createWorkWorkflow(apiClient: ApiClient, seedData: SeedData, releaseFile: string) {
  const { profileA } = await createWorkflowAgentProfiles(apiClient, seedData.agentProfileId, {
    connectDuringLoad: true,
    providerWorkloadReleaseFile: releaseFile,
  });
  const workflow = await apiClient.createWorkflow(seedData.workspaceId, "Load-only work survives");
  const backlog = await apiClient.createWorkflowStep(workflow.id, "Backlog", 0, {
    is_start_step: true,
  });
  const working = await apiClient.createWorkflowStep(workflow.id, "Working", 1, {
    is_start_step: true,
    auto_advance_requires_signal: true,
    agent_profile_id: profileA.id,
    profile_session_start_policy: "new",
    profile_session_end_policy: "park",
    events: {
      on_enter: [{ type: "auto_start_agent" }],
      on_turn_complete: [{ type: "move_to_next" }],
    },
  });
  const done = await apiClient.createWorkflowStep(workflow.id, "Done", 2);
  return { profileA, workflow, backlog, working, done };
}

export async function startLoadOnlyWorkScenario(
  apiClient: ApiClient,
  seedData: SeedData,
  releaseFile: string,
): Promise<LoadOnlyWorkScenario> {
  const setup = await createWorkWorkflow(apiClient, seedData, releaseFile);
  const aMarker = "Load-only process turn A";
  const bMarker = "Load-only process turn B";
  const cMarker = "Load-only process turn C";
  const dMarker = "Load-only process turn D";
  await apiClient.updateWorkflowStep(setup.working.id, {
    prompt: [
      "e2e:provider_workload()",
      "e2e:process_id()",
      `e2e:message(${JSON.stringify(aMarker)})`,
    ].join("\n"),
  });
  const task = await apiClient.createTaskWithAgent(
    seedData.workspaceId,
    "Load-only work survives task",
    setup.profileA.id,
    {
      workflow_id: setup.workflow.id,
      workflow_step_id: setup.backlog.id,
      repository_ids: [seedData.repositoryId],
    },
  );
  const initialSessionId = await waitForWorkflowProfileSession(
    apiClient,
    task.id,
    setup.profileA.id,
  );
  await apiClient.moveTask(task.id, setup.workflow.id, setup.working.id);
  const sessionId = await waitForProfileSessionCreated(
    apiClient,
    task.id,
    setup.profileA.id,
    initialSessionId,
  );
  await waitForAgentMarker(apiClient, sessionId, aMarker);
  const firstProcessId = await waitForAgentMarkerProcessId(apiClient, sessionId, aMarker);
  let workloadPid = 0;
  await expect
    .poll(
      async () => {
        workloadPid = await readPositiveInteger(`${releaseFile}.pid`);
        return workloadPid;
      },
      { timeout: 15_000, message: "provider workload child did not start" },
    )
    .toBeGreaterThan(0);
  expect(processIsRunning(workloadPid)).toBe(true);
  return {
    taskId: task.id,
    sessionId,
    doneStepId: setup.done.id,
    releaseFile,
    workloadPid,
    firstProcessId,
    bMarker,
    cMarker,
    dMarker,
  };
}

async function assertPromptKeepsProcess(
  apiClient: ApiClient,
  session: SessionPage,
  scenario: LoadOnlyWorkScenario,
  marker: string,
) {
  await session.waitForChatIdle({ timeout: 30_000, requireEditable: true });
  await session.sendMessage(`e2e:process_id()\ne2e:message(${JSON.stringify(marker)})`);
  await waitForAgentMarker(apiClient, scenario.sessionId, marker);
  expect(await waitForAgentMarkerProcessId(apiClient, scenario.sessionId, marker)).toBe(
    scenario.firstProcessId,
  );
  expect(processIsRunning(scenario.workloadPid)).toBe(true);
}

export async function finishLoadOnlyWorkScenario(
  apiClient: ApiClient,
  session: SessionPage,
  scenario: LoadOnlyWorkScenario,
) {
  await assertPromptKeepsProcess(apiClient, session, scenario, scenario.bMarker);
  await assertPromptKeepsProcess(apiClient, session, scenario, scenario.cMarker);
  await writeFile(scenario.releaseFile, "release", "utf8");
  await expect
    .poll(() => processIsRunning(scenario.workloadPid), {
      timeout: 10_000,
      message: "provider workload stayed alive after release",
    })
    .toBe(false);

  await session.waitForChatIdle({ timeout: 30_000, requireEditable: true });
  await session.sendMessage(
    [
      "e2e:process_id()",
      `e2e:message(${JSON.stringify(scenario.dMarker)})`,
      'e2e:mcp:kandev:step_complete_kandev({"summary":"Work finished"})',
    ].join("\n"),
  );
  await waitForTaskStep(apiClient, scenario.taskId, scenario.doneStepId);
  const replacementProcessId = await waitForAgentMarkerProcessId(
    apiClient,
    scenario.sessionId,
    scenario.dMarker,
  );
  expect(replacementProcessId).not.toBe(scenario.firstProcessId);
}
