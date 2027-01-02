import { execFileSync } from "node:child_process";
import fs from "node:fs";
import path from "node:path";
import {
  devices,
  expect,
  type Browser,
  type BrowserContext,
  type Locator,
  type Page,
} from "@playwright/test";
import { backendFixture as test, type BackendContext } from "../../fixtures/backend";
import { acceptInvite, createInviteToken, login, setupAdmin } from "../../helpers/auth";
import { waitForHttp, watchWs } from "../../helpers/causal-waits";
import { loadInterimSettingsInterlockToken } from "../../helpers/interim-settings-interlock";
import { assertNoDocumentHorizontalOverflow } from "../../helpers/layout-assertions";

const OWNER = {
  email: "shared-owner@e2e.dev",
  password: "ownerpass123",
  displayName: "Shared Owner",
};
const COLLABORATOR = {
  email: "shared-collaborator@e2e.dev",
  password: "collaboratorpass123",
  displayName: "Shared Collaborator",
};
const VIEWER = {
  email: "shared-viewer@e2e.dev",
  password: "viewerpass123",
  displayName: "Shared Viewer",
};
export const SHARED_NAME = "TEAM_ANTHROPIC_KEY";
const SHARED_ENV_KEY = "TEAM_ANTHROPIC_KEY";
const SHARED_VALUE = "team-secret-value";
const WORKSPACE_NAME = "Shared secret workspace";

type SharedSecret = {
  id: string;
  name: string;
  owner_kind?: string;
  use_policy?: string;
  can_manage?: boolean;
};

export type SharedSetup = {
  owner: BrowserContext;
  collaborator: BrowserContext;
  viewer: BrowserContext;
  workspaceId: string;
  collaboratorId: string;
  repositoryPath: string;
  baseUrl: string;
  interlock: string;
};

async function userID(context: BrowserContext, baseUrl: string): Promise<string> {
  const response = await context.request.get(`${baseUrl}/api/v1/auth/me`);
  expect(response.ok(), await response.text()).toBe(true);
  return ((await response.json()) as { user: { id: string } }).user.id;
}

export async function listShared(
  context: BrowserContext,
  setup: SharedSetup,
): Promise<SharedSecret[]> {
  const response = await context.request.get(
    `${setup.baseUrl}/api/v1/secrets?scope=workspace&workspace_id=${setup.workspaceId}`,
  );
  expect(response.ok(), await response.text()).toBe(true);
  return ((await response.json()) as SharedSecret[]).filter(
    (item) => item.owner_kind === "workspace",
  );
}

export async function clickOrTap(control: Locator, mobile: boolean) {
  if (mobile) await control.tap();
  else await control.click();
}

export async function openExecutorEnvironmentTab(page: Page, mobile: boolean) {
  const tab = page.getByRole("tab", { name: /^Environment(?:,|$)/ });
  await expect(tab).toBeVisible();
  await clickOrTap(tab, mobile);
}

export async function sharedAction(page: Page, name: string, mobile: boolean) {
  await clickOrTap(page.getByRole("button", { name: `Actions for ${SHARED_NAME}` }), mobile);
  await clickOrTap(page.getByRole("menuitem", { name, exact: true }), mobile);
}

