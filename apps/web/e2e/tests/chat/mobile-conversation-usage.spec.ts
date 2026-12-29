import { openPhoneTaskContext } from "../../helpers/phone-task-navigation";
import { expect, test } from "../../fixtures/test-base";
import { waitForFiniteAnimations } from "../../helpers/pr-capture";
import { SessionPage } from "../../pages/session-page";
import { openConversationUsageTask, totals } from "./conversation-usage-helpers";

test("shows usage in the mobile drawer with touch-sized controls", async ({
  testPage,
  apiClient,
  seedData,
  prCapture,
}) => {
  test.setTimeout(60_000);
  const { session } = await openConversationUsageTask(
    testPage,
    apiClient,
    seedData,
    "Mobile conversation usage",
  );
  const editor = await session.composerReady();
  await editor.fill("Draft to keep");
  const opener = testPage.getByTestId("app-nav-trigger");
  await expect(session.chatStatusBar().getByTestId("conversation-usage-trigger")).toHaveCount(0);
  await opener.tap();

  const menu = testPage.getByTestId("app-nav-sheet");
  const trigger = menu.getByTestId("conversation-usage-trigger");
  await expect(trigger).toBeVisible({ timeout: 15_000 });
  await expect(testPage.getByTestId("conversation-usage-trigger")).toHaveCount(1);
  await expect(trigger).toHaveAccessibleName("Usage");
  await expect(trigger).toHaveText("Usage");
  await waitForFiniteAnimations(menu);
  const triggerBox = await trigger.boundingBox();
  expect(triggerBox).not.toBeNull();
  expect(triggerBox!.width).toBeGreaterThanOrEqual(44);
  expect(triggerBox!.height).toBeGreaterThanOrEqual(44);
  const menuBox = await menu.boundingBox();
  expect(menuBox).not.toBeNull();
  expect(triggerBox!.x).toBeGreaterThanOrEqual(menuBox!.x - 1);
  expect(triggerBox!.x + triggerBox!.width).toBeLessThanOrEqual(menuBox!.x + menuBox!.width + 1);
  await trigger.scrollIntoViewIfNeeded();
  await prCapture.screenshot("task-menu");
  await trigger.tap();
  await expect(menu).toBeHidden();

  const drawerScroll = testPage.getByTestId("conversation-usage-drawer");
  await expect(drawerScroll).toBeVisible();
  await expect(drawerScroll).toContainText("1,200");
  const details = drawerScroll.getByRole("button", { name: "Last turn details" });
  expect((await details.boundingBox())!.height).toBeGreaterThanOrEqual(44);
  await details.tap();
  await expect(drawerScroll).toContainText("Last response");
  await expect(drawerScroll).toContainText("Estimated cost");
  await expect(drawerScroll).toHaveCSS("overflow-y", "auto");
  await waitForFiniteAnimations(drawerScroll);
  await prCapture.screenshot("mobile-conversation-usage", {
    caption: "Mobile usage drawer with turn and session detail",
  });

  const hasHorizontalOverflow = await testPage.evaluate(() => {
    const root = document.scrollingElement ?? document.documentElement;
    return root.scrollWidth > root.clientWidth + 1;
  });
  expect(hasHorizontalOverflow).toBe(false);

  await drawerScroll.getByRole("button", { name: "Close" }).first().tap();
  await expect(opener).toBeFocused();
  await expect(editor).toHaveText("Draft to keep");
  await opener.tap();
  const share = menu.getByTestId("share-task-button");
  await expect(share).toHaveText("Share");
  await waitForFiniteAnimations(menu);
  expect((await share.boundingBox())!.height).toBeGreaterThanOrEqual(44);
  await share.tap();
  await expect(menu).toBeHidden();
  const dialog = testPage.getByRole("dialog", { name: "Share this task" });
  await expect(dialog.getByRole("button", { name: "Publish to GitHub Gist" })).toBeVisible();
  await prCapture.screenshot("share-preview");
  await testPage.keyboard.press("Escape");
  await expect(opener).toBeFocused();
  await expect(editor).toHaveText("Draft to keep");
});

test("keeps Usage available in the archived mobile transcript", async ({
  testPage,
  apiClient,
  seedData,
  prCapture,
}) => {
  test.setTimeout(60_000);
  const { taskId } = await openConversationUsageTask(
    testPage,
    apiClient,
    seedData,
    "Archived mobile conversation usage",
  );
  await apiClient.archiveTask(taskId);
  await testPage.goto(`/t/${taskId}`);
  await new SessionPage(testPage).waitForLoad();

  await expect(testPage.getByTestId("task-unarchive-button")).toBeVisible();
  const archivedFooter = testPage.getByTestId("archived-chat-footer");
  const trigger = archivedFooter.getByTestId("conversation-usage-trigger");
  await expect(trigger).toBeVisible();
  await prCapture.screenshot("archived");
  await expect(trigger).toHaveAccessibleName("Usage");
  const triggerBox = await trigger.boundingBox();
  expect(triggerBox).not.toBeNull();
  expect(triggerBox!.width).toBeGreaterThanOrEqual(44);
  expect(triggerBox!.height).toBeGreaterThanOrEqual(44);
  await trigger.tap();

  const drawer = testPage.getByTestId("conversation-usage-drawer");
  await expect(drawer).toBeVisible();
  await expect(drawer.getByTestId("usage-turn-summary")).toContainText("1,200");
});

