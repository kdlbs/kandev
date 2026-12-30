import { expandLastActivity } from "../../helpers/chat-activity";
import fs from "node:fs";
import path from "node:path";
import { test, expect } from "../../fixtures/test-base";
import { SessionPage } from "../../pages/session-page";
import {
  agentDetailSurface,
  closeAgentDetail,
  expectLateSubagentReadyAfterChild,
  expectPromptReachesAgentDuringSubagentText,
  expectNoBackgroundJobsChip,
  expectSingleCompletedSubagentWorkload,
  expectSubagentWorkloadPreserved,
  openAgentRow,
  readSingleCompletedSubagentWorkload,
} from "./subagent-background-work-helpers";

async function waitForPersistedSubagentMetrics(
  apiClient: {
    listSessionMessages: (sessionId: string) => Promise<{
      messages: Array<{ metadata?: Record<string, unknown> }>;
    }>;
  },
  sessionId: string,
) {
  await expect
    .poll(
      async () => {
        const { messages } = await apiClient.listSessionMessages(sessionId);
        return messages.some((message) => {
          const normalized = message.metadata?.normalized;
          if (!normalized || typeof normalized !== "object") return false;
          const subagentTask = (normalized as { subagent_task?: unknown }).subagent_task;
          if (!subagentTask || typeof subagentTask !== "object") return false;
          const metrics = subagentTask as {
            duration_ms?: unknown;
            total_tokens?: unknown;
            tool_use_count?: unknown;
          };
          return (
            metrics.duration_ms === 2200 &&
            metrics.total_tokens === 9987 &&
            metrics.tool_use_count === 3
          );
        });
      },
      {
        timeout: 30_000,
        message: "subagent completion metrics were not persisted in the session",
      },
    )
    .toBe(true);
}

// Drives the mock-agent's `subagent` scenario (triggered by the `/e2e:subagent`
// directive). The scenario emits a claude-style subagent (Task) tool call with
// full result metadata, which the kandev adapter normalizes to a subagent_task
// payload. This file asserts the one-line chat row opens the dedicated agent
// details view with the description, metrics, prompt and nested child work.

