import { expect, test } from "../../fixtures/test-base";
import { dwell, waitForHttp } from "../../helpers/causal-waits";
import {
  activeSetupSnapshot,
  captureExecutorLayout,
  createSpritesProfile,
  failedSetupSnapshot,
  routeSprites,
} from "../../helpers/profile-layout";

const PROFILE_PATCH = /^\/api\/v1\/executors\/[^/]+\/profiles\/[^/]+$/;

test("desktop tabs keep drafts, route targets and retain edits after a refused save", async ({
  testPage,
  apiClient,
}) => {
  test.setTimeout(180_000);
  await testPage.setViewportSize({ width: 1440, height: 1000 });
  const fixture = await createSpritesProfile(apiClient, "E2E Profile Tabs Desktop");
  let setupSnapshot: Record<string, unknown> = failedSetupSnapshot(fixture.profileId);
  try {
    await routeSprites(testPage);
    await testPage.route(
      `**/api/v1/executor-profiles/${fixture.profileId}/environment-setup`,
      (route) => route.fulfill({ json: setupSnapshot }),
    );
    await testPage.goto(`/settings/executors/${fixture.profileId}?tab=general`);
    await expect(testPage.locator("#profile-name")).toHaveValue("E2E Profile Tabs Desktop");
    await expect(testPage.getByRole("tab", { name: "General" })).toHaveAttribute(
      "aria-selected",
      "true",
    );
    const spritesApiTarget = `setting-executor-profile-${fixture.profileId}-sprites-api-key`;
    await expect(
      testPage.getByTestId("sprites-api-key-card").getByText("API token", { exact: true }),
    ).toBeVisible();
    await expect(testPage.getByTestId("sprites-api-key-card")).toHaveCount(1);
    await captureExecutorLayout(testPage, "order-08-general-desktop.png", true);

    await testPage.locator("#profile-name").fill("E2E Profile Tabs Saved");
    await testPage.getByRole("tab", { name: "Environment" }).click();
    await expect(testPage.getByTestId("environment-setup-run-launch-error")).toContainText(
      "Prepare script failed.",
    );
    await expect(testPage.getByTestId("env-var-row-0")).toHaveCount(0);
    const tokenNote = testPage.getByTestId("env-vars-managed-note").getByRole("link", {
      name: "General",
    });
    await expect(tokenNote).toHaveAttribute("href", new RegExp(`#${spritesApiTarget}$`));
    await testPage.getByTestId("env-var-open-add").click();
    const newKey = testPage.getByTestId("env-var-new-key-input");
    await newKey.fill("PROFILE_LAYOUT_VALUE");
    await testPage.getByTestId("env-var-new-value-input").fill("first draft");
    await testPage.getByTestId("env-var-add-button").click();
    await expect(
      testPage.getByRole("tab", { name: /^General, Has unsaved changes/ }),
    ).toBeVisible();
    await expect(
      testPage.getByRole("tab", { name: /^Environment, Has unsaved changes/ }),
    ).toBeVisible();
    await expect(testPage.getByTestId("environment-setup-status")).toContainText("Needs attention");
    await captureExecutorLayout(testPage, "order-08-environment-desktop.png", true);

    await testPage.getByRole("tab", { name: "Credentials" }).click();
    const addAgent = testPage.getByTestId("profile-add-agent");
    await expect(addAgent).toBeVisible();
    await addAgent.click();
    const agentOption = testPage.getByRole("option").first();
    const agentName = (await agentOption.textContent())?.trim();
    expect(agentName).toBeTruthy();
    await agentOption.click();
    await expect(testPage.getByText(agentName!, { exact: true })).toBeVisible();
    await expect(testPage.getByText(/\d+ agents? (?:has|have) no credentials/)).toBeVisible();
    await expect(testPage.getByText(agentName!, { exact: true })).toHaveCount(1);
    await captureExecutorLayout(testPage, "order-08-credentials-desktop.png", true);

    await testPage.getByRole("tab", { name: "Advanced" }).click();
    await expect(testPage.getByRole("heading", { name: /MCP Policy/ })).toBeVisible();
    await captureExecutorLayout(testPage, "order-08-advanced-desktop.png", true);

    const save = testPage.getByTestId("settings-floating-save").getByRole("button", {
      name: "Save changes",
    });
    const savedResponse = waitForHttp(testPage, "PATCH", PROFILE_PATCH, {
      predicate: (response) => response.ok(),
    });
    await save.click();
    expect((await savedResponse).ok()).toBe(true);
    await expect(testPage.getByRole("tab", { name: /^General, Has unsaved changes/ })).toHaveCount(
      0,
    );
    await expect(
      testPage.getByRole("tab", { name: /^Environment, Has unsaved changes/ }),
    ).toHaveCount(0);
    await expect
      .poll(
        async () =>
          (await apiClient.getExecutorProfile(fixture.executorId, fixture.profileId)).name,
      )
      .toBe("E2E Profile Tabs Saved");

    await testPage.reload();
    await testPage.getByRole("tab", { name: "General" }).click();
    await expect(testPage.locator("#profile-name")).toHaveValue("E2E Profile Tabs Saved");
    await testPage.getByRole("tab", { name: "Environment" }).click();
    await testPage
      .getByTestId("env-vars-managed-note")
      .getByRole("link", { name: "General" })
      .click();
    await expect(testPage.getByRole("tab", { name: "General" })).toHaveAttribute(
      "aria-selected",
      "true",
    );
    await expect(testPage.getByTestId("sprites-api-key-card")).toBeVisible();
    await testPage.getByRole("tab", { name: "Environment" }).click();
    await expect(testPage.getByTestId("env-var-row-0").getByLabel("Key")).toHaveValue(
      "PROFILE_LAYOUT_VALUE",
    );

    await testPage.getByRole("tab", { name: "General" }).click();
    await testPage.locator("#profile-name").fill("Draft to discard");
    await testPage.getByRole("tab", { name: "Environment" }).click();
    await testPage
      .getByTestId("env-var-row-0")
      .getByRole("textbox", { name: "Value", exact: true })
      .fill("discard me");
    await testPage
      .getByTestId("settings-floating-save")
      .getByRole("button", { name: "Reset" })
      .click();
    await expect(testPage.locator("#profile-name")).toHaveValue("E2E Profile Tabs Saved");
    await expect(
      testPage.getByTestId("env-var-row-0").getByRole("textbox", { name: "Value", exact: true }),
    ).toHaveValue("first draft");
    await expect(testPage.getByRole("tab", { name: /^General, Has unsaved changes/ })).toHaveCount(
      0,
    );
    await expect(
      testPage.getByRole("tab", { name: /^Environment, Has unsaved changes/ }),
    ).toHaveCount(0);

    await testPage.getByRole("tab", { name: "General" }).click();
    await testPage.locator("#profile-name").fill("Name draft survives failure");
    await testPage.getByRole("tab", { name: "Environment" }).click();
    await testPage.getByTestId("env-var-open-add").click();
    await testPage.getByTestId("env-var-new-key-input").fill("INVALID-NAME");
    await testPage.getByTestId("env-var-new-value-input").fill("bad draft");
    await testPage.getByTestId("env-var-add-button").click();
    await testPage.getByRole("tab", { name: "Credentials" }).click();
    const patchRequests: string[] = [];
    testPage.on("request", (request) => {
      if (request.method() === "PATCH" && PROFILE_PATCH.test(new URL(request.url()).pathname)) {
        patchRequests.push(request.url());
      }
    });
    await testPage
      .getByTestId("settings-floating-save")
      .getByRole("button", { name: "Save changes" })
      .click();
    await expect(testPage.getByRole("tab", { name: "Environment" })).toHaveAttribute(
      "aria-selected",
      "true",
    );
    const invalidName = testPage.locator('[data-env-var-name-invalid="true"]');
    await expect(invalidName).toBeVisible();
    await expect(invalidName).toHaveAttribute("aria-invalid", "true");
    await dwell(testPage, 150, "negative-assertion", "refused profile saves must not send a patch");
    expect(patchRequests).toEqual([]);
    await captureExecutorLayout(testPage, "order-08-refused-save-desktop.png", true);

    await testPage.locator('[data-env-var-name-invalid="true"]').fill("FIXED_NAME");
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
      .getByRole("button", { name: "Save changes" })
      .click();
    expect((await failedSave).status()).toBe(500);
    await expect(testPage.locator("#profile-name")).toHaveValue("Name draft survives failure");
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
      .click();
    expect((await retrySave).ok()).toBe(true);
    await expect(testPage.getByRole("tab", { name: /^General, Has unsaved changes/ })).toHaveCount(
      0,
    );
    await expect(
      testPage.getByRole("tab", { name: /^Environment, Has unsaved changes/ }),
    ).toHaveCount(0);

    setupSnapshot = activeSetupSnapshot(fixture.profileId);
    const prepareTarget = `setting-executor-profile-${fixture.profileId}-prepare-script`;
    await testPage.goto(`/settings/executors/${fixture.profileId}?tab=advanced#${prepareTarget}`);
    const prepareEditor = testPage.getByRole("dialog");
    await expect(prepareEditor.getByRole("heading", { name: "Prepare Script" })).toBeVisible();
    await captureExecutorLayout(testPage, "order-08-targets-desktop.png", true);
    await prepareEditor.getByRole("button", { name: "Close" }).click();
    await expect(testPage.getByRole("tab", { name: /Environment/ })).toHaveAttribute(
      "aria-selected",
      "true",
    );

    await testPage.goto(`/settings/executors/${fixture.profileId}?tab=general&setup_script=shared`);
    const sharedEditor = testPage.getByTestId("environment-setup-script-editor");
    await expect(sharedEditor.getByTestId("environment-setup-shared-script-input")).toHaveValue(
      "echo shared setup",
    );
    await testPage.reload();
    const reloadedSharedEditor = testPage.getByTestId("environment-setup-script-editor");
    await expect(
      reloadedSharedEditor.getByTestId("environment-setup-shared-script-input"),
    ).toHaveValue("echo shared setup");
    await reloadedSharedEditor.getByRole("button", { name: "Cancel" }).click();
    await expect(testPage.getByRole("tab", { name: "Environment" })).toHaveAttribute(
      "aria-selected",
      "true",
    );
    await testPage.goto(
      `/settings/executors/${fixture.profileId}?setup_script=profile-layout-repository`,
    );
    await expect(
      testPage.getByTestId("environment-setup-editor-tab-profile-layout-repository"),
    ).toHaveAttribute("aria-selected", "true");
    await expect(
      testPage.getByTestId("environment-setup-editor-repository").locator("textarea"),
    ).toHaveValue("echo repository setup");
  } finally {
    await fixture.cleanup();
  }
});
