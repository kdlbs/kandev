import { test, expect } from "../../fixtures/test-base";
import { WorkflowSettingsPage } from "../../pages/workflow-settings-page";
import { waitForHttp } from "../../helpers/causal-waits";

const GITLAB_PROJECT = "platform/kandev";

const SYNCED_WORKFLOW_DESCRIPTION = "rev 1 (2026-08-08) — synced from GitLab";

const VALID_WORKFLOW_YAML = `version: 1
type: kandev_workflow
workflows:
  - name: GitLab Synced Workflow
    description: "${SYNCED_WORKFLOW_DESCRIPTION}"
    steps:
      - name: Open
        position: 0
        color: bg-blue-500
        is_start_step: true
        allow_manual_move: true
      - name: Closed
        position: 1
        color: bg-green-500
        allow_manual_move: true`;

async function openGitLabSyncTab(testPage: import("@playwright/test").Page) {
  await testPage.getByTestId("workflow-sync-open").click();
  const dialog = testPage.getByTestId("workflow-sync-dialog");
  await expect(dialog).toBeVisible();
  await dialog.getByRole("tab", { name: "GitLab" }).click();
  return dialog;
}

async function syncWorkflowNow(
  testPage: import("@playwright/test").Page,
  status: import("@playwright/test").Locator,
) {
  const response = waitForHttp(testPage, "POST", /^\/api\/v1\/workflow-sync\/sync$/);
  await status.getByTestId("workflow-sync-now").click();
  expect((await response).ok()).toBe(true);
}

