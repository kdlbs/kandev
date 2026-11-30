import { expect, test } from "../../fixtures/test-base";
import {
  installFixturePlugin,
  PLUGIN_ID,
  uninstallFixturePlugin,
} from "../../helpers/plugin-fixture";

// @covers AC-PLUGINS-REPOSITORY-TASK-CREATION-002.3, AC-PLUGINS-REPOSITORY-TASK-CREATION-002.4
test("phone plugin transport toggle keeps a 44px target without overflow", async ({
  testPage,
  apiClient,
}) => {
  try {
    await installFixturePlugin(testPage);
    await testPage.goto(`/settings/plugins/${PLUGIN_ID}`);

    const toggle = testPage.getByTestId("plugin-allow-insecure-http");
    await expect(testPage.getByTestId("plugin-repository-transport-card")).toBeVisible();
    await expect(toggle).toHaveAttribute("aria-checked", "false");
    await expect(testPage.getByTestId("plugin-insecure-http-warning")).toContainText(
      "cleartext over HTTP",
    );

    const touchTarget = testPage.locator(
      'label[data-settings-touch-target="true"]:has([data-testid="plugin-allow-insecure-http"])',
    );
    const box = await touchTarget.boundingBox();
    expect(box?.height ?? 0).toBeGreaterThanOrEqual(44);
    expect(box?.width ?? 0).toBeGreaterThanOrEqual(44);

    const overflow = await testPage.evaluate(
      () => document.documentElement.scrollWidth - document.documentElement.clientWidth,
    );
    expect(overflow).toBeLessThanOrEqual(0);

    await toggle.tap();
    await expect(toggle).toHaveAttribute("aria-checked", "true");
    await testPage.reload();
    await expect(testPage.getByTestId("plugin-allow-insecure-http")).toHaveAttribute(
      "aria-checked",
      "true",
    );
    await testPage.getByTestId("plugin-allow-insecure-http").tap();
    await expect(testPage.getByTestId("plugin-allow-insecure-http")).toHaveAttribute(
      "aria-checked",
      "false",
    );
  } finally {
    await uninstallFixturePlugin(apiClient);
  }
});
