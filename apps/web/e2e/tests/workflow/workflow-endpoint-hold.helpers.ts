import { expect } from "../../fixtures/test-base";
import type { SeedData } from "../../fixtures/test-base";
import type { ApiClient } from "../../helpers/api-client";
import {
  createWorkflowAgentProfiles,
  waitForWorkflowProfileSession,
} from "./workflow-agent-switch-helpers";

export type WorkflowEndpointHoldScenario = {
  taskId: string;
  sessionId: string;
  workflowId: string;
  heldStepId: string;
  doneStepId: string;
  heldPromptMarker: string;
  directReplyMarker: string;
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

export async function startWorkflowEndpointHoldScenario(
  apiClient: ApiClient,
  seedData: SeedData,
  options: { signalOnSendNow?: boolean } = {},
): Promise<WorkflowEndpointHoldScenario> {
  const { profileA, profileB } = await createWorkflowAgentProfiles(
    apiClient,
    seedData.agentProfileId,
    { connectDuringLoad: false },
  );
  const workflow = await apiClient.createWorkflow(seedData.workspaceId, "Workflow endpoint hold");
  const source = await apiClient.createWorkflowStep(workflow.id, "Source", 0, {
    is_start_step: true,
    agent_profile_id: profileA.id,
    profile_session_end_policy: "park",
    events: { on_enter: [{ type: "auto_start_agent" }] },
  });
  const interlude = await apiClient.createWorkflowStep(workflow.id, "Interlude", 1, {
    agent_profile_id: profileB.id,
    profile_session_start_policy: "new",
    profile_session_end_policy: "park",
    events: { on_enter: [{ type: "auto_start_agent" }] },
  });
  const held = await apiClient.createWorkflowStep(workflow.id, "Held", 2, {
    session_target: { kind: "initial" },
    profile_session_end_policy: "park",
    auto_advance_requires_signal: true,
    events: {
      on_enter: [{ type: "auto_start_agent" }],
      on_turn_complete: [{ type: "move_to_next" }],
    },
  });
  const done = await apiClient.createWorkflowStep(workflow.id, "Done", 3);

  const sourceMarker = "Workflow endpoint source conversation ready";
  const interludeMarker = "Workflow endpoint interlude conversation ready";
  const heldPromptMarker = "Workflow endpoint held prompt sent";
  const directReplyMarker = "Workflow endpoint direct message answered";
  await apiClient.updateWorkflowStep(source.id, {
    prompt: `e2e:message(${JSON.stringify(sourceMarker)})`,
  });
  await apiClient.updateWorkflowStep(interlude.id, {
    prompt: `e2e:message(${JSON.stringify(interludeMarker)})`,
  });
  await apiClient.updateWorkflowStep(held.id, {
    prompt: [
      `e2e:message(${JSON.stringify(heldPromptMarker)})`,
      ...(options.signalOnSendNow === false
        ? []
        : ['e2e:mcp:kandev:step_complete_kandev({"summary":"Endpoint hold E2E complete"})']),
    ].join("\n"),
  });

  const task = await apiClient.createTaskWithAgent(
    seedData.workspaceId,
    "Workflow endpoint hold E2E",
    profileA.id,
    {
      workflow_id: workflow.id,
      workflow_step_id: source.id,
      repository_ids: [seedData.repositoryId],
    },
  );
  const sessionId = await waitForWorkflowProfileSession(apiClient, task.id, profileA.id);
  await waitForAgentMarker(apiClient, sessionId, sourceMarker);

  await apiClient.moveTask(task.id, workflow.id, interlude.id);
  const interludeSessionId = await waitForWorkflowProfileSession(apiClient, task.id, profileB.id);
  await waitForAgentMarker(apiClient, interludeSessionId, interludeMarker);

  await apiClient.moveTask(task.id, workflow.id, held.id);
  await apiClient.setPrimarySession(sessionId);
  const identity = await apiClient.getQueueSessionIdentity(task.id, sessionId);
  await expect
    .poll(async () => (await apiClient.getQueueStatus(identity)).entries.length, {
      timeout: 60_000,
      message: "the held workflow prompt did not stay in the initial conversation queue",
    })
    .toBe(1);
  await expect
    .poll(
      async () => {
        const { messages } = await apiClient.listSessionMessages(sessionId);
        return messages.some(
          (message) => message.metadata?.kind === "workflow_endpoint_unattached",
        );
      },
      { timeout: 30_000, message: "workflow endpoint hold notice was not persisted" },
    )
    .toBe(true);

  return {
    taskId: task.id,
    sessionId,
    workflowId: workflow.id,
    heldStepId: held.id,
    doneStepId: done.id,
    heldPromptMarker,
    directReplyMarker,
  };
}