test.describe("GitLab workflow sync", () => {
  test("matches profile options and reports an ambiguous sync", async ({
    testPage,
    apiClient,
    seedData,
  }) => {
    const seed = await apiClient.getAgentProfile(seedData.agentProfileId);
    const model = `portable-match-${Date.now()}`;
    const profileIds: string[] = [];
    const create = async (effort: string) => {
      const profile = await apiClient.createAgentProfile(
        seed.agentId,
        `Portable ${effort} ${profileIds.length}`,
        {
          model,
          mode: seed.mode,
          config_options: { reasoning_effort: effort },
        },
      );
      profileIds.push(profile.id);
      return profile;
    };
    try {
      const low = await create("low");
      await create("high");
      const yaml = `version: 3
type: kandev_workflow
workflows:
  - name: Option-aware sync
    steps:
      - name: Work
        position: 0
        color: bg-blue-500
        complete_task_on_enter: false
        agent_profile:
          agent_name: ${JSON.stringify(seed.agentDisplayName)}
          model: ${JSON.stringify(model)}
          mode: ${JSON.stringify(seed.mode ?? "")}
          config_options:
            reasoning_effort: low`;
      await apiClient.configureGitLab(seedData.workspaceId);
      await apiClient.mockGitLabAddRepoFiles(seedData.workspaceId, GITLAB_PROJECT, "main", [
        { path: ".kandev/workflows/options.yaml", content: yaml },
      ]);
      const configured = await apiClient.rawRequest(
        "POST",
        `/api/v1/workflow-sync/config?workspace_id=${encodeURIComponent(seedData.workspaceId)}`,
        {
          provider: "gitlab",
          project_path: GITLAB_PROJECT,
          branch: "main",
          path: ".kandev/workflows",
          interval_seconds: 300,
          poll_enabled: false,
        },
      );
      expect(configured.ok).toBe(true);
      const page = new WorkflowSettingsPage(testPage);
      await page.goto(seedData.workspaceId);
      const status = testPage.getByTestId("workflow-sync-status");
      await syncWorkflowNow(testPage, status);
      const card = await page.findWorkflowCard("Option-aware sync", { waitForName: true });
      await expect(card).toBeVisible();
      const { workflows } = await apiClient.listWorkflows(seedData.workspaceId);
      const workflow = workflows.find((item) => item.name === "Option-aware sync");
      expect(workflow).toBeDefined();
      expect((await apiClient.listWorkflowSteps(workflow!.id)).steps[0].agent_profile_id).toBe(
        low.id,
      );

      const duplicate = await create("low");
      await syncWorkflowNow(testPage, status);
      await expect(status.getByTestId("workflow-sync-warnings")).toContainText(
        "multiple matching profiles",
      );
      expect((await apiClient.listWorkflowSteps(workflow!.id)).steps[0].agent_profile_id).toBe(
        low.id,
      );
      await apiClient.updateAgentProfile(duplicate.id, { enabled: false });
      await syncWorkflowNow(testPage, status);
      await expect(status.getByTestId("workflow-sync-warnings")).toHaveCount(0);
      await testPage.reload();
      await expect(
        await page.findWorkflowCard("Option-aware sync", { waitForName: true }),
      ).toBeVisible();
    } finally {
      for (const id of profileIds) await apiClient.deleteAgentProfile(id, true);
    }
  });

  test("binds Dynamic steps by profile name and reports ambiguity without it", async ({
    testPage,
    apiClient,
    backend,
    seedData,
  }) => {
    test.setTimeout(120_000);
    const releaseDynamicRouting = await backend.useEnv({
      KANDEV_FEATURES_DYNAMIC_AGENT_ROUTING: "true",
    });
    const suffix = Date.now();
    const policy = {
      enabled: true,
      unclassifiedEnabled: false,
      consecutiveFailureThreshold: 0,
    };
    const dynamicIds: string[] = [];
    try {
      const planning = await apiClient.createDynamicAgentProfile(`Planning Route ${suffix}`, [
        { executionProfileId: seedData.agentProfileId, ...policy },
      ]);
      dynamicIds.push(planning.id);
      const coding = await apiClient.createDynamicAgentProfile(`Coding Route ${suffix}`, [
        { executionProfileId: seedData.agentProfileId, ...policy },
      ]);
      dynamicIds.push(coding.id);
      const namedYaml = `version: 1
type: kandev_workflow
workflows:
  - name: Named dynamic sync
    steps:
      - name: Plan
        position: 0
        color: bg-blue-500
        agent_profile:
          agent_name: "Dynamic"
          profile_name: ${JSON.stringify(planning.name)}
      - name: Implement
        position: 1
        color: bg-green-500
        agent_profile:
          agent_name: "Dynamic"
          profile_name: ${JSON.stringify(coding.name)}`;
      await apiClient.configureGitLab(seedData.workspaceId);
      await apiClient.mockGitLabAddRepoFiles(seedData.workspaceId, GITLAB_PROJECT, "main", [
        { path: ".kandev/workflows/dynamic.yaml", content: namedYaml },
      ]);
      const configured = await apiClient.rawRequest(
        "POST",
        `/api/v1/workflow-sync/config?workspace_id=${encodeURIComponent(seedData.workspaceId)}`,
        {
          provider: "gitlab",
          project_path: GITLAB_PROJECT,
          branch: "main",
          path: ".kandev/workflows",
          interval_seconds: 300,
          poll_enabled: false,
        },
      );
      expect(configured.ok).toBe(true);
      const page = new WorkflowSettingsPage(testPage);
      await page.goto(seedData.workspaceId);
      const status = testPage.getByTestId("workflow-sync-status");
      await syncWorkflowNow(testPage, status);
      await expect(
        await page.findWorkflowCard("Named dynamic sync", { waitForName: true }),
      ).toBeVisible();
      const { workflows } = await apiClient.listWorkflows(seedData.workspaceId);
      const workflow = workflows.find((item) => item.name === "Named dynamic sync");
      expect(workflow).toBeDefined();
      const { steps } = await apiClient.listWorkflowSteps(workflow!.id);
      expect(steps.find((step) => step.name === "Plan")?.agent_profile_id).toBe(planning.id);
      expect(steps.find((step) => step.name === "Implement")?.agent_profile_id).toBe(coding.id);

      await apiClient.mockGitLabAddRepoFiles(seedData.workspaceId, GITLAB_PROJECT, "main", [
        {
          path: ".kandev/workflows/dynamic.yaml",
          content: namedYaml.replace(/\n\s+profile_name: .*/g, ""),
        },
      ]);
      await syncWorkflowNow(testPage, status);
      await expect(status.getByTestId("workflow-sync-warnings")).toContainText(
        "multiple matching profiles",
      );
      const unchanged = await apiClient.listWorkflowSteps(workflow!.id);
      expect(unchanged.steps.find((step) => step.name === "Plan")?.agent_profile_id).toBe(
        planning.id,
      );
      expect(unchanged.steps.find((step) => step.name === "Implement")?.agent_profile_id).toBe(
        coding.id,
      );
    } finally {
      for (const id of dynamicIds) await apiClient.deleteAgentProfile(id, true).catch(() => {});
      await releaseDynamicRouting();
    }
  });

  test("syncs a workflow from a seeded GitLab repo file", async ({
    testPage,
    apiClient,
    seedData,
  }) => {
    await apiClient.configureGitLab(seedData.workspaceId);
    await apiClient.mockGitLabAddRepoFiles(seedData.workspaceId, GITLAB_PROJECT, "main", [
      { path: ".kandev/workflows/e2e.yaml", content: VALID_WORKFLOW_YAML },
    ]);

    const page = new WorkflowSettingsPage(testPage);
    await page.goto(seedData.workspaceId);

    const dialog = await openGitLabSyncTab(testPage);
    await dialog.getByTestId("workflow-sync-url-input").fill(GITLAB_PROJECT);
    await dialog.getByTestId("workflow-sync-branch-input").fill("main");
    await dialog.getByTestId("workflow-sync-directory-input").fill(".kandev/workflows");
    await dialog.getByTestId("workflow-sync-save").click();
    await expect(dialog).not.toBeVisible();

    const status = testPage.getByTestId("workflow-sync-status");
    await expect(status).toBeVisible();

    const initialSync = await apiClient.rawRequest(
      "POST",
      `/api/v1/workflow-sync/sync?workspace_id=${encodeURIComponent(seedData.workspaceId)}`,
    );
    expect(initialSync.ok).toBe(true);

    let importedWorkflowId = "";
    await expect
      .poll(
        async () => {
          const { workflows } = await apiClient.listWorkflows(seedData.workspaceId);
          const imported = workflows.find((workflow) => workflow.name === "GitLab Synced Workflow");
          if (imported) importedWorkflowId = imported.id;
          return imported;
        },
        { message: "waiting for the imported workflow", timeout: 15_000 },
      )
      .toMatchObject({ source: "github" });

    const card = page.workflowCard(importedWorkflowId);
    await expect(card).toBeVisible();
    await expect(card.getByText("Open")).toBeVisible();
    await expect(card.getByText("Closed")).toBeVisible();

    // Synced workflows are read-only: the description renders the synced
    // value but must not be editable, or a later reconcile would just
    // revert a user's in-UI edit.
    const descriptionInput = card.getByLabel("Description", { exact: true });
    await expect(descriptionInput).toHaveValue(SYNCED_WORKFLOW_DESCRIPTION);
    await expect(descriptionInput).toBeDisabled();

    const syncResponse = waitForHttp(testPage, "POST", /^\/api\/v1\/workflow-sync\/sync$/);
    await status.getByTestId("workflow-sync-now").click();
    const response = await syncResponse;
    expect((await response.json()).result.unchanged).toBe(true);
    await expect(descriptionInput).toBeDisabled();
  });

  test("requires a project path before Save is enabled", async ({ testPage, seedData }) => {
    const page = new WorkflowSettingsPage(testPage);
    await page.goto(seedData.workspaceId);

    const dialog = await openGitLabSyncTab(testPage);
    await expect(dialog.getByTestId("workflow-sync-save")).toBeDisabled();

    await dialog.getByTestId("workflow-sync-url-input").fill(GITLAB_PROJECT);
    await expect(dialog.getByTestId("workflow-sync-save")).toBeEnabled();
  });

  test("removes sync through inline actions without a native dialog", async ({
    testPage,
    apiClient,
    seedData,
  }) => {
    await apiClient.configureGitLab(seedData.workspaceId);
    const configResponse = await apiClient.rawRequest(
      "POST",
      `/api/v1/workflow-sync/config?workspace_id=${encodeURIComponent(seedData.workspaceId)}`,
      {
        provider: "gitlab",
        project_path: GITLAB_PROJECT,
        branch: "main",
        path: ".kandev/workflows",
        interval_seconds: 300,
        poll_enabled: true,
      },
    );
    expect(configResponse.ok).toBe(true);

    const page = new WorkflowSettingsPage(testPage);
    await page.goto(seedData.workspaceId);

    let nativeDialogSeen = false;
    testPage.on("dialog", async (nativeDialog) => {
      nativeDialogSeen = true;
      await nativeDialog.dismiss();
    });

    const dialog = testPage.getByTestId("workflow-sync-dialog");
    await testPage.getByTestId("workflow-sync-open").click();
    await expect(dialog).toBeVisible();
    await dialog.getByTestId("workflow-sync-remove").click();
    await expect(dialog.getByTestId("workflow-sync-remove-confirmation")).toBeVisible();
    await expect(testPage.getByRole("dialog")).toHaveCount(1);

    await dialog
      .getByTestId("workflow-sync-remove-confirmation")
      .getByRole("button", { name: "Cancel" })
      .click();
    await expect(dialog.getByTestId("workflow-sync-remove")).toBeVisible();
    expect(
      (
        await apiClient.rawRequest(
          "GET",
          `/api/v1/workflow-sync/config?workspace_id=${encodeURIComponent(seedData.workspaceId)}`,
        )
      ).status,
    ).toBe(200);

    await dialog.getByTestId("workflow-sync-remove").click();
    await dialog.getByTestId("workflow-sync-remove-confirm").click();
    await expect(dialog).not.toBeVisible();
    expect(nativeDialogSeen).toBe(false);
    expect(
      (
        await apiClient.rawRequest(
          "GET",
          `/api/v1/workflow-sync/config?workspace_id=${encodeURIComponent(seedData.workspaceId)}`,
        )
      ).status,
    ).toBe(204);
  });

  // A branch name containing a slash (a common convention, e.g.
  // "features/TICKET-123") can't always be told apart from the directory
  // that follows it when parsing a pasted link — this is exactly what
  // broke a real config in production. The Branch/Directory fields exist
  // specifically so a wrong guess is directly correctable.
  test("corrects a mis-parsed slash-containing branch via the Branch field", async ({
    testPage,
    apiClient,
    seedData,
  }) => {
    await apiClient.configureGitLab(seedData.workspaceId);

    const page = new WorkflowSettingsPage(testPage);
    await page.goto(seedData.workspaceId);

    const dialog = await openGitLabSyncTab(testPage);
    await dialog
      .getByTestId("workflow-sync-url-input")
      .fill(`${GITLAB_PROJECT}/-/tree/features/kegmil-location-adoption/.kandev/workflows`);

    // The parser can only assume a single-segment branch, so this is the
    // (wrong) guess it makes.
    await expect(dialog.getByTestId("workflow-sync-branch-input")).toHaveValue("features");
    await expect(dialog.getByTestId("workflow-sync-directory-input")).toHaveValue(
      "kegmil-location-adoption/.kandev/workflows",
    );

    await dialog
      .getByTestId("workflow-sync-branch-input")
      .fill("features/kegmil-location-adoption");
    await dialog.getByTestId("workflow-sync-directory-input").fill(".kandev/workflows");
    await dialog.getByTestId("workflow-sync-save").click();
    await expect(dialog).not.toBeVisible();

    const response = await apiClient.rawRequest(
      "GET",
      `/api/v1/workflow-sync/config?workspace_id=${encodeURIComponent(seedData.workspaceId)}`,
    );
    const config = (await response.json()) as { branch: string; path: string };
    expect(config.branch).toBe("features/kegmil-location-adoption");
    expect(config.path).toBe(".kandev/workflows");
  });
});

