import path from "node:path";
import { devices, expect, type BrowserContext, type Locator, type Page } from "@playwright/test";
import { backendFixture as test } from "../../fixtures/backend";
import { acceptInvite, createInviteToken, login, setupAdmin } from "../../helpers/auth";
import { waitForHttp } from "../../helpers/causal-waits";
import { loadInterimSettingsInterlockToken } from "../../helpers/interim-settings-interlock";
import { assertNoDocumentHorizontalOverflow } from "../../helpers/layout-assertions";
import {
  interceptLLMProxyCatalog,
  waitForLLMProxyCatalogAdapter,
} from "../../helpers/llm-proxy-catalog";

const OWNER = {
  email: "proxy-owner@e2e.dev",
  password: "ownerpass123",
  displayName: "Proxy Owner",
};
const MEMBER = {
  email: "proxy-member@e2e.dev",
  password: "memberpass123",
  displayName: "Proxy Member",
};
const VIEWER = {
  email: "proxy-viewer@e2e.dev",
  password: "viewerpass123",
  displayName: "Proxy Viewer",
};
const WORKSPACE_NAME = "LLM proxy handles workspace";
const HANDLE_NAME = "Team proxy key";
const MEMBER_HANDLE_NAME = "Member proxy key";
const HANDLE_VALUE = "e2e-upstream-value";

type Setup = {
  owner: BrowserContext;
  member: BrowserContext;
  viewer: BrowserContext;
  workspaceId: string;
  profileId: string;
  executorId: string;
  baseUrl: string;
  interlock: string;
};

async function createExecutorProfile(
  context: BrowserContext,
  setup: Pick<Setup, "baseUrl" | "interlock">,
) {
  const headers = { "X-Kandev-Interim-Settings-Interlock": setup.interlock };
  const executorResponse = await context.request.post(`${setup.baseUrl}/api/v1/executors`, {
    headers,
    data: { name: "Proxy member executor", type: "local_docker", config: {} },
  });
  expect(executorResponse.ok(), await executorResponse.text()).toBe(true);
  const executor = (await executorResponse.json()) as { id: string };
  const profileResponse = await context.request.post(
    `${setup.baseUrl}/api/v1/executors/${executor.id}/profiles`,
    {
      headers,
      data: { name: "Proxy member profile", config: { auth_mode: "managed" } },
    },
  );
  expect(profileResponse.ok(), await profileResponse.text()).toBe(true);
  const profile = (await profileResponse.json()) as { id: string };
  return { executorId: executor.id, profileId: profile.id };
}

async function createHandle(context: BrowserContext, setup: Setup, name = MEMBER_HANDLE_NAME) {
  const response = await context.request.post(
    `${setup.baseUrl}/api/v1/workspaces/${setup.workspaceId}/llm-proxy-secret-handles`,
    { data: { name, route_id: "/openai", auth_kind: "authorization_bearer", value: HANDLE_VALUE } },
  );
  expect(response.ok(), await response.text()).toBe(true);
  return (await response.json()) as { id: string };
}

async function listHandles(context: BrowserContext, setup: Setup) {
  const response = await context.request.get(
    `${setup.baseUrl}/api/v1/workspaces/${setup.workspaceId}/llm-proxy-secret-handles`,
  );
  expect(response.ok(), await response.text()).toBe(true);
  return (await response.json()) as Array<{ id: string; name: string; route_id: string }>;
}

function clickOrTap(page: Page, mobile: boolean, locator: ReturnType<Page["locator"]>) {
  return mobile ? locator.tap() : locator.click();
}

async function assertLLMProxyEditorControlGeometry(editor: Locator, mobile: boolean) {
  for (const name of ["Source", "Workspace", "Handle"]) {
    const control = editor.getByRole("combobox", { name });
    const [controlBox, fieldBox] = await Promise.all([
      control.boundingBox(),
      control.locator("xpath=..").boundingBox(),
    ]);
    expect(controlBox).not.toBeNull();
    expect(fieldBox).not.toBeNull();
    expect(Math.abs(controlBox!.width - fieldBox!.width)).toBeLessThanOrEqual(1);
    if (mobile) {
      expect(controlBox!.height).toBeGreaterThanOrEqual(44);
    } else {
      expect(controlBox!.height).toBeGreaterThanOrEqual(27);
      expect(controlBox!.height).toBeLessThanOrEqual(29);
    }
  }
}

