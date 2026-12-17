import { expect } from "@playwright/test";
import path from "node:path";
import { backendFixture as test } from "../../fixtures/backend";
import { login, setupAdmin } from "../../helpers/auth";
import { installFixturePlugin, PLUGIN_ID } from "../../helpers/plugin-fixture";

const ADMIN = {
  email: "plugin-personal-admin@demo.dev",
  password: "adminpass123",
  displayName: "Ada",
};
const MEMBER = {
  email: "plugin-personal-member@demo.dev",
  password: "memberpass123",
  displayName: "Sam",
};

test.describe.serial("personal plugin settings", () => {
  test.beforeAll(async ({ backend }) => {
    await backend.restart({
      KANDEV_FEATURES_AUTH: "true",
      KANDEV_DATABASE_PATH: path.join(backend.tmpDir, "kandev-auth-plugin-personal.db"),
    });
  });

  test.afterAll(async ({ backend }) => {
    await backend.restart();
  });

  test("members see only the personal contribution while administrators see both", async ({
    browser,
    backend,
  }) => {
    const adminContext = await browser.newContext({ baseURL: backend.frontendUrl });
    await setupAdmin(adminContext, backend.baseUrl, ADMIN);
    await login(adminContext, backend.baseUrl, ADMIN);

    const adminPage = await adminContext.newPage();
    await installFixturePlugin(adminPage);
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
    const memberPage = await memberContext.newPage();

    try {
      await adminPage.goto(`/settings/plugins/${PLUGIN_ID}`);
      const adminDetail = adminPage.getByTestId(`plugin-detail-${PLUGIN_ID}`);
      await expect(adminDetail.getByTestId("fixture-personal-settings")).toBeVisible();
      await expect(adminDetail.getByTestId("fixture-admin-settings")).toBeVisible();

      await memberPage.goto(`/settings/plugins/${PLUGIN_ID}`);
      const memberDetail = memberPage.getByTestId(`plugin-detail-${PLUGIN_ID}`);
      await expect(memberDetail.getByTestId("fixture-personal-settings")).toBeVisible();
      await expect(memberDetail.getByTestId("fixture-admin-settings")).toHaveCount(0);
      await expect(memberDetail.getByTestId("plugin-settings-card")).toHaveCount(0);

      const personalSwitch = memberDetail.getByTestId("fixture-personal-enabled");
      await expect(personalSwitch).not.toBeChecked();
      await personalSwitch.click();
      await expect(personalSwitch).toBeChecked();
      await expect
        .poll(async () => {
          const response = await memberContext.request.get(
            `${backend.baseUrl}/api/plugins/${PLUGIN_ID}/user-state/instance/global/fixture-personal`,
          );
          if (!response.ok()) return null;
          return ((await response.json()) as { value?: { enabled?: boolean } }).value?.enabled;
        })
        .toBe(true);

      await memberPage.reload();
      await expect(memberDetail.getByTestId("fixture-personal-enabled")).toBeChecked();

      // A disable removes the personal contribution but leaves the caveat
      // shortcut editor on the host detail page.
      const disable = await adminContext.request.post(
        `${backend.baseUrl}/api/plugins/${PLUGIN_ID}/disable`,
      );
      expect(disable.status(), await disable.text()).toBe(200);
      await memberPage.reload();
      await expect(memberDetail.getByTestId("fixture-personal-settings")).toHaveCount(0);
      await expect(memberDetail.getByTestId("plugin-shortcuts-card")).toBeVisible();
    } finally {
      await memberContext.close();
      await adminContext.close();
    }
  });
});
