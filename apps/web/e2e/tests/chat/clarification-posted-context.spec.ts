import { test, expect } from "../../fixtures/test-base";
import {
  expectPostedSequence,
  expectPostedContext,
  openPostedContextSession,
} from "../../helpers/posted-context";

test("Claude posts the explanation as agent text before its question", async ({
  testPage,
  backend,
  apiClient,
  seedData,
}) => {
  test.setTimeout(180_000);
  const fixture = await openPostedContextSession(testPage, backend, apiClient, seedData);
  try {
    const { session } = fixture;
    await expectPostedSequence(apiClient, fixture.sessionId);
    await expect(session.clarificationOverlay()).toBeVisible({ timeout: 30_000 });
    await expectPostedContext(session);

    await testPage.reload();
    await session.waitForLoad();
    await expectPostedContext(session);

    await session.clarificationOption("PostgreSQL").click();
    await session.submitClarification();
    await expect(session.idleInput()).toBeVisible({ timeout: 30_000 });
    await expect(session.chat).toContainText("You answered");
    await expectPostedContext(session);
  } finally {
    await fixture.dispose();
  }
});
