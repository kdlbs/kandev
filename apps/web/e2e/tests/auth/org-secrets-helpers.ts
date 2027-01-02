import path from "node:path";
import { readProfileProbeEvidence } from "../../helpers/profile-capability-discovery";
import { expect, type BrowserContext, type Locator, type Page } from "@playwright/test";
import { backendFixture as test } from "../../fixtures/backend";
import { watchWs, waitForHttp } from "../../helpers/causal-waits";
import { waitForFiniteAnimations } from "../../helpers/animations";
import {
  assertNoDocumentHorizontalOverflow,
  assertVerticalCentersAligned,
} from "../../helpers/layout-assertions";
import { SessionPage } from "../../pages/session-page";
import type { SecretListItem, SecretUsage } from "../../../lib/types/http-secrets";
import type { MCPServerDefinition } from "../../../lib/types/http-mcp";
import {
  clickOrTap,
  openExecutorEnvironmentTab,
  setupSharedSecretUsers,
  type SharedSetup,
} from "./shared-secrets-helpers";
import { createRepoFreeTask } from "./mcp-shared-secrets-helpers";

const ORG_NAME = "Organization documentation credential for Atlas platform and infrastructure";
const ORG_VALUE = "synthetic-org-credential-value";
const SERVER_NAME = "Org documentation MCP";
const TASK_TITLE = "Org-backed collaborator task without a repository";
const ENV_KEY = "MOCK_AGENT_PROFILE_CATALOG";
const INPUT_NAME = "Authorization";
const ORG_METADATA = "Org / Selected workspaces";

async function listOrg(setup: SharedSetup) {
  const response = await setup.owner.request.get(`${setup.baseUrl}/api/v1/secrets?owner_kind=org`);
  expect(response.ok(), await response.text()).toBe(true);
  return (await response.json()) as SecretListItem[];
}

async function orgAction(page: Page, action: string, mobile: boolean) {
  await clickOrTap(page.getByRole("button", { name: `Actions for ${ORG_NAME}` }), mobile);
  await clickOrTap(page.getByRole("menuitem", { name: action, exact: true }), mobile);
}

async function confirmAccess(page: Page, mobile: boolean) {
  const dialog = page.getByTestId("secret-share-confirmation");
  await expect(dialog).toHaveCount(1);
  await expect(dialog).toContainText("People who can use this credential can obtain its value");
  const confirm = dialog.getByTestId("secret-share-confirm");
  await waitForFiniteAnimations(dialog);
  expect((await confirm.boundingBox())!.height).toBeGreaterThanOrEqual(mobile ? 44 : 27);
  if (mobile) await confirm.tap();
  else {
    await expect(dialog.getByRole("button", { name: "Cancel", exact: true })).toBeFocused();
    await page.keyboard.press("Tab");
    await expect(confirm).toBeFocused();
    await page.keyboard.press("Enter");
  }
  await expect(dialog).toBeHidden();
}

async function saveSettings(page: Page, mobile: boolean, method: string, path: RegExp) {
  const save = page
    .getByTestId("settings-floating-save")
    .getByRole("button", { name: "Save changes", exact: true });
  await expect(save).toBeEnabled();
  const saved = waitForHttp(page, method, path);
  await clickOrTap(save, mobile);
  const response = await saved;
  expect(response.ok(), await response.text()).toBe(true);
}

