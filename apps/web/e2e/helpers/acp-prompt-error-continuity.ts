import { expect } from "@playwright/test";
import fs from "node:fs";
import path from "node:path";
import type { BackendContext } from "../fixtures/backend";
import type { SeedData } from "../fixtures/test-base";
import type { ApiClient } from "./api-client";
import {
  assertRetainedACPTrace,
  createRetainedCapacityFixture,
  readMockACPTrace,
} from "./transient-turn-runtime-continuity";
import { parseStrictRfc3339Timestamp } from "@/lib/utils/strict-timestamp";
import { pollUntil } from "./poll-until";
import { firstSessionId } from "./session";
import type { SessionPage } from "../pages/session-page";

export const GENERIC_PROMPT_ERROR = "Internal error: Failed to execute statement";

export type PromptErrorFixture = Awaited<ReturnType<typeof createPromptErrorFixture>>;

/**
 * Seeds an interactive mock-agent task whose first prompt fails with a plain
 * JSON-RPC error: no capacity marker and no transient keyword. The runtime must
 * survive purely because the peer returned the error.
 */
export async function createPromptErrorFixture(
  backend: BackendContext,
  apiClient: ApiClient,
  seedData: SeedData,
  command = "/prompt-error:1",
) {
  const fixture = await createRetainedCapacityFixture(
    backend,
    apiClient,
    seedData,
    "generic-error",
    {
      initialPrompt: command,
    },
  );
  return { ...fixture, taskTitle: "Retained capacity generic-error" };
}

export async function waitForPromptError(apiClient: ApiClient, sessionId: string) {
  return pollUntil(
    async () => {
      const { messages } = await apiClient.listSessionMessages(sessionId);
      return messages.find(
        (message) =>
          message.metadata?.runtime_retained === true &&
          message.metadata?.failure_scope === "turn" &&
          message.content?.includes(GENERIC_PROMPT_ERROR) === true,
      );
    },
    (message): message is NonNullable<typeof message> => message !== undefined,
    180_000,
    "waiting for the retained generic prompt error",
  );
}

export function promptEventCount(tracePath: string): number {
  return readMockACPTrace(tracePath).filter((record) => record.event === "prompt").length;
}

export function assertPromptErrorACPTrace(tracePath: string, expectedPrompts: number) {
  assertRetainedACPTrace(tracePath, expectedPrompts);
}

export async function expectPromptErrorRow(
  session: SessionPage,
  options: { dismiss?: boolean; continue?: boolean } = {},
) {
  const row = session.activeChat().getByTestId("session-recovery-action-message");
  await expect(row).toHaveCount(1);
  await expect(row).toHaveAttribute("data-row-kind", "retained-turn-failure");
  await expect(row.getByTestId("retained-turn-failure-sentence")).toHaveText(
    "The agent couldn't finish this turn.",
  );
  const details = row.getByTestId("retained-turn-failure-details");
  if ((await details.count()) > 0 && (await details.isVisible())) {
    await row.getByTestId("turn-error-details-toggle").click();
  }
  await expect(row).not.toContainText(GENERIC_PROMPT_ERROR);
  await expect(row.getByTestId("turn-error-details-toggle")).toHaveText("Show details");
  expect(await row.locator('[class*="text-red"]').count()).toBe(0);
  const sentenceColor = await row
    .getByTestId("retained-turn-failure-sentence")
    .evaluate((element) => getComputedStyle(element).color);
  if (sentenceColor.startsWith("oklch(")) {
    const chroma = Number(sentenceColor.slice(6).trim().split(/\s+/)[1] ?? "1");
    expect(chroma).toBeLessThan(0.02);
  } else {
    const channels = sentenceColor.match(/\d+/g)?.slice(0, 3).map(Number) ?? [];
    expect(channels.length).toBe(3);
    expect(Math.max(...channels) - Math.min(...channels)).toBeLessThan(12);
  }
  if (options.dismiss === false) {
    await expect(row.getByTestId("turn-error-dismiss-button")).toHaveCount(0);
  } else {
    await expect(row.getByTestId("turn-error-dismiss-button")).toBeVisible({ timeout: 30_000 });
  }
  if (options.continue === false) {
    await expect(row.getByTestId("turn-error-continue-button")).toHaveCount(0);
  } else if (options.continue === true) {
    await expect(row.getByTestId("turn-error-continue-button")).toBeVisible();
  }
  return row;
}

export async function openPromptErrorDetails(row: import("@playwright/test").Locator) {
  await row.getByTestId("turn-error-details-toggle").click();
  await expect(row.getByTestId("turn-error-details-toggle")).toHaveAttribute(
    "aria-expanded",
    "true",
  );
  const details = row.getByTestId("retained-turn-failure-details");
  await expect(details).toContainText(GENERIC_PROMPT_ERROR);
  return details;
}

export async function waitForUserContinueMessages(apiClient: ApiClient, sessionId: string) {
  return pollUntil(
    async () => {
      const { messages } = await apiClient.listSessionMessages(sessionId);
      return messages.filter(
        (message) => message.author_type === "user" && message.content === "continue",
      );
    },
    (messages) => messages.length > 0,
    60_000,
    "waiting for the manual continue message",
  );
}

