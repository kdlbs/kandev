import { randomUUID } from "node:crypto";
import { expect, type Page, type TestInfo } from "@playwright/test";
import type { SeedData } from "../../fixtures/test-base";
import type { ApiClient } from "../../helpers/api-client";
import { SessionPage } from "../../pages/session-page";
import { createSubscriptionsTask } from "./subscriptions-panel-helpers";
import type {
  AgentSubscription,
  TaskAgentSubscriptions,
} from "@/lib/api/domains/agent-subscriptions-api";
import type { AppState } from "@/lib/state/store";
import type { StoreApi } from "zustand";

export async function runWatchRecovery(
  apiClient: ApiClient,
  seedData: SeedData,
  testPage: Page,
  testInfo: TestInfo,
) {
  const taskId = await createSubscriptionsTask(apiClient, seedData, "Watch recovery and scope");
  const first = (await apiClient.listTaskSessions(taskId)).sessions[0].id;
  const second = (
    await apiClient.seedTaskSession(taskId, {
      sessionId: randomUUID(),
      state: "IDLE",
      agentProfileId: seedData.agentProfileId,
    })
  ).session_id;
  expect(second).not.toBe(first);
  const rows = makeRows(taskId, first, second);
  const data: TaskAgentSubscriptions = {
    watching: rows,
    watched_by: [],
    history: [],
    pr_automation: [],
  };
  let initialError = true;
  let reads = 0;
  await testPage.route(
    (url) => url.pathname === `/api/v1/tasks/${taskId}/subscriptions`,
    (route) => {
      reads += 1;
      return route.fulfill({
        status: initialError ? 503 : 200,
        contentType: "application/json",
        body: JSON.stringify(initialError ? { error: "unavailable" } : data),
      });
    },
  );
  await testPage.goto(`/t/${taskId}`);
  const session = new SessionPage(testPage);
  await session.waitForLoad();
  const mobile = !!testInfo.project.use.isMobile;
  const chip = testPage.locator('[data-testid="subscription-watch-chip"]:visible');
  await expect(chip).toHaveText("Subscriptions");
  await chip.click();
  const summary = testPage.getByTestId(
    mobile ? "subscription-watch-drawer" : "subscription-watch-popover",
  );
  initialError = false;
  await summary.getByTestId("subscriptions-retry").click();
  await expect(chip).toContainText("Watching (");
  await testPage.keyboard.press("Escape");
  await switchSession(testPage, first, mobile);
  await expect(chip).toHaveText("Watching (2)");
  await chip.click();
  await expect(summary.getByTestId("subscription-row-ended")).toHaveCount(0);
  await expect(summary.getByTestId("subscription-row-other")).toHaveCount(0);
  await updateReadState(testPage, taskId, "loading");
  await expect(summary.getByTestId("subscriptions-loading")).toHaveCount(0);
  await expect(summary.getByTestId("subscriptions-refreshing")).toHaveClass(/sr-only/);
  await expect(summary.getByTestId("subscription-row-first")).toBeVisible();
  await updateReadState(testPage, taskId, "error");
  await expect(chip).toHaveAccessibleName(/Watching 2 subscriptions.*Couldn't load/);
  await expect(summary.getByTestId("subscriptions-retry")).toBeVisible();
  await testPage.screenshot({
    animations: "disabled",
    path: testInfo.outputPath("watch-cached-error.png"),
  });
  await testPage.keyboard.press("Escape");
  const readsBeforeSwitch = reads;
  await switchSession(testPage, second, mobile);
  await expect(chip).toHaveText("Watching (1)");
  await switchSession(testPage, first, mobile);
  await expect(chip).toHaveText("Watching (2)");
  await chip.click();
  expect(reads).toBe(readsBeforeSwitch);
  await updateReadState(testPage, taskId, "empty-error");
  await expect(chip).toHaveCount(0);
  await expect(summary.getByTestId("subscriptions-retry")).toBeVisible();
  await testPage.keyboard.press("Escape");
  await expect(chip).toHaveCount(0);
}

function makeRows(taskId: string, first: string, second: string): AgentSubscription[] {
  const row: AgentSubscription = {
    id: "first",
    subscriber_task_id: taskId,
    subscriber_session_id: first,
    target_task_id: taskId,
    target_kind: "session",
    target_key: "session:target",
    target_label: "First target",
    events: ["settled"],
    status: "active",
    mode: "observe",
    revision: 1,
    wake_count: 0,
    created_at: new Date().toISOString(),
    updated_at: new Date().toISOString(),
  };
  return [
    row,
    { ...row, id: "wait", mode: "wait" },
    { ...row, id: "ended", status: "ended" },
    { ...row, id: "other", subscriber_session_id: second },
  ];
}

async function switchSession(page: import("@playwright/test").Page, id: string, mobile: boolean) {
  if (mobile) {
    await page.getByTestId("mobile-task-picker-trigger").click();
    await page.getByTestId(`mobile-session-row-${id}`).click();
  } else await page.getByTestId(`session-tab-${id}`).click();
}

async function updateReadState(
  page: import("@playwright/test").Page,
  taskId: string,
  status: "loading" | "error" | "empty-error",
) {
  await page.evaluate(
    ({ id, status }) => {
      const state = (
        window as Window & { __KANDEV_E2E_STORE__: StoreApi<AppState> }
      ).__KANDEV_E2E_STORE__.getState();
      const token = state.beginAgentSubscriptionsRead(id);
      if (status === "empty-error")
        state.applyAgentSubscriptionsSnapshot(id, token, {
          watching: [],
          watched_by: [],
          history: [],
          pr_automation: [],
        });
      if (status !== "loading") state.failAgentSubscriptionsRead(id, token);
    },
    { id: taskId, status },
  );
}
