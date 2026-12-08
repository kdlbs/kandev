import path from "node:path";
import { expect, test } from "../../fixtures/test-base";

const PLUGIN_ID = "kandev-plugin-voice";
const packagePath = process.env.KANDEV_E2E_VOICE_PACKAGE?.trim();

test.skip(!packagePath, "requires KANDEV_E2E_VOICE_PACKAGE from the attached Voice repository");

test("packaged Voice settings keep the phone hierarchy and touch targets", async ({ testPage }) => {
  test.setTimeout(180_000);
  if (!packagePath) throw new Error("Voice package path is required");

  await testPage.goto("/settings/plugins");
  await testPage.getByTestId("install-plugin-trigger").tap();
  await testPage.getByTestId("install-plugin-tab-upload").tap();
  await testPage.getByTestId("install-plugin-file-input").setInputFiles(path.resolve(packagePath));
  await testPage.getByTestId("install-plugin-upload-submit").tap();
  await expect(testPage.getByTestId(`plugin-row-${PLUGIN_ID}`)).toBeVisible({ timeout: 30_000 });

  let blockedStylesheet = false;
  await testPage.route("**/plugin.css", async (route) => {
    blockedStylesheet = true;
    await route.abort();
  });

  await testPage.goto(`/settings/plugins/${PLUGIN_ID}`);
  const detail = testPage.getByTestId(`plugin-detail-${PLUGIN_ID}`);
  const personal = detail.getByTestId("voice-plugin-settings");
  await expect(personal).toBeVisible({ timeout: 30_000 });
  await expect.poll(() => blockedStylesheet).toBe(true);

  const enableRow = personal.getByTestId("voice-plugin-enabled-row");
  const touchTarget = enableRow.locator('[data-settings-touch-target="true"]');
  expect((await touchTarget.boundingBox())?.height).toBeGreaterThanOrEqual(44);

  const shortcutLink = personal.getByTestId("voice-plugin-shortcut-link");
  expect((await shortcutLink.boundingBox())?.height).toBeGreaterThanOrEqual(44);
  const advanced = personal.getByTestId("voice-plugin-advanced");
  expect((await advanced.locator("summary").boundingBox())?.height).toBeGreaterThanOrEqual(44);
  const enableBox = await enableRow.boundingBox();
  const dictationBox = await personal.getByTestId("voice-plugin-section-dictation").boundingBox();
  if (!enableBox || !dictationBox) throw new Error("Voice settings group has no layout box");
  expect(dictationBox.y - (enableBox.y + enableBox.height)).toBeGreaterThanOrEqual(12);

  const order = await personal
    .locator(
      [
        '[data-testid="voice-plugin-enabled-row"]',
        '[data-testid="voice-plugin-section-dictation"]',
        '[data-testid="voice-plugin-section-voice-conversations"]',
        '[data-testid="voice-plugin-advanced"]',
      ].join(","),
    )
    .evaluateAll((elements) => elements.map((element) => element.getAttribute("data-testid")));
  expect(order).toEqual([
    "voice-plugin-enabled-row",
    "voice-plugin-section-dictation",
    "voice-plugin-section-voice-conversations",
    "voice-plugin-advanced",
  ]);

  const touchMode = personal.getByTestId("voice-plugin-touch-mode");
  await expect(touchMode).toContainText("Tap to start or stop recording");
  await advanced.locator("summary").tap();
  await expect(advanced).toHaveAttribute("open", "");
  await expect(personal.getByTestId("voice-plugin-engine")).toBeVisible();

  expect(await testPage.evaluate(() => document.documentElement.scrollWidth)).toBeLessThanOrEqual(
    await testPage.evaluate(() => document.documentElement.clientWidth),
  );
});
