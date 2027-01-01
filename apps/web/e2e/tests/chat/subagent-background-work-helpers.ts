import fs from "node:fs";
import { type Page, type TestInfo } from "@playwright/test";
import { expect, type SeedData } from "../../fixtures/test-base";
import type { ApiClient } from "../../helpers/api-client";
import { firstSessionId } from "../../helpers/session";
import { SessionPage } from "../../pages/session-page";

type BackgroundWorkApi = {
  listBackgroundWorkloads: (sessionId: string) => Promise<{
    workloads: Array<{
      work_id: string;
      title: string;
      kind?: string;
      state: string;
      source_call_id?: string;
      finished_at?: string | null;
    }>;
  }>;
};

export type SubagentWorkload = {
  workId: string;
  sourceCallId: string;
  state: string;
  finishedAt: string;
};

async function subagentWorkloads(apiClient: BackgroundWorkApi, sessionId: string) {
  const { workloads } = await apiClient.listBackgroundWorkloads(sessionId);
  return workloads.filter((workload) => workload.kind === "subagent");
}

/**
 * Asserts the durable projection keeps exactly one subagent row, keyed by the
 * launch tool call, and that it settled with a completion timestamp.
 */
export async function expectSingleCompletedSubagentWorkload(
  apiClient: BackgroundWorkApi,
  sessionId: string,
): Promise<void> {
  await expect
    .poll(
      async () => {
        const rows = await subagentWorkloads(apiClient, sessionId);
        if (rows.length !== 1) return `rows:${rows.length}`;
        const row = rows[0];
        if (!row) return "rows:0";
        return `${row.state}|${row.work_id === row.source_call_id}|${Boolean(row.finished_at)}`;
      },
      {
        timeout: 30_000,
        message: "expected exactly one completed subagent workload keyed by its launch tool call",
      },
    )
    .toBe("completed|true|true");
}

export async function readSingleCompletedSubagentWorkload(
  apiClient: BackgroundWorkApi,
  sessionId: string,
): Promise<SubagentWorkload> {
  await expectSingleCompletedSubagentWorkload(apiClient, sessionId);
  const rows = await subagentWorkloads(apiClient, sessionId);
  const row = rows[0];
  if (!row) throw new Error("completed subagent workload disappeared after the assertion");
  return {
    workId: row.work_id,
    sourceCallId: row.source_call_id ?? "",
    state: row.state,
    finishedAt: row.finished_at ?? "",
  };
}

/**
 * Asserts a resume or reload neither duplicates the subagent row nor rewrites
 * its original completion timestamp.
 */
export async function expectSubagentWorkloadPreserved(
  apiClient: BackgroundWorkApi,
  sessionId: string,
  workload: SubagentWorkload,
): Promise<void> {
  await expect
    .poll(
      async () => {
        const rows = await subagentWorkloads(apiClient, sessionId);
        if (rows.length !== 1) return `rows:${rows.length}`;
        const row = rows[0];
        if (!row) return "rows:0";
        return [
          row.state,
          row.work_id === workload.workId,
          row.source_call_id === workload.sourceCallId,
          row.finished_at === workload.finishedAt,
        ].join("|");
      },
      {
        timeout: 30_000,
        message: "expected the original completed subagent workload to stay settled",
      },
    )
    .toBe("completed|true|true|true");
}

export async function expectNoBackgroundJobsChip(page: Page): Promise<void> {
  await expect(page.getByTestId("background-work-chip")).toHaveCount(0);
}

async function createLateSubagentProfile(
  apiClient: ApiClient,
  signalFile: string,
): Promise<string> {
  let agentId = "";
  await expect
    .poll(
      async () => {
        const { agents } = await apiClient.listAgents();
        agentId = agents.find((agent) => agent.name === "mock-agent")?.id ?? "";
        return agentId;
      },
      { message: "mock-agent should be registered", timeout: 30_000 },
    )
    .not.toBe("");

  const profile = await apiClient.createAgentProfile(agentId, `Late subagent E2E ${Date.now()}`, {
    model: "mock-fast",
    env_vars: [{ key: "E2E_MOCK_AGENT_LATE_SUBAGENT_SIGNAL_FILE", value: signalFile }],
  });
  return profile.id;
}

