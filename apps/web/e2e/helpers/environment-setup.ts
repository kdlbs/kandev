import { expect, type Page } from "@playwright/test";
import type { ApiClient } from "./api-client";

export type EnvironmentSetupSnapshotFixture = {
  eligible: boolean;
  executor_profile_id: string;
  active_revision?: Record<string, unknown>;
  open_revision?: Record<string, unknown>;
  active_run?: Record<string, unknown>;
  latest_check?: Record<string, unknown>;
  latest_run?: Record<string, unknown>;
  agent_results: Array<Record<string, unknown>>;
  history_count: number;
};

export async function ensureMockRemoteExecutor(apiClient: ApiClient): Promise<string> {
  const { executors } = await apiClient.listExecutors();
  const existing = executors.find((executor) => executor.type === "mock_remote");
  if (existing) return existing.id;
  const created = await apiClient.createExecutor("E2E Mock Remote", "mock_remote");
  return created.id;
}

export async function createMockRemoteProfile(
  apiClient: ApiClient,
  name = "E2E Environment Setup",
  prepareScript = "",
): Promise<{ executorId: string; profileId: string; cleanup: () => Promise<void> }> {
  const executorId = await ensureMockRemoteExecutor(apiClient);
  const profile = await apiClient.createExecutorProfile(executorId, {
    name,
    config: {},
    prepare_script: prepareScript,
    cleanup_script: "",
    env_vars: [],
  });
  return {
    executorId,
    profileId: profile.id,
    cleanup: async () => {
      await apiClient.deleteExecutorProfile(profile.id).catch(() => undefined);
    },
  };
}

export function manualRevisionInput(overrides: Record<string, unknown> = {}) {
  return {
    shared_script: "printf environment-setup > /tmp/kandev-environment-setup",
    repositories: [],
    required_secrets: [],
    summary: "Installs shared tools",
    ...overrides,
  };
}

export async function createRevision(
  apiClient: ApiClient,
  profileId: string,
  overrides: Record<string, unknown> = {},
): Promise<Record<string, unknown>> {
  const response = await apiClient.rawRequest(
    "POST",
    `/api/v1/executor-profiles/${encodeURIComponent(profileId)}/environment-setup/revisions`,
    manualRevisionInput(overrides),
  );
  const text = await response.text();
  expect(response.ok, text).toBe(true);
  return JSON.parse(text) as Record<string, unknown>;
}

export async function approveRevision(
  apiClient: ApiClient,
  profileId: string,
  revisionId: string,
  digest: string,
  secretBindings: Array<{ key: string; secret_id: string }> = [],
): Promise<Record<string, unknown>> {
  const response = await apiClient.rawRequest(
    "POST",
    `/api/v1/executor-profiles/${encodeURIComponent(profileId)}/environment-setup/revisions/${encodeURIComponent(revisionId)}/approve`,
    { digest, secret_bindings: secretBindings },
  );
  const text = await response.text();
  expect(response.ok, text).toBe(true);
  return JSON.parse(text) as Record<string, unknown>;
}

export async function getSetupSnapshot(
  apiClient: ApiClient,
  profileId: string,
): Promise<EnvironmentSetupSnapshotFixture> {
  const response = await apiClient.rawRequest(
    "GET",
    `/api/v1/executor-profiles/${encodeURIComponent(profileId)}/environment-setup`,
  );
  const text = await response.text();
  expect(response.ok, text).toBe(true);
  return JSON.parse(text) as EnvironmentSetupSnapshotFixture;
}

export async function openEnvironmentSetupProfile(page: Page, profileId: string): Promise<void> {
  await page.goto(`/settings/executors/${encodeURIComponent(profileId)}`);
  await expect(page.getByTestId("environment-setup-section")).toBeVisible({ timeout: 20_000 });
}

