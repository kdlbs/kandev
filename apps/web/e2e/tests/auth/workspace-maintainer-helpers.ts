import { expect, type BrowserContext, type Page } from "@playwright/test";
import { backendFixture as test } from "../../fixtures/backend";
import { PrAssetCapture } from "../../helpers/pr-asset-capture";
import { waitForHttp, watchWs } from "../../helpers/causal-waits";
import { assertNoDocumentHorizontalOverflow } from "../../helpers/layout-assertions";
import { clickOrTap, setupSharedSecretUsers, type SharedSetup } from "./shared-secrets-helpers";

const PROTECTED = "Owner protected credential";
const TEAM = "Team deployment credential";
const RENAMED = "Team credential updated by inherited maintainer";
const UNIT = "Platform maintainers";

type Secret = { id: string; name: string; team_managed: boolean; can_manage: boolean };

async function secrets(context: BrowserContext, setup: SharedSetup): Promise<Secret[]> {
  const response = await context.request.get(
    `${setup.baseUrl}/api/v1/secrets?scope=workspace&workspace_id=${setup.workspaceId}`,
  );
  expect(response.ok(), await response.text()).toBe(true);
  return response.json();
}

async function setDirectRole(setup: SharedSetup, role: "maintainer" | "viewer") {
  const result = await setup.owner.request.put(
    `${setup.baseUrl}/api/v1/workspaces/${setup.workspaceId}/members/${setup.collaboratorId}`,
    {
      headers: { "X-Kandev-Interim-Settings-Interlock": setup.interlock },
      data: { role },
    },
  );
  expect(result.ok(), await result.text()).toBe(true);
}

async function openSettingsPage(context: BrowserContext, path: string) {
  const page = await context.newPage();
  await page.addInitScript(() => localStorage.setItem("kandev.onboarding.completed", "true"));
  watchWs(page);
  await page.goto(path);
  return page;
}

async function assignDirectMaintainer(setup: SharedSetup, mobile: boolean) {
  const page = await openSettingsPage(setup.owner, `/settings/workspaces/${setup.workspaceId}`);
  try {
    if (mobile) await page.setViewportSize({ width: 320, height: 851 });
    const name = "Shared Collaborator";
    const row = page.getByTestId("workspace-member-row").filter({ hasText: name });
    const role = row.getByRole("combobox", { name: "Role", exact: true });
    await expect(role).toHaveText("Collaborator");
    if (mobile) {
      const memberName = row.getByText(name, { exact: true });
      await expect.poll(() => memberName.evaluate((el) => el.scrollWidth - el.clientWidth)).toBe(0);
      for (const action of [
        role,
        row.getByRole("button", { name: "Make owner", exact: true }),
        row.getByRole("button", { name: "Remove member", exact: true }),
      ]) {
        expect((await action.boundingBox())!.height).toBeGreaterThanOrEqual(44);
      }
      await assertNoDocumentHorizontalOverflow(page, "workspace team access");
    }
    await clickOrTap(role, mobile);
    const updated = waitForHttp(page, "PUT", /\/api\/v1\/workspaces\/[^/]+\/members\/[^/]+$/);
    await clickOrTap(page.getByRole("option", { name: "Maintainer", exact: true }), mobile);
    const response = await updated;
    expect(response.ok(), await response.text()).toBe(true);
    await page.reload();
    await expect(role).toHaveText("Maintainer");
  } finally {
    await page.close();
  }
}

async function verifyViewerDefaultsAreReadOnly(setup: SharedSetup) {
  const page = await openSettingsPage(setup.viewer, `/settings/workspaces/${setup.workspaceId}`);
  try {
    await expect(page.getByRole("textbox", { name: "Name", exact: true })).toBeDisabled();
    for (const label of ["Default Executor", "Default Agent Profile"]) {
      await expect(page.getByRole("combobox", { name: label, exact: true })).toBeDisabled();
    }
  } finally {
    await page.close();
  }
}

async function assignInheritedMaintainer(setup: SharedSetup, mobile: boolean) {
  const page = await openSettingsPage(setup.owner, "/settings/units");
  try {
    const unit = page.getByTestId("unit-row").filter({ hasText: UNIT });
    await clickOrTap(unit.getByTestId("unit-members"), mobile);
    const dialog = page.getByTestId("unit-members-dialog");
    const role = dialog.getByTestId("unit-role-picker");
    await expect(role).toHaveText("Collaborator");
    await clickOrTap(dialog.getByTestId("unit-member-picker"), mobile);
    await clickOrTap(page.getByRole("option", { name: "Shared Viewer", exact: true }), mobile);
    await clickOrTap(role, mobile);
    await clickOrTap(page.getByRole("option", { name: "Maintainer", exact: true }), mobile);
    const add = dialog.getByRole("button", { name: "Add", exact: true });
    await expect(add).toBeEnabled();
    const updated = waitForHttp(page, "PUT", /\/api\/v1\/units\/[^/]+\/members\/[^/]+$/);
    await clickOrTap(add, mobile);
    const response = await updated;
    expect(response.ok(), await response.text()).toBe(true);
    const member = dialog.getByTestId("unit-member-row").filter({ hasText: "Shared Viewer" });
    await expect(member.getByTestId("unit-member-effective")).toHaveText(
      "Effective role: Maintainer",
    );
  } finally {
    await page.close();
  }
}

