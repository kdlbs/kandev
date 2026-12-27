import {
  expect,
  type APIRequestContext,
  type BrowserContext,
  type Locator,
  type Page,
} from "@playwright/test";
import { waitForCascadeArchiveCleanup } from "../../helpers/session-resume-recovery";
import type { PrAssetCapture } from "../../helpers/pr-asset-capture";
import { createExternalAgentWorkspace } from "./external-agent-access-helpers";
import {
  assertSavedLifetime,
  captureTokenSurface,
  formattedLocalExpiry,
  type SavedTokenRecord,
} from "./token-expiration-helpers";

export type ExternalManagementWorkspace = Awaited<ReturnType<typeof createExternalAgentWorkspace>>;

export async function seedExternalManagementTask(
  context: BrowserContext,
  baseUrl: string,
  workspace: ExternalManagementWorkspace,
  title: string,
) {
  const response = await context.request.post(`${baseUrl}/api/v1/_test/tasks`, {
    data: {
      workspace_id: workspace.workspaceID,
      title,
      workflow_id: workspace.workflowID,
      workflow_step_id: "",
      parent_id: "",
      state: "",
    },
  });
  expect(response.ok(), await response.text()).toBeTruthy();
  const task = (await response.json()) as { task_id: string };
  expect(task.task_id).toBeTruthy();
  return task;
}

export async function chooseSelect(page: Page, testId: string, optionName: string) {
  await page.getByTestId(testId).click();
  await expect(page.getByRole("listbox")).toBeVisible();
  await page.getByRole("option", { name: optionName, exact: true }).click();
  await expect(page.getByRole("listbox")).toBeHidden();
}

async function selectOnlyWorkspace(page: Page, workspaceName: string, touch: boolean) {
  const selection = page.getByTestId("api-tokens-workspace-selection");
  const checkboxes = selection.getByRole("checkbox");
  const count = await checkboxes.count();
  let matched = false;
  for (let index = 0; index < count; index += 1) {
    const checkbox = checkboxes.nth(index);
    const name = await checkbox.getAttribute("aria-label");
    const selected = (await checkbox.getAttribute("aria-checked")) === "true";
    const shouldSelect = name === workspaceName;
    matched ||= shouldSelect;
    if (selected === shouldSelect) continue;
    if (touch) await checkbox.tap();
    else await checkbox.click();
    await expect(checkbox).toHaveAttribute("aria-checked", String(shouldSelect));
  }
  expect(matched, `workspace ${workspaceName} is listed in the current account access`).toBe(true);
}

type ManagementExpiration = "30 days" | "7 days" | "90 days" | "No expiration";

type MintManagementOptions = {
  page: Page;
  workspaceName: string;
  touch: boolean;
  capture: PrAssetCapture;
  scopeMode?: "selected" | "all_accessible";
  enableSensitiveOptIns?: boolean;
  expiration?: ManagementExpiration;
};

async function openTokenMintForm(page: Page, touch: boolean) {
  await page.goto("/settings/account/tokens");
  await expect(page.getByTestId("api-tokens-card")).toBeVisible();
  const create = page.getByTestId("api-tokens-create");
  if (touch) await create.tap();
  else {
    await create.focus();
    await page.keyboard.press("Enter");
  }
  const dialog = page.getByTestId("api-tokens-mint-dialog");
  await expect(dialog).toBeVisible();
  if (touch) await expect(page.locator('[data-slot="drawer-content"]')).toBeVisible();
  return { create, dialog };
}

async function assertOptInDefaults(page: Page) {
  for (const grant of ["configure-execution", "delete"]) {
    await expect(page.getByTestId(`api-tokens-management-${grant}`)).toHaveAttribute(
      "aria-checked",
      "false",
    );
  }
}

async function enableSensitiveGrants(page: Page, touch: boolean) {
  for (const grant of ["configure-execution", "delete"]) {
    const checkbox = page.getByTestId(`api-tokens-management-${grant}`);
    if (touch) await checkbox.tap();
    else await checkbox.click();
    await expect(checkbox).toHaveAttribute("aria-checked", "true");
    await expect(page.getByTestId(`api-tokens-management-${grant}-description`)).toBeVisible();
  }
}

