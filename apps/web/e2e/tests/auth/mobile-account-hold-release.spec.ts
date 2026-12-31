import { devices, expect } from "@playwright/test";
import { backendFixture as test } from "../../fixtures/backend";
import { login } from "../../helpers/auth";
import {
  seedHeldTask,
  setupAccountHoldFixture,
  type AccountHoldFixture,
} from "./account-hold-helpers";

const ADMIN = {
  email: "mobile-account-hold-admin@e2e.dev",
  password: "mobileholdpass123",
  displayName: "Mobile Hold Admin",
};
const DATABASE = "kandev-auth-mobile-account-hold.db";

let fixture: AccountHoldFixture;
let taskId = "";

test.describe.serial("mobile account hold recovery", () => {
  test.beforeAll(async ({ backend, browser }) => {
    fixture = await setupAccountHoldFixture(backend, browser, {
      databaseName: DATABASE,
      admin: ADMIN,
      profilePrefix: "Mobile",
    });
    taskId = (await seedHeldTask(fixture, backend, fixture.heldProfiles[0].id, "Mobile notice"))
      .taskId;
  });

  test.afterAll(async ({ backend }) => {
    await fixture?.admin.close();
    await backend.restart();
  });

  test("chat hold notice and release controls are touch-safe on a phone", async ({
    browser,
    backend,
  }, testInfo) => {
    test.setTimeout(120_000);
    const mobile = await browser.newContext({
      ...devices["Pixel 5"],
      baseURL: backend.frontendUrl,
    });
    try {
      await login(mobile, backend.baseUrl, ADMIN);
      const page = await mobile.newPage();

      await page.goto(`/t/${taskId}`);
      const notice = page.getByTestId("provider-wait-notice");
      await expect(notice).toBeVisible({ timeout: 30_000 });
      await expect(notice).toContainText("account needs attention");
      await expect(notice.getByRole("button", { name: "Try now" })).toHaveCount(0);
      const link = notice.getByRole("link", { name: "View held profiles" });
      const linkBox = await link.boundingBox();
      expect(linkBox).not.toBeNull();
      expect(linkBox!.height).toBeGreaterThanOrEqual(44);
      await page.screenshot({ path: testInfo.outputPath("phone-account-hold-notice.png") });
      await link.tap();
      await expect(page).toHaveURL(/\/settings\/agents$/);

      const card = page.getByTestId("held-profiles-card");
      await expect(card).toBeVisible({ timeout: 15_000 });
      await expect(
        page.evaluate(
          () => document.documentElement.scrollWidth <= document.documentElement.clientWidth,
        ),
      ).resolves.toBe(true);

      const first = fixture.heldProfiles[0];
      const second = fixture.heldProfiles[1];
      const releaseButton = card.getByTestId(`release-hold-${first.id}`);
      const releaseBox = await releaseButton.boundingBox();
      expect(releaseBox).not.toBeNull();
      expect(releaseBox!.height).toBeGreaterThanOrEqual(44);
      await releaseButton.tap();
      const dialog = page.getByTestId("release-hold-confirmation");
      await expect(dialog).toBeVisible();
      await dialog.getByRole("button", { name: "Cancel", exact: true }).tap();
      await expect(dialog).toHaveCount(0);
      await page.screenshot({ path: testInfo.outputPath("phone-account-hold-list.png") });

      await releaseButton.tap();
      const released = page.waitForResponse(
        (response) =>
          response.request().method() === "POST" &&
          new URL(response.url()).pathname ===
            `/api/v1/agent-profiles/${first.id}/account-block/release`,
      );
      await dialog.getByRole("button", { name: "Confirm release", exact: true }).tap();
      expect((await released).status()).toBe(200);
      await expect(card.getByTestId(`held-profile-${first.id}`)).toHaveCount(0);
      await expect(card.getByTestId(`held-profile-${second.id}`)).toBeVisible();
      await expect(card.getByText("Released", { exact: true })).toBeVisible();
      await page.screenshot({ path: testInfo.outputPath("phone-account-hold-released.png") });
      expect(
        await page.evaluate(
          () => document.documentElement.scrollWidth <= document.documentElement.clientWidth,
        ),
      ).toBe(true);

      await page.reload();
      await expect(card.getByTestId(`held-profile-${second.id}`)).toBeVisible({
        timeout: 15_000,
      });
      await expect(card.getByTestId(`held-profile-${first.id}`)).toHaveCount(0);
    } finally {
      await mobile.close();
    }
  });
});
