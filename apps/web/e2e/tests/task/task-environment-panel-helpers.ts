import { openPhoneTaskSwitcher } from "../../helpers/phone-task-navigation";
import fs from "node:fs";
import path from "node:path";
import { execFileSync } from "node:child_process";
import { expect, type Locator, type Page, type Request } from "@playwright/test";
import type { BackendContext } from "../../fixtures/backend";
import type { SeedData } from "../../fixtures/test-base";
import type { ApiClient } from "../../helpers/api-client";
import { makeGitEnv } from "../../helpers/git-helper";
import { openMobileTaskViews } from "../../helpers/mobile-task-views";
import { waitForSessionDone, waitForWorkspacePath } from "../../helpers/session";
import { KanbanPage } from "../../pages/kanban-page";
import { SessionPage } from "../../pages/session-page";

export const ENV_FILE_CONTENT = "# panel sentinel\nPANEL_SENTINEL=keep-this-file\n";

export type EnvironmentFixture = {
  taskId: string;
  sessionId: string;
  workspacePath: string;
  envFilePath: string;
  secretId: string;
  secretName: string;
  secretValue: string;
  baselineBindings: Array<{ key: string; secret_id: string }>;
  additionalSecretIds?: string[];
  additionalGlobalSecretIds?: string[];
};

type SessionFixture = { taskId: string; sessionId: string };

export type InventoryFixture = {
  workspaceAName?: string;
  workspaceB?: { id: string; name: string };
  taskA?: SessionFixture;
  taskB?: SessionFixture;
  repositoryA2?: { id: string; path: string };
  repositoryB?: { id: string; path: string };
  seedRepositoryBindings?: Array<{ key: string; secret_id: string }>;
  secretA?: { id: string; name: string };
  boundSecretB?: { id: string; name: string; value: string };
  unrelatedSecretB?: { id: string; name: string; value: string };
  agentProfileA?: { id: string; name: string };
  agentProfileB?: { id: string; name: string };
  executorProfileA?: { id: string; name: string };
  executorProfileB?: { id: string; name: string };
};

export function requireCompleteInventoryFixture(
  fixture: InventoryFixture,
): asserts fixture is Required<InventoryFixture> {
  if (Object.values(fixture).some((value) => !value)) {
    throw new Error("inventory fixture was incomplete");
  }
}

export type VisibilityFixture = {
  task?: SessionFixture;
  seedRepositoryId?: string;
  missingRepository?: { id: string; path: string };
  missingSecret?: { id: string };
  seedRepositoryBindings?: Array<{ key: string; secret_id: string }>;
};

export type EnvironmentSurfaceKey =
  | "desktop/inventory"
  | "phone/inventory"
  | "desktop/retry"
  | "phone/retry"
  | "desktop/no-files"
  | "phone/no-files"
  | "desktop/keyboard"
  | "phone/drawer"
  | "phone/resized"
  | "desktop/create"
  | "phone/create"
  | "phone/denied"
  | "desktop/stale"
  | "phone/stale"
  | "desktop/partial"
  | "phone/partial"
  | "desktop/conflict"
  | "phone/conflict"
  | "desktop/changed"
  | "phone/changed"
  | "desktop/chat"
  | "phone/chat"
  | "desktop/warning"
  | "phone/warning"
  | "desktop/definition"
  | "phone/definition"
  | "desktop/rotation"
  | "phone/rotation"
  | "phone/details"
  | "desktop/unknown"
  | "phone/unknown"
  | "desktop/untracked"
  | "phone/untracked"
  | "desktop/saved-notice"
  | "phone/saved-notice"
  | "desktop/current"
  | "phone/current"
  | "phone/no-environment"
  | "desktop/reconnected"
  | "phone/reconnected";

