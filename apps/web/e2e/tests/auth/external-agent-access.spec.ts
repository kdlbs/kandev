import { expect, request as playwrightRequest } from "@playwright/test";
import path from "node:path";
import { backendFixture as test } from "../../fixtures/backend";
import { setupAdmin } from "../../helpers/auth";
import { PrAssetCapture } from "../../helpers/pr-asset-capture";
import {
  createExternalAgentWorkspace,
  createExternalTask,
  mintExternalTokenInUI,
} from "./external-agent-access-helpers";
import { formattedLocalExpiry } from "./token-expiration-helpers";

test.describe.serial("external agent access", () => {
  test.beforeAll(async ({ backend }) => {
    await backend.restart({
      KANDEV_FEATURES_AUTH: "true",
      KANDEV_DATABASE_PATH: path.join(backend.tmpDir, "external-agent-desktop.db"),
    });
  });
  test.afterAll(async ({ backend }) => {
    await backend.restart();
  });

  test("creates a scoped token, submits, replays, and revokes it", async ({
    browser,
    backend,
  }, testInfo) => {
    const context = await browser.newContext({ baseURL: backend.frontendUrl });
    const page = await context.newPage();
    const capture = new PrAssetCapture(page, testInfo.file);
    try {
      await setupAdmin(context, backend.baseUrl, {
        email: "external-agent-desktop@e2e.dev",
        password: "adminpass123",
        displayName: "External Agent Admin",
      });
      const fixture = await createExternalAgentWorkspace(context, backend.baseUrl);
      const { token, expiresAt } = await mintExternalTokenInUI(page, fixture, false, capture);
      expect(token).toMatch(/^kandev_agent_/);
      const expectedExpiry = await formattedLocalExpiry(page, expiresAt);

      const external = await playwrightRequest.newContext({ baseURL: backend.baseUrl });
      try {
        const discovery = await external.get("/api/v1/external/workspaces", {
          headers: { Authorization: `Bearer ${token}` },
        });
        const discoveryBody = await discovery.text();
        expect(discovery.status(), discoveryBody).toBe(200);
        expect(discoveryBody).toContain(fixture.workspaceID);

        const created = await createExternalTask(
          external,
          backend.baseUrl,
          token,
          fixture,
          "external-e2e-1",
        );
        const createdBody = (await created.json()) as {
          task: { id: string; title: string };
          deduplicated: boolean;
        };
        expect(created.status(), JSON.stringify(createdBody)).toBe(200);
        expect(createdBody.deduplicated).toBe(false);

        const replay = await external.post(
          `/api/v1/external/workspaces/${fixture.workspaceID}/tasks`,
          {
            headers: { Authorization: `Bearer ${token}` },
            data: { external_id: "external-e2e-1" },
          },
        );
        const replayBody = (await replay.json()) as {
          task: { id: string; title: string };
          deduplicated: boolean;
        };
        expect(replay.status(), JSON.stringify(replayBody)).toBe(200);
        expect(replayBody.task.id).toBe(createdBody.task.id);
        expect(replayBody.task.title).toBe("External agent task");
        expect(replayBody.deduplicated).toBe(true);

        const read = await external.get(
          `/api/v1/external/workspaces/${fixture.workspaceID}/tasks/${createdBody.task.id}`,
          { headers: { Authorization: `Bearer ${token}` } },
        );
        expect(read.status(), await read.text()).toBe(200);

        await page.getByTestId("api-tokens-copy").click();
        await expect(
          page.getByTestId("api-tokens-copy").locator(".tabler-icon-check"),
        ).toBeVisible();
        await page.getByRole("button", { name: "Done" }).click();
        await expect(page.getByRole("dialog")).toBeHidden();
        await page.reload();
        const row = page.getByTestId("api-tokens-row").filter({ hasText: "Dot" });
        await expect(row).toHaveCount(1);
        await expect(row).toContainText(fixture.workspaceName);
        await expect(row).toContainText("Submit tasks");
        await expect(row.getByTestId("api-tokens-row-expiration")).toContainText(expectedExpiry);
        await row.getByTestId("api-tokens-revoke").click();
        await expect(page.getByTestId("api-tokens-row").filter({ hasText: "Dot" })).toHaveCount(0);

        const revoked = await external.get("/api/v1/external/workspaces", {
          headers: { Authorization: `Bearer ${token}` },
        });
        expect(revoked.status()).toBe(401);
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

test.describe("external agent access without authentication", () => {
  test.beforeAll(async ({ backend }) => {
    await backend.restart({
      KANDEV_FEATURES_AUTH: "false",
      KANDEV_DATABASE_PATH: path.join(backend.tmpDir, "external-agent-disabled.db"),
    });
  });
  test.afterAll(async ({ backend }) => {
    await backend.restart();
  });

  test("shows the enablement prompt on a direct visit", async ({ browser, backend }) => {
    const context = await browser.newContext({ baseURL: backend.frontendUrl });
    try {
      const page = await context.newPage();
      await page.goto("/settings/account/tokens");
      await expect(page.getByTestId("api-tokens-disabled")).toBeVisible();
      await expect(page.getByTestId("api-tokens-create")).toHaveCount(0);
    } finally {
      await context.close();
    }
  });
});