async function waitForPersistedLateChildMarker(
  apiClient: ApiClient,
  sessionId: string,
): Promise<void> {
  await expect
    .poll(
      async () => {
        const { messages } = await apiClient.listSessionMessages(sessionId);
        return messages.some((message) => {
          const metadata = message.metadata;
          if (!metadata || typeof metadata !== "object") return false;
          const parentToolCallId = (metadata as { parent_tool_call_id?: unknown })
            .parent_tool_call_id;
          if (typeof parentToolCallId !== "string" || parentToolCallId === "") return false;
          return JSON.stringify(metadata).includes("Late child marker");
        });
      },
      {
        timeout: 30_000,
        message: "late child marker was not persisted under the subagent launch",
      },
    )
    .toBe(true);
}

async function expandSubagentCard(card: ReturnType<Page["locator"]>): Promise<void> {
  const toggle = card.getByRole("button").first();
  if ((await toggle.getAttribute("aria-expanded")) !== "true") {
    await toggle.click();
  }
}

async function expectReadyComposer(session: SessionPage, page: Page): Promise<void> {
  await expect(session.anyIdleInput()).toBeVisible({ timeout: 30_000 });
  await session.composerReady();
  await expect(page.getByTestId("queue-chip")).toHaveCount(0);
}

/**
 * Exercises the late subagent fixture: the parent settles first, test-owned
 * signal releases nested child activity and a repeated terminal launch update,
 * then desktop and phone reload and send a direct follow-up.
 */
export async function expectLateSubagentReadyAfterChild(
  page: Page,
  apiClient: ApiClient,
  seedData: SeedData,
  signalFile: string,
  testInfo?: TestInfo,
): Promise<void> {
  fs.rmSync(signalFile, { force: true });
  const profileId = await createLateSubagentProfile(apiClient, signalFile);
  const task = await apiClient.createTaskWithAgent(
    seedData.workspaceId,
    "Parent stays ready after late subagent child",
    profileId,
    {
      description: "/e2e:late-subagent",
      repository_ids: [seedData.repositoryId],
      workflow_id: seedData.workflowId,
      workflow_step_id: seedData.startStepId,
    },
  );

  await page.goto(`/t/${task.id}`);
  const session = new SessionPage(page);
  await session.waitForLoad();
  const sessionId = task.session_id ?? (await firstSessionId(apiClient, task.id));

  await session.expectChatResponseVisible(
    "The parent response finished while the subagent continued.",
  );
  await session.waitForChatIdle({ timeout: 30_000 });
  await expectReadyComposer(session, page);
  const cards = session.activeChat().locator('[data-testid="subagent-card"]');
  await expect(cards).toHaveCount(1, { timeout: 30_000 });

  fs.writeFileSync(signalFile, "release-late-child");
  await waitForPersistedLateChildMarker(apiClient, sessionId);
  await expectSingleCompletedSubagentWorkload(apiClient, sessionId);
  await expectReadyComposer(session, page);
  await expandSubagentCard(cards.first());
  await expect(cards.first()).toContainText("echo late-child-marker");
  if (testInfo) {
    await page.screenshot({ path: testInfo.outputPath("late-subagent-ready.png") });
  }

  await page.reload();
  await session.waitForLoad();
  await session.waitForChatIdle({ timeout: 30_000 });
  await expectReadyComposer(session, page);
  await expect(cards).toHaveCount(1, { timeout: 30_000 });
  await expect(cards.first().locator('[data-testid="subagent-child-count"]')).toContainText(
    "1 tool call",
  );
  await expandSubagentCard(cards.first());
  await expect(cards.first()).toContainText("echo late-child-marker");
  await expectSingleCompletedSubagentWorkload(apiClient, sessionId);
  if (testInfo) {
    await page.screenshot({ path: testInfo.outputPath("late-subagent-reloaded.png") });
  }

  await session.sendMessageViaButton("/e2e:simple-message");
  await session.expectChatResponseVisible("This is a simple mock response for e2e testing.", 0, {
    timeout: 30_000,
  });
  await session.waitForChatIdle({ timeout: 30_000 });
  await expect(page.getByTestId("queue-chip")).toHaveCount(0);
}
