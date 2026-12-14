import { type Page } from "@playwright/test";
import { test, expect } from "../../fixtures/test-base";
import type { SeedData } from "../../fixtures/test-base";
import type { ApiClient } from "../../helpers/api-client";
import { SessionPage } from "../../pages/session-page";
import { expectOutcomeUnderPrompt, installReconnectableWebSocket } from "./empty-turn-helpers";

const HINT = /without the leading slash/i;
const MOCK_OUTPUT = "This is a simple mock response for e2e testing.";
const NEUTRAL = "The agent finished without a reply.";
const FILTERED = "A content filter blocked the response.";
const FOLLOW_UP_REPLY = "EMPTY_TURN_FOLLOW_UP";
const FOLLOW_UP_PROMPT = `e2e:message("${FOLLOW_UP_REPLY}")`;

/** Open a normal completed turn before triggering the live-only empty-turn notice. */
async function seedAndOpenChat(
  testPage: Page,
  apiClient: ApiClient,
  seedData: SeedData,
  title: string,
): Promise<SessionPage> {
  const task = await apiClient.createTaskWithAgent(
    seedData.workspaceId,
    title,
    seedData.agentProfileId,
    {
      description: "/e2e:simple-message",
      workflow_id: seedData.workflowId,
      workflow_step_id: seedData.startStepId,
      repository_ids: [seedData.repositoryId],
    },
  );

  await testPage.goto(`/t/${task.id}`);
  const session = new SessionPage(testPage);
  await session.waitForLoad();
  await expect(session.chat).toContainText(MOCK_OUTPUT, {
    timeout: 30_000,
  });
  await session.waitForChatIdle();
  return session;
}

test.describe("Mobile empty-turn notice", () => {
  test.describe.configure({ retries: 1, timeout: 120_000 });

  test("shows the slash-command hint in the mobile chat", async ({
    testPage,
    apiClient,
    seedData,
  }) => {
    const session = await seedAndOpenChat(testPage, apiClient, seedData, "Mobile Empty Turn Hint");

    await session.sendMessageViaButton("/e2e:empty-turn");
    await expect(session.chat).toContainText(HINT, { timeout: 30_000 });
  });

  test("keeps the correct outcome under each prompt after reload", async ({
    testPage,
    apiClient,
    seedData,
  }) => {
    const reconnectable = await installReconnectableWebSocket(testPage);
    const session = await seedAndOpenChat(
      testPage,
      apiClient,
      seedData,
      "Mobile Empty Turn Durable Outcomes",
    );

    await session.sendMessageViaButton("e2e:empty-turn");
    await expect(session.chat).toContainText(NEUTRAL, { timeout: 30_000 });
    await session.waitForChatIdle();
    await expectOutcomeUnderPrompt(session, "e2e:empty-turn", NEUTRAL);

    await session.sendMessageViaButton("e2e:content-filter");
    await expect(session.chat).toContainText(FILTERED, { timeout: 30_000 });
    await session.waitForChatIdle();
    await expectOutcomeUnderPrompt(session, "e2e:content-filter", FILTERED);

    await reconnectable.reconnect();
    await expectOutcomeUnderPrompt(session, "e2e:empty-turn", NEUTRAL);
    await expectOutcomeUnderPrompt(session, "e2e:content-filter", FILTERED);

    await session.sendMessageViaButton(FOLLOW_UP_PROMPT);
    await expect(session.chat.getByText(FOLLOW_UP_REPLY, { exact: true })).toHaveCount(1, {
      timeout: 30_000,
    });
    await session.waitForChatIdle();

    await testPage.reload();
    await session.waitForLoad();
    await expect(session.chat).toContainText("e2e:empty-turn", { timeout: 30_000 });
    await expectOutcomeUnderPrompt(session, "e2e:empty-turn", NEUTRAL);
    await expectOutcomeUnderPrompt(session, "e2e:content-filter", FILTERED);
    await expect(session.chat).not.toContainText(HINT);
    await expect(session.chat.getByText(NEUTRAL, { exact: true })).toHaveCount(1);
    await expect(session.chat.getByText(FILTERED, { exact: true })).toHaveCount(1);
    await expect(session.chat.getByText(FOLLOW_UP_REPLY, { exact: true })).toHaveCount(1);
  });
});