// @covers AC-INTEGRATIONS-PROMPT-SYNC-006.1
test.describe("GitLab workflow sync prompt references", () => {
  test("warns about a step prompt that references a missing saved prompt", async ({
    testPage,
    apiClient,
    seedData,
  }) => {
    const yaml = `version: 1
type: kandev_workflow
workflows:
  - name: Reference check
    steps:
      - name: Review
        position: 0
        color: bg-blue-500
        is_start_step: true
        prompt: "Apply @missing-team-rules before review"`;
    await apiClient.configureGitLab(seedData.workspaceId);
    await apiClient.mockGitLabAddRepoFiles(seedData.workspaceId, GITLAB_PROJECT, "main", [
      { path: ".kandev/workflows/refs.yaml", content: yaml },
    ]);
    const configured = await apiClient.rawRequest(
      "POST",
      `/api/v1/workflow-sync/config?workspace_id=${encodeURIComponent(seedData.workspaceId)}`,
      { provider: "gitlab", project_path: GITLAB_PROJECT, poll_enabled: false },
    );
    expect(configured.ok).toBe(true);
    const page = new WorkflowSettingsPage(testPage);
    await page.goto(seedData.workspaceId);
    const status = testPage.getByTestId("workflow-sync-status");
    const response = waitForHttp(testPage, "POST", /^\/api\/v1\/workflow-sync\/sync$/);
    await status.getByTestId("workflow-sync-now").click();
    expect((await response).ok()).toBe(true);
    await expect(status.getByTestId("workflow-sync-warnings")).toContainText("@missing-team-rules");
  });
});