/** Picks a repository in the open start dialog and closes the repository list. */
export async function pickSetupRepository(page: Page, repositoryId: string): Promise<void> {
  const dialog = page.getByTestId("environment-setup-start-dialog");
  const select = dialog.getByTestId("environment-setup-repository-select");
  await select.click();
  const option = page.getByTestId(`environment-setup-repository-${repositoryId}`);
  await option.click();
  await expect(option).toHaveAttribute("aria-checked", "true");
  await page.keyboard.press("Escape");
  await expect(option).toBeHidden();
  await expect(dialog.getByTestId("environment-setup-selected-repository")).toBeVisible();
}

/** Submits the start dialog from the profile page. */
export async function submitAgentSetup(
  page: Page,
  apiClient: ApiClient,
  profileId: string,
  repositoryId: string,
): Promise<void> {
  const { workspace_id: workspaceId } = await apiClient.getRepository(repositoryId);
  const { workspaces } = await apiClient.listWorkspaces();
  const workspace = workspaces.find(({ id }) => id === workspaceId);
  if (!workspace) throw new Error(`Setup repository workspace ${workspaceId} was not found`);
  await openEnvironmentSetupProfile(page, profileId);
  await page.getByTestId("environment-setup-start-with-agent").click();
  const selector = page.getByTestId("environment-setup-workspace-select");
  if (workspaces.length > 1) {
    await selector.click();
    await page.getByRole("option", { name: workspace.name, exact: true }).click();
    await expect(selector).toContainText(workspace.name);
  }
  await pickSetupRepository(page, repositoryId);
  const submit = page.getByTestId("environment-setup-start-submit");
  await expect(submit).toBeEnabled({ timeout: 30_000 });
  await submit.click();
  await expect(page.getByTestId("environment-setup-start-dialog")).toBeHidden();
}

/** Starts a setup through the profile page and waits for the agent's first proposal. */
export async function startAgentSetup(
  page: Page,
  apiClient: ApiClient,
  profileId: string,
  repositoryId: string,
): Promise<string> {
  await submitAgentSetup(page, apiClient, profileId, repositoryId);
  await expect
    .poll(async () => (await getSetupSnapshot(apiClient, profileId)).open_revision?.summary, {
      timeout: 60_000,
      message: "the setup agent should submit its first proposal",
    })
    .toBe("First setup proposal");
  const taskId = (await getSetupSnapshot(apiClient, profileId)).active_run?.task_id;
  expect(taskId).toBeTruthy();
  return taskId as string;
}

export async function saveManualProposalThroughUI(
  page: Page,
  script = "printf environment-setup > /tmp/kandev-environment-setup",
): Promise<void> {
  await page.getByTestId("environment-setup-write-manually").click();
  const editor = page.getByTestId("environment-setup-script-editor");
  await expect(editor).toBeVisible();
  await page.getByTestId("environment-setup-shared-script-input").fill(script);
  await page.getByTestId("environment-setup-script-save").click();
  await expect(editor).toBeHidden({ timeout: 20_000 });
}

export function setupSnapshotWithOpenRevision(profileId: string) {
  const revision = {
    id: "revision-open",
    executor_profile_id: profileId,
    run_id: "run-open",
    source: "agent",
    status: "proposed",
    shared_script: "mise install go@1.26 node@24",
    repositories: [
      {
        repository_id: "repo-1",
        repository_name: "kandev",
        base_branch: "main",
        script: "pnpm install --frozen-lockfile",
        check_command: "pnpm test",
      },
    ],
    required_secrets: [{ key: "NPM_TOKEN", purpose: "Install packages", configured: false }],
    secret_bindings: [],
    summary: "Installs Go and Node and runs build checks.",
    digest: "digest-open",
    created_at: "2026-12-20T10:00:00Z",
    updated_at: "2026-12-20T10:00:00Z",
  };
  return {
    snapshot: {
      eligible: true,
      executor_profile_id: profileId,
      open_revision: revision,
      active_run: {
        id: "run-open",
        executor_profile_id: profileId,
        workspace_id: "ws-1",
        task_id: "task-setup",
        session_id: "session-setup",
        agent_profile_ids: [],
        status: "active",
        created_at: "2026-12-20T10:00:00Z",
        updated_at: "2026-12-20T10:00:00Z",
      },
      agent_results: [],
      history_count: 1,
    } satisfies EnvironmentSetupSnapshotFixture,
    revision,
  };
}

