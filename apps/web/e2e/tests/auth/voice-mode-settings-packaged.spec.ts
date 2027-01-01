import { expect } from "@playwright/test";
import path from "node:path";
import { backendFixture as test } from "../../fixtures/backend";
import { login, setupAdmin } from "../../helpers/auth";

const PLUGIN_ID = "kandev-plugin-voice";
const BINDING_ID = "toggle-dictation";
const packagePath = process.env.KANDEV_E2E_VOICE_PACKAGE?.trim();
const ADMIN = { email: "voice-admin@demo.dev", password: "adminpass123", displayName: "Ada" };
const MEMBER = { email: "voice-member@demo.dev", password: "memberpass123", displayName: "Sam" };

test.skip(!packagePath, "requires KANDEV_E2E_VOICE_PACKAGE from the attached Voice repository");

async function installVoice(page: import("@playwright/test").Page): Promise<void> {
  if (!packagePath) throw new Error("Voice package path is required");
  await page.goto("/settings/plugins");
  await page.getByTestId("install-plugin-trigger").click();
  await page.getByTestId("install-plugin-tab-upload").click();
  await page.getByTestId("install-plugin-file-input").setInputFiles(path.resolve(packagePath));
  await page.getByTestId("install-plugin-upload-submit").click();
  await expect(page.getByTestId(`plugin-row-${PLUGIN_ID}`)).toBeVisible({ timeout: 30_000 });
  await expect(
    page.getByTestId(`plugin-row-${PLUGIN_ID}`).getByText("Active", { exact: true }),
  ).toBeVisible({ timeout: 30_000 });
}

test.describe.serial("packaged Voice Mode settings", () => {
  test.beforeAll(async ({ backend }) => {
    await backend.restart({
      KANDEV_FEATURES_AUTH: "true",
      KANDEV_DATABASE_PATH: path.join(backend.tmpDir, "kandev-auth-voice-mode.db"),
    });
  });

  test.afterAll(async ({ backend }) => {
    await backend.restart();
  });

  test("a member saves personal Voice Mode preferences and finds the dictation shortcut", async ({
    browser,
    backend,
  }) => {
    test.setTimeout(180_000);
    const adminContext = await browser.newContext({ baseURL: backend.frontendUrl });
    await setupAdmin(adminContext, backend.baseUrl, ADMIN);
    await login(adminContext, backend.baseUrl, ADMIN);
    const adminPage = await adminContext.newPage();
    await installVoice(adminPage);

    const createMember = await adminContext.request.post(`${backend.baseUrl}/api/v1/users`, {
      data: {
        email: MEMBER.email,
        password: MEMBER.password,
        display_name: MEMBER.displayName,
        role: "member",
      },
    });
    expect(createMember.status(), await createMember.text()).toBe(201);

    const memberContext = await browser.newContext({ baseURL: backend.frontendUrl });
    await login(memberContext, backend.baseUrl, MEMBER);
    const page = await memberContext.newPage();

    try {
      await page.goto(`/settings/plugins/${PLUGIN_ID}`);
      const detail = page.getByTestId(`plugin-detail-${PLUGIN_ID}`);
      const personal = detail.getByTestId("voice-plugin-settings");
      await expect(personal).toBeVisible({ timeout: 30_000 });
      await expect(personal.getByTestId("voice-plugin-section-dictation")).toBeVisible();
      await expect(personal.getByTestId("voice-plugin-section-voice-conversations")).toBeVisible();
      await expect(detail.getByTestId("plugin-settings-card")).toHaveCount(0);

      const enabled = personal.getByTestId("voice-plugin-enabled");
      await expect(enabled).toBeChecked();
      await enabled.click();
      await expect
        .poll(async () => {
          const response = await memberContext.request.get(
            `${backend.baseUrl}/api/plugins/${PLUGIN_ID}/user-state/instance/global/voice-mode`,
          );
          if (!response.ok()) return null;
          return ((await response.json()) as { value?: { enabled?: boolean } }).value?.enabled;
        })
        .toBe(false);
      await enabled.click();
      await expect
        .poll(async () => {
          const response = await memberContext.request.get(
            `${backend.baseUrl}/api/plugins/${PLUGIN_ID}/user-state/instance/global/voice-mode`,
          );
          if (!response.ok()) return null;
          return ((await response.json()) as { value?: { enabled?: boolean } }).value?.enabled;
        })
        .toBe(true);
      await page.reload();
      await expect(detail.getByTestId("voice-plugin-enabled")).toBeChecked();

      const shortcutLink = personal.getByTestId("voice-plugin-shortcut-link");
      await expect(shortcutLink).toHaveAttribute("href", new RegExp(BINDING_ID));
      const shortcutTarget = page.locator(
        `[data-settings-target="plugin-shortcut:${PLUGIN_ID}:${BINDING_ID}"]`,
      );
      await shortcutLink.click();
      await expect(page).toHaveURL(
        new RegExp(
          `/settings/plugins/${PLUGIN_ID}#plugin-shortcut%3A${PLUGIN_ID}%3A${BINDING_ID}$`,
        ),
      );
      await expect(shortcutTarget).toHaveAttribute("data-settings-target-highlight", "true");
      await expect(shortcutTarget).not.toHaveAttribute("data-settings-target-highlight", "true", {
        timeout: 5_000,
      });
      await shortcutLink.click();
      await expect(shortcutTarget).toHaveAttribute("data-settings-target-highlight", "true");

      const sidebar = page.getByTestId("app-sidebar-settings-mode");
      const search = sidebar.getByRole("searchbox", { name: "Search settings" });
      await search.fill("dictation");
      const shortcutResult = sidebar
        .getByTestId("settings-search-results")
        .getByRole("link")
        .filter({ hasText: "Start or stop dictation in the focused composer" });
      await expect(shortcutResult).toBeVisible();
      await shortcutResult.click();
      await expect(page).toHaveURL(
        new RegExp(
          `/settings/plugins/${PLUGIN_ID}#plugin-shortcut%3A${PLUGIN_ID}%3A${BINDING_ID}$`,
        ),
      );
      await expect(
        page.locator(`[data-settings-target="plugin-shortcut:${PLUGIN_ID}:${BINDING_ID}"]`),
      ).toHaveAttribute("data-settings-target-highlight", "true");
    } finally {
      await memberContext.close();
      await adminContext.close();
    }
  });
});