async function confirmCollaboratorPolicy(page: Page, mobile: boolean) {
  const ownerOnly = page.getByRole("radio", { name: "Workspace owner only" });
  const collaborators = page.getByRole("radio", { name: "Owner and collaborators" });
  const confirmation = page.getByRole("dialog", { name: "Share with collaborators?" });
  await expect(ownerOnly).toBeChecked();
  if (mobile) {
    await collaborators.tap();
  } else {
    await page.keyboard.press("Tab");
    await expect(ownerOnly).toBeFocused();
    await page.keyboard.down("ArrowDown");
    await expect(confirmation).toBeVisible();
    await page.keyboard.up("ArrowDown");
  }
  await expect(confirmation).toBeVisible();
  await expect(confirmation).toHaveAttribute(
    "data-slot",
    mobile ? "drawer-content" : "dialog-content",
  );
  await expect(confirmation.getByText(/can read it through an agent/)).toBeVisible();
  const confirm = confirmation.getByTestId("secret-share-confirm");
  const minHeight = mobile ? 44 : 28;
  await expect
    .poll(async () => Math.round((await confirm.boundingBox())?.height ?? 0))
    .toBeGreaterThanOrEqual(minHeight);
  if (mobile) await confirmation.getByRole("button", { name: "Cancel", exact: true }).tap();
  else await page.keyboard.press("Escape");
  await expect(confirmation).toBeHidden();
  await expect(ownerOnly).toBeChecked();
  await expect(collaborators).toBeFocused();
  if (mobile) await collaborators.tap();
  else await page.keyboard.press("Space");
  await clickOrTap(confirm, mobile);
  await expect(collaborators).toBeChecked();
}

export async function createSharedViaUI(
  page: Page,
  setup: SharedSetup,
  mobile: boolean,
): Promise<void> {
  watchWs(page);
  await page.goto(`/settings/workspaces/${setup.workspaceId}/secrets`);
  await clickOrTap(page.getByRole("button", { name: "Add secret" }), mobile);
  await page.getByPlaceholder("Name (e.g. OpenAI Production Key)").fill(SHARED_NAME);
  await page.getByPlaceholder("Secret value").fill(SHARED_VALUE);
  await expect(page.getByRole("radio", { name: "Personal", exact: true })).toBeChecked();
  await clickOrTap(page.getByRole("radio", { name: "Shared", exact: true }), mobile);
  await confirmCollaboratorPolicy(page, mobile);
  const dialog = page.getByRole("dialog");
  const save = dialog.getByRole("button", { name: "Add secret", exact: true });
  const created = waitForHttp(page, "POST", /\/api\/v1\/secrets$/);
  await clickOrTap(save, mobile);
  await created;
  const name = page.getByText(SHARED_NAME, { exact: true });
  await expect(name).toBeVisible();
  await expect
    .poll(() => name.evaluate((element) => element.scrollWidth - element.clientWidth))
    .toBe(0);
  await expect(page.getByRole("heading", { name: "Secrets", exact: true })).toHaveCount(1);
  await assertNoDocumentHorizontalOverflow(page, "workspace shared secrets");
}

