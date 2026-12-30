import { expect, type Page, type Locator, type TestInfo } from "@playwright/test";
import type { SeedData } from "../../fixtures/test-base";
import type { ApiClient } from "../../helpers/api-client";

export async function createSubscriptionsTask(
  apiClient: ApiClient,
  seedData: SeedData,
  title: string,
) {
  const task = await apiClient.createTask(seedData.workspaceId, title, {
    description: title,
    workflow_id: seedData.workflowId,
    workflow_step_id: seedData.startStepId,
    agent_profile_id: seedData.agentProfileId,
    repository_ids: [seedData.repositoryId],
  });
  await apiClient.seedTaskSession(task.id, {
    state: "IDLE",
    agentProfileId: seedData.agentProfileId,
  });
  return task.id;
}

export async function failSubscriptionReadsUntilRetry(page: Page, taskId: string) {
  let readCount = 0;
  let retryAllowed = false;
  await page.route(
    (url) => url.pathname.endsWith(`/api/v1/tasks/${taskId}/subscriptions`),
    async (route) => {
      if (route.request().method() !== "GET") {
        await route.continue();
        return;
      }
      readCount += 1;
      if (!retryAllowed) {
        await route.fulfill({
          status: 503,
          contentType: "application/json",
          body: JSON.stringify({ error: "temporarily unavailable" }),
        });
        return;
      }
      await route.continue();
    },
  );
  return {
    readCount: () => readCount,
    allowRetry: () => {
      retryAllowed = true;
    },
  };
}

export async function stubPopulatedSubscriptions(page: Page, taskId: string) {
  const subscriptionId = "fixture-agent-subscription";
  const now = new Date().toISOString();
  const activeSubscription = {
    id: subscriptionId,
    subscriber_task_id: taskId,
    subscriber_session_id: "worker",
    target_kind: "session",
    target_key: "session:fixture-target-session",
    target_task_id: taskId,
    target_session_id: "fixture-target-session",
    target_label: "Worker session",
    mode: "observe",
    events: ["settled"],
    status: "active",
    revision: 1,
    wake_count: 0,
    created_at: now,
    updated_at: now,
  };
  let removed = false;
  let retryAttempt = 0;
  let revision = 1;
  let readCount = 0;
  let removeCount = 0;

  await page.route(
    (url) => url.pathname === `/api/v1/tasks/${taskId}/subscriptions`,
    async (route) => {
      if (route.request().method() !== "GET") {
        await route.continue();
        return;
      }

      readCount += 1;
      const history = removed
        ? [
            {
              ...activeSubscription,
              status: "ended",
              end_reason: "removed_by_user",
              revision: revision + 1,
              ended_at: now,
            },
          ]
        : [];
      await route.fulfill({
        status: 200,
        contentType: "application/json",
        body: JSON.stringify({
          watching: removed
            ? []
            : [
                {
                  ...activeSubscription,
                  revision,
                  occurrences: retryAttempt
                    ? {
                        settled: {
                          pending: {
                            occurrence_id: "fixture-occurrence",
                            state: "queued",
                            retry_attempt: retryAttempt,
                            next_retry_at: new Date(Date.now() + 30_000).toISOString(),
                            last_retry_code: "dispatch",
                          },
                        },
                      }
                    : undefined,
                },
                { ...activeSubscription, id: "fixture-watching-wait", mode: "wait" },
              ],
          watched_by: [
            { ...activeSubscription, id: "fixture-watched-observe", mode: "observe" },
            { ...activeSubscription, id: "fixture-waiting-subscription", mode: "wait" },
          ],
          history,
          pr_automation: [],
        }),
      });
    },
  );
  await page.route(
    (url) => url.pathname === `/api/v1/agent-subscriptions/${subscriptionId}`,
    async (route) => {
      if (route.request().method() !== "DELETE") {
        await route.continue();
        return;
      }

      removeCount += 1;
      removed = true;
      await route.fulfill({
        status: 200,
        contentType: "application/json",
        body: JSON.stringify({ ended: true }),
      });
    },
  );

  return {
    subscriptionId,
    setRetryAttempt(attempt: number) {
      retryAttempt = attempt;
      revision += 1;
    },
    readCount: () => readCount,
    removeCount: () => removeCount,
  };
}

export async function openDesktopSubscriptionsPanel(page: Page) {
  const addPanel = page.getByTestId("dockview-add-panel-btn").first();
  await expect(addPanel).toBeVisible();
  await addPanel.click();
  const entry = page.getByTestId("add-panel-subscriptions");
  await expect(entry).toBeVisible();
  await entry.click();
  await expect(entry).toBeHidden();
  await expect(page.getByTestId("subscriptions-panel")).toBeVisible();
}

export async function openPhoneSubscriptionsPanel(page: Page) {
  await page.getByTestId("mobile-task-views-trigger").tap();
  const sheet = page.getByTestId("mobile-task-views-sheet");
  await expect(sheet).toBeVisible();
  await sheet.getByTestId("mobile-subscriptions-open").tap();
  await expect(sheet).toBeHidden();
  await expect(page.getByTestId("subscriptions-mobile-panel")).toBeVisible();
}

export async function assertSubscriptionRetryStates(
  panel: Locator,
  subscription: Awaited<ReturnType<typeof stubPopulatedSubscriptions>>,
  refresh: () => Promise<void>,
  surface: "desktop" | "phone",
  testInfo: TestInfo,
) {
  const row = panel.getByTestId(`subscription-row-${subscription.subscriptionId}`);
  for (const [attempt, label, name] of [
    [1, "Retrying delivery", "retrying"],
    [5, "Delivery delayed", "delayed"],
    [0, "", "recovered"],
  ] as const) {
    subscription.setRetryAttempt(attempt);
    await refresh();
    const pending = row.getByRole("status");
    if (attempt) {
      await expect(pending).toContainText(label);
      await expect(pending).toContainText("Next retry at");
    } else await expect(pending).toHaveCount(0);
    await expect(
      row.getByTestId(`subscription-remove-${subscription.subscriptionId}`),
    ).toBeVisible();
    await panel.screenshot({ path: testInfo.outputPath(`${surface}-${name}.png`) });
  }
}