async function createHandleViaUI(page: Page, setup: Setup, mobile: boolean) {
  await page.goto(`/settings/workspaces/${setup.workspaceId}/secrets`);
  await clickOrTap(page, mobile, page.getByTestId("llm-proxy-handle-add"));
  const form = page.getByTestId("llm-proxy-handle-form");
  await expect(form).toBeVisible();
  await page.getByLabel("Display name").fill(HANDLE_NAME);
  await page.getByLabel("Auth kind").click();
  await page.getByRole("option", { name: "Bearer token" }).click();
  await page.getByLabel("Secret value").fill(HANDLE_VALUE);
  const created = waitForHttp(
    page,
    "POST",
    /\/api\/v1\/workspaces\/[^/]+\/llm-proxy-secret-handles$/,
  );
  await clickOrTap(page, mobile, page.getByTestId("llm-proxy-handle-create"));
  const request = (await created).request();
  expect(request.postDataJSON()).toMatchObject({ name: HANDLE_NAME, value: HANDLE_VALUE });
  await expect(page.getByText(HANDLE_NAME, { exact: true })).toBeVisible();
  await expect(page.getByText(HANDLE_VALUE, { exact: true })).toHaveCount(0);
  await assertNoDocumentHorizontalOverflow(page, "llm proxy handles");
}

