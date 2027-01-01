import { readFile } from "node:fs/promises";
import path from "node:path";

import { expect, test } from "../../fixtures/test-base";
import { openTaskSession, waitForSessionDone } from "../../helpers/session";

type TraceEntry = { event: string; session_id: string; process_id: string };

const HELD = "ACP v2 response before cancellation";
const COMPLETED = "ACP v2 completed response";

test("streams, cancels, and restores an ACP v2 chat", async ({
  backend,
  apiClient,
  seedData,
  testPage,
}) => {
  test.setTimeout(120_000);
  const trace = path.join(backend.tmpDir, "acp-v2-preview.jsonl");
  const release = await backend.useEnv({
    E2E_MOCK_AGENT_ACP_TRACE_FILE: trace,
    E2E_MOCK_AGENT_ACP_V2: "true",
  });
  try {
    const task = await apiClient.createTaskWithAgent(
      seedData.workspaceId,
      "ACP v2 chat",
      seedData.agentProfileId,
      {
        description: "/e2e:acp-v2-hold",
        workflow_id: seedData.workflowId,
        workflow_step_id: seedData.startStepId,
        repository_ids: [seedData.repositoryId],
      },
    );
    const sessionId = task.session_id!;
    expect(sessionId).toBeTruthy();
    const chat = await openTaskSession(testPage, task.id);
    await expect(chat.activeChat().getByText(HELD, { exact: true })).toBeVisible({
      timeout: 30_000,
    });
    const cancel = chat.activeChat().getByTestId("cancel-agent-button");
    await expect(cancel).toBeVisible();
    await cancel.click();
    await chat.waitForChatIdle({ timeout: 30_000 });

    await chat.sendMessageViaButton("/e2e:acp-v2-complete");
    await expect(chat.activeChat().getByText(COMPLETED, { exact: true })).toBeVisible();
    await waitForSessionDone(apiClient, task.id, sessionId, "Wait for ACP v2 completion", 30_000);
    const started = await firstTraceEntry(trace, "session_new", (entry) =>
      /^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$/.test(entry.session_id),
    );
    expect(started.session_id).toBeTruthy();

    const beforeRestart = (await readFile(trace, "utf8")).length;
    await backend.restart({ KANDEV_FEATURES_ACP_V2: "false" });
    const restored = await openTaskSession(testPage, task.id);
    await restored.composerReady();
    await restored.sendMessageViaButton("/e2e:acp-v2-after-restart");
    // The restored turn is slow under load (resume, then prompt). Wait for the
    // backend to persist its reply, then assert only the render with the default timeout.
    await expect
      .poll(
        async () => {
          const { messages } = await apiClient.listSessionMessages(sessionId);
          return messages.filter(
            (message) => message.author_type === "agent" && message.content.trim() === COMPLETED,
          ).length;
        },
        { timeout: 30_000, message: "restored ACP v2 reply persisted" },
      )
      .toBe(2);
    await expect(restored.activeChat().getByText(COMPLETED, { exact: true })).toHaveCount(2);
    await waitForSessionDone(
      apiClient,
      task.id,
      sessionId,
      "Wait for restored ACP v2 turn",
      30_000,
    );
    const resumed = await firstTraceEntry(
      trace,
      "session_load",
      (entry) => entry.session_id === started.session_id,
      beforeRestart,
    );
    expect(resumed.session_id).toBe(started.session_id);
    expect(resumed.process_id).not.toBe(started.process_id);
    await expect(restored.activeChat().getByText(HELD, { exact: true })).toHaveCount(1);
  } finally {
    const evidence = await readFile(trace).catch(() => undefined);
    if (evidence) {
      await test.info().attach("ACP fixture trace", { body: evidence, contentType: "text/plain" });
    }
    await release();
  }
});

async function firstTraceEntry(
  path: string,
  event: string,
  predicate: (entry: TraceEntry) => boolean,
  offset = 0,
): Promise<TraceEntry> {
  const lines = (await readFile(path, "utf8")).slice(offset).trim().split("\n");
  const match = lines
    .filter(Boolean)
    .map((line) => JSON.parse(line) as TraceEntry)
    .find((entry) => entry.event === event && predicate(entry));
  if (!match) throw new Error(`ACP fixture trace has no ${event} event`);
  return match;
}
