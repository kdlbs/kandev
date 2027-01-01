import { expect, test } from "../../fixtures/test-base";
import {
  createMockRemoteProfile,
  openEnvironmentSetupProfile,
  saveManualProposalThroughUI,
} from "../../helpers/environment-setup";

test.describe("Mobile environment setup profile section", () => {
  test("writes a manual proposal on a phone without horizontal overflow", async ({
    testPage,
    apiClient,
  }) => {
    test.setTimeout(120_000);
    const profile = await createMockRemoteProfile(apiClient, "E2E Mobile Setup");
    try {
      await openEnvironmentSetupProfile(testPage, profile.profileId);
      await saveManualProposalThroughUI(testPage, "printf mobile-setup");
      await expect(testPage.getByTestId("environment-setup-proposal-review")).toBeVisible();
      const overflow = await testPage.evaluate(
        () => document.documentElement.scrollWidth > window.innerWidth + 1,
      );
      expect(overflow).toBe(false);
      await expect(testPage.getByTestId("environment-setup-approve")).toHaveCSS(
        "min-height",
        "44px",
      );
    } finally {
      await profile.cleanup();
    }
  });
});
