import { randomUUID } from "node:crypto";
import { writeFileSync } from "node:fs";
import path from "node:path";
import { expect, type Page } from "@playwright/test";
import type { BackendContext } from "../fixtures/backend";
import type { SeedData } from "../fixtures/test-base";
import type { ApiClient } from "./api-client";
import type { PrAssetCapture } from "./pr-asset-capture";
import { openTaskSession, waitForSessionState } from "./session";

const PROMPT = "/e2e:acp-v2-late-turn-end";
const STARTED = "Late turn end fixture is working.";
const NEXT_PROMPT = "/e2e:acp-v2-complete";
const NEXT_REPLY = "ACP v2 completed response";

/** Stop an agent that keeps working, let it end later, and continue the conversation. */
export async function expectStopRecoversAfterLateTurnEnd(options: {
  backend: BackendContext;
  testPage: Page;
  apiClient: ApiClient;
  seedData: SeedData;
  prCapture: PrAssetCapture;
}): Promise<void> {
  const { backend, testPage, apiClient, seedData, prCapture } = options;
  const stageFile = path.join(backend.tmpDir, `late-turn-end-${randomUUID()}`);
  const setStage = (stage: "output" | "end") => writeFileSync(stageFile, stage);
  const releaseEnvironment = await backend.useEnv({
    E2E_MOCK_AGENT_ACP_V2: "true",
    E2E_MOCK_AGENT_LATE_TURN_END_FILE: stageFile,
  });
  try {
    const task = await apiClient.createTaskWithAgent(
      seedData.workspaceId,
      "Stop before a late turn end",
      seedData.agentProfileId,
      {
        description: PROMPT,
        workflow_id: seedData.workflowId,
        workflow_step_id: seedData.startStepId,
        repository_ids: [seedData.repositoryId],
      },
    );
    const sessionId = task.session_id!;
    const waitForState = (expectedState: string, message: string) =>
      waitForSessionState(apiClient, {
        taskId: task.id,
        sessionId,
        expectedState,
        message,
        timeout: 45_000,
      });
    const session = await openTaskSession(testPage, task.id);
    const chat = session.activeChat();
    await expect(chat.getByText(STARTED, { exact: true })).toBeVisible({ timeout: 30_000 });

    // The agent ignores Stop, so Kandev settles the prompt when its wait expires.
    await chat.getByTestId("cancel-agent-button").click();
    await waitForState("WAITING_FOR_INPUT", "Stop should settle the prompt without the agent");

    setStage("output");
    await waitForState("RUNNING", "output after Stop should reopen the turn");
    await expect(session.agentStatus(chat).first()).toBeVisible();

    setStage("end");
    await waitForState("WAITING_FOR_INPUT", "the late end should close the reopened turn");

    await testPage.reload();
    await session.waitForLoad();
    await session.waitForDirectInput(30_000);
    await expect(session.agentStatus(session.activeChat())).toHaveCount(0);
    await expect(testPage.getByTestId("session-delivery-storage-notice")).toHaveCount(0);
    await expect(testPage.getByTestId("session-recovery-card")).toHaveCount(0);
    await expect(testPage.getByTestId("failed-session-banner")).toHaveCount(0);
    const { turns } = await apiClient.listSessionTurns(sessionId);
    expect(turns.filter((turn) => !turn.completed_at)).toHaveLength(0);

    await session.sendMessageViaButton(NEXT_PROMPT);
    await expect(session.activeChat().getByText(NEXT_REPLY, { exact: true })).toHaveCount(1, {
      timeout: 30_000,
    });
    await waitForState("WAITING_FOR_INPUT", "the next prompt should finish normally");
    const surface = (testPage.viewportSize()?.width ?? 0) < 768 ? "phone" : "desktop";
    await prCapture.screenshot(`${surface}-stop-late-turn-end`, {
      caption: "After a late turn end, the composer is ready and the next prompt has its reply.",
    });
  } finally {
    setStage("end");
    await releaseEnvironment();
  }
}
