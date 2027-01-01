import type { Page } from "@playwright/test";
import { test, expect, moveTaskToTerminalStep } from "../../fixtures/office-fixture";
import type { ApiClient } from "../../helpers/api-client";
import type { OfficeApiClient } from "../../helpers/office-api-client";

type Clients = {
  testPage: Page;
  apiClient: ApiClient;
  officeApi: OfficeApiClient;
  officeSeed: { workspaceId: string; agentId: string; workflowId: string };
  seedProfileId: string;
};

async function createDynamicProfile(
  apiClient: ApiClient,
  name: string,
  candidateProfileId: string,
) {
  const response = await apiClient.createDynamicAgentProfile(name, [
    {
      executionProfileId: candidateProfileId,
      enabled: true,
      unclassifiedEnabled: false,
      consecutiveFailureThreshold: 0,
    },
  ]);
  return response.id;
}

async function prepareBlockedTask({ testPage, apiClient, officeApi, officeSeed }: Clients) {
  const blocker = (await officeApi.createTask(officeSeed.workspaceId, "Replacement blocker", {
    workflow_id: officeSeed.workflowId,
  })) as { id: string };
  const task = (await officeApi.createTask(officeSeed.workspaceId, "Replacement target", {
    workflow_id: officeSeed.workflowId,
    blocked_by: [blocker.id],
  })) as { id: string };
  await officeApi.assignTask(task.id, officeSeed.agentId);

  await testPage.goto(`/t/${task.id}`);
  await expect
    .poll(
      async () => (await apiClient.listTaskSessions(task.id)).sessions[0]?.agent_execution_id ?? "",
      { timeout: 20_000, message: "opening the task page never prepared a session runtime" },
    )
    .not.toBe("");
  const [prepared] = (await apiClient.listTaskSessions(task.id)).sessions;
  return { blocker, task, prepared };
}

type LaunchExpectation = {
  blockerId: string;
  taskId: string;
  sessionId: string;
  expectedProfileId: string;
  replacementExpected: boolean;
  preparedExecutionId: string;
};

async function resolveBlockerAndLaunch(
  { apiClient, officeSeed }: Clients,
  expectation: LaunchExpectation,
) {
  const {
    blockerId,
    taskId,
    sessionId,
    expectedProfileId,
    replacementExpected,
    preparedExecutionId,
  } = expectation;
  await moveTaskToTerminalStep(apiClient, officeSeed.workflowId, blockerId);
  const liveSession = async () =>
    (await apiClient.listTaskSessions(taskId)).sessions.find((s) => s.id === sessionId);
  let launched: Awaited<ReturnType<typeof liveSession>>;
  await expect
    .poll(
      async () => {
        launched = await liveSession();
        if (!launched) return false;
        const live = /^(STARTING|RUNNING|WAITING_FOR_INPUT|IDLE|COMPLETED)$/.test(launched.state);
        const profileMatches = launched.execution_profile_id === expectedProfileId;
        const executionChanged = replacementExpected
          ? launched.agent_execution_id !== preparedExecutionId
          : launched.agent_execution_id === preparedExecutionId;
        return live && profileMatches && executionChanged;
      },
      { timeout: 40_000, message: "the prepared session did not launch with its routed profile" },
    )
    .toBe(true);
  return { launched: await liveSession() };
}

test.describe("Office prepared session profile replacement", () => {
  test.afterAll(async ({ backend }) => {
    await backend.restart();
  });

  test("prepared session binds to the dynamic profile candidate the run launches with", async ({
    backend,
    testPage,
    apiClient,
    officeApi,
    officeSeed,
    seedData,
  }) => {
    test.setTimeout(120_000);
    const clients: Clients = {
      testPage,
      apiClient,
      officeApi,
      officeSeed,
      seedProfileId: seedData.agentProfileId,
    };
    await backend.restart({ KANDEV_MOCK_PROVIDERS: "claude-acp" });
    const dynamicId = await createDynamicProfile(
      apiClient,
      "Prepared session route",
      seedData.agentProfileId,
    );
    try {
      await officeApi.updateAgent(officeSeed.agentId, { agent_profile_id: dynamicId });
      const { blocker, task, prepared } = await prepareBlockedTask(clients);
      expect(prepared.execution_profile_id).toBe(seedData.agentProfileId);
      const { launched } = await resolveBlockerAndLaunch(clients, {
        blockerId: blocker.id,
        taskId: task.id,
        sessionId: prepared.id,
        expectedProfileId: seedData.agentProfileId,
        replacementExpected: false,
        preparedExecutionId: prepared.agent_execution_id ?? "",
      });
      expect(launched?.agent_execution_id).toBe(prepared.agent_execution_id);
    } finally {
      await officeApi
        .updateAgent(officeSeed.agentId, { agent_profile_id: seedData.agentProfileId })
        .catch(() => undefined);
      await apiClient.deleteAgentProfile(dynamicId, true).catch(() => undefined);
    }
  });

  test("changing the Office execution binding replaces the prepared runtime", async ({
    backend,
    testPage,
    apiClient,
    officeApi,
    officeSeed,
    seedData,
  }) => {
    test.setTimeout(120_000);
    const clients: Clients = {
      testPage,
      apiClient,
      officeApi,
      officeSeed,
      seedProfileId: seedData.agentProfileId,
    };
    await backend.restart({ KANDEV_MOCK_PROVIDERS: "claude-acp" });
    const seed = await apiClient.getAgentProfile(seedData.agentProfileId);
    const replacement = await apiClient.createAgentProfile(
      seed.agentId,
      "Prepared session replacement candidate",
      { model: "mock-smart" },
    );
    const firstDynamicId = await createDynamicProfile(
      apiClient,
      "Prepared session route A",
      seedData.agentProfileId,
    );
    let secondDynamicId = "";
    try {
      await officeApi.updateAgent(officeSeed.agentId, { agent_profile_id: firstDynamicId });
      const { blocker, task, prepared } = await prepareBlockedTask(clients);
      expect(prepared.execution_profile_id).toBe(seedData.agentProfileId);

      secondDynamicId = await createDynamicProfile(
        apiClient,
        "Prepared session route B",
        replacement.id,
      );
      await officeApi.updateAgent(officeSeed.agentId, { agent_profile_id: secondDynamicId });

      const { launched } = await resolveBlockerAndLaunch(clients, {
        blockerId: blocker.id,
        taskId: task.id,
        sessionId: prepared.id,
        expectedProfileId: replacement.id,
        replacementExpected: true,
        preparedExecutionId: prepared.agent_execution_id ?? "",
      });
      expect(launched?.execution_profile_id).toBe(replacement.id);
    } finally {
      await officeApi
        .updateAgent(officeSeed.agentId, { agent_profile_id: seedData.agentProfileId })
        .catch(() => undefined);
      await apiClient.deleteAgentProfile(secondDynamicId, true).catch(() => undefined);
      await apiClient.deleteAgentProfile(firstDynamicId, true).catch(() => undefined);
      await apiClient.deleteAgentProfile(replacement.id, true).catch(() => undefined);
    }
  });
});
