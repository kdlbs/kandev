import { expect, type Page, type Locator, type TestInfo } from "@playwright/test";
import type { SeedData } from "../../fixtures/test-base";
import type { ApiClient } from "../../helpers/api-client";
import { waitForHttp } from "../../helpers/causal-waits";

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

export async function stubPopulatedSubscriptions(
  page: Page,
  taskId: string,
  sessionId = "worker",
  targetLabel = "Worker session",
  options: {
    includePanelRows?: boolean;
    targetTaskId?: string;
    targetTaskTitle?: string;
    targetSessionId?: string;
    targetSessionName?: string;
    linkedTaskId?: string;
    linkedTaskTitle?: string;
  } = {},
) {
  const subscriptionId = "fixture-agent-subscription";
  const now = new Date().toISOString();
  const targetTaskId = options.targetTaskId ?? taskId;
  const targetSessionId = options.targetSessionId ?? "fixture-target-session";
  const targetTaskTitle = options.targetTaskTitle ?? "Subscriptions fixture task";
  const activeSubscription = {
    id: subscriptionId,
    subscriber_task_id: taskId,
    subscriber_session_id: sessionId,
    target_kind: "session",
    target_key: `session:${targetSessionId}`,
    target_task_id: targetTaskId,
    target_session_id: targetSessionId,
    target_label: targetLabel,
    target_task_title: targetTaskTitle,
    target_session_name: options.targetSessionName ?? targetLabel,
    subscriber_task_title: "Release coordinator",
    subscriber_session_name: "Watcher session",
    mode: "observe",
    events: ["settled"],
    status: "active",
    revision: 1,
    wake_count: 2,
    last_event: "settled",
    last_wake_at: now,
    created_at: now,
    updated_at: now,
  };
  let removed = false;
  let includeExtraPanelRows = options.includePanelRows ?? false;
  let includeOtherSession = false;
  let retryAttempt = 0;
  let revision = 1;
  let readCount = 0;
  let removeCount = 0;
  let failRemoval = false;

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
      const watching = removed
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
            {
              ...activeSubscription,
              id: "fixture-watching-wait",
              mode: "wait",
              events: ["settled"],
              last_event: undefined,
              last_wake_at: undefined,
              wake_count: 0,
            },
          ];
      if (includeExtraPanelRows && !removed) {
        watching.push(
          {
            ...activeSubscription,
            id: "fixture-watching-stalled",
            target_kind: "change_request",
            target_key: "github:acme/app#57",
            target_label: "acme/app#57",
            last_event: "checks_stalled",
            events: ["checks_finished", "checks_stalled"],
          },
          {
            ...activeSubscription,
            id: "fixture-watching-pr",
            target_kind: "change_request",
            target_key: "github:acme/app#42",
            target_label: "acme/app#42",
            target_url: "https://github.test/acme/app/pull/42",
            last_event: "checks_finished",
            events: ["checks_finished", "new_feedback"],
            last_observed_at: now,
          },
        );
      }
      if (options.linkedTaskId && !removed) {
        watching.push({
          ...activeSubscription,
          id: "fixture-watching-task",
          target_kind: "task",
          target_key: `task:${options.linkedTaskId}`,
          target_task_id: options.linkedTaskId,
          target_session_id: undefined,
          target_task_title: options.linkedTaskTitle ?? "Linked task",
          target_session_name: undefined,
          target_label: options.linkedTaskTitle ?? "Linked task",
        });
      }
      if (includeOtherSession && !removed) {
        watching.push({
          ...activeSubscription,
          id: "fixture-watching-second-session",
          subscriber_session_id: "other-session",
          subscriber_session_name: "Deploy session",
        });
      }
      await route.fulfill({
        status: 200,
        contentType: "application/json",
        body: JSON.stringify({
          watching,
          watched_by: [
            { ...activeSubscription, id: "fixture-watched-observe", mode: "observe" },
            { ...activeSubscription, id: "fixture-waiting-subscription", mode: "wait" },
          ],
          history,
          pr_automation: includeExtraPanelRows
            ? [
                {
                  provider: "github",
                  number: 42,
                  title: "Fix login redirect",
                  url: "https://github.test/acme/app/pull/42",
                  switches: ["auto_fix"],
                },
              ]
            : [],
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
      if (failRemoval) {
        failRemoval = false;
        await route.fulfill({
          status: 503,
          contentType: "application/json",
          body: JSON.stringify({ error: "temporary removal failure" }),
        });
        return;
      }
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
    failNextRemoval() {
      failRemoval = true;
    },
    setRetryAttempt(attempt: number) {
      retryAttempt = attempt;
      revision += 1;
    },
    setAdditionalSession(enabled: boolean) {
      includeOtherSession = enabled;
    },
    setPanelRows(enabled: boolean) {
      includeExtraPanelRows = enabled;
    },
    readCount: () => readCount,
    removeCount: () => removeCount,
  };
}

export async function linkAutomationPullRequest(
  apiClient: ApiClient,
  seedData: SeedData,
  taskId: string,
) {
  await apiClient.mockGitHubReset();
  await apiClient.mockGitHubSetUser("test-user");
  await apiClient.mockGitHubAssociateTaskPR({
    task_id: taskId,
    workspace_id: seedData.workspaceId,
    repository_id: seedData.repositoryId,
    owner: "acme",
    repo: "app",
    pr_number: 42,
    pr_url: "https://github.test/acme/app/pull/42",
    pr_title: "Fix login redirect",
    head_branch: "fix/login-redirect",
    base_branch: "main",
    author_login: "test-user",
    state: "open",
    checks_state: "success",
  });
}

/** The panel's PR status chip must lead to the switches it describes. */
export async function assertAutomationSwitchesReachable(
  page: Page,
  panel: Locator,
  mobile: boolean,
) {
  const section = panel.getByTestId("subscriptions-pr-automation");
  await expect(section.getByTestId("subscription-pr-automation-github-42")).toContainText(
    "On: Auto-fix",
  );
  const chip = section.getByTestId("pr-status-chip");
  if (mobile) await chip.tap();
  else await chip.hover();
  await expect(page.getByTestId("pr-ci-automation-controls")).toBeVisible();
  await page.keyboard.press("Escape");
  await expect(page.getByTestId("pr-ci-automation-controls")).toBeHidden();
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
      const detailsToggle = row.getByTestId(
        `subscription-details-toggle-${subscription.subscriptionId}`,
      );
      const details = row.getByTestId(`subscription-details-${subscription.subscriptionId}`);
      if (surface === "phone") await detailsToggle.tap();
      else await detailsToggle.click();
      await expect(details).toContainText("Next retry at");
      if (surface === "phone") await detailsToggle.tap();
      else await detailsToggle.click();
    } else await expect(pending).toHaveCount(0);
    await expect(
      row.getByTestId(`subscription-remove-${subscription.subscriptionId}`),
    ).toBeVisible();
    await panel.screenshot({ path: testInfo.outputPath(`${surface}-${name}.png`) });
  }
}

