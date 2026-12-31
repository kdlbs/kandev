import { expect, type Locator, type Page } from "@playwright/test";
import type { ApiClient } from "../../helpers/api-client";
import type { SeedData } from "../../fixtures/test-base";
import { SessionPage } from "../../pages/session-page";

export const LAST_LINE = "This is the last line of the queued message.";
export const SHORT_MESSAGE = "Please fix the login test";

const LONG_MESSAGE = [
  ...Array.from({ length: 24 }, (_, index) => `Step ${index + 1}: check this part of the plan.`),
  LAST_LINE,
].join("\n\n");

/** Opens the queue of an idle session with a long message between two short ones. */
export async function openQueueWithLongMessage(page: Page, api: ApiClient, seed: SeedData) {
  const task = await api.createTask(seed.workspaceId, "Read a long queued message", {
    workflow_id: seed.workflowId,
    workflow_step_id: seed.startStepId,
    repository_ids: [seed.repositoryId],
  });
  const { session_id: sessionId } = await api.seedTaskSession(task.id, {
    state: "IDLE",
    agentProfileId: seed.agentProfileId,
  });
  const identity = await api.getQueueSessionIdentity(task.id, sessionId);
  await api.setQueueAutoRun(identity, false);
  await api.setQueueAutoMerge(identity, false);
  for (const content of ["First", LONG_MESSAGE, SHORT_MESSAGE]) {
    await api.queueMessage(identity, content);
  }

  await page.goto(`/t/${task.id}`);
  const session = new SessionPage(page);
  await session.waitForLoad();
  const chat = session.activeChat();
  await chat.getByTestId("queue-chip").click();
  const panel = chat.getByTestId("queued-ghost-list");
  const rows = panel.getByTestId("queue-entry");
  await expect(rows).toHaveCount(3);
  const row = rows.nth(1);
  return {
    panel,
    rows,
    row,
    scrollRegion: panel.getByTestId("queue-scroll-region"),
    text: row.getByTestId("queue-entry-text"),
    toggle: row.getByTestId("queue-entry-expand"),
    lastLine: row.getByText(LAST_LINE),
  };
}

/** The opened message is laid out completely, and only the queue list scrolls. */
export async function expectCompleteInSingleScroller(panel: Locator, text: Locator): Promise<void> {
  await expect(text).toHaveAttribute("data-expanded", "true");
  expect(await text.evaluate((element) => element.scrollHeight - element.clientHeight)).toBe(0);
  const scrollOwners = await panel.evaluate((element) =>
    [element, ...element.querySelectorAll<HTMLElement>("*")]
      .filter((candidate) => /auto|scroll/.test(getComputedStyle(candidate).overflowY))
      .map((candidate) => (candidate as HTMLElement).dataset.testid),
  );
  expect(scrollOwners).toEqual(["queue-scroll-region"]);
}
