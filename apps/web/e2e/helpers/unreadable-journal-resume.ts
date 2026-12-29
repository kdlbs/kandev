import fs from "node:fs/promises";
import path from "node:path";
import { expect, type Page } from "@playwright/test";
import type { SeedData } from "../fixtures/test-base";
import type { BackendContext } from "../fixtures/backend";
import { SessionPage } from "../pages/session-page";
import type { ApiClient } from "./api-client";
import { createSettledHistoryTask } from "./session-entry-recovery";

type Inputs = {
  page: Page;
  apiClient: ApiClient;
  seedData: SeedData;
  backend: BackendContext;
  /** Damage the record while a prompt is still running. */
  inFlight?: boolean;
};

const NOTICE = "Session restored. Some agent output may be missing.";

async function damageJournal(tmpDir: string, sessionId: string): Promise<string> {
  const root = path.join(tmpDir, ".kandev", "agentctl-journals");
  for (const owner of await fs.readdir(root)) {
    if (!owner.includes(sessionId)) continue;
    const journal = path.join(root, owner, "delivery.bbolt");
    // Replace rather than truncate: a process may still have the old file mapped.
    await fs.writeFile(`${journal}.damaged`, "damaged delivery record");
    await fs.rename(`${journal}.damaged`, journal);
    return path.dirname(journal);
  }
  throw new Error(`no delivery journal for session ${sessionId}`);
}

export async function exerciseUnreadableJournalResume({
  page,
  apiClient,
  seedData,
  backend,
  inFlight = false,
}: Inputs) {
  const task = await createSettledHistoryTask(apiClient, seedData, "Damaged delivery record");
  const sessionId = task.session_id!;
  const nativeId = async () => {
    const { session } = await apiClient.getTaskSession(sessionId);
    return (session.metadata?.acp as { session_id?: string } | undefined)?.session_id;
  };
  const before = await nativeId();
  const session = new SessionPage(page);
  if (inFlight) {
    await page.goto(`/t/${task.id}`);
    await session.waitForLoad();
    await session.waitForDirectInput();
    await session.sendMessageViaButton("/slow 120");
    await expect
      .poll(async () => (await apiClient.getTaskSession(sessionId)).session.state)
      .toBe("RUNNING");
    await apiClient.queueMessage(
      await apiClient.getQueueSessionIdentity(task.id, sessionId),
      "queued follow-up",
    );
    await page.goto("/");
  }

  const directory = await damageJournal(backend.tmpDir, sessionId);
  await backend.restart();
  await page.goto(`/t/${task.id}`);
  await session.waitForLoad();

  // Opening the task must not set the damaged file aside.
  const resume = page.getByRole("button", { name: /^Resume/ }).filter({ visible: true });
  await expect(resume).toHaveCount(1, { timeout: 60_000 });
  expect(await fs.readdir(directory)).not.toContainEqual(expect.stringContaining("unreadable"));
  if (!inFlight) {
    await expect(
      page.getByText(/delivery record for this session is damaged/).filter({ visible: true }),
    ).toHaveCount(1);
  }
  await resume.click();

  await expect(page.getByText(NOTICE)).toBeVisible({ timeout: 60_000 });
  if (inFlight) {
    // The prompt stays as a draft when the page left before its send was
    // acknowledged, and a reload can restore it again. Clear until it holds.
    const editor = page.getByTestId("chat-input-editor-shell").locator("[contenteditable=true]");
    await expect(async () => {
      await editor.fill("");
      await session.waitForDirectInput(5_000);
    }).toPass({ timeout: 60_000 });
  } else {
    await session.waitForDirectInput();
  }
  expect(await nativeId()).toBe(before);
  await session.sendMessageViaButton("/e2e:simple-message");
  await session.expectChatResponseVisible("simple mock response", 1, { timeout: 30_000 });
  await expect(page.getByText(NOTICE)).toHaveCount(1);
  // The refused first launch is internal to the one Resume.
  await expect(page.getByText(/open delivery journal/)).toHaveCount(0);
  if (inFlight) {
    await expect(page.getByTestId("user-message-delivery-interrupted")).toBeVisible();
    await expect(page.getByTestId("user-message-delivery-blocked")).toHaveCount(0);
    // Queued work waits for the user; recovery does not release it.
    const identity = await apiClient.getQueueSessionIdentity(task.id, sessionId);
    expect((await apiClient.getQueueStatus(identity)).count).toBe(1);
    // The unproven prompt is neither resent nor shown twice.
    await expect(
      page.getByTestId("user-message-bubble").filter({ hasText: "/slow 120" }),
    ).toHaveCount(1);
  }
  expect(
    (await fs.readdir(directory)).filter((name) => name.includes(".unreadable-")),
  ).toHaveLength(1);
}