async function configureManagementForm(options: MintManagementOptions) {
  const { page, workspaceName, touch } = options;
  const scopeMode = options.scopeMode ?? "selected";
  const expiration = options.expiration ?? "30 days";
  await chooseSelect(page, "api-tokens-type", "External agent");
  await expect(page.getByTestId("api-tokens-expiration")).toContainText("30 days");
  await expect(page.getByTestId("api-tokens-expiration-summary")).toContainText("Estimated expiry");
  if (expiration !== "30 days") {
    await chooseSelect(page, "api-tokens-expiration", expiration);
    if (expiration === "No expiration") {
      await expect(page.getByTestId("api-tokens-expiration-summary")).toHaveText(
        "Valid until revoked.",
      );
      await captureTokenSurface(
        page,
        options.capture,
        `${touch ? "phone" : "desktop"}-unlimited`,
        "Unlimited management token form",
      );
    }
  }
  await page.getByTestId("api-tokens-name").fill("Release helper");
  if (scopeMode === "selected") {
    await selectOnlyWorkspace(page, workspaceName, touch);
  }
  await chooseSelect(
    page,
    "api-tokens-workspace-mode",
    scopeMode === "selected" ? "Selected workspaces" : "All workspaces I can access",
  );
  await chooseSelect(page, "api-tokens-access", "Manage Kandev");
  await expect(page.getByTestId("api-tokens-automation-notice")).toBeVisible();
  await expect(page.getByTestId("api-tokens-global-profile-note")).toBeVisible();
  await assertOptInDefaults(page);
  if (options.enableSensitiveOptIns) await enableSensitiveGrants(page, touch);
}

async function assertDrawerLayout(page: Page, requireTouchTarget: boolean) {
  type DrawerLayout = {
    drawerTop: number;
    drawerBottom: number;
    submitTop: number;
    submitBottom: number;
    submitHeight: number;
    submitInViewport: boolean;
    submitContained: boolean;
    bodyOverflowY: string;
    documentFits: boolean;
  };

  let layout: DrawerLayout | null = null;
  await expect
    .poll(
      async () => {
        layout = await page.evaluate(() => {
          const drawer = document.querySelector<HTMLElement>('[data-slot="drawer-content"]');
          const submit = document.querySelector<HTMLElement>(
            '[data-testid="api-tokens-mint-submit"]',
          );
          const body = document.querySelector<HTMLElement>(
            '[data-testid="api-tokens-mint-scroll-body"]',
          );
          if (!drawer || !submit || !body) return null;

          const drawerBounds = drawer.getBoundingClientRect();
          const submitBounds = submit.getBoundingClientRect();
          return {
            drawerTop: drawerBounds.top,
            drawerBottom: drawerBounds.bottom,
            submitTop: submitBounds.top,
            submitBottom: submitBounds.bottom,
            submitHeight: submitBounds.height,
            submitInViewport: submitBounds.top >= 0 && submitBounds.bottom <= window.innerHeight,
            submitContained:
              submitBounds.top >= drawerBounds.top && submitBounds.bottom <= drawerBounds.bottom,
            bodyOverflowY: getComputedStyle(body).overflowY,
            documentFits:
              document.documentElement.scrollWidth <= document.documentElement.clientWidth,
          };
        });
        return layout?.submitInViewport === true && layout.submitContained;
      },
      { message: "mint submit should settle inside the visible drawer" },
    )
    .toBe(true);

  if (!layout) throw new Error("mint drawer controls must have visible bounds");
  if (requireTouchTarget) expect(layout.submitHeight).toBeGreaterThanOrEqual(44);
  expect(layout.submitTop).toBeGreaterThanOrEqual(layout.drawerTop);
  expect(layout.submitBottom).toBeLessThanOrEqual(layout.drawerBottom);
  expect(["auto", "scroll"]).toContain(layout.bodyOverflowY);
  expect(layout.documentFits).toBe(true);
}

async function assertNarrowFinePointerLayout(page: Page, capture: PrAssetCapture) {
  const desktopViewport = page.viewportSize();
  await page.setViewportSize({ width: 390, height: 844 });
  await expect(page.locator('[data-slot="drawer-content"]')).toBeVisible();
  await expect(page.getByRole("button", { name: "Cancel" })).toBeVisible();
  await expect(page.getByTestId("api-tokens-mint-submit")).toBeVisible();
  await assertDrawerLayout(page, false);
  await capture.screenshot("narrow-form", {
    caption: "Narrow fine-pointer layout before minting",
  });
  if (desktopViewport) await page.setViewportSize(desktopViewport);
  await expect(page.getByTestId("api-tokens-mint-dialog")).toBeVisible();
}

