import { expect, test } from "../../fixtures/test-base";
import { dwell, waitForHttp } from "../../helpers/causal-waits";
import {
  activeSetupSnapshot,
  captureExecutorLayout,
  createSpritesProfile,
  failedSetupSnapshot,
  routeSprites,
} from "../../helpers/profile-layout";
import { assertNoDocumentHorizontalOverflow } from "../../helpers/layout-assertions";

const PROFILE_PATCH = /^\/api\/v1\/executors\/[^/]+\/profiles\/[^/]+$/;

test("phone tabs keep drafts and open invalid fields, scripts and configured agents", async ({
  testPage,
  apiClient,
}) => {
  test.setTimeout(180_000);
  await testPage.setViewportSize({ width: 390, height: 844 });
  const fixture = await createSpritesProfile(apiClient, "E2E Profile Tabs Phone");
  let setupSnapshot: Record<string, unknown> = failedSetupSnapshot(fixture.profileId);
  try {
    await routeSprites(testPage);
    await testPage.route(
      `**/api/v1/executor-profiles/${fixture.profileId}/environment-setup`,
      (route) => route.fulfill({ json: setupSnapshot }),
    );
    await testPage.goto(`/settings/executors/${fixture.profileId}?tab=general`);
    const tabs = testPage.getByRole("tablist", { name: "Profile settings" });
    await expect(tabs).toBeVisible();
    await expect(testPage.getByTestId("sprites-api-key-card")).toHaveCount(1);
    const tabBounds = await testPage.getByRole("tab", { name: "General" }).boundingBox();
    expect(tabBounds?.height).toBeGreaterThanOrEqual(44);
    await assertNoDocumentHorizontalOverflow(testPage, "phone profile tabs");
    await captureExecutorLayout(testPage, "order-08-general-phone.png", false);

    await testPage.locator("#profile-name").fill("Phone saved profile draft");
    await testPage.getByRole("tab", { name: "Environment" }).tap();
    await expect(testPage.getByTestId("environment-setup-run-launch-error")).toContainText(
      "Prepare script failed.",
    );
    await expect(testPage.getByTestId("env-var-row-0")).toHaveCount(0);
    await expect(
      testPage.getByTestId("env-vars-managed-note").getByRole("link", { name: "General" }),
    ).toHaveAttribute(
      "href",
      new RegExp(`#setting-executor-profile-${fixture.profileId}-sprites-api-key$`),
    );
    await testPage.getByTestId("env-var-open-add").tap();
    await testPage.getByTestId("env-var-new-key-input").fill("PHONE_LAYOUT_VALUE");
    await testPage.getByTestId("env-var-new-value-input").fill("phone draft value");
    await testPage.getByTestId("env-var-add-button").tap();
    await expect(
      testPage.getByRole("tab", { name: /^General, Has unsaved changes/ }),
    ).toBeVisible();
    await expect(
      testPage.getByRole("tab", { name: /^Environment, Has unsaved changes/ }),
    ).toBeVisible();
    await assertNoDocumentHorizontalOverflow(testPage, "phone environment tab");
    await captureExecutorLayout(testPage, "order-08-environment-phone.png", false);

    await testPage.getByRole("tab", { name: "Credentials" }).tap();
    await testPage.getByTestId("profile-add-agent").tap();
    const agentOption = testPage.getByRole("option").first();
    const agentName = (await agentOption.textContent())?.trim();
    expect(agentName).toBeTruthy();
    await agentOption.tap();
    await expect(testPage.getByText(agentName!, { exact: true })).toBeVisible();
    await expect(testPage.getByText(/\d+ agents? (?:has|have) no credentials/)).toBeVisible();
    await expect(testPage.getByText(agentName!, { exact: true })).toHaveCount(1);
    await captureExecutorLayout(testPage, "order-08-credentials-phone.png", false);

    await testPage
      .getByTestId("settings-floating-save")
      .getByRole("button", { name: "Save" })
      .tap();
    await expect(testPage.getByRole("tab", { name: /^General, Has unsaved changes/ })).toHaveCount(
      0,
    );
    await expect(
      testPage.getByRole("tab", { name: /^Environment, Has unsaved changes/ }),
    ).toHaveCount(0);
    await testPage.reload();
    await testPage.getByRole("tab", { name: "General" }).tap();
    await expect(testPage.locator("#profile-name")).toHaveValue("Phone saved profile draft");
    await testPage.getByRole("tab", { name: "Environment" }).tap();
    await testPage
      .getByTestId("env-vars-managed-note")
      .getByRole("link", { name: "General" })
      .tap();
    await expect(testPage.getByRole("tab", { name: "General" })).toHaveAttribute(
      "aria-selected",
      "true",
    );
    await expect(testPage.getByTestId("sprites-api-key-card")).toBeVisible();

    await testPage.locator("#profile-name").fill("Phone refused save draft");
    await testPage.getByRole("tab", { name: "Environment" }).tap();
    await testPage.getByTestId("env-var-open-add").tap();
    await testPage.getByTestId("env-var-new-key-input").fill("PHONE-INVALID");
    await testPage.getByTestId("env-var-new-value-input").fill("keep this");
    await testPage.getByTestId("env-var-add-button").tap();
    await testPage.getByRole("tab", { name: "Advanced" }).tap();
    const refusedPatches: string[] = [];
    testPage.on("request", (request) => {
      if (request.method() === "PATCH" && PROFILE_PATCH.test(new URL(request.url()).pathname)) {
        refusedPatches.push(request.url());
      }
    });
    await testPage
      .getByTestId("settings-floating-save")
      .getByRole("button", { name: "Save" })
      .tap();
    await expect(testPage.getByRole("tab", { name: "Environment" })).toHaveAttribute(
      "aria-selected",
      "true",
    );
    const invalidName = testPage.locator('[data-env-var-name-invalid="true"]');
    await expect(invalidName).toBeVisible();
    await expect(invalidName).toHaveAttribute("aria-invalid", "true");
    await dwell(testPage, 150, "negative-assertion", "refused profile saves must not send a patch");
    expect(refusedPatches).toEqual([]);
    await assertNoDocumentHorizontalOverflow(testPage, "phone refused save");
    await captureExecutorLayout(testPage, "order-08-refused-save-phone.png", false);

    await testPage.locator('[data-env-var-name-invalid="true"]').fill("PHONE_VALID");
    await testPage.route(
      `**/api/v1/executors/${fixture.executorId}/profiles/${fixture.profileId}`,
      (route) =>
        route.request().method() === "PATCH"
          ? route.fulfill({ status: 500, json: { error: "profile save unavailable" } })
          : route.continue(),
    );
    const failedSave = waitForHttp(testPage, "PATCH", PROFILE_PATCH);
    await testPage
      .getByTestId("settings-floating-save")
      .getByRole("button", { name: "Save" })
      .tap();
    expect((await failedSave).status()).toBe(500);
    await expect(testPage.locator("#profile-name")).toHaveValue("Phone refused save draft");
    await expect(
      testPage.getByRole("tab", { name: /^General, Has unsaved changes/ }),
    ).toBeVisible();
    await expect(
      testPage.getByRole("tab", { name: /^Environment, Has unsaved changes/ }),
    ).toBeVisible();
    await testPage.unroute(
      `**/api/v1/executors/${fixture.executorId}/profiles/${fixture.profileId}`,
    );
    const retrySave = waitForHttp(testPage, "PATCH", PROFILE_PATCH, {
      predicate: (response) => response.ok(),
    });
    await testPage
      .getByTestId("settings-floating-save")
      .getByRole("button", { name: "Retry save" })
      .tap();
    expect((await retrySave).ok()).toBe(true);

    setupSnapshot = activeSetupSnapshot(fixture.profileId);
    const prepareTarget = `setting-executor-profile-${fixture.profileId}-prepare-script`;
    await testPage.goto(`/settings/executors/${fixture.profileId}?tab=advanced#${prepareTarget}`);
    await expect(
      testPage.getByRole("dialog").getByRole("heading", { name: "Prepare Script" }),
    ).toBeVisible();
    await assertNoDocumentHorizontalOverflow(testPage, "phone script target");
    await captureExecutorLayout(testPage, "order-08-targets-phone.png", false);
    await testPage.goto(`/settings/executors/${fixture.profileId}?tab=general&setup_script=shared`);
    await expect(testPage.getByTestId("environment-setup-shared-script-input")).toHaveValue(
      "echo shared setup",
    );
    await testPage.reload();
    await expect(testPage.getByTestId("environment-setup-shared-script-input")).toHaveValue(
      "echo shared setup",
    );
  } finally {
    await fixture.cleanup();
  }
});