async function createOrgViaUI(page: Page, setup: SharedSetup, mobile: boolean) {
  watchWs(page);
  await page.goto("/settings/secrets");
  if (mobile) await page.setViewportSize({ width: 320, height: 740 });
  await clickOrTap(page.getByRole("button", { name: "Add secret", exact: true }), mobile);
  const ownership = page.getByTestId("secret-org-ownership");
  await clickOrTap(ownership, mobile);
  if (mobile) await page.getByRole("option", { name: "Org", exact: true }).tap();
  else {
    await expect(page.getByRole("listbox")).toBeVisible();
    await expect(page.getByRole("option", { name: "Personal", exact: true })).toBeFocused();
    await page.keyboard.press("End");
    await expect(page.getByRole("option", { name: "Org", exact: true })).toBeFocused();
    await page.keyboard.press("Enter");
  }
  await page.getByRole("textbox", { name: "Name", exact: true }).fill(ORG_NAME);
  await page.getByRole("textbox", { name: "Secret value", exact: true }).fill(ORG_VALUE);
  const policy = page.getByTestId("secret-org-policy");
  await expect(policy).toHaveText("Administrators only");
  await clickOrTap(policy, mobile);
  await clickOrTap(page.getByRole("option", { name: "Selected workspaces", exact: true }), mobile);
  await confirmAccess(page, mobile);
  const workspace = page
    .getByTestId("secret-org-workspaces")
    .getByRole("checkbox", { name: "Shared secret workspace", exact: true });
  await clickOrTap(workspace, mobile);
  await confirmAccess(page, mobile);
  await expect(workspace).toBeChecked();
  if (mobile) expect((await policy.boundingBox())!.height).toBeGreaterThanOrEqual(44);
  else {
    const [ownershipBox, nameBox, policyBox] = await Promise.all([
      ownership.boundingBox(),
      page.getByRole("textbox", { name: "Name", exact: true }).boundingBox(),
      policy.boundingBox(),
    ]);
    expect(
      Math.abs(ownershipBox!.x - nameBox!.x),
      "Desktop org controls align",
    ).toBeLessThanOrEqual(1);
    expect(
      Math.abs(policyBox!.x - nameBox!.x),
      "Desktop access and name controls align",
    ).toBeLessThanOrEqual(1);
  }
  await assertNoDocumentHorizontalOverflow(page, "org credential editor");
  await page.screenshot({ path: test.info().outputPath("org-secret-editor.png"), fullPage: true });
  const created = waitForHttp(page, "POST", /\/api\/v1\/secrets$/);
  await clickOrTap(
    page.getByRole("dialog").getByRole("button", { name: "Add secret", exact: true }),
    mobile,
  );
  const createdResponse = await created;
  expect(createdResponse.ok(), await createdResponse.text()).toBe(true);
  const [secret] = await listOrg(setup);
  expect(secret).toMatchObject({
    name: ORG_NAME,
    owner_kind: "org",
    access_policy: "selected_workspaces",
    allowed_workspace_ids: [setup.workspaceId],
    can_manage: true,
  });
  await page.reload();
  const row = page.getByTestId(`secret-row-${secret.id}`);
  await expect(row).toContainText("Selected workspaces");
  await expect(row).not.toContainText(ORG_VALUE);
  return secret;
}

async function transfer(setup: SharedSetup, context: BrowserContext, target: BrowserContext) {
  const me = await target.request.get(`${setup.baseUrl}/api/v1/auth/me`);
  expect(me.ok(), await me.text()).toBe(true);
  const { user } = (await me.json()) as { user: { id: string } };
  const response = await context.request.post(
    `${setup.baseUrl}/api/v1/workspaces/${setup.workspaceId}/transfer-ownership`,
    {
      headers: { "X-Kandev-Interim-Settings-Interlock": setup.interlock },
      data: { user_id: user.id },
    },
  );
  expect(response.ok(), await response.text()).toBe(true);
}

async function definitions(setup: SharedSetup) {
  const response = await setup.owner.request.get(
    `${setup.baseUrl}/api/v1/workspaces/${setup.workspaceId}/mcp-servers`,
  );
  expect(response.ok(), await response.text()).toBe(true);
  return ((await response.json()) as { servers: MCPServerDefinition[] }).servers;
}

async function chooseOrg(page: Page, selector: Locator, mobile: boolean) {
  await clickOrTap(selector, mobile);
  const option = page.getByRole("listbox").getByRole("option").filter({ hasText: ORG_NAME });
  await expect(option).toHaveCount(1);
  await expect(option).toContainText(ORG_METADATA);
  if (mobile) {
    await waitForFiniteAnimations(page.getByRole("listbox"));
    const bounds = (await option.boundingBox())!;
    expect(bounds.x).toBeGreaterThanOrEqual(0);
    expect(bounds.x + bounds.width).toBeLessThanOrEqual(page.viewportSize()!.width);
  }
  await clickOrTap(option, mobile);
}