async function assignMaintainers(setup: SharedSetup, mobile: boolean) {
  const headers = { "X-Kandev-Interim-Settings-Interlock": setup.interlock };
  await assignDirectMaintainer(setup, mobile);
  await verifyViewerDefaultsAreReadOnly(setup);
  const tree = await setup.owner.request.get(`${setup.baseUrl}/api/v1/units`);
  expect(tree.ok()).toBe(true);
  const { units } = (await tree.json()) as { units: { id: string; kind: string }[] };
  const root = units.find((unit) => unit.kind === "root")!;
  expect(root).toBeDefined();
  const unit = await setup.owner.request.post(`${setup.baseUrl}/api/v1/units`, {
    data: { parent_id: root.id, name: UNIT },
  });
  expect(unit.status(), await unit.text()).toBe(201);
  const { id } = (await unit.json()) as { id: string };
  const moved = await setup.owner.request.patch(
    `${setup.baseUrl}/api/v1/workspaces/${setup.workspaceId}`,
    { headers, data: { unit_id: id } },
  );
  expect(moved.ok(), await moved.text()).toBe(true);
  // The direct viewer assignment remains: the inherited maintainer must win.
  await assignInheritedMaintainer(setup, mobile);
  const protectedSecret = await setup.owner.request.post(`${setup.baseUrl}/api/v1/secrets`, {
    headers,
    data: {
      name: PROTECTED,
      value: "synthetic-protected-value",
      scope: "workspace",
      workspace_id: setup.workspaceId,
      owner_kind: "workspace",
      use_policy: "collaborators",
    },
  });
  expect(protectedSecret.status(), await protectedSecret.text()).toBe(201);
}

function openSecrets(context: BrowserContext, setup: SharedSetup) {
  return openSettingsPage(context, `/settings/workspaces/${setup.workspaceId}/secrets`);
}

async function secretAction(page: Page, name: string, action: string, mobile: boolean) {
  await clickOrTap(page.getByRole("button", { name: `Actions for ${name}` }), mobile);
  await clickOrTap(page.getByRole("menuitem", { name: action, exact: true }), mobile);
}

async function createTeamCredential(page: Page, setup: SharedSetup, mobile: boolean) {
  await expect(page.getByRole("button", { name: "Add secret" })).toBeVisible();
  await clickOrTap(page.getByRole("button", { name: "Add secret" }), mobile);
  await expect(page.getByRole("radio", { name: "Shared", exact: true })).toBeChecked();
  await expect(page.getByRole("radio", { name: "Personal", exact: true })).toHaveCount(0);
  await page.getByPlaceholder("Name (e.g. OpenAI Production Key)").fill(TEAM);
  await page.getByPlaceholder("Secret value").fill("synthetic-team-value");
  const saved = waitForHttp(page, "POST", /\/api\/v1\/secrets$/);
  await clickOrTap(
    page.getByRole("dialog").getByRole("button", { name: "Add secret", exact: true }),
    mobile,
  );
  expect((await saved).status()).toBe(201);
  const team = (await secrets(setup.collaborator, setup)).find((secret) => secret.name === TEAM)!;
  expect(team).toMatchObject({ team_managed: true, can_manage: true });
  await expect(page.getByTestId(`secret-row-${team.id}`)).toContainText(
    "Managed by workspace maintainers.",
  );
  return team;
}