export async function openWatchSummary(page: Page, mobile: boolean, testInfo: TestInfo) {
  const chip = page.getByTestId("subscription-watch-chip");
  await expect(chip).toContainText("Watching (2)");
  await expect(page.locator('[data-testid^="session-tab-subscription-count-"]')).toHaveCount(0);
  if (mobile) {
    const box = await chip.boundingBox();
    expect(box!.height).toBeGreaterThanOrEqual(44);
    await chip.tap();
  } else {
    await chip.focus();
    await page.keyboard.press("Enter");
  }
  const summary = page.getByTestId(
    mobile ? "subscription-watch-drawer" : "subscription-watch-popover",
  );
  await expect(summary).toBeVisible();
  await expect(summary).toContainText("Worker session");
  const conditions = summary.getByTestId("subscription-conditions");
  await expect(conditions).toHaveText(["Notify when: Finishes", "Notify when: Finishes"]);
  await expect(summary).toContainText("Agent is waiting");
  await page.screenshot({
    animations: "disabled",
    path: testInfo.outputPath(mobile ? "watch-chip-phone.png" : "watch-chip-desktop.png"),
  });
  await summary.getByTestId("subscription-watch-view-all").click();
  await expect(summary).toBeHidden();
}

export async function removeFromWatchSummary(
  page: Page,
  mobile: boolean,
  subscriptionId: string,
  testInfo: TestInfo,
) {
  const chip = page.getByTestId("subscription-watch-chip");
  await expect(chip).toContainText("Watching (2)");
  const composer = page.locator('[contenteditable="true"]').last();
  await composer.fill("Keep this unsent draft");
  await chip.click();
  const summary = page.getByTestId(
    mobile ? "subscription-watch-drawer" : "subscription-watch-popover",
  );
  const anchor = await chip.boundingBox();
  await summary.getByTestId(`subscription-remove-${subscriptionId}`).click();
  const confirmation = page.getByTestId("subscription-remove-dialog");
  await confirmation.getByRole("button", { name: "Cancel", exact: true }).click();
  await expect(summary.getByTestId(`subscription-row-${subscriptionId}`)).toBeVisible();
  await summary.getByTestId(`subscription-remove-${subscriptionId}`).click();
  await confirmation.getByTestId("subscription-remove-confirm").click();
  await expect(summary.getByTestId("subscriptions-remove-error")).toBeVisible();
  await expect(chip).toContainText("Watching (2)");
  await page.screenshot({
    animations: "disabled",
    path: testInfo.outputPath(`watch-${mobile ? "phone" : "desktop"}-remove-error.png`),
  });
  await summary.getByTestId(`subscription-remove-${subscriptionId}`).click();
  await confirmation.getByTestId("subscription-remove-confirm").click();
  await expect(summary).toContainText("This session is not watching anything.");
  await expect(chip).toBeHidden();
  if (!mobile) {
    await expect.poll(async () => (await summary.boundingBox())?.x).toBeCloseTo(anchor!.x, 0);
  }
  await page.screenshot({
    animations: "disabled",
    path: testInfo.outputPath(`watch-${mobile ? "phone" : "desktop"}-removed.png`),
  });
  if (mobile) await summary.getByRole("button", { name: "Close", exact: true }).click();
  else await page.keyboard.press("Escape");
  await expect(summary).toBeHidden();
  await expect(composer).toContainText("Keep this unsent draft");
  await expect(composer).toBeFocused();
}

