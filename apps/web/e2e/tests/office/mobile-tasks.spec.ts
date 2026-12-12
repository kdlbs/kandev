import { test, expect } from "../../fixtures/office-fixture";
import type { OfficeApiClient } from "../../helpers/office-api-client";
import { assertNoDocumentHorizontalOverflow } from "../../helpers/layout-assertions";
import { openMobileOfficeBoard, selectMobileOfficeStatus } from "../../helpers/office-mobile-board";

const ROUTING_PROFILE_WAIT_MS = 20_000;
const ROUTING_MOCK_MODEL = "mock-fast";

test.describe("Tasks on mobile", () => {
  test("cleans only the stale profile from workspace routing", async ({
    apiClient,
    backend,
    officeApi,
    officeSeed,
    seedData,
  }) => {
    await backend.restart({ KANDEV_MOCK_PROVIDERS: "claude-acp,codex-acp" });
    const { agents } = await apiClient.listAgents();
    const claudeAgent = agents.find((agent) => agent.name === "claude-acp");
    const codexAgent = agents.find((agent) => agent.name === "codex-acp");
    if (!claudeAgent || !codexAgent) {
      throw new Error("E2E seed has no Claude and Codex agents");
    }

    // User-modified profiles intentionally keep an empty model as "use the
    // provider default". Routing requires an explicit launch model, so use
    // the mock providers' advertised model instead of inheriting an optional
    // seed profile value.
    const profile = await apiClient.createAgentProfile(claudeAgent.id, "Routing cleanup profile", {
      model: ROUTING_MOCK_MODEL,
    });
    const preservedProfile = await apiClient.createAgentProfile(
      codexAgent.id,
      "Preserved routing profile",
      {
        model: ROUTING_MOCK_MODEL,
      },
    );
    const routingProfile = await waitForRoutingProfile(
      officeApi,
      officeSeed.workspaceId,
      profile.id,
    );
    const preservedRoutingProfile = await waitForRoutingProfile(
      officeApi,
      officeSeed.workspaceId,
      preservedProfile.id,
    );
    await officeApi.updateRouting(officeSeed.workspaceId, {
      enabled: true,
      provider_order: ["claude-acp", "codex-acp"],
      default_tier: "balanced",
      provider_profiles: {
        "claude-acp": {
          tier_map: { balanced: routingProfile.model },
          execution_profile_ids: { balanced: routingProfile.id },
        },
        "codex-acp": {
          tier_map: { balanced: preservedRoutingProfile.model },
          execution_profile_ids: { balanced: preservedRoutingProfile.id },
        },
      },
    });

    await expect(apiClient.deleteAgentProfile(profile.id, true)).rejects.toThrow("routing_tiers");

    await apiClient.cleanupTestProfiles([seedData.agentProfileId, preservedProfile.id]);

    const remainingProfiles = (await apiClient.listAgents()).agents.flatMap(
      (agent) => agent.profiles ?? [],
    );
    expect(remainingProfiles.map((item) => item.id)).not.toContain(profile.id);

    const routing = await officeApi.getRouting(officeSeed.workspaceId);
    expect(routing.config.enabled).toBe(false);
    expect(routing.config.provider_order).toEqual(["claude-acp", "codex-acp"]);
    expect(routing.config.provider_profiles["codex-acp"]).toEqual({
      tier_map: { balanced: preservedRoutingProfile.model },
      execution_profile_ids: { balanced: preservedRoutingProfile.id },
    });
  });

  test("does not mutate routing for malformed or unrelated profile conflicts", async ({
    apiClient,
  }) => {
    const client = apiClient as unknown as TestableApiClient;
    const rawRequest = client.rawRequest;
    const request = client.request;
    let putRequests = 0;
    try {
      client.rawRequest = async () => new Response("not JSON", { status: 409 });
      await expect(client.deleteTestProfile("target-profile")).rejects.toThrow("not JSON");

      client.rawRequest = async () =>
        new Response(JSON.stringify({ routing_tiers: [{ workspace_id: "workspace-1" }] }), {
          status: 409,
        });
      client.request = async (method) => {
        if (method === "PUT") putRequests += 1;
        return {
          config: {
            enabled: true,
            provider_order: ["claude-acp"],
            default_tier: "balanced",
            provider_profiles: {
              "claude-acp": {
                execution_profile_ids: { balanced: "different-profile" },
              },
            },
          },
        };
      };
      await expect(client.deleteTestProfile("target-profile")).rejects.toThrow("routing_tiers");
      expect(putRequests).toBe(0);
    } finally {
      client.rawRequest = rawRequest;
      client.request = request;
    }
  });

  test.afterAll(async ({ backend }) => {
    await backend.restart();
  });

  test("shows subtasks expanded by default", async ({ testPage, apiClient, officeSeed }) => {
    const parentTitle = "Mobile Expanded Parent";
    const childTitle = "Mobile Expanded Child";
    const parent = await apiClient.createTask(officeSeed.workspaceId, parentTitle, {
      workflow_id: officeSeed.workflowId,
    });
    await apiClient.createTask(officeSeed.workspaceId, childTitle, {
      workflow_id: officeSeed.workflowId,
      parent_id: parent.id,
    });

    await testPage.goto("/office/tasks");

    await expect(testPage.getByText(parentTitle)).toBeVisible({ timeout: 10_000 });
    await expect(testPage.getByText(childTitle)).toBeVisible();
  });

  test("keeps an empty status focused and adds a task with that status", async ({
    testPage,
    apiClient,
    officeApi,
    officeSeed,
  }) => {
    const projectName = "Board column project";
    await officeApi.createProject(officeSeed.workspaceId, projectName);
    await apiClient.createTask(officeSeed.workspaceId, "Mobile board status seed", {
      workflow_id: officeSeed.workflowId,
    });

    await testPage.goto("/office/tasks");
    await openMobileOfficeBoard(testPage);
    await selectMobileOfficeStatus(testPage, "todo");
    await selectMobileOfficeStatus(testPage, "done");
    await expect(testPage.getByTestId("mobile-task-board-column-done")).toContainText("No tasks");
    await expect(testPage.getByTestId("mobile-task-board-add-task")).toHaveCount(0);

    await assertNoDocumentHorizontalOverflow(testPage, "Office mobile task board");
    await selectMobileOfficeStatus(testPage, "in_progress");
    await testPage.getByTestId("mobile-task-board-add-task").tap();

    const dialog = testPage.getByTestId("office-new-issue-dialog");
    await expect(dialog).toBeVisible();
    await expect(dialog.getByRole("button", { name: "In Progress" })).toBeVisible();
    const title = "Task from the focused status";
    await dialog.getByPlaceholder("Task title").fill(title);
    await dialog.getByRole("button", { name: "Project" }).tap();
    await testPage.getByRole("button", { name: projectName, exact: true }).tap();
    await dialog.getByRole("button", { name: "Create Task" }).tap();
    await expect(dialog).toBeHidden();
    await expect(
      testPage
        .getByTestId("mobile-task-board-column-in_progress")
        .getByText(title, { exact: true }),
    ).toBeVisible();
  });

  test("opens a task card and moves a task through the touch status sheet", async ({
    testPage,
    apiClient,
    officeApi,
    officeSeed,
  }) => {
    const task = await apiClient.createTask(officeSeed.workspaceId, "Mobile board move task", {
      workflow_id: officeSeed.workflowId,
    });

    await testPage.goto("/office/tasks");
    await openMobileOfficeBoard(testPage);
    await selectMobileOfficeStatus(testPage, "todo");

    const card = testPage.getByTestId(`mobile-task-board-card-${task.id}`);
    await expect(card).toBeVisible();
    await card.tap();
    await expect(testPage).toHaveURL(new RegExp(`/office/tasks/${task.id}$`));

    await testPage.goBack();
    await openMobileOfficeBoard(testPage);
    await selectMobileOfficeStatus(testPage, "todo");
    await testPage.getByTestId(`mobile-task-board-move-${task.id}`).tap();
    await testPage.getByTestId("mobile-task-board-move-option-in_progress").tap();

    await expect
      .poll(
        async () => {
          const persisted = (await officeApi.getTask(task.id)) as { task: { status: string } };
          return persisted.task.status;
        },
        { timeout: 15_000 },
      )
      .toBe("in_progress");
  });
});

async function waitForRoutingProfile(
  officeApi: OfficeApiClient,
  workspaceId: string,
  profileId: string,
): Promise<{ id: string; model: string }> {
  let profile: { id: string; model: string } | undefined;
  await expect
    .poll(
      async () => {
        const routing = await officeApi.getRouting(workspaceId);
        profile = routing.execution_profiles.find((candidate) => candidate.id === profileId);
        return Boolean(profile);
      },
      { timeout: ROUTING_PROFILE_WAIT_MS, message: `routing profile ${profileId} did not appear` },
    )
    .toBe(true);
  if (!profile) throw new Error(`Routing profile ${profileId} did not appear`);
  return profile;
}

type TestableApiClient = {
  deleteTestProfile(profileId: string): Promise<void>;
  rawRequest(method: string, path: string): Promise<Response>;
  request(method: string, path: string, body?: unknown): Promise<unknown>;
};
