import { test, expect } from "../../fixtures/test-base";

test.describe("Dynamic utility profile selection", () => {
  test("routes one logical utility profile to its concrete candidate without creating a task tab", async ({
    apiClient,
    backend,
    seedData,
  }) => {
    test.setTimeout(120_000);
    const releaseFeature = await backend.useEnv({
      KANDEV_FEATURES_DYNAMIC_AGENT_ROUTING: "true",
    });
    let dynamicProfileId = "";
    let utilityId = "";
    try {
      const seeded = await apiClient.getAgentProfile(seedData.agentProfileId);
      const second = await apiClient.createAgentProfile(
        seeded.agentId,
        "Dynamic utility successor",
        {
          model: "mock-smart",
        },
      );
      const dynamic = await apiClient.createDynamicAgentProfile("Dynamic utility profile", [
        {
          executionProfileId: seeded.id,
          enabled: true,
          unclassifiedEnabled: false,
          consecutiveFailureThreshold: 0,
        },
        {
          executionProfileId: second.id,
          enabled: true,
          unclassifiedEnabled: false,
          consecutiveFailureThreshold: 0,
        },
      ]);
      dynamicProfileId = dynamic.id;
      const created = await apiClient.rawRequest("POST", "/api/v1/utility/agents", {
        name: `Dynamic utility ${Date.now().toString(36)}`,
        prompt: "Summarize the supplied text.",
        agent_profile_id: dynamic.id,
        profile_binding_state: "explicit",
      });
      const createdBody = await created.text();
      expect(created.ok, createdBody).toBe(true);
      const utility = JSON.parse(createdBody) as { id: string };
      utilityId = utility.id;
      const beforeTasks = (await apiClient.listTasks(seedData.workspaceId)).tasks.length;
      const executed = await apiClient.rawRequest("POST", "/api/v1/utility/execute", {
        utility_agent_id: utility.id,
        user_prompt: "Dynamic utility smoke",
      });
      const executeBody = await executed.text();
      expect(executed.ok, executeBody).toBe(true);
      expect(JSON.parse(executeBody)).toMatchObject({ success: true });
      const callsResponse = await apiClient.rawRequest(
        "GET",
        `/api/v1/utility/agents/${utility.id}/calls`,
      );
      expect(callsResponse.ok).toBe(true);
      const calls = (await callsResponse.json()) as {
        calls: Array<{ agent_profile_id: string; execution_profile_id?: string; status: string }>;
      };
      expect(calls.calls[0]).toMatchObject({
        agent_profile_id: dynamic.id,
        execution_profile_id: seedData.agentProfileId,
        status: "completed",
      });
      const afterTasks = (await apiClient.listTasks(seedData.workspaceId)).tasks.length;
      expect(afterTasks).toBe(beforeTasks);
      await apiClient.deleteAgentProfile(second.id, true).catch(() => undefined);
    } finally {
      if (utilityId) {
        await apiClient
          .rawRequest("DELETE", `/api/v1/utility/agents/${utilityId}`)
          .catch(() => undefined);
      }
      if (dynamicProfileId)
        await apiClient.deleteAgentProfile(dynamicProfileId, true).catch(() => undefined);
      await releaseFeature();
    }
  });

  test("falls back once on a classified pre-result failure and returns one result without a task tab", async ({
    apiClient,
    backend,
    seedData,
  }) => {
    test.setTimeout(120_000);
    const candidateIds: string[] = [];
    let dynamicProfileId = "";
    let utilityId = "";
    try {
      const seeded = await apiClient.getAgentProfile(seedData.agentProfileId);
      const suffix = Date.now().toString(36);
      const marker = `${backend.tmpDir}/utility-fallback-${suffix}.marker`;
      const first = await apiClient.createAgentProfile(
        seeded.agentId,
        "Dynamic utility failing first",
        {
          model: seeded.model || "mock-fast",
          env_vars: [
            ...(seeded.envVars ?? []),
            { key: "ANTHROPIC_API_KEY", value: `e2e-utility-first-${suffix}` },
            { key: "E2E_MOCK_AGENT_FAIL_ONCE_FILE", value: marker },
          ],
        },
      );
      candidateIds.push(first.id);
      const second = await apiClient.createAgentProfile(
        seeded.agentId,
        "Dynamic utility fallback successor",
        {
          model: "mock-smart",
          env_vars: [
            ...(seeded.envVars ?? []),
            { key: "ANTHROPIC_API_KEY", value: `e2e-utility-second-${suffix}` },
          ],
        },
      );
      candidateIds.push(second.id);
      const dynamic = await apiClient.createDynamicAgentProfile(
        "Dynamic utility fallback profile",
        [
          {
            executionProfileId: first.id,
            enabled: true,
            unclassifiedEnabled: false,
            consecutiveFailureThreshold: 0,
            transientOnExhausted: "skip",
          },
          {
            executionProfileId: second.id,
            enabled: true,
            unclassifiedEnabled: false,
            consecutiveFailureThreshold: 0,
          },
        ],
      );
      dynamicProfileId = dynamic.id;
      const created = await apiClient.rawRequest("POST", "/api/v1/utility/agents", {
        name: `Dynamic utility fallback ${Date.now().toString(36)}`,
        prompt: "Summarize the supplied text.",
        agent_profile_id: dynamic.id,
        profile_binding_state: "explicit",
      });
      const createdBody = await created.text();
      expect(created.ok, createdBody).toBe(true);
      utilityId = (JSON.parse(createdBody) as { id: string }).id;
      const beforeTasks = (await apiClient.listTasks(seedData.workspaceId)).tasks.length;

      const executed = await apiClient.rawRequest("POST", "/api/v1/utility/execute", {
        utility_agent_id: utilityId,
        user_prompt: "Dynamic utility fallback smoke",
      });
      const executeBody = await executed.text();
      expect(executed.ok, executeBody).toBe(true);
      const payload = JSON.parse(executeBody) as { success?: boolean; response?: string };
      expect(payload.success).toBe(true);
      expect(payload.response?.trim()).toBeTruthy();

      const callsResponse = await apiClient.rawRequest(
        "GET",
        `/api/v1/utility/agents/${utilityId}/calls`,
      );
      expect(callsResponse.ok).toBe(true);
      const calls = (await callsResponse.json()) as {
        calls: Array<{ agent_profile_id: string; execution_profile_id?: string; status: string }>;
      };
      expect(calls.calls).toHaveLength(1);
      expect(calls.calls[0]).toMatchObject({
        agent_profile_id: dynamic.id,
        execution_profile_id: second.id,
        status: "completed",
      });
      const afterTasks = (await apiClient.listTasks(seedData.workspaceId)).tasks.length;
      expect(afterTasks).toBe(beforeTasks);
    } finally {
      if (utilityId) {
        await apiClient
          .rawRequest("DELETE", `/api/v1/utility/agents/${utilityId}`)
          .catch(() => undefined);
      }
      if (dynamicProfileId)
        await apiClient.deleteAgentProfile(dynamicProfileId, true).catch(() => undefined);
      for (const id of candidateIds) {
        await apiClient.deleteAgentProfile(id, true).catch(() => undefined);
      }
    }
  });
});
