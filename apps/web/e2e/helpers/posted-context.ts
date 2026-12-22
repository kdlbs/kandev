import { expect, type Page } from "@playwright/test";
import type { BackendContext } from "../fixtures/backend";
import type { SeedData } from "../fixtures/test-base";
import type { ApiClient } from "./api-client";
import { waitForSessionState } from "./session";
import { SessionPage } from "../pages/session-page";

const CLAUDE_AGENT_NAME = "claude-acp";
export const POSTED_HEADING = "Two ways to fix the import";
export const LEADING_TEXT = "Let me compare the two fixes.";
export const POSTED_ROW_TITLE = "Kandev: posted message";

export type PostedContextFixture = {
  session: SessionPage;
  taskId: string;
  sessionId: string;
  dispose: () => Promise<void>;
};

/**
 * Runs the mock agent under the claude-acp identity, the only agent offered
 * post_message_kandev, and opens its task once the question is pending.
 */
export async function openPostedContextSession(
  testPage: Page,
  backend: BackendContext,
  apiClient: ApiClient,
  seedData: SeedData,
): Promise<PostedContextFixture> {
  let profileId = "";
  let taskId = "";
  const dispose = async () => {
    try {
      if (taskId) await apiClient.deleteTask(taskId);
      if (profileId) await apiClient.deleteAgentProfile(profileId, true);
    } finally {
      await backend.restart();
    }
  };
  try {
    await backend.restart({ KANDEV_MOCK_PROVIDERS: CLAUDE_AGENT_NAME });
    const { agents } = await apiClient.listAgents();
    const agent = agents.find((candidate) => candidate.name === CLAUDE_AGENT_NAME);
    if (!agent) throw new Error("claude-acp mock agent was not registered");
    const profile = await apiClient.createAgentProfile(agent.id, `Posted context ${Date.now()}`, {
      model: "mock-fast",
      auto_fallback: false,
    });
    profileId = profile.id;
    const task = await apiClient.createTaskWithAgent(
      seedData.workspaceId,
      "Posted context",
      profile.id,
      {
        description: "/e2e:clarification-posted-context",
        workflow_id: seedData.workflowId,
        workflow_step_id: seedData.startStepId,
        repository_ids: [seedData.repositoryId],
      },
    );
    taskId = task.id;
    if (!task.session_id) throw new Error("createTaskWithAgent did not return a session_id");
    await waitForSessionState(apiClient, {
      taskId: task.id,
      sessionId: task.session_id,
      expectedState: "WAITING_FOR_INPUT",
      message: "posted-context session should block on its question",
      timeout: 60_000,
    });
    await testPage.goto(`/t/${task.id}`);
    const session = new SessionPage(testPage);
    await session.waitForLoad();
    return { session, taskId, sessionId: task.session_id, dispose };
  } catch (error) {
    await dispose().catch((cleanupError) =>
      console.warn("posted-context cleanup failed", cleanupError),
    );
    throw error;
  }
}

/** Asserts the posted Markdown renders as agent text below the leading text. */
export async function expectPostedContext(session: SessionPage): Promise<void> {
  const chat = session.activeChat();
  const heading = chat.getByRole("heading", { name: POSTED_HEADING });
  const leading = chat.getByText(LEADING_TEXT);
  await expect(heading).toBeVisible({ timeout: 30_000 });
  await expect(chat.locator("strong", { hasText: "Pin the version" })).toBeVisible();
  await expect(chat.getByRole("listitem").filter({ hasText: "Upgrade" })).toBeVisible();
  await expect(leading).toBeVisible();
  const headingBox = await heading.boundingBox();
  const leadingBox = await leading.boundingBox();
  expect(headingBox && leadingBox && headingBox.y > leadingBox.y).toBe(true);

  // The compact tool row shows only its title, so the content appears once.
  const activity = chat.getByTestId("activity-toggle").first();
  if ((await activity.getAttribute("aria-expanded")) === "false") await activity.click();
  await expect(chat.getByText(POSTED_ROW_TITLE)).toBeVisible();
  await expect(chat.getByText(POSTED_HEADING)).toHaveCount(1);
}

/**
 * Asserts the stored transcript order: the post tool call, then the posted
 * agent text matched to it, then the question. Run it as soon as the question
 * is pending, so a question created before its explanation fails.
 */
export async function expectPostedSequence(apiClient: ApiClient, sessionId: string) {
  const { messages } = await apiClient.listSessionMessages(sessionId);
  const postCall = messages.findIndex(
    (message) => message.type === "tool_call" && message.content.includes("post_message_kandev"),
  );
  const posted = messages.filter(
    (message) => message.metadata?.posted_via === "post_message_kandev",
  );
  expect(posted).toHaveLength(1);
  expect(posted[0].type).toBe("message");
  expect(posted[0].author_type).toBe("agent");
  expect(posted[0].metadata?.posted_ordering).toBe("confirmed");
  const postedIndex = messages.indexOf(posted[0]);
  const question = messages.findIndex((message) => message.type === "clarification_request");
  expect(postCall).toBeGreaterThanOrEqual(0);
  expect(question).toBeGreaterThan(postedIndex);
  expect(postedIndex).toBeGreaterThan(postCall);
  expect(Date.parse(messages[question].created_at ?? "")).toBeGreaterThanOrEqual(
    Date.parse(posted[0].created_at ?? ""),
  );
}
