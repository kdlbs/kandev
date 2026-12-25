import { expect, request as playwrightRequest, type Page } from "@playwright/test";
import path from "node:path";
import { backendFixture as test } from "../../fixtures/backend";
import { acceptInvite, createInviteToken, setupAdmin } from "../../helpers/auth";
import { PrAssetCapture } from "../../helpers/pr-asset-capture";
import {
  assertExternalTaskManagement,
  chooseSelect,
  mintManagementTokenInUI,
  seedExternalManagementTask,
} from "./external-management-helpers";
import { createExternalAgentWorkspace } from "./external-agent-access-helpers";

const mintRoute = "**/api/v1/auth/external-agent-tokens";

async function assertVisibleMintRejection(page: Page) {
  await page.route(mintRoute, (route) =>
    route.fulfill({ status: 403, json: { error: "insufficient workspace permissions" } }),
  );
  await page.getByTestId("api-tokens-mint-submit").click();
  const error = page.getByTestId("api-tokens-mint-error");
  await expect(error).toBeInViewport();
  await expect(error).toHaveAttribute("role", "alert");
  await page.unroute(mintRoute);
}

async function mintAfterSlowResponse(page: Page) {
  const { promise: waitForRelease, resolve: release } = Promise.withResolvers<void>();
  const { promise: waitForCommit, resolve: committed } = Promise.withResolvers<number>();
  await page.route(mintRoute, async (route) => {
    const response = await route.fetch();
    committed(response.status());
    await waitForRelease;
    await route.fulfill({ response });
  });
  try {
    await page.getByTestId("api-tokens-mint-submit").click();
    expect(await waitForCommit).toBe(201);
    await expect(page.getByRole("button", { name: "Cancel" })).toBeDisabled();
    await page.keyboard.press("Escape");
    await expect(page.getByTestId("api-tokens-mint-dialog")).toBeVisible();
  } finally {
    release();
  }
  const result = page.getByTestId("api-tokens-raw-value");
  await expect(result).toBeVisible();
  const token = await result.inputValue();
  await page.getByRole("button", { name: "Done" }).click();
  await expect(result).toHaveCount(0);
  return token;
}

async function assertRevokeRecovery(page: Page, label: string) {
  const revokeRoute = "**/api/v1/auth/tokens/*";
  await page.route(revokeRoute, (route) =>
    route.fulfill({ status: 503, json: { error: "temporary revoke failure" } }),
  );
  const row = page.getByTestId("api-tokens-row").filter({ hasText: label });
  const revoke = row.getByTestId("api-tokens-revoke");
  await revoke.click();
  await expect(row.getByRole("alert")).toBeVisible();
  await expect(revoke).toBeEnabled();
  await page.unroute(revokeRoute);
  await revoke.click();
  await expect(row).toHaveCount(0);
}

const MANAGEMENT_DATABASE = "external-management-desktop.db";