test.describe("Subagent row and details", () => {
  test("renders title, state, duration and opens details with metrics and nested child", async ({
    testPage,
    apiClient,
    seedData,
  }) => {
    test.setTimeout(90_000);

    const task = await apiClient.createTaskWithAgent(
      seedData.workspaceId,
      "Subagent card",
      seedData.agentProfileId,
      {
        description: "/e2e:subagent",
        workflow_id: seedData.workflowId,
        workflow_step_id: seedData.startStepId,
        repository_ids: [seedData.repositoryId],
      },
    );

    await testPage.goto(`/t/${task.id}`);
    const session = new SessionPage(testPage);
    await session.waitForLoad();
    await session.waitForChatIdle({ timeout: 30_000 });

    const sessionId = task.session_id ?? task.primary_session_id;
    expect(sessionId).toBeTruthy();
    if (!sessionId) throw new Error("agent task did not return a session id");
    await waitForPersistedSubagentMetrics(apiClient, sessionId);
    await expectSingleCompletedSubagentWorkload(apiClient, sessionId, "foreground");

    // One one-line row renders, not the generic tool_call row or a duplicate.
    const rows = session.activeChat().locator('[data-testid="subagent-row"]');
    await expect(rows).toHaveCount(1, { timeout: 30_000 });
    const row = rows.first();
    await expect(row).toBeVisible();
    await expect(row).toHaveAttribute("data-state", "completed");
    await expect(row.getByTestId("subagent-row-title")).toHaveText("Explore the codebase");
    await expect(row.getByTestId("subagent-row-step")).toHaveText("E2E subagent completed");
    await expect(row.getByTestId("subagent-row-duration")).toHaveText("2s");
    await expect(row.getByTestId("subagent-row-chevron")).toBeVisible();
    await expect(row.getByLabel("Completed")).toHaveCount(1);
    await expectNoBackgroundJobsChip(testPage);

    await openAgentRow(testPage, row, false);
    const detail = agentDetailSurface(testPage, false);
    await expect(detail.getByTestId("agent-detail-title")).toHaveText("Explore the codebase");
    const meta = detail.getByTestId("agent-detail-meta");
    await expect(meta).toContainText("Completed");
    await expect(meta).toContainText("2s");
    await expect(meta).toContainText("general-purpose");
    await expect(meta).toContainText("9,987 tokens");
    await expect(meta).toContainText("3 tools");

    await detail.getByRole("button", { name: "Prompt", exact: true }).click();
    await expect(detail).toContainText("Find all files and summarize the project structure");
    await expect(detail.getByTestId("agent-detail-body")).toContainText("E2E subagent completed");
    await expect(detail.getByTestId("agent-detail-body")).toContainText("sleep 30", {
      timeout: 15_000,
    });
    await closeAgentDetail(testPage, session, false);
  });

  test("renders a localized control label and keeps a generic wait title", async ({
    testPage,
    apiClient,
    seedData,
  }) => {
    test.setTimeout(60_000);
    const task = await apiClient.createTaskWithAgent(
      seedData.workspaceId,
      "Subagent controls",
      seedData.agentProfileId,
      {
        description: "/e2e:subagent-controls",
        workflow_id: seedData.workflowId,
        workflow_step_id: seedData.startStepId,
        repository_ids: [seedData.repositoryId],
      },
    );

    await testPage.goto(`/t/${task.id}`);
    const session = new SessionPage(testPage);
    await session.waitForLoad();
    await session.waitForChatIdle({ timeout: 30_000 });

    await expandLastActivity(session.activeChat(), false);
    await expect(session.chat.getByText("Messaged subagent", { exact: true })).toBeVisible();
    await expect(session.chat.getByText("wait", { exact: true })).toBeVisible();
    await expect(session.chat.getByText("SendMessage", { exact: true })).toHaveCount(0);
  });

  test("resumes a background subagent and shows the resume count in details", async ({
    testPage,
    apiClient,
    seedData,
  }) => {
    test.setTimeout(90_000);
    const task = await apiClient.createTaskWithAgent(
      seedData.workspaceId,
      "Resume a background subagent",
      seedData.agentProfileId,
      {
        description: "/e2e:subagent-resume-setup",
        workflow_id: seedData.workflowId,
        workflow_step_id: seedData.startStepId,
        repository_ids: [seedData.repositoryId],
      },
    );

    await testPage.goto(`/t/${task.id}`);
    const session = new SessionPage(testPage);
    await session.waitForLoad();
    await session.waitForChatIdle({ timeout: 30_000 });

    const sessionId = task.session_id ?? task.primary_session_id;
    expect(sessionId).toBeTruthy();
    if (!sessionId) throw new Error("agent task did not return a session id");

    const rows = session.activeChat().locator('[data-testid="subagent-row"]');
    await expect(rows).toHaveCount(1);
    const row = rows.first();
    await expect(row).toBeVisible();
    await expect(row).toHaveAttribute("data-state", "completed");
    const workload = await readSingleCompletedSubagentWorkload(apiClient, sessionId, "async");
    await expectNoBackgroundJobsChip(testPage);

    await testPage.reload();
    await session.waitForLoad();
    await session.waitForChatIdle({ timeout: 30_000 });
    await expect(rows).toHaveCount(1);
    await expect(row).toHaveAttribute("data-state", "completed");
    await expectSubagentWorkloadPreserved(apiClient, sessionId, workload);
    await expectNoBackgroundJobsChip(testPage);

    await session.sendMessage("/e2e:subagent-resume");
    await session.waitForChatIdle({ timeout: 30_000 });

    await expect
      .poll(async () => {
        const { messages } = await apiClient.listSessionMessages(sessionId);
        return messages.some((message) => {
          const normalized = message.metadata?.normalized;
          if (!normalized || typeof normalized !== "object") return false;
          const subagentTask = (normalized as { subagent_task?: unknown }).subagent_task;
          return (
            !!subagentTask &&
            typeof subagentTask === "object" &&
            (subagentTask as { resume_count?: unknown }).resume_count === 1
          );
        });
      })
      .toBe(true);

    await openAgentRow(testPage, row, false);
    const detail = agentDetailSurface(testPage, false);
    const meta = detail.getByTestId("agent-detail-meta");
    await expect(meta).toContainText("Resumed x1", { timeout: 15_000 });
    await expect(meta).toContainText("Completed");
    await expect(meta).toHaveText(/Resumed x1$/);
    await expectSubagentWorkloadPreserved(apiClient, sessionId, workload);
    await expectNoBackgroundJobsChip(testPage);
    await closeAgentDetail(testPage, session, false);
  });

  test("stays ready after late subagent child activity", async ({
    testPage,
    apiClient,
    seedData,
    backend,
  }, testInfo) => {
    test.setTimeout(120_000);
    const signalFile = path.join(
      backend.tmpDir,
      `late-subagent-${Date.now()}-${testInfo.workerIndex}.signal`,
    );
    try {
      await expectLateSubagentReadyAfterChild(testPage, apiClient, seedData, signalFile, testInfo);
    } finally {
      fs.rmSync(signalFile, { force: true });
    }
  });

  test("delivers a message while a subagent keeps streaming text", async ({
    testPage,
    apiClient,
    seedData,
    backend,
  }, testInfo) => {
    test.setTimeout(120_000);
    const signalFile = path.join(
      backend.tmpDir,
      `streaming-subagent-${Date.now()}-${testInfo.workerIndex}.signal`,
    );
    try {
      await expectPromptReachesAgentDuringSubagentText(
        testPage,
        apiClient,
        seedData,
        signalFile,
        testInfo,
      );
    } finally {
      fs.rmSync(signalFile, { force: true });
    }
  });
});
