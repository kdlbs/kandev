import { expect, type APIResponse, type Browser, type Locator, type Page } from "@playwright/test";
import type { BackendContext } from "../../fixtures/backend";
import { openTaskSession } from "../../helpers/session";
import { setupSharedSecretUsers, type SharedSetup } from "../auth/shared-secrets-helpers";
import {
  captureEnvironmentSurface,
  chooseBindingSecret,
  openDesktopEnvironmentPanel,
  openPhoneEnvironmentPanel,
} from "./task-environment-panel-helpers";
import {
  expectBindingPreviewRequest,
  PREVIEW_SECRET_PLACEHOLDER,
  routeEnvironmentPreview,
} from "./task-environment-binding-preview-helpers";

export type BindingAuthorizationFixture = {
  setup: SharedSetup;
  taskId: string;
  sessionId: string;
  repositoryId: string;
  repositoryName: string;
  workspaceName: string;
  existingSecretId: string;
};

async function clickOrTap(locator: Locator, mobile: boolean) {
  if (mobile) await locator.tap();
  else await locator.click();
}

async function repositoryBindings(fixture: BindingAuthorizationFixture) {
  const response = await fixture.setup.owner.request.get(
    `${fixture.setup.baseUrl}/api/v1/repositories/${fixture.repositoryId}`,
  );
  expect(response.ok(), await response.text()).toBe(true);
  return (
    (
      (await response.json()) as {
        secret_bindings?: Array<{ key: string; secret_id: string }>;
      }
    ).secret_bindings ?? []
  );
}

async function requireSuccessfulResponse(
  response: APIResponse,
  description: string,
  expectedStatus?: number,
): Promise<void> {
  let successful = response.ok();
  if (expectedStatus !== undefined) successful = response.status() === expectedStatus;
  if (!successful) throw new Error(`${description} (${response.status()})`);
}

async function bindExistingSecret(
  page: Page,
  fixture: BindingAuthorizationFixture,
  mobile: boolean,
) {
  const opener = page.getByTestId(`env-binding-add-${fixture.repositoryId}`);
  await clickOrTap(opener, mobile);
  const editor = page.getByTestId("env-binding-editor");
  await expect(editor).toBeVisible();
  await expect(editor.getByTestId("env-binding-workspace")).toContainText(fixture.workspaceName);
  await page.getByTestId("env-binding-key").fill("E2E_SCOPE_EXISTING");
  await chooseBindingSecret(page, "Task environment existing secret", mobile);
  await expect(editor.getByTestId("env-binding-owner")).toContainText("Shared");
  await expect(editor.getByTestId("env-binding-scope")).toContainText("Workspace");
  await expect(editor.getByTestId("env-binding-scope")).toContainText(/owner/i);
  await expect(editor.getByTestId("env-binding-key")).toHaveValue("E2E_SCOPE_EXISTING");
  await expect(editor.getByTestId("env-binding-impact")).toContainText(fixture.repositoryName);
  await expect(editor.getByTestId("env-binding-impact")).toContainText(
    "Applies to every task using",
  );
  await captureEnvironmentSurface(
    page,
    mobile ? "phone/create" : "desktop/create",
    "The binding editor identifies the workspace secret owner and scope, the key, repository, and task-wide effect before saving.",
    { suffix: "binding-disclosure" },
  );
  await clickOrTap(page.getByTestId("env-binding-save"), mobile);
  await expect(editor).toHaveCount(0);
  await expect
    .poll(() => repositoryBindings(fixture))
    .toContainEqual({ key: "E2E_SCOPE_EXISTING", secret_id: fixture.existingSecretId });
}

