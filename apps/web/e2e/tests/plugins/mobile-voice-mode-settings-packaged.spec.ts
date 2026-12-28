import path from "node:path";
import { expect, test } from "../../fixtures/test-base";

const PLUGIN_ID = "kandev-plugin-voice";
const packagePath = process.env.KANDEV_E2E_VOICE_PACKAGE?.trim();

test.skip(!packagePath, "requires KANDEV_E2E_VOICE_PACKAGE from the attached Voice repository");

test("packaged Voice settings keep the phone hierarchy and touch targets", async ({ testPage }) => {
  test.setTimeout(180_000);
  if (!packagePath) throw new Error("Voice package path is required");

  await testPage.context().grantPermissions(["microphone"]);
  await testPage.addInitScript(() => {
    class SampleRecognition {
      onresult?: (event: unknown) => void;
      onend?: () => void;
      start() {
        this.onresult?.({
          resultIndex: 0,
          results: [{ isFinal: true, 0: { transcript: "Sample voice draft" } }],
        });
      }
      stop() {
        this.onend?.();
      }
      abort() {}
    }
    Object.assign(window, { SpeechRecognition: SampleRecognition });
  });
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

  const check = personal.getByTestId("dictation-check");
  const testButton = check.getByRole("button", { name: "Test dictation" });
  await expect(testButton).toBeVisible();
  expect((await testButton.boundingBox())?.height).toBeGreaterThanOrEqual(44);
  await testButton.tap();
  await check.getByRole("button", { name: "Stop & check" }).tap();
  await expect(check).toContainText("Sample voice draft");

  const recording = personal.getByText("Recording and shortcuts", { exact: true });
  expect((await recording.boundingBox())?.height).toBeGreaterThanOrEqual(44);
  await recording.tap();
  const shortcutLink = personal.getByTestId("voice-plugin-shortcut-link");
  expect((await shortcutLink.boundingBox())?.height).toBeGreaterThanOrEqual(44);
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
        '[data-testid="dictation-check"]',
      ].join(","),
    )
    .evaluateAll((elements) => elements.map((element) => element.getAttribute("data-testid")));
  expect(order).toEqual([
    "voice-plugin-enabled-row",
    "voice-plugin-section-dictation",
    "dictation-check",
    "voice-plugin-section-voice-conversations",
  ]);

  const touchMode = personal.getByTestId("voice-plugin-touch-mode");
  await expect(touchMode).toContainText("Tap to start or stop recording");
  await personal.getByText("Voice conversations", { exact: true }).tap();
  await expect(personal.getByTestId("voice-plugin-realtime-model")).toBeVisible();
  const openAI = personal.getByTestId("voice-plugin-section-voice-conversations");
  const shared = openAI.locator("#plugin-config-openai_api_key");
  await expect(shared).toBeVisible();
  await expect(shared).toHaveAttribute("type", "password");
  await expect(detail.getByTestId("plugin-settings-card")).toHaveCount(0);
  await expect(openAI.getByRole("link", { name: "Create an API key on OpenAI" })).toHaveAttribute(
    "href",
    "https://platform.openai.com/api-keys",
  );
  const endpoint = openAI.locator("#plugin-config-openai_base_url");
  await expect(endpoint).toBeHidden();
  await openAI.getByTestId("plugin-config-advanced").locator("summary").tap();
  await expect(endpoint).toBeVisible();
  await shared.fill("test-only-placeholder");
  await expect(openAI.getByRole("status").filter({ hasText: "Save your changes" })).toBeVisible();
  await shared.clear();
  await expect(personal.getByTestId("voice-plugin-engine")).toBeVisible();

  expect(await testPage.evaluate(() => document.documentElement.scrollWidth)).toBeLessThanOrEqual(
    await testPage.evaluate(() => document.documentElement.clientWidth),
  );
});