async function assertManagerCannotManageOrg(page: Page, secret: SecretListItem, mobile: boolean) {
  watchWs(page);
  const loaded = waitForHttp(page, "GET", /\/api\/v1\/secrets$/, {
    predicate: (response) => new URL(response.url()).searchParams.get("include_org") === "true",
  });
  await page.goto("/settings/secrets");
  await loaded;
  await expect(page.getByTestId(`secret-row-${secret.id}`)).toHaveCount(0);
  await clickOrTap(page.getByRole("button", { name: "Add secret", exact: true }), mobile);
  await expect(page.getByTestId("secret-org-ownership")).toHaveCount(0);
  await clickOrTap(page.getByRole("button", { name: "Cancel", exact: true }), mobile);
}

async function bindMCP(page: Page, setup: SharedSetup, secret: SecretListItem, mobile: boolean) {
  watchWs(page);
  await page.goto(`/settings/workspaces/${setup.workspaceId}/mcp-servers`);
  if (mobile) await page.setViewportSize({ width: 320, height: 740 });
  await clickOrTap(page.getByTestId("mcp-add-server"), mobile);
  const form = page.getByTestId("mcp-definition-form");
  await expect(form).toHaveCount(1);
  await form.getByLabel("Runtime name", { exact: true }).fill("org-docs");
  await form.getByLabel("Display name", { exact: true }).fill(SERVER_NAME);
  await clickOrTap(form.getByLabel("Setup mode", { exact: true }), mobile);
  await clickOrTap(page.getByRole("option", { name: "Remote endpoint", exact: true }), mobile);
  await form.getByLabel("Remote URL", { exact: true }).fill("https://mcp.example.test/org");
  await clickOrTap(form.getByRole("button", { name: "Add secret binding", exact: true }), mobile);
  const input = form.getByLabel("Input name 1", { exact: true });
  await input.fill(INPUT_NAME);
  const selector = form.getByLabel("Secret 1", { exact: true });
  await chooseOrg(page, selector, mobile);
  await expect(selector).toHaveAccessibleDescription(ORG_METADATA);
  const remove = form.getByRole("button", { name: "Remove input 1", exact: true });
  if (mobile) {
    await waitForFiniteAnimations(form);
    expect((await selector.boundingBox())!.height).toBeGreaterThanOrEqual(44);
    expect((await remove.boundingBox())!.height).toBeGreaterThanOrEqual(44);
    expect(
      await selector.evaluate((element) => {
        const rect = element.getBoundingClientRect();
        const hit = document.elementFromPoint(rect.x + rect.width / 2, rect.y + rect.height / 2);
        return hit === element || element.contains(hit);
      }),
    ).toBe(true);
  } else {
    await assertVerticalCentersAligned(input, selector, "Org input and credential");
    await assertVerticalCentersAligned(remove, selector, "Org remove and credential");
  }
  await assertNoDocumentHorizontalOverflow(page, "org credential native binding");
  await form.screenshot({ path: test.info().outputPath("org-secret-mcp-binding.png") });
  await saveSettings(page, mobile, "POST", /\/mcp-servers$/);
  const server = (await definitions(setup)).find((entry) => entry.display_name === SERVER_NAME)!;
  expect(server.secret_bindings).toEqual([{ input_name: INPUT_NAME, secret_id: secret.id }]);
  await page.reload();
  await clickOrTap(
    page
      .getByTestId(`mcp-server-card-${server.id}`)
      .getByRole("button", { name: "Edit", exact: true }),
    mobile,
  );
  await expect(form.getByLabel("Secret 1", { exact: true })).toContainText(ORG_NAME);
  await expect(form.locator("#mcp-secret-reference-0-policy")).toHaveText(ORG_METADATA);
  await page.route("**/api/v1/secrets?**", (route) =>
    route.fulfill({ status: 503, json: { error: "synthetic metadata outage" } }),
  );
  await page.reload();
  await clickOrTap(
    page
      .getByTestId(`mcp-server-card-${server.id}`)
      .getByRole("button", { name: "Edit", exact: true }),
    mobile,
  );
  await expect(form.getByRole("alert")).toHaveText(
    "Could not load secret options. Existing references are preserved.",
  );
  await expect(form.getByLabel("Input name 1", { exact: true })).toHaveValue(INPUT_NAME);
  await expect(form.getByLabel("Secret 1", { exact: true })).toBeDisabled();
  await expect(form.getByLabel("Secret 1", { exact: true })).toContainText(
    "Missing secret reference",
  );
  await expect(page.getByTestId("settings-floating-save")).toHaveCount(0);
  await page.unroute("**/api/v1/secrets?**");
  return server;
}