async function cancelAndCreateWorkspaceSecret(
  page: Page,
  fixture: BindingAuthorizationFixture,
  mobile: boolean,
  preview: Awaited<ReturnType<typeof routeEnvironmentPreview>>,
) {
  let secretCreateRequests = 0;
  page.on("request", (request) => {
    if (request.method() === "POST" && new URL(request.url()).pathname === "/api/v1/secrets") {
      secretCreateRequests += 1;
    }
  });

  const opener = page.getByTestId(`env-binding-add-${fixture.repositoryId}`);
  await clickOrTap(opener, mobile);
  await page.getByTestId("env-binding-key").fill("E2E_SCOPE_CANCELLED");
  await clickOrTap(page.getByTestId("env-binding-create-secret"), mobile);
  const cancelledEditor = page.getByTestId("env-secret-editor");
  await expect(cancelledEditor).toBeVisible({ timeout: 15_000 });
  expectBindingPreviewRequest(
    preview.requests(),
    fixture.repositoryId,
    "E2E_SCOPE_CANCELLED",
    PREVIEW_SECRET_PLACEHOLDER,
  );
  await page.getByTestId("env-secret-name").fill("Cancelled Workspace secret");
  await page.getByTestId("env-secret-value").fill("synthetic-cancelled-value");
  await clickOrTap(cancelledEditor.getByRole("button", { name: "Cancel", exact: true }), mobile);
  await expect(cancelledEditor).toHaveCount(0);
  await expect(page.getByTestId("env-binding-editor")).toBeVisible();
  await clickOrTap(page.getByRole("button", { name: "Cancel", exact: true }), mobile);
  await expect(page.getByTestId("env-binding-editor")).toHaveCount(0);
  expect(secretCreateRequests).toBe(0);
  expect(await repositoryBindings(fixture)).not.toContainEqual(
    expect.objectContaining({ key: "E2E_SCOPE_CANCELLED" }),
  );

  await clickOrTap(opener, mobile);
  await page.getByTestId("env-binding-key").fill("E2E_SCOPE_CREATED");
  await clickOrTap(page.getByTestId("env-binding-create-secret"), mobile);
  const secretEditor = page.getByTestId("env-secret-editor");
  await expect(secretEditor).toBeVisible({ timeout: 15_000 });
  expectBindingPreviewRequest(
    preview.requests(),
    fixture.repositoryId,
    "E2E_SCOPE_CREATED",
    PREVIEW_SECRET_PLACEHOLDER,
  );
  await expect(secretEditor.getByTestId("env-secret-workspace")).toContainText(
    fixture.workspaceName,
  );
  await expect(secretEditor.getByTestId("env-secret-repository")).toContainText(
    fixture.repositoryName,
  );
  await expect(secretEditor.getByTestId("env-secret-key")).toContainText("E2E_SCOPE_CREATED");
  await expect(secretEditor.getByTestId("env-secret-scope")).toContainText("Workspace");
  await clickOrTap(page.getByRole("radio", { name: "Shared", exact: true }), mobile);
  await expect(secretEditor.getByTestId("env-secret-owner")).toContainText("Shared");
  await expect(secretEditor.getByTestId("env-secret-use-policy")).toContainText(/owner only/i);
  await expect(secretEditor.getByTestId("env-secret-impact")).toContainText("repository binding");
  await captureEnvironmentSurface(
    page,
    mobile ? "phone/create" : "desktop/create",
    "The create step repeats the Workspace scope, workspace, repository, key, and cross-task effect before accepting a value.",
    { suffix: "secret-create-context" },
  );
  const secretName = "Task environment Workspace-created secret";
  const secretValue = "synthetic-workspace-created-value";
  await page.getByTestId("env-secret-name").fill(secretName);
  await page.getByTestId("env-secret-value").fill(secretValue);
  await clickOrTap(page.getByTestId("env-secret-save"), mobile);
  await expect(secretEditor.getByRole("alert")).toBeVisible();
  const secretCreated = page.waitForResponse(
    (response) =>
      response.request().method() === "POST" &&
      new URL(response.url()).pathname === "/api/v1/secrets" &&
      response.status() === 201,
  );
  await clickOrTap(page.getByTestId("env-secret-save"), mobile);
  const secretResponse = await secretCreated;
  const createdSecret = (await secretResponse.json()) as {
    id: string;
    name: string;
    scope: string;
    owner_kind: string;
    use_policy: string;
  };
  await expect(secretEditor).toHaveCount(0);

  const bindingEditor = page.getByTestId("env-binding-editor");
  await expect(bindingEditor).toBeVisible();
  await expect(bindingEditor.getByTestId("env-binding-workspace")).toContainText(
    fixture.workspaceName,
  );
  await expect(page.getByTestId("env-binding-key")).toHaveValue("E2E_SCOPE_CREATED");
  await chooseBindingSecret(page, secretName, mobile);
  await expect(bindingEditor.getByTestId("env-binding-owner")).toContainText("Shared");
  await expect(bindingEditor.getByTestId("env-binding-scope")).toContainText("Workspace");
  await expect(bindingEditor.getByTestId("env-binding-impact")).toContainText(
    fixture.repositoryName,
  );
  await expect(bindingEditor.getByTestId("env-binding-impact")).toContainText(
    "Applies to every task using",
  );
  const previewCount = preview.requestCount();
  await clickOrTap(page.getByTestId("env-binding-save"), mobile);
  await expect.poll(() => preview.requestCount()).toBeGreaterThan(previewCount);
  expectBindingPreviewRequest(
    preview.requests(),
    fixture.repositoryId,
    "E2E_SCOPE_CREATED",
    createdSecret.id,
  );
  await expect(bindingEditor).toHaveCount(0);
  await expect
    .poll(() => repositoryBindings(fixture))
    .toContainEqual({ key: "E2E_SCOPE_CREATED", secret_id: createdSecret.id });
  expect(createdSecret).toMatchObject({
    name: secretName,
    scope: "workspace",
    owner_kind: "workspace",
    use_policy: "owner",
  });
  expect(secretCreateRequests).toBe(1);
}