/** A one-repository worktree task with one disposable Workspace secret. */
export async function seedEnvironmentTask(
  apiClient: ApiClient,
  seedData: SeedData,
  title: string,
  options: { bindKeys?: string[]; createEnvFile?: boolean } = {},
): Promise<EnvironmentFixture> {
  const repository = await apiClient.getRepository(seedData.repositoryId);
  const secretName = `${title} binding secret`;
  const secretValue = "e2e-environment-panel-secret-value";
  const secret = await apiClient.createSecret(secretName, secretValue, {
    scope: "workspace",
    workspaceId: seedData.workspaceId,
  });
  const baselineBindings = repository.secret_bindings ?? [];
  if (options.bindKeys?.length) {
    await apiClient.updateRepository(seedData.repositoryId, {
      secret_bindings: [
        ...baselineBindings,
        ...options.bindKeys.map((key) => ({ key, secret_id: secret.id })),
      ],
    });
  }
  const task = await apiClient.createTaskWithAgent(
    seedData.workspaceId,
    title,
    seedData.agentProfileId,
    {
      description: "/e2e:simple-message",
      workflow_id: seedData.workflowId,
      workflow_step_id: seedData.startStepId,
      repository_ids: [seedData.repositoryId],
      executor_profile_id: seedData.worktreeExecutorProfileId,
    },
  );
  if (!task.session_id) throw new Error("createTaskWithAgent did not return a session_id");
  await waitForSessionDone(apiClient, task.id, task.session_id, "initial turn", 60_000);
  const workspacePath = await waitForWorkspacePath(apiClient, task.id, task.session_id);
  const envFilePath = path.join(workspacePath, ".env");
  if (options.createEnvFile) fs.writeFileSync(envFilePath, ENV_FILE_CONTENT);
  return {
    taskId: task.id,
    sessionId: task.session_id,
    workspacePath,
    envFilePath,
    secretId: secret.id,
    secretName,
    secretValue,
    baselineBindings,
  };
}

/** A prepared task for visible task-switcher session changes. */
export async function seedPreparedTask(
  apiClient: ApiClient,
  seedData: SeedData,
  title: string,
): Promise<SessionFixture> {
  const task = await apiClient.createTaskWithAgent(
    seedData.workspaceId,
    title,
    seedData.agentProfileId,
    {
      workflow_id: seedData.workflowId,
      workflow_step_id: seedData.startStepId,
      repository_ids: [seedData.repositoryId],
      executor_profile_id: seedData.worktreeExecutorProfileId,
      start_agent: false,
      prepare_session: true,
    },
  );
  if (!task.session_id) throw new Error("prepared task did not return a session_id");
  return { taskId: task.id, sessionId: task.session_id };
}

/** Restores the seed repository and removes the secret and file owned by a test. */
export async function cleanupEnvironmentTask(
  apiClient: ApiClient,
  seedData: SeedData,
  fixture: EnvironmentFixture | undefined,
): Promise<void> {
  if (!fixture) return;
  await apiClient.updateRepository(seedData.repositoryId, {
    secret_bindings: fixture.baselineBindings,
  });
  await apiClient.deleteSecretIfPresent(fixture.secretId, seedData.workspaceId);
  for (const secretId of fixture.additionalSecretIds ?? []) {
    await apiClient.deleteSecretIfPresent(secretId, seedData.workspaceId);
  }
  for (const secretId of fixture.additionalGlobalSecretIds ?? []) {
    await apiClient.deleteSecretIfPresent(secretId);
  }
  fs.rmSync(fixture.envFilePath, { force: true });
}

