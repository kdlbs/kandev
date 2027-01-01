import { expect, test } from "../../fixtures/test-base";
import { waitForHttp } from "../../helpers/causal-waits";
import { PLUGIN_ID, installFixturePlugin } from "../../helpers/plugin-fixture";

test.afterEach(async ({ apiClient }) => {
  const cleanup = await apiClient.rawRequest("DELETE", `/api/plugins/${PLUGIN_ID}`);
  expect(cleanup.ok || cleanup.status === 404, `Fixture deletion returned ${cleanup.status}`).toBe(
    true,
  );
});

/**
 * The fixture declares a required enum default (`numbers_format`) that is not
 * stored on install. Prompt History hit the same generic form state: setup
 * looked like an unsaved user edit and navigating away opened the discard
 * dialog before the user changed anything.
 */
test("first open offers Save defaults without a draft", async ({ testPage }) => {
  test.setTimeout(120_000);

  await installFixturePlugin(testPage);
  await testPage.goto(`/settings/plugins/${PLUGIN_ID}`);
  const detail = testPage.getByTestId(`plugin-detail-${PLUGIN_ID}`);
  await expect(detail.getByTestId("plugin-save-defaults")).toBeVisible();
  await expect(testPage.getByTestId("settings-floating-save")).toHaveCount(0);
  const config = detail.getByTestId("plugin-settings-card");
  await expect(config.locator('[data-testid^="plugin-config-field-"]').first()).toHaveAttribute(
    "data-testid",
    "plugin-config-field-numbers_format",
  );
  const note = config.getByRole("textbox", { name: "Advanced note" });
  await expect(note).toBeHidden();

  // Visiting another page must not prompt for unsaved changes.
  await testPage.locator('[data-slot="breadcrumb-link"][title="Plugins"]').click();
  await expect(testPage).toHaveURL(/\/settings\/plugins$/);
  await expect(testPage.getByRole("dialog")).toHaveCount(0);

  await testPage.goto(`/settings/plugins/${PLUGIN_ID}`);
  const saved = waitForHttp(testPage, "PATCH", new RegExp(`/api/plugins/${PLUGIN_ID}$`), {
    predicate: (response) => response.ok(),
  });
  await detail
    .getByTestId("plugin-save-defaults")
    .getByRole("button", { name: "Save defaults" })
    .click();
  await saved;

  await expect(detail.getByTestId("plugin-save-defaults")).toHaveCount(0);
  await expect(testPage.getByTestId("settings-floating-save")).toHaveCount(0);

  await testPage.reload();
  await expect(
    detail.getByTestId("plugin-config-field-numbers_format").getByRole("combobox"),
  ).toHaveText("inline");
  await expect(detail.getByTestId("plugin-save-defaults")).toHaveCount(0);
  await expect(testPage.getByTestId("settings-floating-save")).toHaveCount(0);

  const advanced = config.getByTestId("plugin-config-advanced").locator("summary");
  await advanced.press("Enter");
  await note.fill("Keep this draft when collapsed");
  await advanced.press("Enter");
  await expect(note).toBeHidden();
  await expect(testPage.getByTestId("settings-floating-save")).toBeVisible();
  await advanced.press("Enter");
  await expect(note).toHaveValue("Keep this draft when collapsed");
  await advanced.press("Enter");
  const advancedSaved = waitForHttp(testPage, "PATCH", new RegExp(`/api/plugins/${PLUGIN_ID}$`), {
    predicate: (response) => response.ok(),
  });
  await testPage
    .getByTestId("settings-floating-save")
    .getByRole("button", { name: "Save changes" })
    .click();
  await advancedSaved;
  await testPage.reload();
  await advanced.press("Enter");
  await expect(note).toHaveValue("Keep this draft when collapsed");
});
