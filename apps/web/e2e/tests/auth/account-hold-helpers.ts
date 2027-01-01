import path from "node:path";
import type { APIRequestContext, Browser, BrowserContext } from "@playwright/test";
import { expect } from "@playwright/test";
import type { BackendContext } from "../../fixtures/backend";
import { login, setupAdmin, type Credentials } from "../../helpers/auth";
import { loadInterimSettingsInterlockToken } from "../../helpers/interim-settings-interlock";
import { DatabaseSync } from "../../helpers/node-sqlite";

export const ACCOUNT_HOLD_SETTLE_MS = 1500;

export type HoldProfile = { id: string; name: string };

export type AccountHoldFixture = {
  admin: BrowserContext;
  adminCredentials: Credentials;
  databasePath: string;
  heldProfiles: HoldProfile[];
  siblingProfile: HoldProfile;
  agentId: string;
  workflowId: string;
  workspaceId: string;
};

export function seedAccountBlockHolds(databasePath: string, profileIds: string[]) {
  const timestamp = new Date().toISOString().replace("T", " ").replace("Z", "+00:00");
  const db = new DatabaseSync(databasePath);
  db.exec("PRAGMA busy_timeout = 30000");
  try {
    const insert = db.prepare(
      `INSERT OR REPLACE INTO dynamic_resource_circuits
         (resource_key, state, until_at, code, probe_until, failure_count, updated_at)
       VALUES (?, 'open', NULL, 'account_blocked', NULL, 0, ?)`,
    );
    for (const profileId of profileIds) {
      insert.run(`account_block:${profileId}`, timestamp);
    }
  } finally {
    db.close();
  }
}

export function readAccountBlockCircuitState(
  databasePath: string,
  profileId: string,
): string | null {
  const db = new DatabaseSync(databasePath);
  db.exec("PRAGMA busy_timeout = 30000");
  try {
    const row = db
      .prepare(`SELECT state FROM dynamic_resource_circuits WHERE resource_key = ?`)
      .get(`account_block:${profileId}`) as { state?: string } | undefined;
    return row?.state ?? null;
  } finally {
    db.close();
  }
}

function authRestartEnv(databasePath: string, extra: Record<string, string> = {}) {
  return {
    KANDEV_FEATURES_AUTH: "true",
    KANDEV_DATABASE_PATH: databasePath,
    ...extra,
  };
}

async function createWorkspace(request: APIRequestContext, baseUrl: string, name: string) {
  const response = await request.post(`${baseUrl}/api/v1/workspaces`, { data: { name } });
  expect(response.ok(), await response.text()).toBe(true);
  const body = (await response.json()) as { id?: string; workspace?: { id?: string } };
  const id = body.id ?? body.workspace?.id;
  if (!id) throw new Error("workspace creation returned no id");
  return id;
}

async function createSimpleWorkflow(
  request: APIRequestContext,
  baseUrl: string,
  workspaceId: string,
) {
  const response = await request.post(`${baseUrl}/api/v1/workflows`, {
    data: {
      workspace_id: workspaceId,
      name: "Account hold workflow",
      workflow_template_id: "simple",
    },
  });
  expect(response.ok(), await response.text()).toBe(true);
  const workflow = (await response.json()) as { id: string };
  return workflow.id;
}

async function createHeldWaitSession(options: {
  fixture: AccountHoldFixture;
  request: APIRequestContext;
  baseUrl: string;
  profileId: string;
  interlock: string;
  title: string;
}): Promise<{ taskId: string; sessionId: string }> {
  const { fixture, request, baseUrl, profileId, interlock, title } = options;
  const stepsRes = await request.get(
    `${baseUrl}/api/v1/workflows/${fixture.workflowId}/workflow/steps`,
  );
  expect(stepsRes.ok(), await stepsRes.text()).toBe(true);
  const { steps } = (await stepsRes.json()) as {
    steps: Array<{ id: string; position: number; is_start_step?: boolean }>;
  };
  const startStep = steps.find((step) => step.is_start_step) ?? steps[0];
  if (!startStep) throw new Error("the simple workflow has no start step");
  const taskRes = await request.post(`${baseUrl}/api/v1/_test/tasks`, {
    data: {
      workspace_id: fixture.workspaceId,
      workflow_id: fixture.workflowId,
      workflow_step_id: startStep.id,
      title,
    },
  });
  expect(taskRes.ok(), await taskRes.text()).toBe(true);
  const taskBody = (await taskRes.json()) as { task_id?: string };
  const taskId = taskBody.task_id;
  if (!taskId) throw new Error("task creation returned no id");
  const sessionRes = await request.post(`${baseUrl}/api/v1/_test/task-sessions`, {
    headers: { "X-Kandev-Interim-Settings-Interlock": interlock },
    data: {
      task_id: taskId,
      state: "WAITING_FOR_INPUT",
      agent_profile_id: profileId,
      metadata: {
        fixed_profile_resource_wait: {
          incarnation_id: "account-hold-e2e",
          since: new Date().toISOString(),
          scope: "account_block",
          code: "account_blocked",
          provider_name: "Claude",
        },
      },
    },
  });
  expect(sessionRes.ok(), await sessionRes.text()).toBe(true);
  const session = (await sessionRes.json()) as { session_id: string };
  return { taskId, sessionId: session.session_id };
}