/** Two workspaces and three repositories with distinct inventory sentinels. */
export async function seedInventoryFixture(
  apiClient: ApiClient,
  seedData: SeedData,
  backend: BackendContext,
  title: string,
  fixture: InventoryFixture,
): Promise<void> {
  fixture.workspaceAName = (await apiClient.listWorkspaces()).workspaces.find(
    (workspace) => workspace.id === seedData.workspaceId,
  )?.name;
  fixture.seedRepositoryBindings =
    (await apiClient.getRepository(seedData.repositoryId)).secret_bindings ?? [];
  await apiClient.updateRepository(seedData.repositoryId, { secret_bindings: [] });

  const suffix = Date.now().toString(36);
  const repoAPath = createEmptyRepository(backend, `${title}-a2-${suffix}`);
  const repoA = await apiClient.createRepository(seedData.workspaceId, repoAPath, "main", {
    name: `${title} second repository`,
    pull_before_worktree: false,
  });
  fixture.repositoryA2 = { id: repoA.id, path: repoAPath };
  fixture.secretA = await apiClient.createSecret(
    `${title} previous secret`,
    "source-secret-value",
    {
      scope: "workspace",
      workspaceId: seedData.workspaceId,
    },
  );
  await apiClient.updateRepository(repoA.id, {
    secret_bindings: [{ key: "E2E_SOURCE_REPOSITORY_KEY", secret_id: fixture.secretA.id }],
  });

  const workspaceBName = `${title} workspace ${suffix}`;
  fixture.workspaceB = await apiClient.createWorkspace(workspaceBName);
  const repoBPath = createEmptyRepository(backend, `${title}-b-${suffix}`);
  const repoB = await apiClient.createRepository(fixture.workspaceB.id, repoBPath, "main", {
    name: `${title} target repository`,
    pull_before_worktree: false,
  });
  fixture.repositoryB = { id: repoB.id, path: repoBPath };
  const boundSecretB = await apiClient.createSecret(
    `${title} target binding secret`,
    "target-repository-secret-value",
    { scope: "workspace", workspaceId: fixture.workspaceB.id },
  );
  fixture.boundSecretB = { ...boundSecretB, value: "target-repository-secret-value" };
  const unrelatedSecretB = await apiClient.createSecret(
    `${title} unrelated secret`,
    "unrelated-secret-value",
    { scope: "workspace", workspaceId: fixture.workspaceB.id },
  );
  fixture.unrelatedSecretB = { ...unrelatedSecretB, value: "unrelated-secret-value" };
  await apiClient.updateRepository(repoB.id, {
    secret_bindings: [{ key: "E2E_TARGET_REPOSITORY_KEY", secret_id: fixture.boundSecretB.id }],
  });

  const { agents } = await apiClient.listAgents();
  const agentA = agents.find((agent) =>
    agent.profiles?.some((profile) => profile.id === seedData.agentProfileId),
  );
  if (!agentA) throw new Error("seed agent profile owner was not found");
  fixture.agentProfileA = await apiClient.createAgentProfile(
    agentA.id,
    `${title} previous agent profile`,
    {
      model: "mock-fast",
      auto_approve: true,
      cli_passthrough: false,
      env_vars: [{ key: "E2E_SOURCE_AGENT_KEY", value: "source-agent-secret-value" }],
    },
  );
  fixture.agentProfileB = await apiClient.createAgentProfile(
    agentA.id,
    `${title} target agent profile`,
    {
      model: "mock-fast",
      auto_approve: true,
      cli_passthrough: false,
      env_vars: [{ key: "E2E_TARGET_AGENT_KEY", value: "target-agent-secret-value" }],
    },
  );

  const { executors } = await apiClient.listExecutors();
  const worktree = executors.find((executor) => executor.type === "worktree");
  if (!worktree) throw new Error("worktree executor was not found");
  fixture.executorProfileA = await apiClient.createExecutorProfile(worktree.id, {
    name: `${title} previous executor profile`,
    env_vars: [{ key: "E2E_SOURCE_EXECUTOR_KEY", value: "source-executor-secret-value" }],
  });
  fixture.executorProfileB = await apiClient.createExecutorProfile(worktree.id, {
    name: `${title} target executor profile`,
    env_vars: [{ key: "E2E_TARGET_EXECUTOR_KEY", value: "target-executor-secret-value" }],
  });

  const workflowsB = (await apiClient.listWorkflows(fixture.workspaceB.id)).workflows ?? [];
  const workflowB =
    workflowsB.find((workflow) => !workflow.hidden) ??
    (await apiClient.createWorkflow(fixture.workspaceB.id, `${title} workflow`, "simple"));
  const { steps } = await apiClient.listWorkflowSteps(workflowB.id);
  const startStepB = [...steps]
    .sort((a, b) => a.position - b.position)
    .find((step) => step.is_start_step);
  if (!startStepB) throw new Error("target workspace workflow has no start step");

  const taskA = await apiClient.createTaskWithAgent(
    seedData.workspaceId,
    `${title} previous session`,
    fixture.agentProfileA.id,
    {
      workflow_id: seedData.workflowId,
      workflow_step_id: seedData.startStepId,
      repository_ids: [seedData.repositoryId, repoA.id],
      executor_profile_id: fixture.executorProfileA.id,
      start_agent: false,
      prepare_session: true,
    },
  );
  if (!taskA.session_id) throw new Error("previous task did not return a session_id");
  fixture.taskA = { taskId: taskA.id, sessionId: taskA.session_id };

  const taskB = await apiClient.createTaskWithAgent(
    fixture.workspaceB.id,
    `${title} target session`,
    fixture.agentProfileB.id,
    {
      workflow_id: workflowB.id,
      workflow_step_id: startStepB.id,
      repository_ids: [repoB.id],
      executor_profile_id: fixture.executorProfileB.id,
      start_agent: false,
      prepare_session: true,
    },
  );
  if (!taskB.session_id) throw new Error("target task did not return a session_id");
  fixture.taskB = { taskId: taskB.id, sessionId: taskB.session_id };
}

