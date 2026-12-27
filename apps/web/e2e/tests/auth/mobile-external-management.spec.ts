import { devices, expect, request as playwrightRequest } from "@playwright/test";
import path from "node:path";
import { backendFixture as test } from "../../fixtures/backend";
import { setupAdmin } from "../../helpers/auth";
import { PrAssetCapture } from "../../helpers/pr-asset-capture";
import {
  assertExternalTaskManagement,
  mintManagementTokenInUI,
  seedExternalManagementTask,
} from "./external-management-helpers";
import { createExternalAgentWorkspace } from "./external-agent-access-helpers";

const MANAGEMENT_DATABASE = "external-management-mobile.db";

test.describe.serial("external management token settings on phone", () => {
  test.beforeAll(async ({ backend }) => {
    await backend.restart({
      KANDEV_FEATURES_AUTH: "true",
      KANDEV_DATABASE_PATH: path.join(backend.tmpDir, MANAGEMENT_DATABASE),
    });
  });
  test.afterAll(async ({ backend }) => {
    await backend.restart();
  });

  test("uses the inset drawer, creates a token, manages a task, and revokes it", async ({
    browser,
    backend,
  }, testInfo) => {
    const context = await browser.newContext({
      ...devices["Pixel 5"],
      baseURL: backend.frontendUrl,
    });
    const page = await context.newPage();
    const capture = new PrAssetCapture(page, testInfo.file);
    try {
      await setupAdmin(context, backend.baseUrl, {
        email: "external-management-mobile@e2e.dev",
        password: "adminpass123",
        displayName: "External Management Mobile",
      });
      const allowedWorkspace = await createExternalAgentWorkspace(context, backend.baseUrl);
      const disallowedWorkspace = await createExternalAgentWorkspace(context, backend.baseUrl);
      const allowedTask = await seedExternalManagementTask(
        context,
        backend.baseUrl,
        allowedWorkspace,
        "External mobile management task",
      );
      const disallowedTask = await seedExternalManagementTask(
        context,
        backend.baseUrl,
        disallowedWorkspace,
        "External mobile denied task",
      );
      const { token, row } = await mintManagementTokenInUI({
        page,
        workspaceName: allowedWorkspace.workspaceName,
        touch: true,
        capture,
        scopeMode: "selected",
        enableSensitiveOptIns: true,
        expiration: "No expiration",
      });
      expect(token).toMatch(/^kandev_agent_/);
      await expect(row).toContainText("Configure agent execution");
      await expect(row).toContainText("Permanent deletion");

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
        });

        const revoke = row.getByTestId("api-tokens-revoke");
        const revokeBox = await revoke.boundingBox();
        expect(revokeBox?.height ?? 0).toBeGreaterThanOrEqual(44);
        await revoke.tap();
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
