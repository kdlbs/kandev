import { expect, request as playwrightRequest } from "@playwright/test";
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

test.describe.serial("external management token settings", () => {
  test.beforeAll(async ({ backend }) => {
    await backend.restart({
      KANDEV_FEATURES_AUTH: "true",
      KANDEV_DATABASE_PATH: path.join(backend.tmpDir, "external-management-desktop.db"),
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
      });
      expect(token).toMatch(/^kandev_agent_/);
      await expect(page.getByTestId("api-tokens-create")).toBeFocused();

      const external = await playwrightRequest.newContext({ baseURL: backend.baseUrl });
      try {
        await assertExternalTaskManagement({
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