async function assertShortDesktopLayout(options: MintManagementOptions) {
  const { page, workspaceName, scopeMode = "selected" } = options;
  const desktopViewport = page.viewportSize();
  await chooseSelect(page, "api-tokens-workspace-mode", "Selected workspaces");
  await selectOnlyWorkspace(page, workspaceName, false);
  await page.setViewportSize({ width: 1280, height: 640 });
  const body = page.getByTestId("api-tokens-mint-scroll-body");
  await expect(body).toHaveCSS("overflow-y", "auto");
  await expect
    .poll(() => body.evaluate((element) => element.scrollHeight - element.clientHeight))
    .toBeGreaterThan(0);
  const lastGrant = page.getByTestId("api-tokens-management-delete");
  await lastGrant.scrollIntoViewIfNeeded();
  await expect(lastGrant).toBeInViewport({ ratio: 1 });
  await expect(page.getByRole("button", { name: "Cancel" })).toBeInViewport({ ratio: 1 });
  await expect(page.getByTestId("api-tokens-mint-submit")).toBeInViewport({ ratio: 1 });
  if (desktopViewport) await page.setViewportSize(desktopViewport);
  if (scopeMode === "all_accessible") {
    await chooseSelect(page, "api-tokens-workspace-mode", "All workspaces I can access");
  }
}

async function expectTouchTarget(button: Locator) {
  await expect(button).toBeVisible();
  const bounds = await button.boundingBox();
  expect(bounds?.height ?? 0).toBeGreaterThanOrEqual(44);
  expect(bounds?.width ?? 0).toBeGreaterThanOrEqual(44);
}

async function focusMintSubmitWithKeyboard(page: Page, submit: Locator) {
  for (let attempt = 0; attempt < 20; attempt += 1) {
    const focused = await submit.evaluate((element) => element === document.activeElement);
    if (focused) break;
    await page.keyboard.press("Tab");
  }
  await expect(submit).toBeFocused();
  await page.keyboard.press("Enter");
}

async function mintCopyAndDismiss(
  page: Page,
  touch: boolean,
  create: Locator,
  dialog: Locator,
  expiration: ManagementExpiration,
) {
  const submit = page.getByTestId("api-tokens-mint-submit");
  const mintResponse = page.waitForResponse(
    (response) =>
      response.url().includes("/api/v1/auth/external-agent-tokens") &&
      response.request().method() === "POST" &&
      response.status() === 201,
  );
  if (touch) await submit.tap();
  else await focusMintSubmitWithKeyboard(page, submit);
  const record = ((await (await mintResponse).json()) as { record: SavedTokenRecord }).record;
  const expectedHours =
    expiration === "No expiration" ? null : Number(expiration.split(" ")[0]) * 24;
  assertSavedLifetime(record, expectedHours);
  const resultExpiration = page.getByTestId("api-tokens-result-expiration");
  if (expectedHours === null) {
    await expect(resultExpiration).toHaveText("No expiration");
  } else {
    await expect(resultExpiration).toContainText(
      await formattedLocalExpiry(page, record.expires_at as string),
    );
  }
  const tokenField = page.getByTestId("api-tokens-raw-value");
  await expect(tokenField).toBeVisible();
  const token = await tokenField.inputValue();
  const copy = page.getByTestId("api-tokens-copy");
  if (touch) await expectTouchTarget(copy);
  if (touch) await copy.tap();
  else await copy.click();
  await expect(copy.locator(".tabler-icon-check")).toBeVisible();
  await expect(dialog).toBeVisible();

  const done = page.getByRole("button", { name: "Done" });
  if (touch) await expectTouchTarget(done);
  if (touch) await done.tap();
  else await done.click();
  await expect(create).toBeFocused();
  return { token, expiresAt: record.expires_at };
}

