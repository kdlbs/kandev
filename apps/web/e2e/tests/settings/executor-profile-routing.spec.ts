import type { Page } from "@playwright/test";
import { expect, test } from "../../fixtures/test-base";
import { waitForHttp } from "../../helpers/causal-waits";
import { setSettingsMenuMode } from "../../helpers/settings-menu";
import { addSecondSpritesProfile } from "./sprites-profile-creation";

test.use({ trace: "retain-on-failure" });

const INITIAL_IMAGE_TAG = "kandev/e2e:routing-initial";
const EDITED_IMAGE_TAG = "kandev/e2e:routing-edited";
const DRAFT_IMAGE_TAG = "kandev/e2e:routing-draft";
const DOCKERFILE = "FROM busybox\nWORKDIR /workspace\n";

function canonicalProfilePath(profileId: string): string {
  return `/settings/executors/${encodeURIComponent(profileId)}`;
}

async function expectDockerProfileEditor(testPage: Page, profileId: string) {
  await expect(testPage).toHaveURL(canonicalProfilePath(profileId));
  await testPage.getByRole("tab", { name: "General" }).click();
  await expect(testPage.getByRole("textbox", { name: "Image Tag" })).toBeVisible();
  await expect(testPage.getByText("Dockerfile", { exact: true })).toBeVisible();
  await expect(testPage.getByRole("button", { name: "Build Image" })).toBeVisible();
}

