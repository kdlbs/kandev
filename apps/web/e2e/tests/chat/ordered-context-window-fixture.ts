import { randomUUID } from "node:crypto";
import fs from "node:fs";
import path from "node:path";
import { expect, type Page } from "@playwright/test";
import type { SeedData } from "../../fixtures/test-base";
import type { BackendContext } from "../../fixtures/backend";
import type { ApiClient } from "../../helpers/api-client";
import {
  waitForActiveSessionForegroundActivity,
  waitForSessionAgentctlReady,
} from "../../helpers/session-store";
import { SessionPage } from "../../pages/session-page";

export type OrderedContextSample = {
  used: number;
  size: number;
};

type OrderedContextTraceRecord = {
  event: string;
  session_id: string;
  used?: string;
  size?: string;
  at?: string;
};

export type OrderedContextWindowFixture = {
  taskId: string;
  sessionId: string;
  session: SessionPage;
  tracePath: string;
  releaseSample: (index: number) => Promise<void>;
  releaseFinal: () => Promise<void>;
  readContextTrace: () => OrderedContextTraceRecord[];
  dispose: () => Promise<void>;
};

type OrderedContextOptions = {
  title: string;
  samples: OrderedContextSample[];
  finalText?: string;
};

/**
 * Creates a running mock-agent turn whose ACP usage_update samples are
 * released by explicit file gates. Final assistant text stays held until the
 * test releases it, so every browser assertion observes normal session events
 * during an open turn rather than an injected store value.
 */
export async function seedOrderedContextWindowTurn(
  testPage: Page,
  apiClient: ApiClient,
  seedData: SeedData,
  backend: BackendContext,
  options: OrderedContextOptions,
): Promise<OrderedContextWindowFixture> {
  const fixtureId = randomUUID();
  const tracePath = path.join(backend.tmpDir, `ordered-context-${fixtureId}.jsonl`);
  fs.writeFileSync(tracePath, "");
  const gatePaths = options.samples.map((_, index) =>
    path.join(backend.tmpDir, `ordered-context-${fixtureId}-${index}.gate`),
  );
  const finalGate = path.join(backend.tmpDir, `ordered-context-${fixtureId}-final.gate`);
  const lines = options.samples.flatMap((sample, index) => [
    `e2e:await_file(${JSON.stringify(gatePaths[index])})`,
    `e2e:context_window(${sample.used}, ${sample.size})`,
  ]);
  lines.push(
    `e2e:await_file(${JSON.stringify(finalGate)})`,
    `e2e:message(${JSON.stringify(options.finalText ?? "Ordered context final answer.")})`,
  );

  const { agents } = await apiClient.listAgents();
  const agent = agents.find((candidate) => candidate.name === "mock-agent");
  if (!agent) throw new Error("mock-agent was not registered");
  const profile = await apiClient.createAgentProfile(agent.id, `Ordered context ${fixtureId}`, {
    model: "mock-fast",
    auto_fallback: false,
    env_vars: [
      { key: "E2E_MOCK_AGENT_ACP_TRACE_FILE", value: tracePath },
      { key: "E2E_MOCK_AGENT_ACP_V2", value: "true" },
    ],
  });
  const task = await apiClient.createTaskWithAgent(
    seedData.workspaceId,
    options.title,
    profile.id,
    {
      description: lines.join("\n"),
      workflow_id: seedData.workflowId,
      workflow_step_id: seedData.startStepId,
      repository_ids: [seedData.repositoryId],
    },
  );
  if (!task.session_id) throw new Error("ordered context task did not start a session");
  const sessionId = task.session_id;

  await testPage.goto(`/t/${task.id}`);
  const session = new SessionPage(testPage);
  await session.waitForLoad();
  await waitForSessionAgentctlReady(testPage, sessionId);
  await expect(session.agentStatus()).toBeVisible({ timeout: 20_000 });
  await waitForActiveSessionForegroundActivity(testPage, "generating", sessionId);

  return {
    taskId: task.id,
    sessionId,
    session,
    tracePath,
    releaseSample: async (index) => {
      const gatePath = gatePaths[index];
      if (!gatePath) throw new Error(`No ordered context sample gate at index ${index}`);
      await writeGate(gatePath);
    },
    releaseFinal: () => writeGate(finalGate),
    readContextTrace: () => readContextTrace(tracePath),
    dispose: async () => {
      try {
        for (const gatePath of [...gatePaths, finalGate]) await writeGate(gatePath);
      } catch {
        // Task cleanup may already have removed the agent process.
      }
      await apiClient.deleteTask(task.id).catch(() => undefined);
      await apiClient.deleteAgentProfile(profile.id, true).catch(() => undefined);
    },
  };
}

export function readContextTrace(tracePath: string): OrderedContextTraceRecord[] {
  if (!fs.existsSync(tracePath)) return [];
  return fs
    .readFileSync(tracePath, "utf8")
    .split("\n")
    .filter((line) => line.trim() !== "")
    .map((line) => JSON.parse(line) as OrderedContextTraceRecord)
    .filter((record) => record.event === "context_window");
}

export async function expectOrderedContextTrace(
  fixture: Pick<OrderedContextWindowFixture, "tracePath" | "readContextTrace">,
  expected: OrderedContextSample[],
): Promise<void> {
  await expect
    .poll(() => fixture.readContextTrace().length, {
      timeout: 20_000,
      message: "ordered ACP context trace did not record every released sample",
    })
    .toBe(expected.length);
  const trace = fixture.readContextTrace();
  expect(trace.map((record) => ({ used: Number(record.used), size: Number(record.size) }))).toEqual(
    expected,
  );
  for (const record of trace) {
    expect(record.session_id).toBeTruthy();
    expect(record.at).toBeTruthy();
    expect(Number.isNaN(Date.parse(record.at!))).toBe(false);
  }
}

export async function expectPersistedContextWindow(
  apiClient: ApiClient,
  taskId: string,
  sessionId: string,
  expected: OrderedContextSample,
): Promise<void> {
  await expect
    .poll(
      async () => {
        const { session } = await apiClient.getTaskSession(sessionId);
        const metadata = session.metadata as Record<string, unknown> | undefined;
        const window = metadata?.context_window as { used?: number; size?: number } | undefined;
        return window ? { used: window.used, size: window.size } : null;
      },
      {
        timeout: 20_000,
        message: `backend did not persist the ordered context sample for ${taskId}`,
      },
    )
    .toEqual(expected);
}

async function writeGate(gatePath: string): Promise<void> {
  await fs.promises.writeFile(gatePath, "release");
}

export function contextWindowTrigger(page: Page, label: string) {
  return page.getByRole("button", { name: label });
}

export function contextWindowTooltip(page: Page) {
  return page
    .locator('[data-slot="tooltip-content"]:not([data-state="closed"])')
    .filter({ has: page.getByTestId("context-window-usage") });
}

export async function openContextWindowDetails(page: Page, mode: "hover" | "tap", label: string) {
  const trigger = contextWindowTrigger(page, label);
  await expect(trigger).toBeVisible();
  if (mode === "hover") {
    await trigger.hover();
  } else {
    await trigger.tap();
  }
  const tooltip = contextWindowTooltip(page);
  await expect(tooltip.getByTestId("context-window-usage").first()).toBeVisible();
  return tooltip;
}
