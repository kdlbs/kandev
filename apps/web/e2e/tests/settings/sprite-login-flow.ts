import { watchWs } from "../../helpers/causal-waits";
import { expect, test } from "../../fixtures/test-base";
import { assertNoDocumentHorizontalOverflow } from "../../helpers/layout-assertions";

export function spriteLoginFlow(phone: boolean) {
  test("explicit Sprite GitHub account persists and can be removed", async ({
    testPage: page,
    apiClient: api,
  }) => {
    const secret = await api.createSecret("sprite-" + crypto.randomUUID(), "test-only");
    const executor = "exec-sprites";
    const profile = await api.createExecutorProfile(executor, {
      name: "Sprite " + crypto.randomUUID().slice(-6),
      env_vars: [{ key: "SPRITES_API_TOKEN", secret_id: secret.id }],
      config: {
        remote_credentials: '["gh_cli_token"]',
        git_user_name: "Fixture",
        git_user_email: "fixture@example.org",
      },
    });
    try {
      let fail = true;
      await page.route("**/api/v1/github/auth/gh-cli/accounts**", (route) =>
        route.fulfill({
          json: {
            accounts: fail
              ? []
              : ["alex", "sam"].map((login) => ({ login, host: "github.com", state: "success" })),
          },
        }),
      );
      await page.route("**/api/v1/sprites/**", (route) =>
        route.fulfill({
          json: route.request().url().includes("instances")
            ? []
            : { connected: true, token_configured: true },
        }),
      );
      watchWs(page);
      await page.goto("/settings/executors/" + profile.id);
      const credentialsTab = page.getByRole("tab", { name: "Credentials" });
      if (phone) await credentialsTab.tap();
      else await credentialsTab.click();
      const row = page.getByTestId("sprite-host-login");
      const title = "Host GitHub CLI account";
      const capture = async (state: string) => {
        await assertNoDocumentHorizontalOverflow(page, state);
        await page.screenshot({
          path: test.info().outputPath(state + ".png"),
          animations: "disabled",
        });
      };
      await expect(row.getByText(/method is retired/)).toBeVisible();
      await row.scrollIntoViewIfNeeded();
      await capture("retired");
      const retry = row.getByRole("button", { name: "Retry" });
      await expect(retry).toBeVisible();
      await capture("error");
      fail = false;
      const accountsResponse = page.waitForResponse((response) =>
        new URL(response.url()).pathname.endsWith("/github/auth/gh-cli/accounts"),
      );
      await retry.click();
      expect((await accountsResponse).ok()).toBe(true);
      const choose = async (name: string) => {
        if (phone) {
          await row.getByRole("button", { name: title }).tap();
          await expect(page.getByRole("dialog")).toBeVisible();
          await capture("drawer");
          await page.getByRole("dialog").getByRole("button", { name, exact: true }).tap();
        } else {
          await row.getByRole("combobox", { name: title }).click();
          await page.getByRole("option", { name, exact: true }).click();
        }
      };
      const bar = page.getByTestId("settings-floating-save");
      const save = async () => {
        const profileResponse = page.waitForResponse(
          (response) =>
            response.request().method() === "PATCH" &&
            new URL(response.url()).pathname ===
              `/api/v1/executors/${executor}/profiles/${profile.id}`,
        );
        await bar.getByRole("button", { name: "Save changes" }).click();
        expect((await profileResponse).ok()).toBe(true);
        await expect(
          page.getByTestId("toast-message").getByText("Profile saved", { exact: true }),
        ).toBeVisible();
        return (await api.getExecutorProfile(executor, profile.id)).config;
      };
      await choose("sam");
      await bar.getByRole("button", { name: /Discard|Cancel|Reset/ }).click();
      await expect(row.getByText(/method is retired/)).toBeVisible();
      await choose("alex");
      await expect(row.getByText(/all permissions/)).toBeVisible();
      await expect(page.getByRole("button", { name: /^GitHub CLI.*Not Configured/i })).toHaveCount(
        0,
      );
      await capture("selected");
      const saved = await save();
      expect(saved?.sprites_github_login).toBe("alex");
      expect(saved?.remote_credentials ?? "").not.toContain("gh_cli_token");
      expect(saved?.git_user_name).toBe("Fixture");
      await page.reload();
      await expect(row.getByText(/all permissions/)).toContainText("alex");
      await choose("Disabled");
      expect((await save())?.sprites_github_login).toBeUndefined();
      await page.reload();
      await expect(row.getByText("Disabled", { exact: true })).toBeVisible();
      await row.scrollIntoViewIfNeeded();
      await capture("off");
    } finally {
      await api.deleteExecutorProfile(profile.id);
      await api.deleteSecret(secret.id);
    }
  });
}
