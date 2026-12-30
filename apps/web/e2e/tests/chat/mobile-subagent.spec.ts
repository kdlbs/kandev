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

// Mobile (Pixel 5) coverage for the subagent row and details drawer — same
// `/e2e:subagent` scenario as the desktop spec. Filename matches
// /mobile-.*\.spec\.ts/ so the `mobile-chrome` project picks it up.

test.describe("Mobile subagent row and details", () => {
  test("renders the row and opens full-height details with metrics and child activity", async ({
    testPage,
    apiClient,
    seedData,
  }) => {
    test.setTimeout(90_000);

    const task = await apiClient.createTaskWithAgent(
      seedData.workspaceId,
      "Mobile subagent card",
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
    await expectSingleCompletedSubagentWorkload(apiClient, sessionId, "foreground");

    const rows = session.activeChat().locator('[data-testid="subagent-row"]');
    await expect(rows).toHaveCount(1);
    const row = rows.first();
    await expect(row).toBeVisible();
    await expect(row).toHaveAttribute("data-state", "completed");
    await expect(row.getByTestId("subagent-row-title")).toHaveText("Explore the codebase");
    await expect(row.getByTestId("subagent-row-step")).toHaveText("E2E subagent completed");
    await expect(row.getByTestId("subagent-row-duration")).toHaveText("2s");
    await expectNoBackgroundJobsChip(testPage);

    await openAgentRow(testPage, row, true);
    const detail = agentDetailSurface(testPage, true);
    await expect(detail.getByTestId("agent-detail-title")).toHaveText("Explore the codebase");
    const meta = detail.getByTestId("agent-detail-meta");
    await expect(meta).toContainText("Completed", { timeout: 15_000 });
    await expect(meta).toContainText("2s");
    await expect(meta).toContainText("general-purpose");
    await expect(meta).toContainText("9,987 tokens");
    await expect(meta).toContainText("3 tools");
    await detail.getByRole("button", { name: "Prompt", exact: true }).tap();
    await expect(detail).toContainText("Find all files and summarize the project structure");
    await expect(detail.getByTestId("agent-detail-body")).toContainText("sleep 30", {
      timeout: 15_000,
    });
    await closeAgentDetail(testPage, session, true);
    const overflow = await testPage.evaluate(
      () => document.documentElement.scrollWidth > window.innerWidth,
    );
    expect(overflow).toBe(false);
  });

  test("renders control labels at mobile width", async ({ testPage, apiClient, seedData }) => {
    test.setTimeout(60_000);
    const task = await apiClient.createTaskWithAgent(
      seedData.workspaceId,
      "Mobile subagent controls",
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

    await expandLastActivity(session.activeChat(), true);
    await expect(session.chat.getByText("Messaged subagent", { exact: true })).toBeVisible();
    await expect(session.chat.getByText("wait", { exact: true })).toBeVisible();
    const overflow = await testPage.evaluate(
      () => document.documentElement.scrollWidth > window.innerWidth,
    );
    expect(overflow).toBe(false);
  });

  test("shows a resumed background subagent count in details", async ({
    testPage,
    apiClient,
    seedData,
  }) => {
    test.setTimeout(90_000);
    const task = await apiClient.createTaskWithAgent(
      seedData.workspaceId,
      "Resume a background subagent on mobile",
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

    await session.sendMessageViaButton("/e2e:subagent-resume");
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

    await openAgentRow(testPage, row, true);
    const detail = agentDetailSurface(testPage, true);
    const meta = detail.getByTestId("agent-detail-meta");
    await expect(meta).toContainText("Resumed x1", { timeout: 15_000 });
    await expect(meta).toContainText("Completed");
    await expect(meta).toHaveText(/Resumed x1$/);
    await expectSubagentWorkloadPreserved(apiClient, sessionId, workload);
    await expectNoBackgroundJobsChip(testPage);
    await closeAgentDetail(testPage, session, true);
    const overflow = await testPage.evaluate(
      () => document.documentElement.scrollWidth > window.innerWidth,
    );
    expect(overflow).toBe(false);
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
      `mobile-late-subagent-${Date.now()}-${testInfo.workerIndex}.signal`,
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
      `mobile-streaming-subagent-${Date.now()}-${testInfo.workerIndex}.signal`,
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
