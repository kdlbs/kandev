import { expect, test } from "../../fixtures/test-base";
import { seedIdleSession } from "../../helpers/session";
import { assertComposerFocusAfterSend } from "./composer-focus-after-send-helpers";

// The mobile Playwright project uses touch input and only matches mobile-named
// specs. Keep this regression on the real tap path, not only desktop click.
test.describe("Mobile composer focus after send", () => {
  test.describe.configure({ retries: 0 });

  // @covers AC-UI-COMPOSER-SEND-A11Y-001.1, AC-UI-COMPOSER-SEND-A11Y-001.2
  test("keeps the composer focused across consecutive touch sends", async ({
    testPage,
    apiClient,
    seedData,
    prCapture,
  }) => {
    test.setTimeout(120_000);
    const session = await seedIdleSession(
      testPage,
      apiClient,
      seedData,
      "Mobile composer focus after send",
    );
    await assertComposerFocusAfterSend(session, testPage, async () => {
      const send = session.activeChat().getByRole("button", { name: "Send", exact: true });
      await expect(send).toBeVisible();
      await prCapture.screenshot("mobile-send", {
        caption: "Mobile task chat with a draft and the Send button at the right of the composer.",
      });
      await send.tap();
    });
  });
});
