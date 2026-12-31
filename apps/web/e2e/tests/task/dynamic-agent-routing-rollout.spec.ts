import { test, expect } from "../../fixtures/office-fixture";

type RunRow = { id: string; task_id?: string; agent_profile_id: string; status: string };

test.describe("Dynamic routing rollout flag", () => {
  test("rejects disabled dynamic creation, retains configuration, and restores routing on re-enable", async ({
    apiClient,
    backend,
  }) => {
    test.setTimeout(120_000);
    const dynamicName = `Rollout dynamic ${Date.now().toString(36)}`;
    const releaseDisabled = await backend.useEnv({
      KANDEV_FEATURES_DYNAMIC_AGENT_ROUTING: "false",
    });
    try {
      const disabled = await apiClient.rawRequest("POST", "/api/v1/agents/dynamic/profiles", {
        name: dynamicName,
        dynamic: {
          version: 1,
          candidates: [
            {
              position: 0,
              execution_profile_id: "missing-candidate",
              enabled: true,
            },
          ],
        },
      });
      expect(disabled.ok).toBe(false);
    } finally {
      await releaseDisabled();
    }

    const releaseEnabled = await backend.useEnv({
      KANDEV_FEATURES_DYNAMIC_AGENT_ROUTING: "true",
    });
    let dynamicId = "";
    let reenabledId = "";
    let firstProfileId = "";
    try {
      const { agents } = await apiClient.listAgents();
      const owner = agents.find((agent) => (agent.profiles?.length ?? 0) > 0);
      if (!owner?.profiles?.[0]) throw new Error("seed profile missing");
      const first = owner.profiles[0];
      firstProfileId = first.id;
      const created = await apiClient.rawRequest("POST", "/api/v1/agents/dynamic/profiles", {
        name: dynamicName,
        dynamic: {
          version: 1,
          candidates: [
            {
              position: 0,
              execution_profile_id: first.id,
              enabled: true,
            },
          ],
        },
      });
      const createdBody = await created.text();
      expect(created.ok, createdBody).toBe(true);
      dynamicId = (JSON.parse(createdBody) as { id: string }).id;
    } finally {
      await releaseEnabled();
    }

    const releaseDisabledAgain = await backend.useEnv({
      KANDEV_FEATURES_DYNAMIC_AGENT_ROUTING: "false",
    });
    try {
      const afterDisable = await apiClient.rawRequest("POST", "/api/v1/agents/dynamic/profiles", {
        name: `${dynamicName} again`,
        dynamic: {
          version: 1,
          candidates: [{ position: 0, execution_profile_id: firstProfileId, enabled: true }],
        },
      });
      expect(afterDisable.ok).toBe(false);
      const rows = (await apiClient.listAgents()).agents
        .flatMap((agent) => agent.profiles ?? [])
        .filter((profile) => profile.id === dynamicId);
      expect(rows).toHaveLength(1);
      expect(rows[0].name).toBe(dynamicName);
      expect(rows[0].kind).toBe("dynamic");
    } finally {
      await releaseDisabledAgain();
    }

    try {
      const reenabled = await apiClient.rawRequest("POST", "/api/v1/agents/dynamic/profiles", {
        name: `${dynamicName} restored`,
        dynamic: {
          version: 1,
          candidates: [{ position: 0, execution_profile_id: firstProfileId, enabled: true }],
        },
      });
      const reenabledBody = await reenabled.text();
      expect(reenabled.ok, reenabledBody).toBe(true);
      reenabledId = (JSON.parse(reenabledBody) as { id: string }).id;
    } finally {
      if (reenabledId) await apiClient.deleteAgentProfile(reenabledId, true).catch(() => undefined);
      if (dynamicId) await apiClient.deleteAgentProfile(dynamicId, true).catch(() => undefined);
    }
  });

  test("runs concrete Office execution with Office enabled and dynamic routing off", async ({
    apiClient,
    officeApi,
    officeSeed,
    seedData,
    backend,
  }) => {
    test.setTimeout(240_000);
    let taskId = "";
    try {
      await backend.restart({
        KANDEV_FEATURES_OFFICE: "true",
        KANDEV_FEATURES_DYNAMIC_AGENT_ROUTING: "false",
      });
      const features = await fetch(`${backend.baseUrl}/api/v1/features`);
      expect(features.ok).toBe(true);
      expect(await features.json()).toMatchObject({ office: true, dynamicAgentRouting: false });
      const disabledCreate = await apiClient.rawRequest("POST", "/api/v1/agents/dynamic/profiles", {
        name: "Disabled fresh install dynamic",
        dynamic: {
          version: 1,
          candidates: [
            { position: 0, execution_profile_id: seedData.agentProfileId, enabled: true },
          ],
        },
      });
      expect(disabledCreate.ok).toBe(false);
      expect(
        (await officeApi.rawRequest("GET", `/workspaces/${officeSeed.workspaceId}/routing`)).status,
      ).toBe(404);

      await officeApi.updateAgent(officeSeed.agentId, {
        agent_profile_id: seedData.agentProfileId,
      });
      const task = (await officeApi.createTask(
        officeSeed.workspaceId,
        "Office concrete execution with dynamic flag off",
        { workflow_id: officeSeed.workflowId },
      )) as { id: string };
      taskId = task.id;
      await officeApi.assignTask(task.id, officeSeed.agentId);
      await expect
        .poll(
          async () => {
            const { runs = [] } = (await officeApi.listRuns(officeSeed.workspaceId)) as {
              runs?: RunRow[];
            };
            const run = runs.find(
              (candidate) =>
                candidate.task_id === task.id &&
                candidate.agent_profile_id === officeSeed.agentId &&
                candidate.status === "finished",
            );
            if (!run) return "";
            const { sessions } = await apiClient.listTaskSessions(task.id);
            const session = sessions.find(
              (candidate) => candidate.agent_profile_id === officeSeed.agentId,
            );
            return session?.execution_profile_id ?? "";
          },
          {
            timeout: 90_000,
            message: "concrete Office run did not execute while dynamic routing was disabled",
          },
        )
        .toBe(seedData.agentProfileId);
      const { sessions } = await apiClient.listTaskSessions(task.id);
      expect(
        sessions.filter((session) => session.agent_profile_id === officeSeed.agentId),
      ).toHaveLength(1);
    } finally {
      if (taskId) await apiClient.deleteTask(taskId).catch(() => undefined);
      await officeApi
        .updateAgent(officeSeed.agentId, { agent_profile_id: seedData.agentProfileId })
        .catch(() => undefined);
      await backend.restart().catch(() => undefined);
    }
  });
});