export async function cleanupInventoryFixture(
  apiClient: ApiClient,
  seedData: SeedData,
  fixture: InventoryFixture,
): Promise<void> {
  if (fixture.taskA) {
    await apiClient.deleteTask(fixture.taskA.taskId, { discardWorktreeChanges: true });
  }
  if (fixture.workspaceB) {
    await apiClient.deleteWorkspace(fixture.workspaceB.id, fixture.workspaceB.name);
  }
  if (fixture.repositoryA2) {
    await apiClient.deleteRepository(fixture.repositoryA2.id);
  }
  if (fixture.seedRepositoryBindings) {
    await apiClient.updateRepository(seedData.repositoryId, {
      secret_bindings: fixture.seedRepositoryBindings,
    });
  }
  if (fixture.secretA) {
    await apiClient.deleteSecretIfPresent(fixture.secretA.id, seedData.workspaceId);
  }
  if (fixture.agentProfileA) {
    await apiClient.deleteAgentProfile(fixture.agentProfileA.id, true);
  }
  if (fixture.agentProfileB) {
    await apiClient.deleteAgentProfile(fixture.agentProfileB.id, true);
  }
  if (fixture.executorProfileA) {
    await apiClient.deleteExecutorProfile(fixture.executorProfileA.id);
  }
  if (fixture.executorProfileB) {
    await apiClient.deleteExecutorProfile(fixture.executorProfileB.id);
  }
  for (const repository of [fixture.repositoryA2, fixture.repositoryB]) {
    if (repository) fs.rmSync(repository.path, { recursive: true, force: true });
  }
}

/** Adds a missing-reference repository and a prepared session for visibility coverage. */
export async function seedVisibilityFixture(
  apiClient: ApiClient,
  seedData: SeedData,
  backend: BackendContext,
  title: string,
  fixture: VisibilityFixture,
): Promise<void> {
  fixture.seedRepositoryId = seedData.repositoryId;
  fixture.seedRepositoryBindings =
    (await apiClient.getRepository(seedData.repositoryId)).secret_bindings ?? [];
  await apiClient.updateRepository(seedData.repositoryId, { secret_bindings: [] });
  const repositoryPath = createEmptyRepository(backend, `${title}-${Date.now().toString(36)}`);
  const repository = await apiClient.createRepository(
    seedData.workspaceId,
    repositoryPath,
    "main",
    { name: `${title} missing source`, pull_before_worktree: false },
  );
  fixture.missingRepository = { id: repository.id, path: repositoryPath };
  const missingSecret = await apiClient.createSecret(
    `${title} missing metadata secret`,
    "missing-environment-secret-value",
    { scope: "workspace", workspaceId: seedData.workspaceId },
  );
  fixture.missingSecret = { id: missingSecret.id };
  await apiClient.updateRepository(repository.id, {
    secret_bindings: [{ key: "E2E_MISSING_REFERENCE", secret_id: missingSecret.id }],
  });
  const task = await apiClient.createTaskWithAgent(
    seedData.workspaceId,
    title,
    seedData.agentProfileId,
    {
      workflow_id: seedData.workflowId,
      workflow_step_id: seedData.startStepId,
      repository_ids: [seedData.repositoryId, repository.id],
      executor_profile_id: seedData.worktreeExecutorProfileId,
      start_agent: false,
      prepare_session: true,
    },
  );
  if (!task.session_id) throw new Error("visibility task did not return a session_id");
  fixture.task = { taskId: task.id, sessionId: task.session_id };
}

