import { expect, test } from "../../fixtures/test-base";
import {
  createMockRemoteProfile,
  enableEnvironmentSetup,
  openEnvironmentSetupProfile,
  pickSetupRepository,
} from "../../helpers/environment-setup";

const EMPTY_CHAT = "No messages yet. Start the conversation!";

test.describe("Mobile environment setup launch", () => {
  let releaseEnv: (() => Promise<void>) | undefined;
  test.beforeAll(async ({ backend }) => {
    releaseEnv = await enableEnvironmentSetup(backend);
  });
  test.afterAll(async () => {
    await releaseEnv?.();
  });

  test("keeps the failed setup task one tap away", async ({
    testPage,
    apiClient,
    seedData,
    prCapture,
  }) => {
    test.setTimeout(120_000);
    const profile = await createMockRemoteProfile(apiClient, "sprites");
    const expectNoOverflow = async () =>
      expect(
        await testPage.evaluate(
          () => document.documentElement.scrollWidth <= window.innerWidth + 1,
        ),
      ).toBe(true);
    try {
      await openEnvironmentSetupProfile(testPage, profile.profileId);
      await testPage.getByTestId("environment-setup-start-with-agent").tap();
      await pickSetupRepository(testPage, seedData.repositoryId);
      await testPage
        .getByTestId(`environment-setup-branch-${seedData.repositoryId}`)
        .fill("missing-branch");
      const select = testPage.getByTestId("environment-setup-repository-select");
      expect((await select.boundingBox())?.height ?? 0).toBeGreaterThanOrEqual(44);
      await expectNoOverflow();
      await prCapture.screenshot("setup-start-dialog-phone", {
        caption: "Start setup dialog on a phone",
      });
      const submit = testPage.getByTestId("environment-setup-start-submit");
      await expect(submit).toBeEnabled({ timeout: 30_000 });
      await submit.tap();

      const failure = testPage.getByTestId("environment-setup-run-launch-error");
      await expect(failure).toBeVisible({ timeout: 60_000 });
      const link = failure.getByTestId("environment-setup-open-run-task");
      expect((await link.boundingBox())?.height ?? 0).toBeGreaterThanOrEqual(44);
      await expectNoOverflow();
      await failure.scrollIntoViewIfNeeded();
      await prCapture.screenshot("setup-card-launch-failed-phone", {
        caption: "Failed setup launch on a phone",
      });

      await testPage.getByTestId("environment-setup-write-manually").tap();
      const editor = testPage.getByTestId("environment-setup-script-editor");
      await editor.getByTestId("environment-setup-add-repository-select").tap();
      await testPage.getByRole("option").first().tap();
      await expect(editor.getByTestId("environment-setup-editor-repository")).toBeVisible();
      await expectNoOverflow();
      await prCapture.screenshot("setup-script-editor-phone", {
        caption: "Edit script dialog on a phone",
      });
      await editor.getByRole("button", { name: "Cancel" }).tap();

      await link.tap();
      await expect(testPage).toHaveURL(/\/t\//);
      await expect(
        testPage
          .getByText(/missing-branch/)
          .filter({ visible: true })
          .first(),
      ).toBeVisible({ timeout: 20_000 });
      await expect(testPage.getByText(EMPTY_CHAT)).toHaveCount(0);
    } finally {
      await profile.cleanup();
    }
  });
});