export async function setupSharedSecretUsers(
  backend: BackendContext,
  browser: Browser,
  mobile: boolean,
  namespace = "shared-secrets-auth",
): Promise<SharedSetup> {
  await backend.restart({
    KANDEV_FEATURES_AUTH: "true",
    KANDEV_DATABASE_PATH: `${backend.tmpDir}/${namespace}.db`,
  });
  const baseUrl = backend.baseUrl;
  const interlock = await loadInterimSettingsInterlockToken(baseUrl);
  const device = mobile ? devices["Pixel 5"] : { viewport: { width: 1440, height: 960 } };
  const owner = await browser.newContext({ ...device, baseURL: backend.frontendUrl });
  const collaborator = await browser.newContext({ ...device, baseURL: backend.frontendUrl });
  const viewer = await browser.newContext({ ...device, baseURL: backend.frontendUrl });
  await setupAdmin(owner, baseUrl, OWNER);
  await login(owner, baseUrl, OWNER);
  const ownerID = await userID(owner, baseUrl);
  await acceptInvite(collaborator, baseUrl, await createInviteToken(owner, baseUrl), COLLABORATOR);
  await login(collaborator, baseUrl, COLLABORATOR);
  const collaboratorID = await userID(collaborator, baseUrl);
  await acceptInvite(viewer, baseUrl, await createInviteToken(owner, baseUrl), VIEWER);
  await login(viewer, baseUrl, VIEWER);
  const viewerID = await userID(viewer, baseUrl);
  expect(new Set([ownerID, collaboratorID, viewerID]).size).toBe(3);

  const workspaceResponse = await owner.request.post(`${baseUrl}/api/v1/workspaces`, {
    headers: { "X-Kandev-Interim-Settings-Interlock": interlock },
    data: { name: WORKSPACE_NAME },
  });
  expect(workspaceResponse.ok(), await workspaceResponse.text()).toBe(true);
  const workspaceId = ((await workspaceResponse.json()) as { id: string }).id;
  await owner.request.put(`${baseUrl}/api/v1/workspaces/${workspaceId}/members/${collaboratorID}`, {
    headers: { "X-Kandev-Interim-Settings-Interlock": interlock },
    data: { role: "collaborator" },
  });
  await owner.request.put(`${baseUrl}/api/v1/workspaces/${workspaceId}/members/${viewerID}`, {
    headers: { "X-Kandev-Interim-Settings-Interlock": interlock },
    data: { role: "viewer" },
  });
  const repositoryPath = path.join(backend.tmpDir, `${namespace}-repo`);
  await fs.promises.mkdir(repositoryPath, { recursive: true });
  execFileSync("git", ["init", "--initial-branch=main"], { cwd: repositoryPath });
  execFileSync("git", ["config", "user.email", "shared-e2e@example.dev"], {
    cwd: repositoryPath,
  });
  execFileSync("git", ["config", "user.name", "Shared E2E"], { cwd: repositoryPath });
  await fs.promises.writeFile(path.join(repositoryPath, "README.md"), "shared secret\n");
  execFileSync("git", ["add", "README.md"], { cwd: repositoryPath });
  execFileSync("git", ["commit", "-m", "Add shared secret fixture"], { cwd: repositoryPath });
  return {
    owner,
    collaborator,
    viewer,
    workspaceId,
    collaboratorId: collaboratorID,
    repositoryPath,
    baseUrl,
    interlock,
  };
}