/** Starts an authenticated workspace with one task and an eligible secret. */
export async function seedBindingAuthorizationFixture(
  backend: BackendContext,
  browser: Browser,
  mobile: boolean,
  namespace: string,
): Promise<BindingAuthorizationFixture> {
  const setup = await setupSharedSecretUsers(backend, browser, mobile, namespace);

  try {
    const memberHeaders = { "X-Kandev-Interim-Settings-Interlock": setup.interlock };
    const maintainerResponse = await setup.owner.request.put(
      `${setup.baseUrl}/api/v1/workspaces/${setup.workspaceId}/members/${setup.collaboratorId}`,
      { headers: memberHeaders, data: { role: "maintainer" } },
    );
    await requireSuccessfulResponse(maintainerResponse, "Could not promote collaborator");

    const secretResponse = await setup.owner.request.post(`${setup.baseUrl}/api/v1/secrets`, {
      headers: memberHeaders,
      data: {
        name: "Task environment existing secret",
        value: "synthetic-existing-binding-value",
        scope: "workspace",
        workspace_id: setup.workspaceId,
        owner_kind: "workspace",
        use_policy: "owner",
      },
    });
    await requireSuccessfulResponse(
      secretResponse,
      "Could not create the existing Workspace secret",
      201,
    );
    const existingSecretId = ((await secretResponse.json()) as { id: string }).id;

    const repositoryName = "Environment bindings repository";
    const repositoryResponse = await setup.owner.request.post(
      `${setup.baseUrl}/api/v1/workspaces/${setup.workspaceId}/repositories`,
      {
        headers: memberHeaders,
        data: {
          name: repositoryName,
          source_type: "local",
          local_path: setup.repositoryPath,
          default_branch: "main",
          secret_bindings: [],
        },
      },
    );
    await requireSuccessfulResponse(repositoryResponse, "Could not create the bindings repository");
    const repositoryId = ((await repositoryResponse.json()) as { id: string }).id;

    const workspaceResponse = await setup.owner.request.get(
      `${setup.baseUrl}/api/v1/workspaces/${setup.workspaceId}`,
    );
    await requireSuccessfulResponse(
      workspaceResponse,
      "Could not read the authorization workspace",
    );
    const workspaceName = ((await workspaceResponse.json()) as { name: string }).name;

    const templateResponse = await setup.owner.request.get(
      `${setup.baseUrl}/api/v1/workflow/templates`,
    );
    await requireSuccessfulResponse(templateResponse, "Could not read workflow templates");
    const templates = ((await templateResponse.json()) as { templates: Array<{ id: string }> })
      .templates;
    const template = templates[0];
    if (!template)
      throw new Error("No workflow template is available for the authorization fixture");

    const workflowResponse = await setup.owner.request.post(`${setup.baseUrl}/api/v1/workflows`, {
      headers: memberHeaders,
      data: {
        workspace_id: setup.workspaceId,
        name: "Task environment bindings workflow",
        workflow_template_id: template.id,
      },
    });
    await requireSuccessfulResponse(
      workflowResponse,
      "Could not create the authorization workflow",
    );
    const workflowId = ((await workflowResponse.json()) as { id: string }).id;

    const stepsResponse = await setup.owner.request.get(
      `${setup.baseUrl}/api/v1/workflows/${workflowId}/workflow/steps`,
    );
    await requireSuccessfulResponse(
      stepsResponse,
      "Could not read the authorization workflow steps",
    );
    const steps = (
      (await stepsResponse.json()) as {
        steps: Array<{ id: string; is_start_step?: boolean; position: number }>;
      }
    ).steps;
    const startStep =
      steps.find((step) => step.is_start_step) ??
      [...steps].sort((a, b) => a.position - b.position)[0];
    if (!startStep) throw new Error("The authorization workflow has no start step");

    const agentsResponse = await setup.owner.request.get(`${setup.baseUrl}/api/v1/agents`);
    await requireSuccessfulResponse(agentsResponse, "Could not read agent profiles");
    const agents = (
      (await agentsResponse.json()) as {
        agents: Array<{ profiles?: Array<{ id: string }> }>;
      }
    ).agents;
    const agentProfileId = agents.flatMap((agent) => agent.profiles ?? [])[0]?.id;
    if (!agentProfileId)
      throw new Error("No agent profile is available for the authorization fixture");

    const executorsResponse = await setup.owner.request.get(`${setup.baseUrl}/api/v1/executors`);
    await requireSuccessfulResponse(executorsResponse, "Could not read executors");
    const executors = (
      (await executorsResponse.json()) as {
        executors: Array<{ id: string; type: string }>;
      }
    ).executors;
    const localExecutor = executors.find((executor) => executor.type === "local");
    if (!localExecutor)
      throw new Error("The local executor is unavailable for the authorization fixture");

    const profileResponse = await setup.owner.request.post(
      `${setup.baseUrl}/api/v1/executors/${localExecutor.id}/profiles`,
      {
        headers: memberHeaders,
        data: { name: "Task environment bindings local profile" },
      },
    );
    await requireSuccessfulResponse(profileResponse, "Could not create the executor profile");
    const executorProfileId = ((await profileResponse.json()) as { id: string }).id;

    const taskResponse = await setup.owner.request.post(`${setup.baseUrl}/api/v1/tasks`, {
      data: {
        workspace_id: setup.workspaceId,
        workflow_id: workflowId,
        workflow_step_id: startStep.id,
        title: "Task environment binding permissions",
        description: "Synthetic environment binding permission fixture",
        agent_profile_id: agentProfileId,
        executor_profile_id: executorProfileId,
        repositories: [{ repository_id: repositoryId }],
        start_agent: false,
        prepare_session: true,
      },
    });
    await requireSuccessfulResponse(taskResponse, "Could not create the authorization task");
    const task = (await taskResponse.json()) as { id: string; session_id?: string };
    if (!task.session_id)
      throw new Error("The authorization task did not return a prepared session");

    return {
      setup,
      taskId: task.id,
      sessionId: task.session_id,
      repositoryId,
      repositoryName,
      workspaceName,
      existingSecretId,
    };
  } catch (error) {
    await Promise.all([setup.owner.close(), setup.collaborator.close(), setup.viewer.close()]);
    await backend.restart();
    throw error;
  }
}

