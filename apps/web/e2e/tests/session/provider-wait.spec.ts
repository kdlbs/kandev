import { test, expect } from "../../fixtures/test-base";
import { dwell, watchWs } from "../../helpers/causal-waits";
import { assertNoDocumentHorizontalOverflow } from "../../helpers/layout-assertions";
import {
  openSession,
  QUEUED_PROMPT,
  replyCount,
  seedHeldProfileWait,
  seedProviderLimit,
} from "../../helpers/provider-wait";

test("Try now delivers the queued message and releases other waiting sessions", async ({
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
    const { first, second } = await seedProviderLimit(
      apiClient,
      seedData,
      backend,
      "Provider wait",
    );

    const otherPage = await testPage.context().newPage();
    const other = await openSession(otherPage, second.taskId);
    await other.sendMessage(QUEUED_PROMPT);
    const otherNotice = other.activeChat().getByTestId("provider-wait-notice");
    await expect(otherNotice).toBeVisible({ timeout: 60_000 });

    const gateway = watchWs(testPage);
    const session = await openSession(testPage, first.taskId);
    const sent = gateway.waitForResponse("message.add");
    await session.sendMessage(QUEUED_PROMPT);
    await sent;
    const notice = session.activeChat().getByTestId("provider-wait-notice");
    await expect(notice).toContainText("usage limit reached", { timeout: 60_000 });
    const composer = session.activeChat().locator(".tiptap.ProseMirror:visible").first();
    await expect(composer).toHaveText("", { timeout: 60_000 });
    await testPage.reload();
    await session.waitForLoad();
    await expect(notice).toContainText("Resets at");
    expect(await replyCount(apiClient, first.sessionId)).toBe(1);

    const tryNow = notice.getByRole("button", { name: "Try now" });
    expect((await tryNow.boundingBox())!.height).toBeCloseTo(28, 0);
    await testPage.screenshot({ path: testInfo.outputPath("provider-wait-desktop-waiting.png") });

    const desktopViewport = testPage.viewportSize()!;
    await testPage.setViewportSize({ width: 600, height: 800 });
    await expect(tryNow).toBeVisible();
    expect((await tryNow.boundingBox())!.height).toBeGreaterThanOrEqual(44);
    await assertNoDocumentHorizontalOverflow(testPage, "narrow provider wait");
    await testPage.setViewportSize(desktopViewport);

    const retried = gateway.waitForResponse("session.route_action");
    await tryNow.press("Enter");
    await retried;

    await expect.poll(() => replyCount(apiClient, first.sessionId), { timeout: 60_000 }).toBe(2);
    await expect(notice).toHaveCount(0);
    await expect(otherNotice).toHaveCount(0, { timeout: 60_000 });
    await expect.poll(() => replyCount(apiClient, second.sessionId), { timeout: 60_000 }).toBe(2);
    await dwell(testPage, 2_000, "negative-assertion", "a queued message must not be sent twice");
    expect(await replyCount(apiClient, first.sessionId)).toBe(2);
    expect(await replyCount(apiClient, second.sessionId)).toBe(2);
    await testPage.screenshot({ path: testInfo.outputPath("provider-wait-desktop-released.png") });
    await otherPage.close();
  } finally {
    await releaseFeature();
  }
});

test("a held account links to Settings without Try now or automatic dispatch", async ({
  testPage,
  apiClient,
  seedData,
}) => {
  const held = await seedHeldProfileWait(apiClient, seedData, "Desktop provider wait");
  const session = await openSession(testPage, held.taskId);
  const notice = session.activeChat().getByTestId("provider-wait-notice");
  await expect(notice).toBeVisible({ timeout: 30_000 });
  await expect(notice).toHaveAttribute("data-kind", "hold");
  await expect(notice).toContainText("Claude account needs attention");
  await expect(notice).toContainText("until the account hold is released");
  await expect(notice.getByRole("button", { name: "Try now" })).toHaveCount(0);
  const link = notice.getByRole("link", { name: "View held profiles" });
  await expect(link).toHaveAttribute("href", "/settings/agents");
  await expect(session.idleInput()).toBeVisible({ timeout: 15_000 });
  expect((await apiClient.listSessionMessages(held.sessionId)).messages).toHaveLength(0);
});
