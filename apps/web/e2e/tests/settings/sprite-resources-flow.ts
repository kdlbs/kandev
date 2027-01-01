import type { Page } from "@playwright/test";
import { expect } from "../../fixtures/test-base";
import type { ApiClient } from "../../helpers/api-client";
import { waitForHttp } from "../../helpers/causal-waits";
import { assertNoDocumentHorizontalOverflow } from "../../helpers/layout-assertions";
import type { PrAssetCapture } from "../../helpers/pr-asset-capture";

export async function saveSpriteResources(
  page: Page,
  api: ApiClient,
  capture: PrAssetCapture,
  phone: boolean,
) {
  const suffix = phone ? "phone" : "desktop";
  const executor = await api.createExecutor(`E2E resources ${suffix}`, "sprites");
  const secret = await api.createSecret(`e2e-resources-${suffix}`, "fixture-token");
  const profile = await api.createExecutorProfile(executor.id, {
    name: "E2E Sprite resources",
    config: { sprites_version: "2", sprites_max_cpus: "4" },
    prepare_script: "",
    cleanup_script: "",
    env_vars: [{ key: "SPRITES_API_TOKEN", secret_id: secret.id }],
  });
  try {
    await page.route("**/api/v1/sprites/status?*", (route) =>
      route.fulfill({ json: { connected: true, token_configured: true, instance_count: 0 } }),
    );
    await page.route("**/api/v1/sprites/instances?*", (route) => route.fulfill({ json: [] }));
    await page.goto(`/settings/executors/${encodeURIComponent(profile.id)}`);
    const card = page.getByTestId("sprite-resources-card");
    await expect(card.getByRole("combobox", { name: "CPU" })).toHaveText("4 vCPU");
    await expect(card.getByRole("combobox", { name: "Memory" })).toHaveText("Default memory");

    await card.getByRole("combobox", { name: "Memory" }).click();
    await page.getByRole("option", { name: "32 GB" }).click();
    await card.getByRole("combobox", { name: "When idle" }).click();
    await page.getByRole("option", { name: "Suspend" }).click();
    const suspendWarning = card
      .getByRole("status")
      .filter({ hasText: "stop instead of suspending" });
    await expect(suspendWarning).toContainText("stop instead of suspending");
    await card.getByRole("combobox", { name: "Memory" }).click();
    await page.getByRole("option", { name: "16 GB" }).click();
    await expect(suspendWarning).toHaveCount(0);
    await card.getByRole("combobox", { name: "Idle after" }).click();
    await page.getByRole("option", { name: "5 minutes", exact: true }).click();
    await card.getByRole("combobox", { name: "CPU" }).click();
    await page.getByRole("option", { name: "Default CPU" }).click();

    await card.scrollIntoViewIfNeeded();
    await assertNoDocumentHorizontalOverflow(page, `sprite-resources-${suffix}`);
    await capture.screenshot(`sprite-resources-${suffix}`, {
      caption: `Sprite resources on a Sprites profile (${suffix})`,
      locator: card,
    });
    if (phone) {
      const trigger = await card.getByRole("combobox", { name: "Memory" }).boundingBox();
      expect(trigger!.height).toBeGreaterThanOrEqual(44);
    }

    const saved = waitForHttp(page, "PATCH", new RegExp(`/profiles/${profile.id}$`));
    await page
      .getByTestId("settings-floating-save")
      .getByRole("button", { name: "Save changes" })
      .click();
    expect((await saved).ok()).toBe(true);
    const { config } = await api.getExecutorProfile(executor.id, profile.id);
    expect(config).toMatchObject({
      sprites_version: "2",
      sprites_max_ram_gb: "16",
      sprites_auto_idle: "suspend",
      sprites_idle_timeout_ms: "300000",
    });
    expect(config).not.toHaveProperty("sprites_max_cpus");

    await page.reload();
    await expect(card.getByRole("combobox", { name: "Memory" })).toHaveText("16 GB");
    await expect(card.getByRole("combobox", { name: "When idle" })).toHaveText("Suspend");
    await card.getByRole("combobox", { name: "When idle" }).click();
    await page.getByRole("option", { name: "Keep running" }).click();
    await expect(card.getByRole("combobox", { name: "When idle" })).toHaveText("Keep running");
    await expect(card.getByRole("combobox", { name: "Idle after" })).toHaveCount(0);

    await card.getByRole("radio", { name: /^Sprites 1/ }).click();
    await expect(card.getByRole("combobox")).toHaveCount(0);
    await capture.screenshot(`sprites-version-1-${suffix}`, {
      caption: `Sprites 1 has nothing else to set (${suffix})`,
      locator: card,
    });
    const savedVersion1 = waitForHttp(page, "PATCH", new RegExp(`/profiles/${profile.id}$`));
    await page
      .getByTestId("settings-floating-save")
      .getByRole("button", { name: "Save changes" })
      .click();
    expect((await savedVersion1).ok()).toBe(true);
    const version1 = await api.getExecutorProfile(executor.id, profile.id);
    expect(
      Object.keys(version1.config ?? {}).filter((key) => key.startsWith("sprites_max")),
    ).toEqual([]);
    expect(version1.config).not.toHaveProperty("sprites_version");
  } finally {
    await api.deleteExecutorProfile(profile.id).catch(() => undefined);
    await api.deleteSecret(secret.id).catch(() => undefined);
    await api.deleteExecutor(executor.id).catch(() => undefined);
  }
}
