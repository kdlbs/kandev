/**
 * E2E: a plugin row opens its settings page from a phone.
 *
 * The row used to carry its link on the plugin name alone, styled like the
 * headings around it and underlined only on hover, so a touch device got no
 * affordance at all. The whole card is the target now, with a chevron. This is
 * the phone half of that: `e2e/playwright.config.ts` routes only
 * `mobile-*.spec.ts` at the Pixel 5 project, so the desktop coverage in
 * plugins.spec.ts cannot catch phone wrapping, stacking, or hit-target
 * regressions in the row.
 *
 * One test rather than several: installing the fixture plugin is the expensive
 * part of the setup and every assertion here is about the same rendered row.
 */
import { expect, test } from "../../fixtures/test-base";
import { waitForHttp } from "../../helpers/causal-waits";
import { PLUGIN_ID, installFixturePlugin } from "../../helpers/plugin-fixture";
import { expectContentSizedBottomConfirmation } from "../../helpers/mobile-confirmations";

test("mobile plugin row: whole card opens settings, controls still act", async ({
  testPage,
  apiClient,
  seedData,
}, testInfo) => {
  test.setTimeout(180_000);

  const baselineSettings = await apiClient.getUserSettings();
  const baselineShortcuts = baselineSettings.settings.keyboard_shortcuts ?? {};

  try {
    await installFixturePlugin(testPage);
    const pluginRow = testPage.getByTestId(`plugin-row-${PLUGIN_ID}`);
    await expect(pluginRow).toBeVisible({ timeout: 30_000 });
    await expect(pluginRow.getByTestId("plugin-unsigned-badge")).toHaveCount(0);
    await expect(pluginRow).toHaveCSS("padding-inline-start", "12px");
    await expect(pluginRow).toHaveCSS("padding-inline-end", "12px");
    expect(await pluginRow.evaluate((row) => row.scrollWidth <= row.clientWidth)).toBe(true);
    expect(await testPage.evaluate(() => document.documentElement.scrollWidth)).toBeLessThanOrEqual(
      await testPage.evaluate(() => document.documentElement.clientWidth),
    );
    const phoneRowCapture = testInfo.outputPath("plugin-row-phone.png");
    await pluginRow.screenshot({ path: phoneRowCapture });
    await testInfo.attach("plugin-row-phone", { path: phoneRowCapture, contentType: "image/png" });

    // The fixture declares a required default nobody has saved, so the row
    // advertises the page it wants opened. It has to survive the phone's badge
    // wrapping, not just fit on a desktop title row.
    await expect(pluginRow.getByTestId(`plugin-setup-required-${PLUGIN_ID}`)).toBeVisible({
      timeout: 15_000,
    });

    // The overlay link is the whole affordance on touch, where nothing hovers,
    // so it has to actually cover the card. It is inset by the row's 1px border,
    // hence the 2px slack; a `space-y-*` margin landing on it once cost the
    // bottom strip of the card.
    const linkBox = await pluginRow.getByTestId(`plugin-row-link-${PLUGIN_ID}`).boundingBox();
    const rowBox = await pluginRow.boundingBox();
    if (!linkBox || !rowBox) throw new Error("plugin row or its overlay link has no layout box");
    expect(linkBox.width).toBeGreaterThanOrEqual(rowBox.width - 2);
    expect(linkBox.height).toBeGreaterThanOrEqual(rowBox.height - 2);

    // Cancel the phone sheet before exercising the row controls and detail page.
    const rowUninstall = pluginRow.getByRole("button", { name: "Uninstall" });
    expect((await rowUninstall.boundingBox())?.height).toBeGreaterThanOrEqual(44);
    await rowUninstall.tap();
    const rowConfirmation = testPage.getByRole("dialog", { name: "Uninstall plugin", exact: true });
    await expect(rowConfirmation).toBeVisible();
    await expect(rowConfirmation).toHaveAttribute("data-slot", "drawer-content");
    await expect(testPage.getByTestId("plugin-uninstall-inline-confirmation")).toHaveCount(0);
    await expectContentSizedBottomConfirmation(
      rowConfirmation,
      rowConfirmation.getByTestId("mobile-action-confirmation"),
    );
    expect(
      (await rowConfirmation.getByTestId("plugin-uninstall-confirm").boundingBox())?.height,
    ).toBeGreaterThanOrEqual(48);
    await rowConfirmation.getByRole("button", { name: "Cancel" }).tap();
    await expect(rowConfirmation).toHaveCount(0);
    await expect(rowUninstall).toBeFocused();

    await pluginRow.getByTestId(`plugin-settings-link-${PLUGIN_ID}`).tap();
    const connection = testPage.getByRole("link", { name: "Open workspace connection" });
    await expect(connection).toBeVisible();
    expect((await connection.boundingBox())?.height).toBeGreaterThanOrEqual(44);
    await connection.tap();
    await expect(testPage).toHaveURL(
      new RegExp(`/settings/workspaces/${seedData.workspaceId}/integrations/e2e-integration$`),
    );
    await expect(testPage.getByTestId("fixture-integration-workspace")).toHaveText(
      seedData.workspaceId,
    );
    await testPage.goto("/settings/plugins");

    // Every control sits above the overlay. If one slipped below it the tap would
    // navigate instead of acting, and on a phone there is no hover state to
    // reveal which is which.
    const disable = pluginRow.getByRole("button", { name: "Disable" });
    expect((await disable.boundingBox())?.height).toBeGreaterThanOrEqual(44);
    await disable.tap();
    await expect(pluginRow.getByText("Disabled", { exact: true })).toBeVisible({ timeout: 15_000 });
    await expect(testPage).toHaveURL(/\/settings\/plugins$/);

    // Tapping the card body rather than the name is the whole point of the
    // change; keep clear of the row's own controls.
    await pluginRow.tap({ position: { x: 12, y: 12 } });
    await expect(testPage).toHaveURL(new RegExp(`/settings/plugins/${PLUGIN_ID}$`));
    const detail = testPage.getByTestId(`plugin-detail-${PLUGIN_ID}`);
    await expect(detail).toBeVisible();
    const detailHeader = detail.locator("h2").locator("xpath=..");
    await expect(detailHeader.getByText("unsigned", { exact: true })).toHaveCount(0);
    await expect(connection).toHaveCount(0);
    await testPage.getByTestId("plugin-details").locator("summary").tap();
    const manifest = testPage.getByTestId("plugin-manifest-card");
    await expect(manifest).toBeVisible();
    await expect(manifest.getByText("Signed", { exact: true })).toHaveCount(0);
    await expect(manifest.getByText("Declared author", { exact: true })).toBeVisible();
    await expect(
      testPage.getByText(
        "Remote environments can keep running after you disable this plugin. Re-enable it and clean up its task environments before uninstalling.",
        { exact: true },
      ),
    ).toBeHidden({ timeout: 10_000 });
    const phoneHeaderCapture = testInfo.outputPath("plugin-detail-header-phone.png");
    await detail.locator("h2").locator("xpath=..").screenshot({ path: phoneHeaderCapture });
    await testInfo.attach("plugin-detail-header-phone", {
      path: phoneHeaderCapture,
      contentType: "image/png",
    });
    const phoneManifestCapture = testInfo.outputPath("plugin-manifest-phone.png");
    await manifest.screenshot({ path: phoneManifestCapture });
    await testInfo.attach("plugin-manifest-phone", {
      path: phoneManifestCapture,
      contentType: "image/png",
    });

    // Disabled plugins retain editable declarations, but their handlers only run when active.
    const shortcutCard = detail.getByTestId("plugin-shortcuts-card");
    await expect(shortcutCard).toBeVisible();
    const shortcutRecorder = shortcutCard.getByTestId(
      `shortcut-recorder-plugin:${PLUGIN_ID}:open-demo`,
    );
    const recorderBox = await shortcutRecorder.boundingBox();
    expect(recorderBox?.height).toBeGreaterThanOrEqual(44);
    const settingsPanel = testPage.locator('[data-testid="settings-scroll-container"]:visible');
    const scrollState = await settingsPanel.evaluate((element) => ({
      overflowY: getComputedStyle(element).overflowY,
      scrollHeight: element.scrollHeight,
      clientHeight: element.clientHeight,
    }));
    expect(scrollState.overflowY).toMatch(/auto|scroll/);
    expect(scrollState.scrollHeight).toBeGreaterThanOrEqual(scrollState.clientHeight);
    expect(await testPage.evaluate(() => document.documentElement.scrollWidth)).toBeLessThanOrEqual(
      await testPage.evaluate(() => document.documentElement.clientWidth),
    );

    await shortcutRecorder.tap();
    await testPage.keyboard.press("Control+Alt+p");
    await expect(shortcutRecorder).toHaveText("Ctrl+Alt+P");
    const reset = shortcutCard.getByRole("button", { name: "Reset to default" });
    expect((await reset.boundingBox())?.height).toBeGreaterThanOrEqual(44);
    const settingsSaved = waitForHttp(testPage, "PATCH", /^\/api\/v1\/user\/settings$/, {
      predicate: (response) => response.ok(),
    });
    await testPage
      .getByTestId("settings-floating-save")
      .getByRole("button", {
        name: "Save changes",
      })
      .tap();
    await settingsSaved;
    await testPage.reload();
    await expect(
      testPage
        .getByTestId("plugin-shortcuts-card")
        .getByTestId(`shortcut-recorder-plugin:${PLUGIN_ID}:open-demo`),
    ).toHaveText("Ctrl+Alt+P");
    expect(await testPage.evaluate(() => document.documentElement.scrollWidth)).toBeLessThanOrEqual(
      await testPage.evaluate(() => document.documentElement.clientWidth),
    );

    // The detail danger zone uses the same phone sheet and 48px action minimum.
    const detailUninstall = detail.getByRole("button", { name: "Uninstall" });
    expect((await detailUninstall.boundingBox())?.height).toBeGreaterThanOrEqual(44);
    await detailUninstall.tap();
    const detailConfirmation = testPage.getByRole("dialog", {
      name: "Uninstall plugin",
      exact: true,
    });
    await expect(detailConfirmation).toBeVisible();
    await expect(detailConfirmation).toHaveAttribute("data-slot", "drawer-content");
    await expectContentSizedBottomConfirmation(
      detailConfirmation,
      detailConfirmation.getByTestId("mobile-action-confirmation"),
    );
    expect(
      (await detailConfirmation.getByTestId("plugin-uninstall-confirm").boundingBox())?.height,
    ).toBeGreaterThanOrEqual(48);
    await detailConfirmation.getByTestId("plugin-uninstall-confirm").tap();
    await expect(testPage).toHaveURL(/\/settings\/plugins$/);
    await expect(testPage.getByTestId(`plugin-row-${PLUGIN_ID}`)).toHaveCount(0);
  } finally {
    await apiClient.saveUserSettings({ keyboard_shortcuts: baselineShortcuts });
  }
});