function registerSharedSecretTests(mobile: boolean) {
  let setup: SharedSetup;
  test.describe.serial(`shared secrets ${mobile ? "phone" : "desktop"}`, () => {
    test.beforeAll(async ({ backend, browser }) => {
      setup = await setupSharedSecretUsers(backend, browser, mobile);
    });

    test.afterAll(async ({ backend }) => {
      await Promise.all([setup?.owner.close(), setup?.collaborator.close(), setup?.viewer.close()]);
      await backend.restart();
    });

    test("owner creates a Shared secret with collaborator use and sees its usage", async () => {
      const page = await setup.owner.newPage();
      await createSharedViaUI(page, setup, mobile);
      const [secret] = await listShared(setup.owner, setup);
      expect(secret?.name).toBe(SHARED_NAME);
      expect(secret?.use_policy).toBe("collaborators");
      await page.setViewportSize(
        mobile ? { ...devices["Pixel 5"].viewport, height: 510 } : { width: 680, height: 740 },
      );
      const value = page
        .getByTestId(`secret-row-${secret.id}`)
        .getByText(SHARED_VALUE, { exact: true });
      await sharedAction(page, "Reveal secret", mobile);
      await expect(value).toBeVisible();
      await sharedAction(page, "Hide secret", mobile);
      await expect(value).toBeHidden();
      const usesLoaded = waitForHttp(page, "GET", /\/api\/v1\/secrets\/[^/]+\/uses$/);
      await sharedAction(page, "View usage", mobile);
      await usesLoaded;
      const usage = page.getByTestId("secret-usage-dialog");
      await expect(usage).toBeVisible();
      await expect(usage).toHaveAttribute("data-slot", "drawer-content");
      await expect(usage.getByText("No uses yet")).toBeVisible();
      await expect(usage.getByTestId("secret-usage-list")).toHaveCSS("overflow-y", "auto");
      const back = usage.getByRole("button", { name: "Close", exact: true });
      await expect
        .poll(async () => (await back.boundingBox())?.height ?? 0)
        .toBeGreaterThanOrEqual(44);
      await clickOrTap(back, mobile);
      await expect(usage).toBeHidden();
      await expect(page.getByRole("button", { name: `Actions for ${SHARED_NAME}` })).toBeFocused();
      await page.close();
    });

    test("collaborator task resolves the Shared secret and records usage", async () => {
      test.setTimeout(90_000);
      const [secret] = await listShared(setup.owner, setup);
      expect(secret).toBeDefined();
      const repositoryResponse = await setup.owner.request.post(
        `${setup.baseUrl}/api/v1/workspaces/${setup.workspaceId}/repositories`,
        {
          headers: { "X-Kandev-Interim-Settings-Interlock": setup.interlock },
          data: {
            name: "Shared secret repository",
            source_type: "local",
            local_path: setup.repositoryPath,
            default_branch: "main",
            secret_bindings: [{ key: SHARED_ENV_KEY, secret_id: secret.id }],
          },
        },
      );
      expect(repositoryResponse.ok(), await repositoryResponse.text()).toBe(true);
      const repositoryId = ((await repositoryResponse.json()) as { id: string }).id;
      const templatesResponse = await setup.owner.request.get(
        `${setup.baseUrl}/api/v1/workflow/templates`,
      );
      const templates = (await templatesResponse.json()) as { templates: { id: string }[] };
      const workflowResponse = await setup.owner.request.post(`${setup.baseUrl}/api/v1/workflows`, {
        headers: { "X-Kandev-Interim-Settings-Interlock": setup.interlock },
        data: {
          workspace_id: setup.workspaceId,
          name: "Shared secret workflow",
          workflow_template_id: templates.templates[0].id,
        },
      });
      expect(workflowResponse.ok(), await workflowResponse.text()).toBe(true);
      const workflowId = ((await workflowResponse.json()) as { id: string }).id;
      const agents = (await (
        await setup.owner.request.get(`${setup.baseUrl}/api/v1/agents`)
      ).json()) as { agents: { id: string; name: string; profiles: { id: string }[] }[] };
      const agent = agents.agents.find((entry) => entry.profiles?.length);
      expect(agent).toBeDefined();
      const executors = (await (
        await setup.owner.request.get(`${setup.baseUrl}/api/v1/executors`)
      ).json()) as { executors: { id: string; type: string }[] };
      const localExecutor = executors.executors.find((entry) => entry.type === "local");
      expect(localExecutor).toBeDefined();
      const profileResponse = await setup.owner.request.post(
        `${setup.baseUrl}/api/v1/executors/${localExecutor!.id}/profiles`,
        {
          headers: { "X-Kandev-Interim-Settings-Interlock": setup.interlock },
          data: { name: "Shared secret local" },
        },
      );
      expect(profileResponse.ok(), await profileResponse.text()).toBe(true);
      const executorProfileId = ((await profileResponse.json()) as { id: string }).id;

      const taskResponse = await setup.collaborator.request.post(`${setup.baseUrl}/api/v1/tasks`, {
        data: {
          workspace_id: setup.workspaceId,
          workflow_id: workflowId,
          title: "Collaborator shared secret task",
          description: "Say hello",
          agent_profile_id: agent!.profiles[0].id,
          executor_profile_id: executorProfileId,
          start_agent: true,
          repositories: [{ repository_id: repositoryId }],
        },
      });
      expect(taskResponse.ok(), await taskResponse.text()).toBe(true);
      const task = (await taskResponse.json()) as { id: string; session_id: string };
      expect(task.session_id).toBeTruthy();
      await expect
        .poll(
          async () => {
            const response = await setup.collaborator.request.get(
              `${setup.baseUrl}/api/v1/task-sessions/${task.session_id}`,
            );
            if (!response.ok()) return response.status();
            const { session } = (await response.json()) as { session: { state: string } };
            return session.state;
          },
          { timeout: 45_000 },
        )
        .toBe("WAITING_FOR_INPUT");

      const usesResponse = await setup.owner.request.get(
        `${setup.baseUrl}/api/v1/secrets/${secret.id}/uses?workspace_id=${setup.workspaceId}`,
      );
      expect(usesResponse.ok(), await usesResponse.text()).toBe(true);
      const uses = (await usesResponse.json()) as {
        actor_user_id: string;
        task_id: string;
        task_title: string;
        env_key: string;
      }[];
      expect(uses).toHaveLength(1);
      expect(uses[0].actor_user_id).toBe(setup.collaboratorId);
      expect(uses[0].task_id).toBe(task.id);
      expect(uses[0].task_title).toBe("Collaborator shared secret task");
      expect(uses[0].env_key).toBe(SHARED_ENV_KEY);

      const page = await setup.owner.newPage();
      watchWs(page);
      await page.goto(`/settings/workspaces/${setup.workspaceId}/secrets`);
      const usesLoaded = waitForHttp(page, "GET", /\/api\/v1\/secrets\/[^/]+\/uses$/);
      await sharedAction(page, "View usage", mobile);
      await usesLoaded;
      const usage = page.getByTestId("secret-usage-dialog");
      await expect(usage).toBeVisible();
      await expect(usage).toHaveAttribute(
        "data-slot",
        mobile ? "drawer-content" : "dialog-content",
      );
      await expect(usage.getByText("Shared Collaborator")).toBeVisible();
      const taskLink = usage.getByRole("link", { name: "Collaborator shared secret task" });
      await clickOrTap(taskLink, mobile);
      await expect(page).toHaveURL(new RegExp(`/t/${task.id}(?:[/?#]|$)`));
      await page.close();
    });

    test("collaborator and viewer see a read-only Shared row", async () => {
      for (const context of [setup.collaborator, setup.viewer]) {
        const page = await context.newPage();
        watchWs(page);
        await page.goto(`/settings/workspaces/${setup.workspaceId}/secrets`);
        const [secret] = await listShared(context, setup);
        const row = page.getByTestId(`secret-row-${secret.id}`);
        await expect(row.getByText(SHARED_NAME, { exact: true })).toBeVisible();
        await expect(row.getByText("Owner and collaborators", { exact: true })).toBeVisible();
        await expect(row.getByRole("button")).toHaveCount(0);
        await page.close();
      }
      const response = await setup.collaborator.request.post(`${setup.baseUrl}/api/v1/secrets`, {
        headers: { "X-Kandev-Interim-Settings-Interlock": setup.interlock },
        data: {
          name: "DENIED_SHARED",
          value: "value",
          scope: "workspace",
          workspace_id: setup.workspaceId,
          owner_kind: "workspace",
        },
      });
      expect(response.status()).toBe(403);
    });

    test("owner narrows the policy and the list reflects it", async () => {
      const [secret] = await listShared(setup.owner, setup);
      expect(secret).toBeDefined();
      const page = await setup.owner.newPage();
      watchWs(page);
      await page.goto(`/settings/workspaces/${setup.workspaceId}/secrets`);
      await sharedAction(page, "Edit secret", mobile);
      await page.getByRole("radio", { name: "Workspace owner only" }).click();
      const updated = waitForHttp(page, "PUT", new RegExp(`/api/v1/secrets/${secret.id}$`));
      await page.getByRole("button", { name: "Save changes" }).click();
      await updated;
      await expect
        .poll(async () => (await listShared(setup.owner, setup))[0]?.use_policy)
        .toBe("owner");
      await page.reload();
      await expect(
        page.getByTestId(`secret-row-${secret.id}`).getByText("Workspace owner only"),
      ).toBeVisible();
      await page.close();
    });
  });
}

export { registerSharedSecretTests };
