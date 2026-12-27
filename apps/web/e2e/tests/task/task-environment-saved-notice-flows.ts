import { expect, type Locator, type Page } from "@playwright/test";
import type { SeedData } from "../../fixtures/test-base";
import type { ApiClient } from "../../helpers/api-client";
import { switchMobileTaskView } from "../../helpers/mobile-task-views";
import { openTaskSession } from "../../helpers/session";
import { SessionPage } from "../../pages/session-page";
import {
  captureEnvironmentSurface,
  chooseBindingSecret,
  cleanupEnvironmentTask,
  expectNoHorizontalOverflow,
  openDesktopEnvironmentPanel,
  openPhoneEnvironmentPanel,
  repositoryBindingKeys,
  seedEnvironmentTask,
  type EnvironmentFixture,
} from "./task-environment-panel-helpers";
import { warmResumeWithoutReprovisioning } from "./task-environment-freshness-flows";
import { routePendingEnvironmentResponses } from "./task-environment-freshness-journeys";

const SAVED_KEY = "E2E_SAVED_NOTICE_KEY";
const CHAT_WARNING = "env-chat-warning";
const DISMISS = "env-chat-warning-dismiss";

async function press(locator: Locator, mobile: boolean): Promise<void> {
  if (mobile) await locator.tap();
  else await locator.click();
}

async function showChat(page: Page, mobile: boolean): Promise<void> {
  if (mobile) await switchMobileTaskView(page, "Chat");
  else await new SessionPage(page).clickSessionChatTab();
}

/** Resolves with the response of the next binding write for the repository. */
function repositoryBindingWrite(page: Page, repositoryId: string) {
  return page.waitForResponse(
    (response) =>
      response.request().method() === "PATCH" &&
      new URL(response.url()).pathname === `/api/v1/repositories/${repositoryId}`,
  );
}

async function saveBindingFromPanel(
  page: Page,
  apiClient: ApiClient,
  seedData: SeedData,
  fixture: EnvironmentFixture,
  mobile: boolean,
): Promise<void> {
  const panel = mobile
    ? await openPhoneEnvironmentPanel(page)
    : await openDesktopEnvironmentPanel(page);
  await press(panel.getByTestId(`env-binding-add-${seedData.repositoryId}`), mobile);
  const editor = page.getByTestId("env-binding-editor");
  await expect(editor).toBeVisible();
  await page.getByTestId("env-binding-key").fill(SAVED_KEY);
  await chooseBindingSecret(page, fixture.secretName, mobile);
  const saved = repositoryBindingWrite(page, seedData.repositoryId);
  await press(page.getByTestId("env-binding-save"), mobile);
  expect((await saved).ok()).toBe(true);
  await expect(editor).toHaveCount(0);
  await expect
    .poll(() => repositoryBindingKeys(apiClient, seedData.repositoryId))
    .toContain(SAVED_KEY);
}

async function removeSavedBindingFromPanel(
  page: Page,
  apiClient: ApiClient,
  seedData: SeedData,
  mobile: boolean,
): Promise<Locator> {
  const panel = mobile
    ? await openPhoneEnvironmentPanel(page)
    : await openDesktopEnvironmentPanel(page);
  await press(panel.getByTestId(`env-binding-edit-${seedData.repositoryId}-${SAVED_KEY}`), mobile);
  const removed = repositoryBindingWrite(page, seedData.repositoryId);
  await press(page.getByTestId("env-binding-remove"), mobile);
  expect((await removed).ok()).toBe(true);
  await expect(page.getByTestId("env-binding-editor")).toHaveCount(0);
  await expect
    .poll(() => repositoryBindingKeys(apiClient, seedData.repositoryId))
    .not.toContain(SAVED_KEY);
  return panel;
}

/** AC-010.6: a save that cannot be verified shows an accurate, dismissible chat notice. */
export async function runFreshnessSavedNoticeJourney(
  page: Page,
  apiClient: ApiClient,
  seedData: SeedData,
  mobile: boolean,
  retry: number,
): Promise<void> {
  let fixture: EnvironmentFixture | undefined;
  const suffix = retry ? `retry-${retry}` : undefined;
  try {
    fixture = await seedEnvironmentTask(
      apiClient,
      seedData,
      mobile ? "Phone saved notice" : "Desktop saved notice",
    );
    const pending = await routePendingEnvironmentResponses(page, {
      environment: true,
      recorded: false,
      keys: [],
    });
    await openTaskSession(page, fixture.taskId);
    await saveBindingFromPanel(page, apiClient, seedData, fixture, mobile);
    await showChat(page, mobile);

    const warning = page.getByTestId(CHAT_WARNING);
    await expect(warning).toHaveAttribute("data-state", "saved");
    await expect(warning).toContainText("You changed environment settings");
    await expect(warning).not.toContainText(SAVED_KEY);
    await expect(page.getByTestId("env-chat-warning-open")).toBeVisible();
    const dismiss = page.getByTestId(DISMISS);
    await expect(dismiss).toBeVisible();
    if (mobile) await expectNoHorizontalOverflow(page);
    await captureEnvironmentSurface(
      page,
      mobile ? "phone/saved-notice" : "desktop/saved-notice",
      "After a binding save that cannot be compared, chat says settings changed after the agent started and offers View environment and Dismiss.",
      { suffix },
    );
    await press(dismiss, mobile);
    await expect(warning).toHaveCount(0);

    const requestCount = pending.requestCount();
    pending.setResponse({
      environment: true,
      recorded: true,
      keys: [{ key: SAVED_KEY, change: "added" }],
    });
    await page.evaluate(() => document.dispatchEvent(new Event("visibilitychange")));
    await expect.poll(() => pending.requestCount()).toBeGreaterThan(requestCount);
    await expect(warning).toHaveAttribute("data-state", "pending");
    await expect(page.getByTestId(DISMISS)).toHaveCount(0);
  } finally {
    await cleanupEnvironmentTask(apiClient, seedData, fixture);
  }
}

/** AC-010.5, AC-010.6: undoing a change after a resume leaves no stuck chat warning. */
export async function runFreshnessRevertAfterResumeJourney(
  page: Page,
  apiClient: ApiClient,
  seedData: SeedData,
  mobile: boolean,
): Promise<void> {
  let fixture: EnvironmentFixture | undefined;
  try {
    fixture = await seedEnvironmentTask(
      apiClient,
      seedData,
      mobile ? "Phone revert after resume" : "Desktop revert after resume",
    );
    await openTaskSession(page, fixture.taskId);
    await saveBindingFromPanel(page, apiClient, seedData, fixture, mobile);
    await showChat(page, mobile);
    const warning = page.getByTestId(CHAT_WARNING);
    await expect(warning).toHaveAttribute("data-state", "pending");

    await warmResumeWithoutReprovisioning(apiClient, {
      taskId: fixture.taskId,
      sessionId: fixture.sessionId,
      agentProfileId: seedData.agentProfileId,
      executorProfileId: seedData.worktreeExecutorProfileId,
    });
    await expect(warning).toHaveAttribute("data-state", "pending");

    const panel = await removeSavedBindingFromPanel(page, apiClient, seedData, mobile);
    await expect(panel.getByTestId("env-pending-status")).toHaveAttribute(
      "data-status",
      "untracked",
    );
    await showChat(page, mobile);
    await expect(warning).toHaveAttribute("data-state", "saved");
    await press(page.getByTestId(DISMISS), mobile);
    await expect(warning).toHaveCount(0);
  } finally {
    await cleanupEnvironmentTask(apiClient, seedData, fixture);
  }
}