export async function waitForAgentResponseAfter(
  apiClient: ApiClient,
  sessionId: string,
  after: string,
) {
  const afterTimestamp = parseStrictRfc3339Timestamp(after);
  return pollUntil(
    async () => {
      const { messages } = await apiClient.listSessionMessages(sessionId);
      return messages.find((message) => {
        const createdAt = parseStrictRfc3339Timestamp(message.created_at);
        return (
          message.author_type === "agent" &&
          afterTimestamp !== null &&
          createdAt !== null &&
          createdAt > afterTimestamp &&
          (message.content ?? "").trim().length > 0
        );
      });
    },
    (message): message is NonNullable<typeof message> => message !== undefined,
    60_000,
    "waiting for the agent response after the manual continuation",
  );
}

export function originalPromptOccurrences(tracePath: string, command: string): number {
  return readMockACPTrace(tracePath).filter(
    (record) => record.event === "prompt" && record.prompt?.includes(command),
  ).length;
}

export async function expectTurnErrorBadge(session: SessionPage, taskTitle: string) {
  await expect(
    session.sidebarTaskItem(taskTitle).first().getByTestId("task-agent-error-icon"),
  ).toBeVisible({ timeout: 15_000 });
}

export async function expectNoTurnErrorBadge(session: SessionPage, taskTitle: string) {
  await expect(
    session.sidebarTaskItem(taskTitle).first().getByTestId("task-agent-error-icon"),
  ).toBeHidden({ timeout: 15_000 });
}

export const CODEX_POLICY_WARNING_NOTICE =
  "This content was flagged for possible cybersecurity risk. If this seems wrong, try rephrasing your request. If you’re doing authorized security work that requires more cyber permissive safeguards, apply for Daybreak access via https://platform.openai.com/settings/organization/status-and-access before retrying.";
export const CODEX_POLICY_WARNING_NOTICE_MISMATCH = CODEX_POLICY_WARNING_NOTICE.replace(
  "status-and-access",
  "status-and-access-variant",
);
export const CODEX_POLICY_FOREGROUND_ERROR = "ACP v2 agent reported a foreground error";

/** Seeds a Codex ACP v2 task whose prompt emits the exact provider notice + generic failure. */
export async function createCodexPolicyWarningFixture(
  backend: BackendContext,
  apiClient: ApiClient,
  seedData: SeedData,
  command = "/e2e:codex-policy-warning",
) {
  const tracePath = path.join(backend.tmpDir, `codex-policy-${Date.now()}.jsonl`);
  let profileId = "";
  let taskId = "";
  const dispose = async () => {
    try {
      if (taskId) await apiClient.deleteTask(taskId).catch(() => {});
      if (profileId) await apiClient.deleteAgentProfile(profileId, true).catch(() => {});
    } finally {
      fs.rmSync(tracePath, { force: true });
      await backend.restart();
    }
  };
  try {
    await backend.restart({
      KANDEV_MOCK_PROVIDERS: "codex-acp",
    });
    const { agents } = await apiClient.listAgents();
    const agent = agents.find((candidate) => candidate.name === "codex-acp");
    if (!agent) throw new Error("codex-acp mock provider was not registered");
    const profile = await apiClient.createAgentProfile(agent.id, `Codex policy ${Date.now()}`, {
      model: "mock-fast",
      env_vars: [
        { key: "E2E_MOCK_AGENT_ACP_TRACE_FILE", value: tracePath },
        { key: "E2E_MOCK_AGENT_ACP_V2", value: "true" },
      ],
    });
    profileId = profile.id;
    const taskTitle = `Codex policy warning ${Date.now()}`;
    const task = await apiClient.createTaskWithAgent(seedData.workspaceId, taskTitle, profile.id, {
      description: command,
      workflow_id: seedData.workflowId,
      workflow_step_id: seedData.startStepId,
      repository_ids: [seedData.repositoryId],
    });
    taskId = task.id;
    const sessionId = task.session_id ?? (await firstSessionId(apiClient, task.id));
    return { taskId, sessionId, tracePath, taskTitle, dispose };
  } catch (error) {
    try {
      await dispose();
    } catch (cleanupError) {
      console.warn("Codex policy fixture cleanup failed", cleanupError);
    }
    throw error;
  }
}

export async function waitForCodexPolicyWarningTurn(
  apiClient: ApiClient,
  sessionId: string,
  expectedStatuses = 1,
): Promise<void> {
  await pollUntil(
    async () => {
      const { messages } = await apiClient.listSessionMessages(sessionId);
      return messages.filter(
        (message) =>
          message.author_type === "agent" &&
          message.type === "status" &&
          message.metadata?.agent_id === "codex-acp" &&
          message.metadata?.runtime_retained === true &&
          message.metadata?.failure_scope === "turn" &&
          message.content?.includes(CODEX_POLICY_FOREGROUND_ERROR) === true,
      );
    },
    (statuses) => statuses.length >= expectedStatuses,
    180_000,
    "waiting for the retained Codex policy foreground failure",
  );
}

export async function expectCodexPolicyWarning(
  session: SessionPage,
  options: { linkHref?: string } = {},
) {
  const warning = session.activeChat().getByTestId("codex-policy-warning");
  await expect(warning).toHaveCount(1, { timeout: 30_000 });
  await expect(warning).toHaveAttribute("role", "alert");
  await expect(warning).toContainText(CODEX_POLICY_WARNING_NOTICE);
  const link = warning.getByRole("link");
  await expect(link).toHaveAttribute(
    "href",
    options.linkHref ?? "https://platform.openai.com/settings/organization/status-and-access",
  );
  return warning;
}

export async function countUserMessages(apiClient: ApiClient, sessionId: string) {
  const { messages } = await apiClient.listSessionMessages(sessionId);
  return messages.filter((message) => message.author_type === "user").length;
}