export async function setupAccountHoldFixture(
  backend: BackendContext,
  browser: Browser,
  options: {
    databaseName: string;
    admin: Credentials;
    profilePrefix: string;
  },
): Promise<AccountHoldFixture> {
  const databasePath = path.join(backend.tmpDir, options.databaseName);
  await backend.restart(authRestartEnv(databasePath));
  const admin = await browser.newContext({ baseURL: backend.frontendUrl });
  try {
    await setupAdmin(admin, backend.baseUrl, options.admin);
    await login(admin, backend.baseUrl, options.admin);
    const interlock = await loadInterimSettingsInterlockToken(backend.baseUrl);
    const agentsRes = await admin.request.get(`${backend.baseUrl}/api/v1/agents`);
    expect(agentsRes.ok(), await agentsRes.text()).toBe(true);
    const { agents } = (await agentsRes.json()) as {
      agents: Array<{
        id: string;
        name: string;
        profiles?: Array<{ id: string; name: string; model?: string }>;
      }>;
    };
    const agent =
      agents.find((item) => item.name === "mock-agent" && item.profiles?.length) ??
      agents.find((item) => item.profiles?.length);
    if (!agent) throw new Error("mock agent must be available for account hold setup");
    const model = agent.profiles?.[0]?.model || "mock-fast";
    const createProfile = async (name: string): Promise<HoldProfile> => {
      const response = await admin.request.post(
        `${backend.baseUrl}/api/v1/agents/${agent.id}/profiles`,
        {
          headers: { "X-Kandev-Interim-Settings-Interlock": interlock },
          data: { name, model, auto_approve: true },
        },
      );
      expect(response.ok(), await response.text()).toBe(true);
      const created = (await response.json()) as { id: string; name?: string };
      return { id: created.id, name: created.name ?? name };
    };
    const heldA = await createProfile(`${options.profilePrefix} Held A`);
    const heldB = await createProfile(`${options.profilePrefix} Held B`);
    const heldC = await createProfile(`${options.profilePrefix} Held C`);
    const sibling = await createProfile(`${options.profilePrefix} Sibling`);
    seedAccountBlockHolds(databasePath, [heldA.id, heldB.id, heldC.id]);
    const workspaceId = await createWorkspace(
      admin.request,
      backend.baseUrl,
      `${options.profilePrefix} workspace`,
    );
    const workflowId = await createSimpleWorkflow(admin.request, backend.baseUrl, workspaceId);
    await backend.restart(authRestartEnv(databasePath));
    await login(admin, backend.baseUrl, options.admin);
    return {
      admin,
      adminCredentials: options.admin,
      databasePath,
      heldProfiles: [heldA, heldB, heldC],
      siblingProfile: sibling,
      agentId: agent.id,
      workflowId,
      workspaceId,
    };
  } catch (error) {
    await admin.close();
    await backend.restart();
    throw error;
  }
}

export function seedHeldTask(
  fixture: AccountHoldFixture,
  backend: BackendContext,
  profileId: string,
  title: string,
) {
  return loadInterimSettingsInterlockToken(backend.baseUrl).then((interlock) =>
    createHeldWaitSession({
      fixture,
      request: fixture.admin.request,
      baseUrl: backend.baseUrl,
      profileId,
      interlock,
      title,
    }),
  );
}

export async function readAdminAgents(fixture: AccountHoldFixture, baseUrl: string) {
  const response = await fixture.admin.request.get(`${baseUrl}/api/v1/agents`);
  expect(response.ok(), await response.text()).toBe(true);
  return (await response.json()) as {
    agents: Array<{
      id: string;
      profiles: Array<{ id: string; name: string; account_block_held?: boolean }>;
    }>;
  };
}

export async function releaseDirect(
  context: BrowserContext,
  baseUrl: string,
  profileId: string,
  interlock: string,
) {
  return context.request.post(
    `${baseUrl}/api/v1/agent-profiles/${profileId}/account-block/release`,
    {
      headers: { "X-Kandev-Interim-Settings-Interlock": interlock },
      data: {},
    },
  );
}
