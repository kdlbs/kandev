import { test, expect } from "../../fixtures/office-fixture";
import type { ApiClient } from "../../helpers/api-client";

type RunRow = { id: string; task_id?: string; agent_profile_id: string; status: string };
type StepEvents = NonNullable<
  Parameters<import("../../helpers/api-client").ApiClient["updateWorkflowStep"]>[1]["events"]
>;

async function providerProfile(apiClient: ApiClient, providerId: string): Promise<string> {
  let profileId = "";
  await expect
    .poll(
      async () => {
        const { agents } = await apiClient.listAgents();
        const agent = agents.find((candidate) => candidate.name === providerId);
        if (!agent) return "";
        const existing = agent.profiles.find((profile) => profile.model !== "");
        if (existing) {
          profileId = existing.id;
          return profileId;
        }
        try {
          const created = await apiClient.createAgentProfile(
            agent.id,
            `E2E ${providerId} author exclusion`,
            { model: "mock-fast" },
          );
          profileId = created.id;
          return profileId;
        } catch {
          return "";
        }
      },
      { timeout: 30_000, message: `${providerId} profile never became available` },
    )
    .not.toBe("");
  return profileId;
}

/**
 * With the Review step declaring exclude_author_provider, the reviewer's run
 * never launches on the work-stage author provider and records the exclusion.
 */
test.describe("Office reviewer author-provider exclusion", () => {
  test.beforeEach(async ({ apiClient, officeSeed }) => {
    await apiClient.e2eReset(officeSeed.workspaceId, [officeSeed.workflowId]);
  });

  test.afterAll(async ({ backend }) => {
    await backend.restart();
  });

  test("reviewer run launches on the provider that did not do the work", async ({
    testPage,
    backend,
    apiClient,
    officeApi,
    officeSeed,
    seedData,
  }) => {
    test.setTimeout(240_000);
    await backend.restart({ KANDEV_MOCK_PROVIDERS: "claude-acp,codex-acp" });
    const claudeProfile = await providerProfile(apiClient, "claude-acp");
    const codexProfile = await providerProfile(apiClient, "codex-acp");
    const dynamicProfile = await apiClient.createDynamicAgentProfile(
      `Author exclusion ${Date.now().toString(36)}`,
      [
        {
          executionProfileId: claudeProfile,
          enabled: true,
          unclassifiedEnabled: false,
          consecutiveFailureThreshold: 0,
        },
        {
          executionProfileId: codexProfile,
          enabled: true,
          unclassifiedEnabled: false,
          consecutiveFailureThreshold: 0,
        },
      ],
    );

    const { steps } = await apiClient.listWorkflowSteps(officeSeed.workflowId);
    const reviewStep = steps.find((s) => s.stage_type === "review");
    expect(reviewStep).toBeTruthy();
    const originalEvents = (reviewStep!.events ?? {}) as StepEvents;
    const guardedOnEnter = (originalEvents.on_enter ?? []).map((action) =>
      action.type === "ensure_participant_seat"
        ? { ...action, config: { ...action.config, exclude_author_provider: true } }
        : action,
    );

    try {
      await apiClient.updateWorkflowStep(reviewStep!.id, {
        events: { ...originalEvents, on_enter: guardedOnEnter },
      });
      const ceo = (await officeApi.getAgent(officeSeed.agentId)) as {
        executor_preference?: string;
      };
      await officeApi.updateAgent(officeSeed.agentId, { agent_profile_id: dynamicProfile.id });
      const reviewer = (await officeApi.createAgent(officeSeed.workspaceId, {
        name: "Exclusion Reviewer",
        role: "specialist",
        executor_preference: ceo.executor_preference,
        agent_profile_id: dynamicProfile.id,
      })) as { id: string };
      expect((await officeApi.getAgent(reviewer.id)).execution_agent_profile_id).toBe(
        dynamicProfile.id,
      );

      const task = (await officeApi.createTask(officeSeed.workspaceId, "Author exclusion", {
        workflow_id: officeSeed.workflowId,
      })) as { id: string };
      await officeApi.assignTask(task.id, officeSeed.agentId);

      const finishedRunFor = async (agentId: string) => {
        const { runs = [] } = (await officeApi.listRuns(officeSeed.workspaceId)) as {
          runs?: RunRow[];
        };
        return runs.find(
          (run) =>
            run.task_id === task.id &&
            run.agent_profile_id === agentId &&
            run.status === "finished",
        );
      };
      const sessionProfileFor = async (agentId: string) => {
        const { sessions } = await apiClient.listTaskSessions(task.id);
        return sessions.find((session) => session.agent_profile_id === agentId);
      };

      let authorProvider = "";
      await expect
        .poll(
          async () => {
            const workRun = await finishedRunFor(officeSeed.agentId);
            const workSession = await sessionProfileFor(officeSeed.agentId);
            if (!workRun || workSession?.execution_profile_id !== claudeProfile) return "";
            authorProvider = "claude-acp";
            return authorProvider;
          },
          { timeout: 40_000, message: "work run never finished on the first candidate" },
        )
        .toBe("claude-acp");

      await expect
        .poll(
          async () => {
            try {
              await apiClient.moveTask(task.id, officeSeed.workflowId, reviewStep!.id);
              return "moved";
            } catch (err) {
              if (String(err).includes("task_move_active_session")) return "busy";
              throw err;
            }
          },
          { timeout: 40_000, message: "task never moved to Review" },
        )
        .toBe("moved");

      let reviewRunId = "";
      await expect
        .poll(
          async () => {
            const reviewRun = await finishedRunFor(reviewer.id);
            const reviewSession = await sessionProfileFor(reviewer.id);
            if (!reviewRun || reviewSession?.execution_profile_id !== codexProfile) return "";
            reviewRunId = reviewRun.id;
            return reviewSession.execution_profile_id;
          },
          { timeout: 120_000, message: "reviewer run never finished on the non-author provider" },
        )
        .toBe(codexProfile);

      await testPage.goto(`/office/agents/${reviewer.id}/runs/${reviewRunId}`);
      const events = testPage.getByTestId("events-log");
      await expect(events).toContainText("routing.author_exclusion", { timeout: 15_000 });
      await expect(events).toContainText(`"author_provider_id":"${authorProvider}"`);
    } finally {
      await apiClient.updateWorkflowStep(reviewStep!.id, { events: originalEvents });
      await officeApi
        .updateAgent(officeSeed.agentId, { agent_profile_id: seedData.agentProfileId })
        .catch(() => undefined);
      await apiClient.deleteAgentProfile(dynamicProfile.id, true).catch(() => undefined);
    }
  });
});