function register(mobile: boolean) {
  let setup: Setup;

  test.describe.serial(`LLM proxy handles ${mobile ? "phone" : "desktop"}`, () => {
    test.beforeAll(async ({ backend, browser }) => {
      await backend.restart({
        KANDEV_FEATURES_AUTH: "true",
        KANDEV_MOCK_PROVIDERS: "codex-acp",
        KANDEV_DATABASE_PATH: path.join(backend.tmpDir, `llm-proxy-handles-${mobile}.db`),
      });
      const baseUrl = backend.baseUrl;
      const interlock = await loadInterimSettingsInterlockToken(baseUrl);
      const device = mobile ? devices["Pixel 5"] : { viewport: { width: 1440, height: 960 } };
      const owner = await browser.newContext({ ...device, baseURL: backend.frontendUrl });
      const member = await browser.newContext({ ...device, baseURL: backend.frontendUrl });
      const viewer = await browser.newContext({ ...device, baseURL: backend.frontendUrl });
      await setupAdmin(owner, baseUrl, OWNER);
      await login(owner, baseUrl, OWNER);
      await acceptInvite(member, baseUrl, await createInviteToken(owner, baseUrl), MEMBER);
      await login(member, baseUrl, MEMBER);
      await acceptInvite(viewer, baseUrl, await createInviteToken(owner, baseUrl), VIEWER);
      await login(viewer, baseUrl, VIEWER);
      const workspaceResponse = await owner.request.post(`${baseUrl}/api/v1/workspaces`, {
        headers: { "X-Kandev-Interim-Settings-Interlock": interlock },
        data: { name: WORKSPACE_NAME },
      });
      expect(workspaceResponse.ok(), await workspaceResponse.text()).toBe(true);
      const workspaceId = ((await workspaceResponse.json()) as { id: string }).id;
      for (const [context, role] of [
        [member, "collaborator"],
        [viewer, "viewer"],
      ] as const) {
        const me = await context.request.get(`${baseUrl}/api/v1/auth/me`);
        const userId = ((await me.json()) as { user: { id: string } }).user.id;
        const memberResponse = await owner.request.put(
          `${baseUrl}/api/v1/workspaces/${workspaceId}/members/${userId}`,
          {
            headers: { "X-Kandev-Interim-Settings-Interlock": interlock },
            data: { role },
          },
        );
        expect(memberResponse.ok(), await memberResponse.text()).toBe(true);
      }
      const { executorId, profileId } = await createExecutorProfile(owner, {
        baseUrl,
        interlock,
      });
      setup = { owner, member, viewer, workspaceId, profileId, executorId, baseUrl, interlock };
    });

    test.afterAll(async ({ backend }) => {
      await Promise.all([setup?.owner.close(), setup?.member.close(), setup?.viewer.close()]);
      await backend.restart();
    });

    test("admin creates a write-only handle and members see metadata only", async () => {
      const page = await setup.owner.newPage();
      await createHandleViaUI(page, setup, mobile);
      const [handle] = await listHandles(setup.owner, setup);
      expect(handle?.name).toBe(HANDLE_NAME);

      const memberPage = await setup.member.newPage();
      await memberPage.goto(`/settings/workspaces/${setup.workspaceId}/secrets`);
      await expect(memberPage.getByText(HANDLE_NAME, { exact: true })).toBeVisible();
      await expect(memberPage.getByTestId("llm-proxy-handle-add")).toHaveCount(0);
      await expect(memberPage.getByTestId(`llm-proxy-handle-revoke-${handle!.id}`)).toHaveCount(0);

      const viewerPage = await setup.viewer.newPage();
      await viewerPage.goto(`/settings/workspaces/${setup.workspaceId}/secrets`);
      await expect(viewerPage.getByText(/workspace read and session prompt access/i)).toBeVisible();
      await expect(viewerPage.getByText(HANDLE_NAME, { exact: true })).toHaveCount(0);
      await Promise.all([memberPage.close(), viewerPage.close(), page.close()]);
    });

    test("member selects a handle for an A2 binding and repairs after revoke", async () => {
      const handle = await createHandle(setup.owner, setup);
      const page = await setup.member.newPage();
      await waitForLLMProxyCatalogAdapter(page, "codex-acp");
      await interceptLLMProxyCatalog(page, { agentId: "codex-acp", qualified: true });
      await page.goto(`/settings/executors/${setup.profileId}`);
      await page.getByRole("button", { name: /Mock Codex/ }).click();
      await clickOrTap(page, mobile, page.getByRole("button", { name: "Configure LLM proxy" }));
      const editor = page.getByTestId("llm-proxy-binding-editor");
      await expect(editor).toBeVisible();
      await editor.getByRole("combobox", { name: "Source" }).click();
      await page.getByRole("option", { name: "Workspace handle" }).click();
      await editor.getByRole("combobox", { name: "Workspace" }).click();
      await page.getByRole("option", { name: WORKSPACE_NAME }).click();
      await editor.getByRole("combobox", { name: "Handle" }).click();
      await page.getByRole("option", { name: MEMBER_HANDLE_NAME }).click();
      await assertLLMProxyEditorControlGeometry(editor, mobile);
      await clickOrTap(page, mobile, editor.getByRole("button", { name: "Apply" }));
      const proxyRow = page.getByTestId("llm-proxy-row-codex-acp");
      await expect(proxyRow.getByRole("button", { name: "Edit LLM proxy" })).toBeFocused();

      const saveResponse = waitForHttp(
        page,
        "PATCH",
        /^\/api\/v1\/executors\/[^/]+\/profiles\/[^/]+$/,
        { predicate: (response) => response.ok() },
      );
      await clickOrTap(
        page,
        mobile,
        page.getByTestId("settings-floating-save").getByRole("button", { name: "Save changes" }),
      );
      const payload = (await saveResponse).request().postDataJSON();
      const bindings = JSON.parse(payload.config.llm_proxy_bindings);
      expect(bindings["codex-acp"]).toMatchObject({
        mode: "a2",
        credentials: [
          {
            route_id: "/openai",
            auth_kind: "authorization_bearer",
            handle_id: handle.id,
            workspace_id: setup.workspaceId,
          },
        ],
      });

      const revoke = await setup.owner.request.delete(
        `${setup.baseUrl}/api/v1/workspaces/${setup.workspaceId}/llm-proxy-secret-handles/${handle.id}`,
      );
      expect(revoke.ok(), await revoke.text()).toBe(true);
      await page.reload();
      await page.getByRole("button", { name: /Mock Codex/ }).click();
      await expect(page.getByTestId("llm-proxy-row-codex-acp")).toContainText(
        /reference is unavailable/i,
      );
      await clickOrTap(
        page,
        mobile,
        page
          .getByTestId("llm-proxy-row-codex-acp")
          .getByRole("button", { name: "Remove LLM proxy binding" }),
      );
      await clickOrTap(
        page,
        mobile,
        page.getByTestId("settings-floating-save").getByRole("button", { name: "Save changes" }),
      );
      await expect
        .poll(async () => {
          const profiles = await setup.owner.request.get(
            `${setup.baseUrl}/api/v1/executors/${setup.executorId}/profiles/${setup.profileId}`,
          );
          return ((await profiles.json()) as { config?: Record<string, string> }).config
            ?.llm_proxy_bindings;
        })
        .toBe("{}");
      await page.close();
    });

    test("admin revokes a handle through the confirmation", async () => {
      const [handle] = await listHandles(setup.owner, setup);
      expect(handle).toBeDefined();
      const page = await setup.owner.newPage();
      await page.goto(`/settings/workspaces/${setup.workspaceId}/secrets`);
      await clickOrTap(page, mobile, page.getByTestId(`llm-proxy-handle-revoke-${handle!.id}`));
      const confirmation = page.getByTestId("llm-proxy-handle-revoke-confirmation");
      await expect(confirmation).toBeVisible();
      const deleted = waitForHttp(
        page,
        "DELETE",
        new RegExp(`/api/v1/workspaces/[^/]+/llm-proxy-secret-handles/${handle!.id}$`),
      );
      await clickOrTap(page, mobile, page.getByTestId("llm-proxy-handle-revoke-confirm"));
      await deleted;
      await expect(page.getByText(HANDLE_NAME, { exact: true })).toHaveCount(0);
      expect(await listHandles(setup.owner, setup)).toEqual([]);
      if (mobile) {
        await expect(confirmation).toBeHidden();
      }
      await page.close();
    });
  });
}

export { register as registerLLMProxyHandleTests };