/** Exercises binding scope and the real owner/maintainer/viewer permission matrix. */
export async function runBindingScopeJourney(
  backend: BackendContext,
  browser: Browser,
  mobile: boolean,
  namespace: string,
): Promise<void> {
  const fixture = await seedBindingAuthorizationFixture(backend, browser, mobile, namespace);
  try {
    const ownerPage = await fixture.setup.owner.newPage();
    const preview = await routeEnvironmentPreview(ownerPage);
    await openTaskSession(ownerPage, fixture.taskId);
    const ownerPanel = mobile
      ? await openPhoneEnvironmentPanel(ownerPage)
      : await openDesktopEnvironmentPanel(ownerPage);
    await expect(
      ownerPanel.getByTestId(`env-group-repository-${fixture.repositoryId}`),
    ).toBeVisible();

    await bindExistingSecret(ownerPage, fixture, mobile);
    await cancelAndCreateWorkspaceSecret(ownerPage, fixture, mobile, preview);

    await expect(
      ownerPanel.getByTestId(`env-binding-${fixture.repositoryId}-E2E_SCOPE_EXISTING`),
    ).toBeVisible();
    await expect(
      ownerPanel.getByTestId(`env-binding-${fixture.repositoryId}-E2E_SCOPE_CREATED`),
    ).toBeVisible();
    await captureEnvironmentSurface(
      ownerPage,
      mobile ? "phone/create" : "desktop/create",
      "An authorized workspace owner binds an existing Workspace secret, cancels one creation without writing, then creates and binds one Workspace secret.",
      { suffix: "scope-owner" },
    );
    await ownerPage.close();

    const deniedBindings = [{ key: "E2E_SCOPE_DENIED", secret_id: fixture.existingSecretId }];
    for (const context of [fixture.setup.collaborator, fixture.setup.viewer]) {
      const response = await context.request.patch(
        `${fixture.setup.baseUrl}/api/v1/repositories/${fixture.repositoryId}`,
        {
          headers: { "X-Kandev-Interim-Settings-Interlock": fixture.setup.interlock },
          data: { secret_bindings: deniedBindings },
        },
      );
      expect([403, 404]).toContain(response.status());
    }
    await expect
      .poll(() => repositoryBindings(fixture))
      .not.toContainEqual(expect.objectContaining({ key: "E2E_SCOPE_DENIED" }));

    if (mobile) {
      const viewerPage = await fixture.setup.viewer.newPage();
      await openTaskSession(viewerPage, fixture.taskId);
      const viewerPanel = await openPhoneEnvironmentPanel(viewerPage);
      await expect(viewerPanel.getByTestId(`env-binding-add-${fixture.repositoryId}`)).toHaveCount(
        0,
      );
      await expect(
        viewerPanel.getByTestId(`env-binding-${fixture.repositoryId}-E2E_SCOPE_CREATED`),
      ).toBeVisible();
      await captureEnvironmentSurface(
        viewerPage,
        "phone/denied",
        "A read-only viewer can inspect the attached repository source but has no binding control; server-side repository mutation is denied for both viewer and maintainer.",
        { suffix: "scope-viewer" },
      );
      await viewerPage.close();

      const maintainerPage = await fixture.setup.collaborator.newPage();
      await openTaskSession(maintainerPage, fixture.taskId);
      const maintainerPanel = await openPhoneEnvironmentPanel(maintainerPage);
      await expect(
        maintainerPanel.getByTestId(`env-binding-add-${fixture.repositoryId}`),
      ).toHaveCount(0);
      await maintainerPage.close();
    }
  } finally {
    await Promise.all([
      fixture.setup.owner.close(),
      fixture.setup.collaborator.close(),
      fixture.setup.viewer.close(),
    ]);
    await backend.restart();
  }
}