export async function cleanupVisibilityFixture(
  apiClient: ApiClient,
  seedData: SeedData,
  fixture: VisibilityFixture,
): Promise<void> {
  if (fixture.task) {
    await apiClient.deleteTask(fixture.task.taskId, { discardWorktreeChanges: true });
  }
  if (fixture.seedRepositoryId && fixture.seedRepositoryBindings) {
    await apiClient.updateRepository(fixture.seedRepositoryId, {
      secret_bindings: fixture.seedRepositoryBindings,
    });
  }
  if (fixture.missingRepository) {
    await apiClient.deleteRepository(fixture.missingRepository.id);
    fs.rmSync(fixture.missingRepository.path, { recursive: true, force: true });
  }
  if (fixture.missingSecret) {
    await apiClient.deleteSecretIfPresent(fixture.missingSecret.id, seedData.workspaceId);
  }
}

/** Reusable, opt-in screenshots and low-detail logs for repeated journey checks. */
export async function captureEnvironmentSurface(
  page: Page,
  surface: EnvironmentSurfaceKey,
  observation: string,
  options: { suffix?: string } = {},
): Promise<string | undefined> {
  const configuredDir = process.env.KANDEV_E2E_EVIDENCE_DIR?.trim();
  let evidenceDir: string | undefined;
  if (configuredDir) evidenceDir = path.resolve(configuredDir);
  else if (process.env.CAPTURE_PR_ASSETS) {
    evidenceDir = path.join(process.cwd(), ".pr-assets", "k5943");
  }
  if (!evidenceDir) return undefined;
  fs.mkdirSync(evidenceDir, { recursive: true, mode: 0o700 });
  const suffix = options.suffix ? `-${safeSlug(options.suffix)}` : "";
  const capture = path.join(evidenceDir, `${surface.replace("/", "-")}${suffix}.png`);
  await page.screenshot({ path: capture, animations: "disabled" });
  fs.chmodSync(capture, 0o600);
  const record = JSON.stringify({ surface, observation, capture: path.basename(capture) });
  const log = path.join(evidenceDir, "environment-journeys.ndjson");
  fs.appendFileSync(log, `${record}\n`, {
    mode: 0o600,
  });
  fs.chmodSync(log, 0o600);
  return capture;
}

export type EnvironmentFileRequestMonitor = { actions: string[]; httpPaths: string[] };

/** Captures the page and React error stacks without recording request payloads. */
export function collectBrowserErrors(page: Page): string[] {
  const errors: string[] = [];
  page.on("console", (message) => {
    if (message.type() === "error") {
      errors.push(`console.${message.type()}: ${message.text()}`);
    }
  });
  page.on("pageerror", (error) => errors.push(`pageerror: ${error.stack ?? error.message}`));
  return errors;
}

