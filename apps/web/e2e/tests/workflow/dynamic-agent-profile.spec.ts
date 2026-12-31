import { test, expect } from "../../fixtures/test-base";

test.describe("Dynamic workflow selection", () => {
  test("keeps one logical session and attributes the concrete execution profile", async ({
    testPage,
    apiClient,
    backend,
    seedData,
  }) => {
    test.setTimeout(180_000);
    const releaseFeature = await backend.useEnv({
      KANDEV_FEATURES_DYNAMIC_AGENT_ROUTING: "true",
    });
    let dynamicProfileId = "";
    let taskId = "";
    try {
      const dynamicProfile = await apiClient.createDynamicAgentProfile(
        "Dynamic workflow selection",
        [
          {
            executionProfileId: seedData.agentProfileId,
            enabled: true,
            unclassifiedEnabled: false,
            consecutiveFailureThreshold: 0,
          },
        ],
      );
      dynamicProfileId = dynamicProfile.id;
      const workflow = await apiClient.createWorkflow(seedData.workspaceId, "Dynamic workflow");
      const source = await apiClient.createWorkflowStep(workflow.id, "Implement", 0, {
        is_start_step: true,
        agent_profile_id: dynamicProfile.id,
        profile_session_start_policy: "reuse",
        profile_session_end_policy: "park",
        events: { on_turn_complete: [{ type: "move_to_next" }] },
      });
      const review = await apiClient.createWorkflowStep(workflow.id, "Review", 1, {
        agent_profile_id: dynamicProfile.id,
        profile_session_start_policy: "reuse",
        profile_session_end_policy: "park",
      });
      const marker = "dynamic-workflow-concrete-turn";
      const task = await apiClient.createTaskWithAgent(
        seedData.workspaceId,
        "Dynamic workflow logical session",
        dynamicProfile.id,
        {
          description: `e2e:message("${marker}")`,
          workflow_id: workflow.id,
          workflow_step_id: source.id,
          repository_ids: [seedData.repositoryId],
        },
      );
      taskId = task.id;
      let sessionId = "";
      await expect
        .poll(
          async () => {
            const { sessions } = await apiClient.listTaskSessions(task.id);
            const session = sessions.find(
              (candidate) => candidate.agent_profile_id === dynamicProfile.id,
            );
            sessionId = session?.id ?? "";
            return session
              ? {
                  state: session.state,
                  execution_profile_id: session.execution_profile_id,
                  route_generation: session.route_generation,
                }
              : null;
          },
          { timeout: 60_000, message: "dynamic workflow session did not start" },
        )
        .toMatchObject({
          state: "WAITING_FOR_INPUT",
          execution_profile_id: seedData.agentProfileId,
        });
      const { turns } = await apiClient.listSessionTurns(sessionId);
      expect(turns).toHaveLength(1);
      expect(turns[0].execution_profile_id).toBe(seedData.agentProfileId);
      expect(
        (turns[0].metadata?.runtime_config_snapshot as { provider?: string } | undefined)?.provider,
      ).toBeTruthy();
      await expect
        .poll(() => apiClient.getTask(task.id).then((current) => current.workflow_step_id), {
          timeout: 30_000,
          message: "workflow did not advance to review",
        })
        .toBe(review.id);
      await testPage.goto(`/t/${task.id}`);
      await expect(testPage.locator('[data-testid="dynamic-route-recovery"]')).toHaveCount(0);
      expect((await apiClient.listTaskSessions(task.id)).sessions).toHaveLength(1);
    } finally {
      if (taskId) await apiClient.deleteTask(taskId).catch(() => undefined);
      if (dynamicProfileId)
        await apiClient.deleteAgentProfile(dynamicProfileId, true).catch(() => undefined);
      await releaseFeature();
    }
  });
});