async function bindRepository(
  page: Page,
  setup: SharedSetup,
  secret: SecretListItem,
  mobile: boolean,
) {
  const response = await setup.viewer.request.post(
    `${setup.baseUrl}/api/v1/workspaces/${setup.workspaceId}/repositories`,
    {
      headers: { "X-Kandev-Interim-Settings-Interlock": setup.interlock },
      data: {
        name: "Org binding repository",
        source_type: "local",
        local_path: setup.repositoryPath,
        default_branch: "main",
      },
    },
  );
  expect(response.ok(), await response.text()).toBe(true);
  const repository = (await response.json()) as { id: string };
  await page.goto(`/settings/workspaces/${setup.workspaceId}/repositories`);
  await clickOrTap(
    page.getByRole("heading", { name: "Org binding repository", exact: true }),
    mobile,
  );
  const bindings = page.getByTestId("repository-secret-bindings");
  await clickOrTap(bindings.getByTestId("repository-secret-add"), mobile);
  const key = bindings.getByTestId("repository-secret-key-0");
  await key.fill("ORG_REPOSITORY_CREDENTIAL");
  const selector = bindings.getByTestId("repository-secret-select-0");
  await chooseOrg(page, selector, mobile);
  await expect(selector).toHaveAccessibleDescription(ORG_METADATA);
  if (!mobile) await assertVerticalCentersAligned(key, selector, "Org repository key and selector");
  await assertNoDocumentHorizontalOverflow(page, "org repository binding");
  await bindings.screenshot({ path: test.info().outputPath("org-secret-repository-binding.png") });
  await saveSettings(page, mobile, "PATCH", new RegExp(`/api/v1/repositories/${repository.id}$`));
  await page.reload();
  await clickOrTap(
    page.getByRole("heading", { name: "Org binding repository", exact: true }),
    mobile,
  );
  await expect(bindings.getByTestId("repository-secret-select-0")).toContainText(ORG_NAME);
  await expect(bindings.getByTestId("org-secret-metadata")).toHaveText(ORG_METADATA);
}

async function inspectProfileBinding(page: Page, profileId: string, mobile: boolean) {
  await page.goto(`/settings/executors/${profileId}`);
  await openExecutorEnvironmentTab(page, mobile);
  const row = page.getByTestId("env-var-row-0");
  await expect(row).toHaveCount(1);
  await expect(row.getByTestId("org-secret-metadata")).toHaveText(ORG_METADATA);
  const selector = row.getByTestId("env-var-secret-select-0");
  await selector.scrollIntoViewIfNeeded();
  await expect(selector).toContainText(ORG_NAME);
  if (mobile) {
    expect((await selector.boundingBox())!.height).toBeGreaterThanOrEqual(44);
    const keyBox = await row.getByRole("textbox", { name: "Key", exact: true }).boundingBox();
    expect((await selector.boundingBox())!.y).toBeGreaterThan(keyBox!.y + keyBox!.height);
  }
  await assertNoDocumentHorizontalOverflow(page, "org profile binding");
  await row.screenshot({ path: test.info().outputPath("org-secret-profile-binding.png") });
}

async function usage(setup: SharedSetup, secretId: string) {
  const response = await setup.owner.request.get(
    `${setup.baseUrl}/api/v1/secrets/${secretId}/uses`,
  );
  expect(response.ok(), await response.text()).toBe(true);
  return (await response.json()) as SecretUsage[];
}

async function inspectUsage(
  page: Page,
  setup: SharedSetup,
  secret: SecretListItem,
  taskId: string,
  mobile: boolean,
) {
  const uses = (await usage(setup, secret.id)).filter((entry) => entry.task_id === taskId);
  expect(uses.length).toBeGreaterThanOrEqual(2);
  expect(uses.map((entry) => entry.env_key)).toEqual(
    expect.arrayContaining([ENV_KEY, `mcp.${(await definitions(setup))[0].id}.${INPUT_NAME}`]),
  );
  for (const entry of uses) expect(entry.actor_user_id).toBe(setup.collaboratorId);
  expect(uses.some((entry) => entry.env_key === "ORG_REPOSITORY_CREDENTIAL")).toBe(false);
  await page.goto("/settings/secrets");
  const loaded = waitForHttp(page, "GET", /\/secrets\/[^/]+\/uses$/);
  await orgAction(page, "View usage", mobile);
  await loaded;
  const dialog = page.getByTestId("secret-usage-dialog");
  await expect(dialog).toHaveCount(1);
  const links = dialog.getByRole("link", { name: TASK_TITLE, exact: true });
  await expect(links).toHaveCount(uses.length);
  await expect(dialog.getByText("Shared Collaborator", { exact: true })).toHaveCount(uses.length);
  await expect(dialog).not.toContainText(ORG_VALUE);
  await dialog.screenshot({ path: test.info().outputPath("org-secret-usage.png") });
  if (mobile) await dialog.getByRole("button", { name: "Close", exact: true }).tap();
  else await page.keyboard.press("Escape");
  await expect(dialog).toBeHidden();
}