/** Records only action names and route paths, never request or response payloads. */
export function monitorEnvironmentFileRequests(page: Page): EnvironmentFileRequestMonitor {
  const monitor: EnvironmentFileRequestMonitor = { actions: [], httpPaths: [] };
  page.on("request", (request) => {
    const requestPath = new URL(request.url()).pathname;
    if (/env[-_]files/i.test(requestPath)) monitor.httpPaths.push(requestPath);
  });
  page.on("websocket", (socket) => {
    const observe = (payload: string | Buffer) => {
      if (typeof payload !== "string") return;
      try {
        const envelope = JSON.parse(payload) as {
          action?: unknown;
          payload?: { action?: unknown };
        };
        let action: string | undefined;
        if (typeof envelope.action === "string") action = envelope.action;
        else if (typeof envelope.payload?.action === "string") action = envelope.payload.action;
        if (action && /env[-_]files/i.test(action)) {
          monitor.actions.push(action);
        }
      } catch {
        // Non-JSON socket frames are outside the Kandev action contract.
      }
    };
    socket.on("framesent", observe);
    socket.on("framereceived", observe);
  });
  return monitor;
}

/** Hides one attached secret from this page's metadata response to model an unavailable name. */
export async function hideSecretMetadata(page: Page, secretId: string): Promise<void> {
  await page.route("**/api/v1/secrets?*", async (route) => {
    if (route.request().method() !== "GET") {
      await route.continue();
      return;
    }
    const response = await route.fetch();
    const items = (await response.json()) as Array<{ id?: unknown }>;
    await route.fulfill({
      response,
      body: JSON.stringify(items.filter((item) => item.id !== secretId)),
    });
  });
}

/** Holds the first selected-agent-profile read until the caller switches sessions. */
export async function deferFirstAgentProfileRead(page: Page): Promise<{
  started: Promise<void>;
  finish: () => Promise<void>;
  remove: () => Promise<void>;
}> {
  const routePattern = "**/api/v1/agents*";
  let releaseGate: () => void = () => undefined;
  let resolveStarted: () => void = () => undefined;
  let heldRequest: Request | undefined;
  let held = false;
  const gate = new Promise<void>((resolve) => {
    releaseGate = resolve;
  });
  const started = new Promise<void>((resolve) => {
    resolveStarted = resolve;
  });
  await page.route(routePattern, async (route) => {
    if (!held && new URL(route.request().url()).pathname === "/api/v1/agents") {
      held = true;
      heldRequest = route.request();
      resolveStarted();
      await gate;
    }
    await route.continue();
  });
  return {
    started,
    finish: async () => {
      releaseGate();
      await heldRequest?.response();
    },
    remove: () => page.unroute(routePattern),
  };
}

export async function openDesktopEnvironmentPanel(
  page: Page,
  browserErrors = collectBrowserErrors(page),
): Promise<Locator> {
  const session = new SessionPage(page);
  await session.addPanelButton().click();
  const item = page.getByTestId("add-environment-panel");
  await expect(item).toBeVisible();
  await item.click();
  const panel = page.getByTestId("environment-panel");
  await expect(panel)
    .toBeVisible({ timeout: 15_000 })
    .catch(async (error: unknown) => {
      const state = await page.evaluate(() => {
        const store = (
          window as Window & {
            __KANDEV_E2E_STORE__?: {
              getState: () => {
                tasks?: { activeTaskId?: string | null; activeSessionId?: string | null };
              };
            };
          }
        ).__KANDEV_E2E_STORE__;
        const tasks = store?.getState().tasks;
        return {
          activeTaskId: tasks?.activeTaskId ?? null,
          activeSessionId: tasks?.activeSessionId ?? null,
        };
      });
      console.error(
        "Task Environment panel did not mount after Add-panel selection",
        JSON.stringify({
          ...state,
          panelCount: await panel.count(),
          emptyPanelCount: await page.getByTestId("environment-panel-empty").count(),
          environmentTabCount: await page
            .locator(".dv-tab")
            .filter({ hasText: "Environment" })
            .count(),
          dockviewTabs: await page.locator(".dv-tab").allTextContents(),
          dockviewPanelNodes: await page.locator(".dv-content-container").count(),
          browserErrors,
        }),
      );
      await captureEnvironmentSurface(
        page,
        "desktop/inventory",
        "Diagnostic capture after selecting Environment when its panel root did not mount.",
        { suffix: "debug-open-failure" },
      );
      throw error;
    });
  return panel;
}

