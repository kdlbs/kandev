import { randomUUID } from "node:crypto";
import { expect, type Page } from "@playwright/test";
import type { BackendContext } from "../fixtures/backend";
import type { SeedData } from "../fixtures/test-base";
import type { ApiClient } from "./api-client";
import { withDatabase } from "./interrupted-prompt-recovery";
import { waitForLatestSessionDone } from "./session";
import { watchWs } from "./causal-waits";

export async function verifyQueuedHandoffRecovery(
  page: Page,
  api: ApiClient,
  seed: SeedData,
  backend: BackendContext,
  mobile: boolean,
) {
  const task = await api.createTaskWithAgent(
    seed.workspaceId,
    "Queued handoff recovery",
    seed.agentProfileId,
    {
      description: "/e2e:simple-message",
      workflow_id: seed.workflowId,
      workflow_step_id: seed.startStepId,
      repository_ids: [seed.repositoryId],
    },
  );
  const id = task.session_id;
  if (!id) throw new Error("Missing session");
  await waitForLatestSessionDone(api, task.id, 1, "finish original turn", 60000);
  await api.stopSession({ session_id: id, force: true });
  const entry = randomUUID(),
    attempt = randomUUID(),
    now = new Date().toISOString();
  withDatabase(backend.tmpDir, (db) => {
    db.prepare("UPDATE task_sessions SET state = 'WAITING_FOR_INPUT' WHERE id = ?").run(id);
    db.prepare(
      "INSERT INTO queue_session_state(session_id,auto_run,session_incarnation_id) SELECT id,0,queue_incarnation_id FROM task_sessions WHERE id=? ON CONFLICT(session_id) DO UPDATE SET auto_run=0",
    ).run(id);
    db.prepare(
      "INSERT INTO queue_dispatch_claims(entry_id,session_id,attempt_id,message_json,protocol_mode,submission_id,created_at) VALUES (?,?,?,?,'pending',?,?)",
    ).run(
      entry,
      id,
      attempt,
      JSON.stringify({
        id: entry,
        session_id: id,
        task_id: task.id,
        position: 1,
        content: "Pending peer handoff",
        queued_at: now,
        queued_by: "user",
      }),
      "queue:" + attempt,
      now,
    );
  });
  await backend.restart();
  const read = () =>
    withDatabase(backend.tmpDir, (db) =>
      db
        .prepare(
          "SELECT state FROM session_recovery_blocks WHERE session_id=? AND reason='unknown_queue_dispatch_outcome'",
        )
        .get(id),
    );
  await expect.poll(read).toEqual({ state: "open" });
  await page.setViewportSize(mobile ? { width: 390, height: 844 } : { width: 1280, height: 800 });
  const gateway = watchWs(page);
  const subscribed = gateway.waitForResponse("session.subscribe");
  await page.goto("/t/" + task.id);
  await subscribed;
  const title = page.getByText("Queued message delivery is uncertain", { exact: true });
  const resume = page.getByTestId("recovery-resume-button");
  await expect(title.first()).toBeVisible();
  await expect(
    page.getByText(/paused retries.*Check the conversation before resuming/),
  ).toBeVisible();
  await expect(resume).toBeEnabled();
  expect(await page.evaluate(() => document.documentElement.scrollWidth <= window.innerWidth)).toBe(
    true,
  );
  const dir = process.env.HANDOFF_CAPTURE_DIR;
  const device = mobile ? "phone" : "desktop";
  if (dir) await page.screenshot({ path: dir + "/" + device + "-blocked.png" });
  if (mobile) await resume.tap();
  else {
    await resume.focus();
    await expect(resume).toBeFocused();
    await resume.press("Enter");
  }
  await expect.poll(read, { timeout: 30000 }).toEqual({ state: "resolved" });
  await expect(title).toHaveCount(0);
  const reconnected = gateway.waitForResponse("session.subscribe");
  await page.reload();
  await reconnected;
  await expect(page.getByText(/simple mock response/).first()).toBeVisible();
  await expect(title).toHaveCount(0);
  expect(
    withDatabase(backend.tmpDir, (db) =>
      db.prepare("SELECT id FROM queued_messages WHERE session_id=?").all(id),
    ),
  ).toEqual([{ id: entry }]);
  if (dir) await page.screenshot({ path: dir + "/" + device + "-resolved.png" });
}