test.describe.serial("external management token settings", () => {
  test.beforeAll(async ({ backend }) => {
    await backend.restart({
      KANDEV_FEATURES_AUTH: "true",
      KANDEV_DATABASE_PATH: path.join(backend.tmpDir, MANAGEMENT_DATABASE),
    });
  });
  test.afterAll(async ({ backend }) => {
    await backend.restart();
  });

  test("issues a scoped management token, archives and restores a task, and enforces reach", async ({
    browser,
    backend,
  }, testInfo) => {
    const context = await browser.newContext({
      baseURL: backend.frontendUrl,
      viewport: { width: 1280, height: 900 },
    });
    const page = await context.newPage();
    const capture = new PrAssetCapture(page, testInfo.file);
    try {
      await setupAdmin(context, backend.baseUrl, {
        email: "external-management-desktop@e2e.dev",
        password: "adminpass123",
        displayName: "External Management Admin",
      });
      const allowedWorkspace = await createExternalAgentWorkspace(context, backend.baseUrl);
      const disallowedWorkspace = await createExternalAgentWorkspace(context, backend.baseUrl);
      const allowedTask = await seedExternalManagementTask(
        context,
        backend.baseUrl,
        allowedWorkspace,
        "External management allowed task",
      );
      const disallowedTask = await seedExternalManagementTask(
        context,
        backend.baseUrl,
        disallowedWorkspace,
        "External management disallowed task",
      );
      const { token, row } = await mintManagementTokenInUI({
        page,
        workspaceName: allowedWorkspace.workspaceName,
        touch: false,
        capture,
        scopeMode: "all_accessible",
        expiration: "No expiration",
      });
      expect(token).toMatch(/^kandev_agent_/);

      const external = await playwrightRequest.newContext({ baseURL: backend.baseUrl });
      try {
        await assertExternalTaskManagement({
          backendTmpDir: backend.tmpDir,
          databaseName: MANAGEMENT_DATABASE,
          client: external,
          baseUrl: backend.baseUrl,
          token,
          allowedWorkspace,
          disallowedWorkspace,
          allowedTaskID: allowedTask.task_id,
          disallowedTaskID: disallowedTask.task_id,
          scopeMode: "all_accessible",
        });

        await row.getByTestId("api-tokens-revoke").click();
        await expect(row).toHaveCount(0);
        const revoked = await external.get("/api/v1/external/workspaces", {
          headers: { Authorization: `Bearer ${token}` },
        });
        expect(revoked.status(), await revoked.text()).toBe(401);
      } finally {
        await external.dispose();
      }
    } finally {
      try {
        capture.flush();
      } finally {
        await context.close();
      }
    }
  });
});

test("a workspace owner can mint with the management preset and recover from token errors", async ({
  browser,
  backend,
}) => {
  await backend.restart({
    KANDEV_FEATURES_AUTH: "true",
    KANDEV_DATABASE_PATH: path.join(backend.tmpDir, "external-management-member.db"),
  });
  const admin = await browser.newContext({ baseURL: backend.frontendUrl });
  const member = await browser.newContext({
    baseURL: backend.frontendUrl,
    viewport: { width: 1120, height: 640 },
  });
  try {
    await setupAdmin(admin, backend.baseUrl, {
      email: "external-management-setup@e2e.dev",
      password: "adminpass123",
    });
    const email = "external-management-owner@e2e.dev";
    await acceptInvite(
      member,
      backend.baseUrl,
      await createInviteToken(admin, backend.baseUrl, { email, role: "member" }),
      { email, password: "memberpass123" },
    );
    const workspace = await createExternalAgentWorkspace(member, backend.baseUrl);
    const page = await member.newPage();
    await page.goto("/settings/account/tokens");
    await page.getByTestId("api-tokens-create").click();
    await chooseSelect(page, "api-tokens-type", "External agent");
    const label = "Workspace owner automation";
    await page.getByTestId("api-tokens-name").fill(label);
    await expect(page.getByRole("checkbox", { name: workspace.workspaceName })).toBeChecked();
    await chooseSelect(page, "api-tokens-access", "Manage Kandev");
    const profiles = page.getByTestId("api-tokens-management-agent-profiles");
    await expect(profiles).toBeDisabled();
    await expect(profiles).not.toBeChecked();
    await expect(page.getByTestId("api-tokens-management-tasks")).toBeChecked();
    await assertVisibleMintRejection(page);
    const token = await mintAfterSlowResponse(page);
    await assertRevokeRecovery(page, label);
    const external = await playwrightRequest.newContext({ baseURL: backend.baseUrl });
    try {
      const response = await external.get("/api/v1/external/capabilities", {
        headers: { Authorization: `Bearer ${token}` },
      });
      expect(response.status()).toBe(401);
    } finally {
      await external.dispose();
    }
  } finally {
    await member.close();
    await admin.close();
    await backend.restart();
  }
});