export async function openPhoneEnvironmentPanel(page: Page): Promise<Locator> {
  const panel = page.getByTestId("environment-panel");
  if (await panel.isVisible()) return panel;
  const viewsSheet = await openMobileTaskViews(page);
  const environmentItem = viewsSheet.getByTestId("mobile-environment-open");
  await expect(environmentItem).toBeVisible();
  await environmentItem.tap({ timeout: 10_000 });
  await expect(viewsSheet).toBeHidden();
  await expect(panel).toBeVisible();
  return panel;
}

export async function switchDesktopWorkspaceTask(
  page: Page,
  workspaceId: string,
  taskId: string,
): Promise<SessionPage> {
  await page.getByTestId("sidebar-workspace-trigger").click();
  await page.getByTestId(`sidebar-workspace-item-${workspaceId}`).click();
  const kanban = new KanbanPage(page);
  await expect(kanban.board).toBeVisible();
  const task = kanban.taskCard(taskId);
  await expect(task).toBeVisible();
  await task.click();
  const session = new SessionPage(page);
  await session.waitForLoad();
  return session;
}

export async function switchPhoneWorkspaceTask(
  page: Page,
  currentWorkspaceName: string,
  targetWorkspaceName: string,
  taskId: string,
): Promise<void> {
  const switcher = await openPhoneTaskSwitcher(page);
  const taskList = switcher.getByTestId("mobile-task-switcher-list");
  await expect(taskList).toBeVisible();
  await switcher.getByRole("button", { name: currentWorkspaceName, exact: true }).click();
  await page.getByRole("menuitem", { name: targetWorkspaceName, exact: true }).click();
  // Workspace selection opens the newest task in its first visible workflow.
  await expect(page).toHaveURL(new RegExp(`/t/${taskId}(?:\\?.*)?$`));
}

export async function switchPhoneTask(page: Page, taskId: string): Promise<void> {
  await openPhoneTaskSwitcher(page);
  const taskRow = page.locator(`[data-task-row-id="${taskId}"]`);
  await expect(taskRow).toBeVisible();
  await taskRow.tap();
  await expect(page).toHaveURL(new RegExp(`/t/${taskId}(?:\\?.*)?$`));
}

export async function repositoryBindingKeys(apiClient: ApiClient, repositoryId: string) {
  const repository = await apiClient.getRepository(repositoryId);
  return (repository.secret_bindings ?? []).map((binding) => binding.key);
}

/** Selects a secret in the binding editor's Radix select. */
export async function chooseBindingSecret(page: Page, secretName: string, touch = false) {
  const trigger = page.getByTestId("env-binding-secret");
  if (touch) await trigger.tap();
  else await trigger.click();
  const listbox = page.getByRole("listbox");
  const option = listbox.getByRole("option", {
    name: new RegExp(`^${escapeRegExp(secretName)}`),
  });
  if (touch) await option.tap();
  else await option.click();
}

export async function expectNoHorizontalOverflow(page: Page) {
  expect(
    await page.evaluate(
      () => document.documentElement.scrollWidth <= document.documentElement.clientWidth,
    ),
  ).toBe(true);
}

function createEmptyRepository(backend: BackendContext, name: string): string {
  const repositoryRoot = path.join(backend.tmpDir, "repos");
  fs.mkdirSync(repositoryRoot, { recursive: true });
  const repositoryPath = fs.mkdtempSync(path.join(repositoryRoot, `${safeSlug(name)}-`));
  const gitEnv = makeGitEnv(backend.tmpDir);
  execFileSync("git", ["init", "-b", "main"], {
    cwd: repositoryPath,
    env: gitEnv,
    stdio: "ignore",
  });
  execFileSync("git", ["commit", "--allow-empty", "-m", "seed"], {
    cwd: repositoryPath,
    env: gitEnv,
    stdio: "ignore",
  });
  return repositoryPath;
}

function safeSlug(value: string): string {
  return value
    .toLowerCase()
    .replace(/[^a-z0-9]+/g, "-")
    .replace(/^-|-$/g, "");
}

function escapeRegExp(value: string): string {
  return value.replace(/[.*+?^${}()|[\]\\]/g, "\\$&");
}