export function setupSnapshotWithCheck(profileId: string) {
  const revision = {
    ...setupSnapshotWithOpenRevision(profileId).revision,
    status: "failed",
  };
  return {
    eligible: true,
    executor_profile_id: profileId,
    open_revision: revision,
    active_run: setupSnapshotWithOpenRevision(profileId).snapshot.active_run,
    latest_check: {
      id: "check-1",
      executor_profile_id: profileId,
      revision_id: revision.id,
      kind: "candidate",
      status: "failed",
      steps: [
        { name: "Shared tools", kind: "shared", status: "passed", output: "installed" },
        {
          name: "Repository check: docs-site",
          kind: "check",
          status: "failed",
          command: "pnpm build",
          exit_code: 1,
          output: "docs-site build failed",
          error: "exit status 1",
        },
      ],
      error_message: "repository check failed",
      created_at: "2026-12-20T10:00:00Z",
      updated_at: "2026-12-20T10:01:00Z",
    },
    agent_results: [],
    history_count: 1,
  } satisfies EnvironmentSetupSnapshotFixture;
}

export function setupSnapshotWithAgentResults(profileId: string) {
  return {
    eligible: true,
    executor_profile_id: profileId,
    active_revision: {
      ...setupSnapshotWithOpenRevision(profileId).revision,
      id: "revision-active",
      status: "active",
      approved_at: "2026-12-21T10:00:00Z",
    },
    agent_results: [
      {
        executor_profile_id: profileId,
        agent_profile_id: "agent-good",
        installed: "passed",
        signed_in: "passed",
        prompted: "passed",
        unsupported: false,
        config_fingerprint: "fp-good",
        checked_at: "2026-12-21T10:00:00Z",
      },
      {
        executor_profile_id: profileId,
        agent_profile_id: "agent-bad",
        installed: "passed",
        signed_in: "failed",
        prompted: "not_run",
        unsupported: false,
        message: "login required",
        config_fingerprint: "fp-bad",
        checked_at: "2026-12-21T10:00:00Z",
      },
      {
        executor_profile_id: profileId,
        agent_profile_id: "agent-custom",
        installed: "not_run",
        signed_in: "not_run",
        prompted: "not_run",
        unsupported: true,
        message: "agent does not support unattended prompts",
        config_fingerprint: "fp-custom",
        checked_at: "2026-12-21T10:00:00Z",
      },
    ],
    history_count: 1,
  } satisfies EnvironmentSetupSnapshotFixture;
}

export async function mockReadinessRoute(
  page: Page,
  mode: "blocked" | "warn" | "ready",
): Promise<void> {
  await page.route("**/api/v1/executor-profiles/*/agent-readiness", async (route) => {
    const body = route.request().postDataJSON() as {
      agent_profile_id?: string;
      workflow_id?: string;
    };
    const agentId = body.agent_profile_id ?? "agent-profile";
    const response = readinessResponse(mode, agentId);
    await route.fulfill({
      status: 200,
      contentType: "application/json",
      body: JSON.stringify(response),
    });
  });
}

function readinessResponse(mode: "blocked" | "warn" | "ready", agentId: string) {
  if (mode === "ready") return { blocked: false, agents: [] };
  if (mode === "blocked") {
    return {
      blocked: true,
      agents: [
        {
          agent_profile_id: agentId,
          agent_name: "OpenCode",
          state: "missing_credentials",
          blocked: true,
          warn: false,
          step_ids: ["step-review"],
          step_names: ["Review"],
        },
      ],
    };
  }
  return {
    blocked: false,
    agents: [
      {
        agent_profile_id: agentId,
        agent_name: "Codex",
        state: "stale",
        blocked: false,
        warn: true,
        step_ids: ["step-review"],
        step_names: ["Review"],
        checked_at: "2026-10-01T10:00:00Z",
      },
    ],
  };
}