test("pending usage reports a failed read and recovers in the same drawer", async ({
  testPage,
  apiClient,
  seedData,
  prCapture,
}) => {
  const { taskId, sessionId, session } = await openConversationUsageTask(
    testPage,
    apiClient,
    seedData,
    "Phone usage recovery",
  );
  const path = `/api/v1/tasks/${taskId}/sessions/${sessionId}/usage`;
  const url = (candidate: URL) => candidate.pathname === path;
  let release!: () => void;
  const gate = new Promise<void>((resolve) => {
    release = resolve;
  });
  let fail = true;
  await testPage.route(url, async (route) => {
    if (!fail) return route.fallback();
    await gate;
    await route.fulfill({ status: 503, json: { error: "Usage unavailable" } });
  });
  try {
    await testPage.reload();
    await session.waitForLoad();
    await testPage.getByTestId("app-nav-trigger").tap();
    await testPage.getByTestId("conversation-usage-trigger").tap();
    const drawer = testPage.getByTestId("conversation-usage-drawer");
    await expect(drawer.getByRole("status")).toBeVisible();
    await prCapture.screenshot("pending");
    release();
    await expect(drawer.getByRole("alert")).toBeVisible();
    await prCapture.screenshot("error");
    fail = false;
    await drawer.getByRole("alert").getByRole("button").tap();
    await expect(drawer.getByTestId("usage-turn-summary")).toContainText("1,200");
    await expect(drawer.getByRole("alert")).toBeHidden();
    await prCapture.screenshot("recovered");
  } finally {
    release();
  }
});

test("switching sessions ignores late totals", async ({ testPage, apiClient, seedData }) => {
  const { taskId, sessionId, session } = await openConversationUsageTask(
    testPage,
    apiClient,
    seedData,
    "Phone session usage",
  );
  let release!: () => void;
  const gate = new Promise<void>((resolve) => {
    release = resolve;
  });
  const first = `/api/v1/tasks/${taskId}/sessions/${sessionId}/usage`;
  await testPage.route(
    (url) => url.pathname === first,
    async (route) => {
      await gate;
      await route.fulfill({ json: totals(sessionId) });
    },
  );
  try {
    const pending = testPage.waitForRequest((req) => new URL(req.url()).pathname === first);
    await testPage.reload();
    await session.waitForLoad();
    await pending;
    await expect(session.activeChat()).toHaveAttribute("data-session-id", sessionId);
    const second = await apiClient.seedTaskSession(taskId, {
      state: "WAITING_FOR_INPUT",
      sessionId: `secondary-${taskId}`,
      repositoryId: seedData.repositoryId,
      agentProfileId: seedData.agentProfileId,
    });
    const root = `/api/v1/tasks/${taskId}/sessions/${second.session_id}/usage`;
    await testPage.route(
      (url) => url.pathname.startsWith(root),
      (route) =>
        route.fulfill({
          json:
            new URL(route.request().url()).pathname === root
              ? { ...totals(second.session_id), tokens_in: 1600, tokens_total: 2400 }
              : { turns: [] },
        }),
    );

    await openPhoneTaskContext(testPage);
    await testPage.getByTestId(`mobile-session-row-${second.session_id}`).tap();
    await expect(session.activeChat()).toHaveAttribute("data-session-id", second.session_id);
    const late = testPage.waitForResponse((r) => new URL(r.url()).pathname === first, {
      timeout: 10000,
    });
    release();
    await late;
    await testPage.getByTestId("app-nav-trigger").tap();
    await testPage.getByTestId("conversation-usage-trigger").tap();
    const drawer = testPage.getByTestId("conversation-usage-drawer");
    await expect(drawer).toContainText("2,400");
    await expect(drawer).not.toContainText("1,200");
  } finally {
    release();
  }
});

/** A task without agent work, in the shape the usage endpoint returns. */
function emptyWorkflowUsage(taskId: string) {
  const usage = {
    tokens: { in: "0", cached_read: "0", cached_write: "0", out: "0", thought: "0", total: "0" },
    events: 0,
    unpriced_events: 0,
    estimated_events: 0,
  };
  return {
    task_id: taskId,
    as_of: new Date().toISOString(),
    session_count: 0,
    totals: { usage, turns: 0, unpriced_turns: 0, covered_turns: 0 },
    steps: [],
    visit_count: 0,
    hidden_visits: 0,
  };
}

test("a task without usage or visits shows empty Usage", async ({
  testPage,
  apiClient,
  seedData,
  prCapture,
}) => {
  const { taskId, sessionId, session } = await openConversationUsageTask(
    testPage,
    apiClient,
    seedData,
    "Empty phone usage",
  );
  const root = `/api/v1/tasks/${taskId}/sessions/${sessionId}/usage`;
  await testPage.route(
    (url) => url.pathname.startsWith(root),
    (route) =>
      route.fulfill({
        json:
          new URL(route.request().url()).pathname === root
            ? { event_count: 0, tokens_total: 0 }
            : { turns: [] },
      }),
  );
  await testPage.route(`**/api/v1/tasks/${taskId}/usage/workflow`, (route) =>
    route.fulfill({ json: emptyWorkflowUsage(taskId) }),
  );
  await testPage.reload();
  await session.waitForLoad();
  await testPage.getByTestId("app-nav-trigger").tap();
  await testPage.getByTestId("conversation-usage-trigger").tap();
  const drawer = testPage.getByTestId("conversation-usage-drawer");
  await expect(drawer.getByTestId("conversation-usage-content")).toContainText("Not available");
  await drawer.getByRole("tab", { name: "Workflow" }).tap();
  await expect(drawer.getByTestId("workflow-usage-empty")).toBeVisible();
  await prCapture.screenshot("unavailable");
});
