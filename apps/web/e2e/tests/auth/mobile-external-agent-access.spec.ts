import { devices, expect, request as playwrightRequest } from "@playwright/test";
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

test.describe.serial("external agent access on phone", () => {
  test.beforeAll(async ({ backend }) => {
    await backend.restart({
      KANDEV_FEATURES_AUTH: "true",
      KANDEV_DATABASE_PATH: path.join(backend.tmpDir, "external-agent-mobile.db"),
    });
  });
  test.afterAll(async ({ backend }) => {
    await backend.restart();
  });

  test("uses the drawer flow and keeps the primary action touch-sized", async ({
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
        email: "external-agent-mobile@e2e.dev",
        password: "adminpass123",
        displayName: "External Agent Mobile",
      });
      const fixture = await createExternalAgentWorkspace(context, backend.baseUrl);
      await page.goto("/settings/account/tokens");
      await expect(page.getByTestId("api-tokens-card")).toBeVisible();
      const create = page.getByTestId("api-tokens-create");
      const box = await create.boundingBox();
      expect(box?.height ?? 0).toBeGreaterThanOrEqual(44);
      const { token, expiresAt } = await mintExternalTokenInUI(page, fixture, true, capture);
      expect(token).toMatch(/^kandev_agent_/);
      const expectedExpiry = await formattedLocalExpiry(page, expiresAt);
      await page.getByTestId("api-tokens-copy").tap();
      await expect(page.getByTestId("api-tokens-copy").locator(".tabler-icon-check")).toBeVisible();
      await expect(page.locator('[data-slot="drawer-content"]')).toBeVisible();
      expect(
        await page.evaluate(
          () => document.documentElement.scrollWidth <= document.documentElement.clientWidth,
        ),
      ).toBe(true);

      const external = await playwrightRequest.newContext({ baseURL: backend.baseUrl });
      try {
        const created = await createExternalTask(
          external,
          backend.baseUrl,
          token,
          fixture,
          "external-mobile-1",
        );
        expect(created.status(), await created.text()).toBe(200);
      } finally {
        await external.dispose();
      }

      await page.getByRole("button", { name: "Done" }).tap();
      await expect(page.locator('[data-slot="drawer-content"]')).toBeHidden();
      await page.reload();
      const row = page.getByTestId("api-tokens-row").filter({ hasText: "Dot" });
      await expect(row).toHaveCount(1);
      await expect(row.getByTestId("api-tokens-row-expiration")).toContainText(expectedExpiry);
      const revoke = row.getByTestId("api-tokens-revoke");
      const revokeBox = await revoke.boundingBox();
      expect(revokeBox?.height ?? 0).toBeGreaterThanOrEqual(44);
      await revoke.tap();
      await expect(page.getByTestId("api-tokens-row").filter({ hasText: "Dot" })).toHaveCount(0);
      expect(
        await page.evaluate(
          () => document.documentElement.scrollWidth <= document.documentElement.clientWidth,
        ),
      ).toBe(true);
    } finally {
      try {
        capture.flush();
      } finally {
        await context.close();
      }
    }
  });
});
