import type { Locator, Page } from "@playwright/test";
import { expect } from "../../fixtures/test-base";
import type { ApiClient } from "../../helpers/api-client";
import type { PrAssetCapture } from "../../helpers/pr-asset-capture";
import { waitForHttp } from "../../helpers/causal-waits";
import {
  requireCopilotPluginFixture,
  installCopilotPluginProbeRoutes,
} from "../../helpers/copilot-plugin-fixture";
import {
  closeModelConfigSheetIfOpen,
  waitForModelConfigSheetSettled,
} from "../../helpers/model-config-sheet";

export async function verifyFusion(
  page: Page,
  api: ApiClient,
  mobile: boolean,
  capture: PrAssetCapture,
) {
  const fixture = await requireCopilotPluginFixture(api);
  const activate = (target: Locator) => (mobile ? target.tap() : target.click());
  const trigger = page.getByRole("button", { name: "Profile start model settings" });
  const preset = "--model fusion --fusion-tier high --reasoning-effort none";
  const nextProbe = () =>
    waitForHttp(page, "POST", /^\/api\/v1\/agent-models\/copilot-acp\/probe$/, {
      predicate: (response) => response.ok() && response.request().postDataJSON()?.refresh === true,
    });
  let tiers = ["standard", "high", "max"];
  try {
    await installCopilotPluginProbeRoutes(page, fixture, "supported");
    await page.route("**/api/v1/agent-models/copilot-acp/probe", (route) =>
      route.fulfill({
        json: {
          agent_name: "copilot-acp",
          status: "ok",
          models: [
            { id: "auto", name: "Auto" },
            { id: "other", name: "Other" },
            ...Array.from({ length: 18 }, (_, i) => ({ id: `fixture-${i}`, name: `Fixture ${i}` })),
          ],
          modes: [],
          commands: [],
          current_model_id: "auto",
          context_revision: "fusion-fixture",
          copilot_fusion_tiers: tiers,
        },
      }),
    );
    await page.route("**/api/v1/agent-models/copilot-acp/resolve", (route) =>
      route.fulfill({
        json: {
          agent_name: "copilot-acp",
          status: "ok",
          model: route.request().postDataJSON().model,
          context_revision: "fusion-fixture",
          config_options: [],
        },
      }),
    );
    await page.goto(`/settings/agents/copilot-acp/profiles/${fixture.profileId}`);
    await expect(trigger).toBeEnabled();
    const height = await trigger.evaluate((el) => el.getBoundingClientRect().height);
    expect(height).toBe(mobile ? 44 : 28);
    await capture.screenshot("ordinary-model");
    await activate(trigger);
    if (mobile) await waitForModelConfigSheetSettled(page);
    await activate(page.getByRole("option", { name: "Copilot Fusion" }));
    const high = page
      .getByRole("radiogroup", { name: "Fusion tier" })
      .getByText("High", { exact: true });
    await expect(high).toBeVisible();
    await expect(high).toBeInViewport();
    expect(await high.locator("..").evaluate((el) => el.getBoundingClientRect().height)).toBe(
      height,
    );
    let refreshed = nextProbe();
    if (mobile) {
      await activate(high);
    } else {
      const standard = page.getByRole("radio", { name: "Standard" });
      await standard.press("Space");
      await refreshed;
      await expect(standard).toBeChecked();
      await expect(trigger).toBeEnabled();
      await expect(standard).toBeFocused();
      refreshed = nextProbe();
      await page.keyboard.press("ArrowRight");
    }
    await refreshed;
    await expect(page.getByRole("radiogroup", { name: "Fusion tier" })).toHaveAttribute(
      "aria-busy",
      "false",
    );
    await expect(page.getByRole("radio", { name: "High" })).toBeChecked();
    if (!mobile) await expect(page.getByRole("radio", { name: "High" })).toBeFocused();
    await expect(page.getByText("Applies to new sessions.", { exact: false })).toBeInViewport({
      ratio: 1,
    });
    await capture.screenshot("tier-selected");
    if (mobile) await closeModelConfigSheetIfOpen(page);
    else await page.keyboard.press("Escape");
    await expect(trigger).toContainText("Copilot Fusion / High");
    await expect(page.locator("pre code").filter({ hasText: preset }).first()).toBeVisible();
    const save = async () => {
      const saved = waitForHttp(
        page,
        "PATCH",
        new RegExp(`^/api/v1/agent-profiles/${fixture.profileId}$`),
        { predicate: (r) => r.status() === 200 },
      );
      await activate(page.getByRole("button", { name: "Save changes", exact: true }));
      await saved;
      return api.getAgentProfile(fixture.profileId);
    };
    const enabled = await save();
    expect(enabled.model).toBe("auto");
    expect(enabled.cliFlags).toContainEqual(
      expect.objectContaining({ flag: preset, enabled: true }),
    );
    await page.reload();
    await expect(trigger).toBeEnabled();
    await expect(trigger).toContainText("Copilot Fusion / High");
    tiers = ["standard"];
    refreshed = nextProbe();
    await activate(page.getByTestId("profile-refresh-capabilities"));
    await refreshed;
    const remove = page.getByRole("button", { name: "Remove Fusion" });
    await expect(remove).toBeVisible();
    await remove.scrollIntoViewIfNeeded();
    await expect(remove).toBeInViewport({ ratio: 1 });
    const modelBox = await trigger.boundingBox();
    const refreshBox = await page.getByTestId("profile-refresh-capabilities").boundingBox();
    const modeBox = await page
      .getByTestId("profile-mode-field")
      .getByRole("combobox")
      .boundingBox();
    expect(refreshBox!.y).toBeCloseTo(modelBox!.y, 0);
    if (!mobile) expect(modeBox!.y).toBeCloseTo(modelBox!.y, 0);
    expect((await remove.boundingBox())!.y).toBeGreaterThanOrEqual(modeBox!.y + modeBox!.height);
    await capture.screenshot("tier-unavailable");
    await activate(remove);
    await expect(trigger).toContainText("Auto");
    expect((await save()).cliFlags).not.toContainEqual(expect.objectContaining({ flag: preset }));
    expect(
      await page.evaluate(() => document.documentElement.scrollWidth <= window.innerWidth),
    ).toBe(true);
  } finally {
    await fixture.dispose();
  }
}
