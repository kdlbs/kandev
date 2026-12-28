// Filename starts with "mobile-" so this runs on the mobile-chrome project.
import { test, expect } from "../../fixtures/test-base";
import { watchWs } from "../../helpers/causal-waits";
import { assertNoDocumentHorizontalOverflow } from "../../helpers/layout-assertions";
import {
  openSession,
  QUEUED_PROMPT,
  replyCount,
  seedProviderLimit,
} from "../../helpers/provider-wait";

test("Try now is touch-safe and delivers the queued message", async ({
  testPage,
  apiClient,
  seedData,
  backend,
}, testInfo) => {
  test.setTimeout(240_000);
  const releaseFeature = await backend.useEnv({
    KANDEV_FEATURES_DYNAMIC_AGENT_ROUTING: "true",
  });
  try {
    const { first } = await seedProviderLimit(apiClient, seedData, backend, "Mobile provider wait");

    const gateway = watchWs(testPage);
    const session = await openSession(testPage, first.taskId);
    // Arm the response wait only once the composer is promptable, so its window covers the send.
    await session.waitForDirectInput();
    const sent = gateway.waitForResponse("message.add");
    await session.sendMessageViaButton(QUEUED_PROMPT);
    await sent;
    const notice = session.activeChat().getByTestId("provider-wait-notice");
    await expect(notice).toContainText("usage limit reached", { timeout: 60_000 });

    const tryNow = notice.getByRole("button", { name: "Try now" });
    const [button, box] = await Promise.all([tryNow.boundingBox(), notice.boundingBox()]);
    expect(button!.height).toBeGreaterThanOrEqual(44);
    expect(button!.x).toBeGreaterThanOrEqual(box!.x);
    expect(button!.x + button!.width).toBeLessThanOrEqual(box!.x + box!.width);
    await assertNoDocumentHorizontalOverflow(testPage, "mobile provider wait");
    await testPage.screenshot({ path: testInfo.outputPath("provider-wait-phone-waiting.png") });

    const retried = gateway.waitForResponse("session.route_action");
    await tryNow.tap();
    await retried;

    await expect.poll(() => replyCount(apiClient, first.sessionId), { timeout: 60_000 }).toBe(2);
    await expect(notice).toHaveCount(0);
    await assertNoDocumentHorizontalOverflow(testPage, "mobile provider wait released");
    await testPage.screenshot({ path: testInfo.outputPath("provider-wait-phone-released.png") });
  } finally {
    await releaseFeature();
  }
});