export async function mintManagementTokenInUI(options: MintManagementOptions) {
  const { page, workspaceName, touch, capture } = options;
  const scopeMode = options.scopeMode ?? "selected";
  const expiration = options.expiration ?? "30 days";
  const prefix = touch ? "phone" : "desktop";
  const { create, dialog } = await openTokenMintForm(page, touch);
  if (touch) {
    const cancel = page.getByRole("button", { name: "Cancel" });
    await expectTouchTarget(cancel);
    await cancel.tap();
    await expect(dialog).toBeHidden();
    await expect(create).toBeFocused();
    await create.tap();
    await expect(dialog).toBeVisible();
  }
  await configureManagementForm(options);
  await capture.screenshot(touch ? "phone-form" : "desktop-form", {
    caption: touch ? "Phone form before minting" : "Desktop form before minting",
  });
  if (touch) {
    await assertDrawerLayout(page, true);
  } else {
    await assertShortDesktopLayout(options);
    await assertNarrowFinePointerLayout(page, capture);
  }
  const { token, expiresAt } = await mintCopyAndDismiss(page, touch, create, dialog, expiration);
  const row = page.getByTestId("api-tokens-row").filter({ hasText: "Release helper" });
  const assertRowMetadata = async () => {
    await expect(row).toHaveCount(1);
    await expect(row).toContainText(
      scopeMode === "selected" ? workspaceName : "All workspaces I can access",
    );
    await expect(row).toContainText("Manage Kandev");
    await expect(row).toContainText("Tasks");
    if (expiration === "No expiration") {
      await expect(row.getByTestId("api-tokens-row-expiration")).toHaveText("No expiration");
    } else {
      await expect(row.getByTestId("api-tokens-row-expiration")).toContainText(
        await formattedLocalExpiry(page, expiresAt as string),
      );
    }
  };
  await assertRowMetadata();
  await page.reload();
  await expect(page.getByTestId("api-tokens-card")).toBeVisible();
  await assertRowMetadata();
  await captureTokenSurface(
    page,
    capture,
    `${prefix}-agent-list`,
    "External agent list after reload",
  );
  return { token, row, expiresAt };
}

type ExternalTaskManagementOptions = {
  backendTmpDir: string;
  databaseName: string;
  client: APIRequestContext;
  baseUrl: string;
  token: string;
  allowedWorkspace: ExternalManagementWorkspace;
  disallowedWorkspace: ExternalManagementWorkspace;
  allowedTaskID: string;
  disallowedTaskID: string;
  scopeMode?: "selected" | "all_accessible";
};

export async function assertExternalTaskManagement(options: ExternalTaskManagementOptions) {
  const {
    client,
    baseUrl,
    token,
    allowedWorkspace,
    disallowedWorkspace,
    allowedTaskID,
    disallowedTaskID,
  } = options;
  const scopeMode = options.scopeMode ?? "selected";
  const headers = { Authorization: `Bearer ${token}` };
  const workspaceList = await client.get(`${baseUrl}/api/v1/external/workspaces`, { headers });
  expect(workspaceList.status(), await workspaceList.text()).toBe(200);
  const workspaceBody = await workspaceList.text();
  expect(workspaceBody).toContain(allowedWorkspace.workspaceID);
  if (scopeMode === "selected") {
    expect(workspaceBody).not.toContain(disallowedWorkspace.workspaceID);
  } else {
    expect(workspaceBody).toContain(disallowedWorkspace.workspaceID);
  }

  const archivePath = `/api/v1/external/workspaces/${allowedWorkspace.workspaceID}/tasks`;
  const archive = await client.post(`${baseUrl}${archivePath}/${allowedTaskID}/archive`, {
    headers,
  });
  expect(archive.ok(), await archive.text()).toBe(true);
  const archived = await client.get(`${baseUrl}${archivePath}?archive=archived`, { headers });
  const archivedBody = await archived.text();
  expect(archived.status(), archivedBody).toBe(200);
  expect(archivedBody).toContain(allowedTaskID);

  if (scopeMode === "selected") {
    const denied = await client.post(
      `${baseUrl}/api/v1/external/workspaces/${disallowedWorkspace.workspaceID}/tasks/${disallowedTaskID}/archive`,
      { headers },
    );
    expect(denied.status(), await denied.text()).toBe(404);
  }

  await waitForCascadeArchiveCleanup(options.backendTmpDir, allowedTaskID, options.databaseName);
  const unarchive = await client.post(`${baseUrl}${archivePath}/${allowedTaskID}/unarchive`, {
    headers,
  });
  expect(unarchive.ok(), await unarchive.text()).toBe(true);
  const active = await client.get(`${baseUrl}${archivePath}?archive=active`, { headers });
  const activeBody = await active.text();
  expect(active.status(), activeBody).toBe(200);
  expect(activeBody).toContain(allowedTaskID);
}