async function editAsInheritedMaintainer(setup: SharedSetup, team: Secret, mobile: boolean) {
  const page = await openSecrets(setup.viewer, setup);
  const capture = new PrAssetCapture(page, test.info().file, {
    captureKey: mobile ? "phone" : "desktop",
  });
  const protectedSecret = (await secrets(setup.viewer, setup)).find(
    (secret) => secret.name === PROTECTED,
  )!;
  expect(protectedSecret).toMatchObject({ team_managed: false, can_manage: false });
  const protectedRow = page.getByTestId(`secret-row-${protectedSecret.id}`);
  await expect(protectedRow).toContainText("Managed by the workspace owner.");
  await expect(protectedRow.getByRole("button")).toHaveCount(0);
  await expect(page.getByRole("button", { name: `Actions for ${TEAM}` })).toBeVisible();
  await assertNoDocumentHorizontalOverflow(page, "maintainer shared secret settings");
  await capture.screenshot("team-and-protected", {
    caption:
      "Inherited maintainer can manage team credentials while owner credentials remain read only.",
  });
  const denied = await setup.viewer.request.put(
    `${setup.baseUrl}/api/v1/secrets/${protectedSecret.id}?workspace_id=${setup.workspaceId}`,
    { data: { name: "Forbidden owner credential rename" } },
  );
  expect(denied.status(), await denied.text()).toBe(403);
  await secretAction(page, TEAM, "Edit secret", mobile);
  await page.getByPlaceholder("Name (e.g. OpenAI Production Key)").fill(RENAMED);
  const saved = waitForHttp(page, "PUT", /\/api\/v1\/secrets\/[^/]+$/);
  await clickOrTap(page.getByRole("button", { name: "Save changes", exact: true }), mobile);
  expect((await saved).status()).toBe(200);
  await page.reload();
  const row = page.getByTestId(`secret-row-${team.id}`);
  await expect(row).toContainText(RENAMED);
  const readback = await secrets(setup.owner, setup);
  expect(readback.find((secret) => secret.id === team.id)).toMatchObject({
    name: RENAMED,
    team_managed: true,
  });
  expect(readback.find((secret) => secret.id === protectedSecret.id)?.name).toBe(PROTECTED);
  await secretAction(page, RENAMED, "Delete secret", mobile);
  const confirm = page.getByTestId("secret-delete-confirm");
  await expect(confirm).toBeVisible();
  if (mobile) {
    const dialog = page.getByRole("dialog", { name: `Delete secret ${RENAMED}`, exact: true });
    await expect(dialog).toBeVisible();
    expect((await confirm.boundingBox())!.height).toBeGreaterThanOrEqual(44);
    await capture.screenshot("delete-confirmation", {
      caption:
        "Phone confirmation preserves the maintainer credential until deletion is confirmed.",
    });
    await dialog.getByRole("button", { name: "Cancel", exact: true }).tap();
  } else {
    await page
      .getByTestId("secret-delete-confirm-popover")
      .getByRole("button", { name: "Cancel" })
      .click();
  }
  await expect(confirm).toBeHidden();
  expect((await secrets(setup.viewer, setup)).some((secret) => secret.id === team.id)).toBe(true);
  await capture.flush();
  await page.close();
}

async function captureInitialGitLabSetup(setup: SharedSetup, mobile: boolean) {
  const page = await openSettingsPage(
    setup.collaborator,
    `/settings/workspaces/${setup.workspaceId}/integrations/gitlab`,
  );
  const token = page.getByTestId("gitlab-token-input");
  await expect(token).toBeEnabled();
  await token.fill("synthetic-preview-token");
  const save = page.getByRole("button", { name: "Save changes", exact: true });
  await expect(save).toBeEnabled();
  await save.scrollIntoViewIfNeeded();
  const box = await save.boundingBox();
  expect(box).not.toBeNull();
  expect(
    await save.evaluate((element) => {
      const rect = element.getBoundingClientRect();
      return element.contains(
        document.elementFromPoint(rect.x + rect.width / 2, rect.y + rect.height / 2),
      );
    }),
  ).toBe(true);
  await assertNoDocumentHorizontalOverflow(page);
  const capture = new PrAssetCapture(page, test.info().file, {
    captureKey: mobile ? "gitlab-phone" : "gitlab-desktop",
  });
  await capture.screenshot("initial-setup", {
    caption:
      "Maintainers can prepare the first GitLab workspace connection; no provider request is sent.",
  });
  try {
    await setDirectRole(setup, "viewer");
    const refreshed = waitForHttp(page, "GET", /\/api\/v1\/gitlab\/status/);
    await clickOrTap(page.getByRole("button", { name: "Refresh", exact: true }), mobile);
    expect((await (await refreshed).json()).can_manage).toBe(false);
    await expect(token).toBeDisabled();
    await expect(token).toHaveValue("synthetic-preview-token");
    await expect(save).toBeDisabled();
    const reset = page.getByRole("button", { name: "Reset", exact: true });
    await expect(reset).toBeEnabled();
    await assertNoDocumentHorizontalOverflow(page);
    await capture.screenshot("revoked-draft", {
      caption: "Current server authority blocks the retained draft while Reset stays available.",
    });
    await clickOrTap(reset, mobile);
    await expect(token).toHaveValue("");
  } finally {
    await setDirectRole(setup, "maintainer");
  }
  await capture.flush();
  await page.close();
}

export function registerWorkspaceMaintainerTests(mobile: boolean) {
  let setup: SharedSetup;
  test.describe.serial(`workspace maintainers ${mobile ? "phone" : "desktop"}`, () => {
    test.beforeAll(async ({ backend, browser }) => {
      setup = await setupSharedSecretUsers(backend, browser, mobile, "workspace-maintainers");
      await assignMaintainers(setup, mobile);
    });
    test.afterAll(async ({ backend }) => {
      await Promise.all([setup?.owner.close(), setup?.collaborator.close(), setup?.viewer.close()]);
      await backend.restart();
    });
    // @covers AC-AUTH-ROLES-AND-SCOPES-002.1 AC-AUTH-ROLES-AND-SCOPES-002.2
    // @covers AC-AUTH-ROLES-AND-SCOPES-002.3 AC-AUTH-ROLES-AND-SCOPES-002.5
    test("direct and inherited maintainers share team controls while owner credentials stay protected", async () => {
      const page = await openSecrets(setup.collaborator, setup);
      const team = await createTeamCredential(page, setup, mobile);
      await page.close();
      await editAsInheritedMaintainer(setup, team, mobile);
      await captureInitialGitLabSetup(setup, mobile);
    });
  });
}
