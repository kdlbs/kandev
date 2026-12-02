import { test, expect } from "../../fixtures/test-base";
import {
  expectPostedContext,
  expectPostedSequence,
  openPostedContextSession,
} from "../../helpers/posted-context";

test("phone shows the posted explanation as agent text before the question", async ({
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
    const width = testPage.viewportSize()?.width ?? 0;
    const heading = session
      .activeChat()
      .getByRole("heading", { name: "Two ways to fix the import" });
    const box = await heading.boundingBox();
    expect(box && box.x >= 0 && box.x + box.width <= width).toBe(true);

    await testPage.reload();
    await session.waitForLoad();
    await expect(session.clarificationOverlay()).toBeVisible({ timeout: 30_000 });
    await expectPostedContext(session);

    await session.clarificationOption("PostgreSQL").tap();
    await session.submitClarification();
    await expect(session.idleInput()).toBeVisible({ timeout: 30_000 });
    await expect(session.activeChat()).toContainText("You answered");
    await expectPostedContext(session);
  } finally {
    await fixture.dispose();
  }
});
