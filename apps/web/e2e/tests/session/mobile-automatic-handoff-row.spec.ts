import { test, expect } from "../../fixtures/test-base";
import { assertNoDocumentHorizontalOverflow } from "../../helpers/layout-assertions";
import {
  LONG_PROFILE_NAME,
  PROVIDER_MESSAGE,
  seedHandedOffSession,
} from "../../helpers/usage-limit";
import { SessionPage } from "../../pages/session-page";

// @covers AC-AGENTS-DYNAMIC-PROFILE-RECOVERY-001.6
// @covers AC-AGENTS-DYNAMIC-PROFILE-RECOVERY-001.7
test("shows automatic handoffs on a phone", async ({ testPage, apiClient, seedData }, testInfo) => {
  const { task } = await seedHandedOffSession(apiClient, seedData);
  await testPage.goto(`/t/${task.id}`);
  const session = new SessionPage(testPage);
  await session.waitForLoad();
  const chat = session.activeChat();
  const rows = chat.getByTestId("automatic-handoff-row");
  await expect(rows).toHaveCount(2);
  await expect(rows.nth(0)).toContainText(
    `${LONG_PROFILE_NAME} reached its usage limit. Continued with Codex.`,
  );
  await expect(rows.nth(1)).toContainText("Codex was rate limited. Retried automatically.");
  await expect(chat.getByTestId("session-recovery-card")).toHaveCount(0);
  await expect(chat.locator('[contenteditable="true"]')).toBeVisible();

  const toggle = rows.nth(0).getByTestId("automatic-handoff-toggle");
  expect((await toggle.boundingBox())!.height).toBeGreaterThanOrEqual(44);
  await toggle.tap();
  await expect(rows.nth(0).getByTestId("automatic-handoff-details")).toHaveText(PROVIDER_MESSAGE);
  await assertNoDocumentHorizontalOverflow(testPage, "mobile automatic handoff row");
  await testPage.screenshot({ path: testInfo.outputPath("handoff-row-phone.png") });
});
