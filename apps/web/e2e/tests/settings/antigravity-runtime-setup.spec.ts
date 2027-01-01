import { test, expect } from "../../fixtures/test-base";
import { openAgentRuntimeDetails } from "../../helpers/agents-settings-menus";
import { waitForHttp } from "../../helpers/causal-waits";
import {
  exerciseInstallCatalog,
  installAntigravityRuntimeFixture,
} from "./antigravity-runtime-setup-helpers";

test.describe("Antigravity runtime setup on desktop", () => {
  test("uses CLI sign-in and refreshes its model catalog", async ({ testPage }) => {
    const fixture = await installAntigravityRuntimeFixture(testPage, "cli");
    await testPage.goto("/settings/agents");

    const card = testPage.getByTestId("agent-group-antigravity-acp");
    const details = testPage.getByRole("dialog", { name: "Antigravity runtime details" });
    await openAgentRuntimeDetails(testPage, "antigravity-acp");
    await expect(details.getByTestId("antigravity-runtime-label")).toContainText("Antigravity CLI");
    await testPage.keyboard.press("Escape");
    await expect(details).toBeHidden();
    const authAction = card.getByTestId("host-setup-sign-in-antigravity-acp");
    const loginStarted = waitForHttp(
      testPage,
      "POST",
      /\/api\/v1\/agent-login\/agents\/antigravity-acp\/start$/,
    );
    await authAction.click();
    await loginStarted;

    await expect(testPage.getByRole("dialog")).toBeVisible();
    await expect(testPage.getByTestId("agent-login-command")).toContainText(
      "/opt/antigravity cli/agy acp --login",
    );
    expect(fixture.loginVariant()).toBe("antigravity-cli");

    const modelRefresh = waitForHttp(testPage, "GET", /\/api\/v1\/agent-models\/antigravity-acp$/);
    const readinessRefresh = waitForHttp(testPage, "GET", /\/api\/v1\/agents\/available$/);
    await testPage.getByTestId("agent-login-done").click();
    const [modelRefreshResponse] = await Promise.all([modelRefresh, readinessRefresh]);
    expect(new URL(modelRefreshResponse.url()).searchParams.get("refresh")).toBe("true");

    await expect(card.getByTestId("host-setup-sign-in-antigravity-acp")).toHaveCount(0);
    await openAgentRuntimeDetails(testPage, "antigravity-acp");
    await expect(details.getByTestId("antigravity-runtime-label")).toContainText("Antigravity CLI");
    expect(fixture.modelRefreshes()).toBe(1);
  });

  test("installs the CLI and recovers after retry", async ({ testPage, prCapture }) => {
    await exerciseInstallCatalog(testPage, async (state) => {
      await prCapture.screenshot("catalog-desktop-" + state);
    });
  });
});
