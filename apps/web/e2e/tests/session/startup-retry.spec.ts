import fs from "node:fs/promises";
import path from "node:path";
import { expect } from "@playwright/test";
import { test } from "../../fixtures/test-base";
import { SessionPage } from "../../pages/session-page";

// @covers AC-PLATFORM-BACKLOG-RESUME-002.1
test("a stalled resume is retried by the backend and keeps the conversation", async ({
  testPage: page,
  apiClient,
  seedData,
  backend,
}) => {
  // The first try must run into its real 90 second limit.
  test.setTimeout(240_000);
  const marker = path.join(backend.tmpDir, `stall-once-${Date.now()}`);
  const { agents } = await apiClient.listAgents();
  const mock = agents.find((agent) => agent.name === "mock-agent");
  if (!mock) throw new Error("mock agent is not registered");
  const profile = await apiClient.createAgentProfile(mock.id, "Stalls one startup", {
    model: "mock-fast",
    env_vars: [{ key: "E2E_MOCK_AGENT_INITIALIZE_STALL_ONCE_FILE", value: marker }],
  });
  const task = await apiClient.createTaskWithAgent(
    seedData.workspaceId,
    "Startup retry",
    profile.id,
    {
      description: "/e2e:simple-message",
      workflow_id: seedData.workflowId,
      workflow_step_id: seedData.startStepId,
      repository_ids: [seedData.repositoryId],
      executor_profile_id: seedData.worktreeExecutorProfileId,
    },
  );
  const session = new SessionPage(page);
  await page.goto(`/t/${task.id}`);
  await session.waitForLoad();
  await session.expectChatResponseVisible("simple mock response", 0, { timeout: 30_000 });
  const primary = async () =>
    (await apiClient.listTaskSessions(task.id)).sessions.find((item) => item.is_primary)!;
  const sessionId = (await primary()).id;
  await expect.poll(async () => (await primary()).state).toBe("WAITING_FOR_INPUT");
  const nativeId = async () =>
    (await apiClient.getTaskSession(sessionId)).session.metadata?.acp as { session_id: string };
  const before = (await nativeId()).session_id;

  await page.goto("/");
  await backend.restart();
  await fs.writeFile(marker, "");
  await page.goto(`/t/${task.id}`);
  await session.waitForLoad();

  const row = page.getByTestId("startup-recovery-bar");
  await expect(row.getByRole("status")).toContainText("Try 2 of 3", { timeout: 150_000 });
  await expect(row.getByRole("button", { name: "Cancel" })).toBeVisible();
  await expect(page.getByTestId("cancel-agent-button")).toHaveCount(0);
  // The expired first try is not a failure the user has to read.
  await expect(page.getByText(/Failed to resume agent/)).toHaveCount(0);
  await expect(row).toHaveCount(0, { timeout: 60_000 });
  await expect.poll(async () => (await primary()).state).toBe("WAITING_FOR_INPUT");
  expect((await nativeId()).session_id).toBe(before);
  // The restored transcript holds one reply, so the next one answers this prompt.
  const replies = session.activeChat().getByText("simple mock response", { exact: false });
  await expect(replies).toHaveCount(1);
  await session.sendMessage("/e2e:simple-message");
  await session.expectChatResponseVisible("simple mock response", 1, { timeout: 30_000 });
});