test.describe("executor profile routing", () => {
  test("Add binds a custom Sprites profile to its executor", async ({ testPage, apiClient }) => {
    const executor = await apiClient.createExecutor("E2E custom Sprites", "sprites");
    const secret = await apiClient.createSecret("e2e-custom-sprites", "fixture-token");
    let profileId: string | undefined;
    try {
      await testPage.route("**/api/v1/sprites/status?*", (route) =>
        route.fulfill({ json: { connected: true, token_configured: true, instance_count: 0 } }),
      );
      await testPage.route("**/api/v1/sprites/instances?*", (route) => route.fulfill({ json: [] }));
      await testPage.goto(`/settings/executor/${executor.id}`);
      await testPage
        .getByTestId(`executor-profiles-card-${executor.id}`)
        .getByRole("button", { name: "Add" })
        .click();
      await expect(testPage).toHaveURL(
        `/settings/executors/new/sprites?executorId=${encodeURIComponent(executor.id)}`,
      );
      await testPage.getByRole("textbox", { name: "Name" }).fill("Custom Sprites profile");
      await testPage
        .locator('[data-slot="card"]')
        .filter({ has: testPage.getByText("API Key", { exact: true }) })
        .getByRole("combobox")
        .click();
      await testPage.getByRole("option", { name: secret.name }).click();
      const responsePromise = waitForHttp(
        testPage,
        "POST",
        new RegExp(`/api/v1/executors/${executor.id}/profiles$`),
      );
      await testPage
        .getByTestId("settings-floating-save")
        .getByRole("button", { name: "Save changes" })
        .click();
      const response = await responsePromise;
      expect(response.ok()).toBe(true);
      profileId = (await response.json()).id;
      expect((await apiClient.getExecutorProfile(executor.id, profileId)).env_vars).toMatchObject([
        { key: "SPRITES_API_TOKEN", secret_id: secret.id },
      ]);
    } finally {
      if (profileId) await apiClient.deleteExecutorProfile(profileId);
      await apiClient.deleteSecret(secret.id);
      await apiClient.deleteExecutor(executor.id);
    }
  });

  test("Add a second Sprites profile", async ({ testPage, apiClient }) => {
    await addSecondSpritesProfile(testPage, apiClient, false);
  });

  test("converges desktop entry points on the complete Docker profile editor", async ({
    testPage,
    apiClient,
  }) => {
    test.setTimeout(60_000);
    const executor = await apiClient.createExecutor("E2E profile routing executor", "local_docker");
    const profile = await apiClient.createExecutorProfile(executor.id, {
      name: "E2E profile routing Docker",
      config: { dockerfile: DOCKERFILE, image_tag: INITIAL_IMAGE_TAG },
      prepare_script: "",
      cleanup_script: "",
      env_vars: [],
    });

    await testPage.route("**/api/v1/docker/build", async (route) => {
      await route.fulfill({
        status: 200,
        contentType: "application/x-ndjson",
        body: JSON.stringify({ stream: "Successfully built\n" }) + "\n",
      });
    });

    try {
      await testPage.goto("/settings/executors");
      const profileCard = testPage.getByTestId(`executor-profile-card-${profile.id}`);
      await expect(profileCard).toBeVisible();
      await expect(profileCard.getByText(profile.name, { exact: true })).toBeVisible();
      await profileCard.click();
      await expectDockerProfileEditor(testPage, profile.id);

      const buildResponse = waitForHttp(testPage, "POST", /^\/api\/v1\/docker\/build$/, {
        predicate: (response) => response.ok(),
      });
      await testPage.getByRole("button", { name: "Build Image" }).click();
      await buildResponse;
      await expect(testPage.getByText("Success", { exact: true })).toBeVisible();

      await testPage.getByRole("textbox", { name: "Image Tag" }).fill(EDITED_IMAGE_TAG);
      const floatingSave = testPage.getByTestId("settings-floating-save");
      const saveResponse = waitForHttp(
        testPage,
        "PATCH",
        /^\/api\/v1\/executors\/[^/]+\/profiles\/[^/]+$/,
        { predicate: (response) => response.ok() },
      );
      await floatingSave.getByRole("button", { name: "Save changes" }).click();
      await saveResponse;
      await expect(
        testPage.getByTestId("toast-message").getByText("Profile saved", { exact: true }),
      ).toBeVisible();
      await expect
        .poll(
          async () =>
            (await apiClient.getExecutorProfile(executor.id, profile.id)).config?.image_tag,
        )
        .toBe(EDITED_IMAGE_TAG);

      await testPage.reload();
      await testPage.getByRole("tab", { name: "General" }).click();
      await expect(testPage.getByRole("textbox", { name: "Image Tag" })).toHaveValue(
        EDITED_IMAGE_TAG,
      );

      await setSettingsMenuMode(testPage, "accordion");
      const settingsTree = testPage.getByTestId("app-sidebar-settings-mode");
      const executorsToggle = settingsTree.getByRole("button", {
        name: /^(Expand|Collapse) Executors$/,
      });
      await expect(executorsToggle).toBeVisible();
      if ((await executorsToggle.getAttribute("aria-expanded")) === "false") {
        await executorsToggle.click();
      }
      const executorToggle = settingsTree.getByRole("button", {
        name: new RegExp(`^(Expand|Collapse) ${executor.name}$`),
      });
      await expect(executorToggle).toBeVisible();
      if ((await executorToggle.getAttribute("aria-expanded")) === "false") {
        await executorToggle.click();
      }
      const profileLink = settingsTree.locator(`a[href="${canonicalProfilePath(profile.id)}"]`);
      await expect(profileLink).toBeVisible({ timeout: 10_000 });
      await profileLink.click();
      await expectDockerProfileEditor(testPage, profile.id);

      await testPage.goto(`/settings/executor/${encodeURIComponent(executor.id)}`);
      await profileCard.click();
      await expectDockerProfileEditor(testPage, profile.id);

      const dockerTarget = `setting-executor-profile-${profile.id}-docker`;
      const legacyBookmark =
        `/settings/executor/${encodeURIComponent(executor.id)}/profile/${encodeURIComponent(profile.id)}` +
        `?tab=advanced#${dockerTarget}`;
      await testPage.goto(legacyBookmark);
      await expect(testPage).toHaveURL(
        `${canonicalProfilePath(profile.id)}?tab=advanced#${dockerTarget}`,
      );
      await expect(testPage.getByRole("tab", { name: "General" })).toHaveAttribute(
        "aria-selected",
        "true",
      );
      await expect(testPage.getByRole("textbox", { name: "Image Tag" })).toHaveValue(
        EDITED_IMAGE_TAG,
      );
      await expect(testPage.getByRole("button", { name: "Build Image" })).toBeVisible();

      await testPage.getByRole("textbox", { name: "Image Tag" }).fill(DRAFT_IMAGE_TAG);
      const executorsLink = settingsTree.locator('a[href="/settings/executors"]');
      await executorsLink.click();
      const leaveDialog = testPage.getByRole("alertdialog");
      await expect(leaveDialog).toBeVisible();
      await leaveDialog.getByRole("button", { name: "Continue editing" }).click();
      await expect(testPage).toHaveURL(
        `${canonicalProfilePath(profile.id)}?tab=advanced#${dockerTarget}`,
      );
      await expect(testPage.getByRole("textbox", { name: "Image Tag" })).toHaveValue(
        DRAFT_IMAGE_TAG,
      );

      await executorsLink.click();
      await expect(leaveDialog).toBeVisible();
      await leaveDialog.getByRole("button", { name: "Discard and leave" }).click();
      await expect(testPage).toHaveURL(/\/settings\/executors$/);

      await testPage.goto(canonicalProfilePath(profile.id));
      await expect(testPage.getByRole("textbox", { name: "Image Tag" })).toHaveValue(
        EDITED_IMAGE_TAG,
      );
    } finally {
      await apiClient.deleteExecutor(executor.id).catch(() => {});
    }
  });
});