async function revokeViaUI(page: Page, secret: SecretListItem, mobile: boolean) {
  await orgAction(page, "Edit secret", mobile);
  await clickOrTap(page.getByTestId("secret-org-policy"), mobile);
  await clickOrTap(page.getByRole("option", { name: "Administrators only", exact: true }), mobile);
  await saveSettings(page, mobile, "PUT", new RegExp(`/api/v1/secrets/${secret.id}$`));
  await page.reload();
  await expect(page.getByTestId(`secret-row-${secret.id}`)).toContainText("Administrators only");
  await orgAction(page, "Edit secret", mobile);
  await page
    .getByRole("textbox", { name: "Secret value", exact: true })
    .fill("synthetic-rotated-org-credential");
  await saveSettings(page, mobile, "PUT", new RegExp(`/api/v1/secrets/${secret.id}$`));
  await page.reload();
  await expect(page.getByTestId(`secret-row-${secret.id}`)).toContainText("Administrators only");
}

async function assertPromptDenied(page: Page, taskId: string, mobile: boolean, sessionId: string) {
  const watcher = watchWs(page);
  await page.goto(`/t/${taskId}`);
  const session = new SessionPage(page);
  const editor = session
    .activeChat()
    .locator('.tiptap.ProseMirror[contenteditable="true"]:visible');
  await expect(editor).toHaveCount(1);
  await expect(editor).toBeEditable();
  const sessionReadback = await page.request.get(`/api/v1/task-sessions/${sessionId}`);
  expect(sessionReadback.ok(), await sessionReadback.text()).toBe(true);
  expect((await sessionReadback.json()).session.state).toBe("WAITING_FOR_INPUT");
  const denied = watcher.waitForResponse("message.add").then(
    () => {
      throw new Error("Revoked org credential unexpectedly admitted a prompt");
    },
    (error: unknown) => String(error),
  );
  await editor.fill("/e2e:simple-message revoked-org-credential");
  await expect(session.submitButton()).toBeEnabled();
  await clickOrTap(session.submitButton(), mobile);
  const deniedFrame = await denied;
  expect(deniedFrame).toMatch(/Cannot send messages to this session/i);
  expect(deniedFrame).toContain("message_not_accepted");
  const toast = page.getByTestId("toast-message").filter({ hasText: "Message not sent" });
  await expect(toast).toHaveCount(1);
  await expect(toast).toContainText("The selected session is not available for input.");
  await expect(page.getByText("Message send status unknown", { exact: true })).toHaveCount(0);
  await expect(toast).not.toContainText(ORG_VALUE);
  await assertNoDocumentHorizontalOverflow(page, "revoked org credential diagnostic");
  await page.screenshot({
    path: test.info().outputPath(`org-secret-denied-${mobile ? "phone" : "desktop"}.png`),
    fullPage: true,
  });
}

async function assertUnavailableBinding(
  page: Page,
  setup: SharedSetup,
  server: MCPServerDefinition,
  mobile: boolean,
) {
  await page.goto(`/settings/workspaces/${setup.workspaceId}/mcp-servers`);
  const card = page.getByTestId(`mcp-server-card-${server.id}`);
  await expect(card).toContainText("Read only");
  await clickOrTap(card.getByRole("button", { name: "View definition", exact: true }), mobile);
  const form = page.getByTestId("mcp-definition-form");
  await expect(form.getByLabel("Input name 1", { exact: true })).toHaveValue(INPUT_NAME);
  await expect(form.getByLabel("Secret 1", { exact: true })).toContainText(
    "Missing secret reference",
  );
  await expect(form.getByLabel("Secret 1", { exact: true })).toBeDisabled();
  await expect(page.getByTestId("settings-floating-save")).toHaveCount(0);
  await expect(form).not.toContainText(ORG_NAME);
  await page.reload();
  await clickOrTap(
    page
      .getByTestId(`mcp-server-card-${server.id}`)
      .getByRole("button", { name: "View definition", exact: true }),
    mobile,
  );
  await expect(form.getByLabel("Secret 1", { exact: true })).toContainText(
    "Missing secret reference",
  );
}