export async function inspectWatchResponsive(
  page: Page,
  taskId: string,
  mobile: boolean,
  testInfo: TestInfo,
) {
  const viewports = mobile
    ? [
        { width: 375, height: 812 },
        { width: 568, height: 320 },
        { width: 768, height: 1024 },
      ]
    : [
        { width: 767, height: 812 },
        { width: 768, height: 1024 },
      ];
  for (const viewport of viewports) {
    await page.setViewportSize(viewport);
    const subscriptionsLoaded = waitForHttp(
      page,
      "GET",
      new RegExp(`/api/v1/tasks/${taskId}/subscriptions$`),
    );
    await page.goto(`/t/${taskId}`);
    await subscriptionsLoaded;
    const chip = page.getByTestId("subscription-watch-chip");
    // The chip also needs the chat composer, which can render well after this read.
    await expect(chip).toBeVisible({ timeout: 15_000 });
    await chip.click();
    const drawer = mobile || viewport.width < 768;
    const summary = page.getByTestId(
      drawer ? "subscription-watch-drawer" : "subscription-watch-popover",
    );
    await expect(summary).toBeVisible();
    const lastRemove = summary.getByTestId("subscription-remove-fixture-watching-wait");
    await lastRemove.scrollIntoViewIfNeeded();
    await expect(lastRemove).toBeInViewport();
    expect(await summary.evaluate((el) => el.scrollWidth <= el.clientWidth + 1)).toBe(true);
    // Boxes are scaled while the surface animates in.
    await summary.evaluate((el) =>
      Promise.all(el.getAnimations({ subtree: true }).map((animation) => animation.finished)),
    );
    const target = (await lastRemove.boundingBox())!;
    expect(Math.min(target.width, target.height)).toBeGreaterThanOrEqual(drawer ? 44 : 28);
    const row = await summary.getByTestId("subscription-row-fixture-watching-wait").boundingBox();
    expect(row!.height).toBeLessThanOrEqual(drawer ? 60 : 50);
    await page.screenshot({
      animations: "disabled",
      path: testInfo.outputPath(`watch-${mobile ? "touch" : "fine"}-${viewport.width}.png`),
    });
    await lastRemove.click();
    const confirmation = page.getByTestId("subscription-remove-dialog");
    await expect(confirmation).toBeVisible();
    await page.keyboard.press("Escape");
  }
}

export async function expireFocusedWatch(page: Page, taskId: string) {
  const chip = page.getByTestId("subscription-watch-chip");
  await expect(chip).toContainText("Watching (2)");
  await chip.focus();
  await expect(chip).toBeFocused();
  await page.evaluate((id) => {
    const state = (
      window as Window & {
        __KANDEV_E2E_STORE__: import("zustand").StoreApi<import("@/lib/state/store").AppState>;
      }
    ).__KANDEV_E2E_STORE__.getState();
    const token = state.beginAgentSubscriptionsRead(id);
    state.applyAgentSubscriptionsSnapshot(id, token, {
      watching: [],
      watched_by: [],
      history: [],
      pr_automation: [],
    });
  }, taskId);
  await expect(chip).toHaveCount(0);
  await expect(page.locator('[contenteditable="true"]').last()).toBeFocused();
}