export function registerOrgSecretTests(mobile: boolean) {
  let setup: SharedSetup;
  test.describe.serial(`org credentials ${mobile ? "phone" : "desktop"}`, () => {
    test.beforeAll(async ({ backend, browser }) => {
      setup = await setupSharedSecretUsers(
        backend,
        browser,
        mobile,
        `org-secrets-${mobile ? "phone" : "desktop"}`,
      );
    });
    test.afterAll(async ({ backend }) => {
      await Promise.all([setup?.owner.close(), setup?.collaborator.close(), setup?.viewer.close()]);
      await backend.restart();
    });
    // @covers AC-WORKSPACES-ORG-SECRETS-001.1 AC-WORKSPACES-ORG-SECRETS-001.3
    // @covers AC-WORKSPACES-ORG-SECRETS-002.2 AC-WORKSPACES-ORG-SECRETS-002.3 AC-WORKSPACES-ORG-SECRETS-002.4
    // @covers AC-WORKSPACES-ORG-SECRETS-005.1 AC-WORKSPACES-ORG-SECRETS-005.2 AC-WORKSPACES-ORG-SECRETS-005.3 AC-WORKSPACES-ORG-SECRETS-005.4
    test("management and binding preserve org policy, native use, and denial after reload", async ({
      backend,
    }) => {
      test.setTimeout(180_000);
      const adminPage = await setup.owner.newPage();
      const secret = await createOrgViaUI(adminPage, setup, mobile);
      await transfer(setup, setup.owner, setup.viewer);
      const managerPage = await setup.viewer.newPage();
      await assertManagerCannotManageOrg(managerPage, secret, mobile);
      const server = await bindMCP(managerPage, setup, secret, mobile);
      await bindRepository(managerPage, setup, secret, mobile);
      expect(await usage(setup, secret.id)).toEqual([]);
      expect(secret).not.toHaveProperty("value");
      const me = await setup.viewer.request.get(`${setup.baseUrl}/api/v1/auth/me`);
      expect((await me.json()).user.role).not.toBe("admin");
      await transfer(setup, setup.viewer, setup.owner);
      await managerPage.close();
      const evidencePath = path.join(
        backend.tmpDir,
        `org-secret-${mobile ? "phone" : "desktop"}-child.jsonl`,
      );
      const task = await createRepoFreeTask(setup, server.id, {
        envVars: [
          { key: ENV_KEY, secret_id: secret.id },
          { key: "MOCK_AGENT_PROFILE_EVIDENCE_FILE", value: evidencePath },
        ],
        title: TASK_TITLE,
      });
      await expect
        .poll(() =>
          readProfileProbeEvidence(evidencePath)
            .filter((entry) => !entry.wrapper && entry.command)
            .map((entry) => entry.env_catalog),
        )
        .toContain(ORG_VALUE);
      const taskReadback = await setup.collaborator.request.get(
        `${setup.baseUrl}/api/v1/tasks/${task.id}`,
      );
      expect(taskReadback.ok(), await taskReadback.text()).toBe(true);
      expect((await taskReadback.json()).repositories ?? []).toEqual([]);
      await inspectProfileBinding(adminPage, task.executorProfileId, mobile);
      await inspectUsage(adminPage, setup, secret, task.id, mobile);
      await revokeViaUI(adminPage, secret, mobile);
      const baseline = await usage(setup, secret.id);
      const collaboratorPage = await setup.collaborator.newPage();
      await assertPromptDenied(collaboratorPage, task.id, mobile, task.session_id);
      await collaboratorPage.reload();
      await assertPromptDenied(collaboratorPage, task.id, mobile, task.session_id);
      expect(await usage(setup, secret.id)).toEqual(baseline);
      await assertUnavailableBinding(collaboratorPage, setup, server, mobile);
      await collaboratorPage.close();
      await adminPage.close();
    });
  });
}
