import fs from "node:fs";
import path from "node:path";
import { expect, type Locator, type Page } from "@playwright/test";
import type { ApiClient } from "../../helpers/api-client";
import type { BackendContext } from "../../fixtures/backend";
import type { SeedData } from "../../fixtures/test-base";
import type { PrAssetCapture } from "../../helpers/pr-asset-capture";

type ACPTrace = {
  event: string;
  session_id: string;
  attempt?: string;
};

export type CopilotSkillBudgetFixture = {
  taskId: string;
  sessionId: string;
  tracePath: string;
  signalPath: string;
  setupSignalPath: string;
  dispose: () => Promise<void>;
};

export const COPILOT_SKILL_BUDGET_FIRST_TEXT =
  "4 of 4 skills exceeded the 100-character skill prompt budget and were partially or completely redacted.";
export const COPILOT_SKILL_BUDGET_LATER_TEXT =
  "3 of 4 skills exceeded the 450-character skill prompt budget and were partially or completely redacted.";
export const COPILOT_CONNECTOR_WARNING_TEXT =
  "Connected Connectors could not be loaded; existing local and self-hosted MCP servers remain available.";

async function getSkillBudgetNotice(apiClient: ApiClient, sessionId: string) {
  const { session } = await apiClient.getTaskSession(sessionId);
  return session.session_notices?.find((notice) => notice.condition === "skill_budget");
}

async function getConnectorWarning(apiClient: ApiClient, sessionId: string) {
  const { session } = await apiClient.getTaskSession(sessionId);
  return session.session_notices?.find((notice) => notice.title === COPILOT_CONNECTOR_WARNING_TEXT);
}

export async function seedCopilotSkillBudgetTask(
  apiClient: ApiClient,
  backend: BackendContext,
  seedData: SeedData,
): Promise<CopilotSkillBudgetFixture> {
  const tracePath = path.join(backend.tmpDir, `copilot-skill-budget-${Date.now()}.jsonl`);
  const signalPath = path.join(backend.tmpDir, `copilot-skill-budget-${Date.now()}.signal`);
  const setupSignalPath = path.join(
    backend.tmpDir,
    `copilot-skill-budget-${Date.now()}.setup.signal`,
  );
  let profileId = "";
  let taskId = "";
  const { agents } = await apiClient.listAgents();
  const copilot = agents.find((agent) => agent.name === "copilot-acp");
  if (!copilot) throw new Error("Copilot is unavailable after enabling KANDEV_E2E_MOCK_COPILOT");
  const profile = await apiClient.createAgentProfile(
    copilot.id,
    `Copilot skill budget ${Date.now().toString(36)}`,
    {
      model: "mock-fast",
      auto_fallback: false,
      env_vars: [
        { key: "E2E_MOCK_AGENT_ACP_TRACE_FILE", value: tracePath },
        { key: "E2E_MOCK_COPILOT_SKILL_BUDGET", value: "true" },
        { key: "E2E_MOCK_COPILOT_SKILL_BUDGET_SIGNAL", value: signalPath },
        { key: "E2E_MOCK_COPILOT_SKILL_BUDGET_SETUP_SIGNAL", value: setupSignalPath },
      ],
    },
  );
  profileId = profile.id;
  const dispose = async () => {
    if (taskId) await apiClient.deleteTask(taskId).catch(() => undefined);
    if (profileId) await apiClient.deleteAgentProfile(profileId, true).catch(() => undefined);
    fs.rmSync(tracePath, { force: true });
    fs.rmSync(signalPath, { force: true });
    fs.rmSync(setupSignalPath, { force: true });
  };

  try {
    const task = await apiClient.createTaskWithAgent(
      seedData.workspaceId,
      "Copilot skill budget warning",
      profile.id,
      {
        description: "/e2e:copilot-skill-budget-setup",
        workflow_id: seedData.workflowId,
        workflow_step_id: seedData.startStepId,
        repository_ids: [seedData.repositoryId],
      },
    );
    taskId = task.id;
    if (!task.session_id) throw new Error("Copilot skill budget task has no session ID");
    return {
      taskId: task.id,
      sessionId: task.session_id,
      tracePath,
      signalPath,
      setupSignalPath,
      dispose,
    };
  } catch (error) {
    await dispose();
    throw error;
  }
}

export function readCopilotSkillBudgetTrace(tracePath: string): ACPTrace[] {
  if (!fs.existsSync(tracePath)) return [];
  return fs
    .readFileSync(tracePath, "utf8")
    .split("\n")
    .filter(Boolean)
    .map((line) => JSON.parse(line) as ACPTrace);
}

export async function markCopilotSkillBudgetSessionRead(
  apiClient: ApiClient,
  sessionId: string,
): Promise<void> {
  const { messages } = await apiClient.listSessionMessages(sessionId);
  const latest = messages[messages.length - 1];
  if (!latest) throw new Error("Copilot skill budget session has no message to mark read");
  const response = await apiClient.rawRequest(
    "POST",
    `/api/v1/task-sessions/${sessionId}/mark-read`,
    { message_id: latest.id },
  );
  if (!response.ok) {
    throw new Error(`mark Copilot skill budget session read: ${response.status}`);
  }
}

export async function waitForCopilotSkillBudgetStartup(
  apiClient: ApiClient,
  tracePath: string,
  fixture: CopilotSkillBudgetFixture,
): Promise<void> {
  await expect
    .poll(
      () =>
        readCopilotSkillBudgetTrace(tracePath).filter(
          (record) => record.event === "copilot_skill_budget_startup",
        ).length,
      { timeout: 45_000, message: "Waiting for the startup skill budget pair" },
    )
    .toBe(1);
  await expect
    .poll(() => getConnectorWarning(apiClient, fixture.sessionId), {
      timeout: 45_000,
      message: "Waiting for the startup connector warning to commit",
    })
    .toMatchObject({
      first_at: expect.any(String),
      title: COPILOT_CONNECTOR_WARNING_TEXT,
      revision: 0,
    });
  await expect
    .poll(() => getSkillBudgetNotice(apiClient, fixture.sessionId), {
      timeout: 45_000,
      message: "Waiting for the startup warning to commit",
    })
    .toMatchObject({
      first_at: expect.any(String),
      description: expect.stringContaining("100-character"),
      revision: 0,
    });
}

/** Release the idle reports only after the startup warning has committed. */
export function signalCopilotSkillBudgetIdle(fixture: CopilotSkillBudgetFixture): void {
  fs.writeFileSync(fixture.signalPath, "idle\n");
}

export function signalCopilotSkillBudgetSetupReply(fixture: CopilotSkillBudgetFixture): void {
  fs.writeFileSync(fixture.setupSignalPath, "ready\n");
}

export async function waitForCopilotSkillBudgetDelivery(
  apiClient: ApiClient,
  tracePath: string,
  fixture: CopilotSkillBudgetFixture,
): Promise<void> {
  await expect
    .poll(
      () => {
        const trace = readCopilotSkillBudgetTrace(tracePath);
        return {
          startup: trace.filter((record) => record.event === "copilot_skill_budget_startup").length,
          idle: trace.filter((record) => record.event === "copilot_skill_budget_idle").length,
        };
      },
      { timeout: 60_000, message: "Waiting for the mock Copilot skill budget pairs" },
    )
    .toEqual({ startup: 1, idle: 2 });
  await expect
    .poll(() => getSkillBudgetNotice(apiClient, fixture.sessionId), {
      timeout: 60_000,
      message: "Waiting for the committed Copilot skill budget snapshot",
    })
    .toMatchObject({
      first_at: expect.any(String),
      description: expect.stringContaining("450-character"),
      revision: 1,
    });
}

export async function expectNoCopilotSkillBudgetEchoes(
  apiClient: ApiClient,
  sessionId: string,
): Promise<void> {
  const { messages } = await apiClient.listSessionMessages(sessionId);
  expect(messages.some((message) => message.content.includes("Warning: "))).toBe(false);
}

export function copilotConnectorWarning(chat: Locator): Locator {
  return chat.getByTestId("copilot-connector-warning");
}

// @covers AC-AGENTS-ACP-SESSION-EVENTS-003.14, AC-AGENTS-ACP-SESSION-EVENTS-003.15
export async function checkConnectorDisclosure(
  chat: Locator,
  mobile: boolean,
  capture: PrAssetCapture,
) {
  const row = copilotConnectorWarning(chat);
  const toggle = row.getByRole("button");
  await expect(toggle).toHaveAttribute("aria-expanded", "false");
  await expect(toggle).toContainText("Show details");
  await expect(row.locator("svg")).toHaveCSS(
    "color",
    await toggle.evaluate((el) => getComputedStyle(el).color),
  );
  await capture.screenshot("connector-collapsed");
  if (mobile) {
    expect((await toggle.boundingBox())?.height).toBeGreaterThanOrEqual(44);
    await toggle.tap();
  } else {
    await toggle.press("Enter");
  }
  await expect(toggle).toHaveAttribute("aria-expanded", "true");
  await expect(toggle).toContainText("Hide details");
  await expect(row).toContainText("GitHub-managed connectors");
  await expect(row).toContainText("Local and self-hosted MCP servers remain available.");
  await expect(row).toContainText("Copilot didn't report which connectors were affected.");
  await capture.screenshot("connector-expanded");
  if (mobile) await toggle.tap();
  else await toggle.click();
  await expect(toggle).toHaveAttribute("aria-expanded", "false");
  await expect(row.getByText(/GitHub-managed connectors/)).toBeHidden();
}

export async function expectCopilotSkillBudgetWarningBeforeSetupReply(
  chat: Locator,
): Promise<void> {
  const setupReply = "Copilot skill budget fixture ready.";
  const connector = copilotConnectorWarning(chat);
  const warning = chat.getByTestId("copilot-skill-budget-warning");
  const reply = chat.getByText(setupReply, { exact: true });
  await expect(connector).toHaveCount(1);
  await expect(connector).toContainText("Some Copilot connectors are unavailable");
  await expect(connector.getByRole("button")).toHaveAttribute("aria-expanded", "false");
  await expect(warning.or(reply)).toHaveText([/Copilot skill prompt budget warning/, setupReply]);
  const chronological = await chat.evaluate(
    (root, selectors) => {
      const connectorRow = root.querySelector('[data-testid="copilot-connector-warning"]');
      const skillWarning = root.querySelector('[data-testid="copilot-skill-budget-warning"]');
      const setupReplyRow = Array.from(
        root.querySelectorAll('[data-agent-message-body="true"]'),
      ).find((message) => message.textContent?.trim() === selectors.setupReply);
      if (!connectorRow || !skillWarning || !setupReplyRow) return false;
      const follows = Node.DOCUMENT_POSITION_FOLLOWING;
      return (
        Boolean(connectorRow.compareDocumentPosition(skillWarning) & follows) &&
        Boolean(skillWarning.compareDocumentPosition(setupReplyRow) & follows)
      );
    },
    {
      setupReply,
    },
  );
  expect(chronological).toBe(true);
}

export async function skillBudgetWarningContrast(page: Page): Promise<number> {
  return noticeTextContrast(page.getByTestId("copilot-skill-budget-warning").locator("p").last());
}

export async function noticeTextContrast(text: Locator): Promise<number> {
  return text.evaluate((element) => {
    const canvas = document.createElement("canvas");
    canvas.width = canvas.height = 1;
    const context = canvas.getContext("2d", { willReadFrequently: true });
    if (!context) throw new Error("Canvas color conversion is unavailable");
    const parse = (color: string): [number, number, number, number] => {
      context.clearRect(0, 0, 1, 1);
      context.fillStyle = color;
      context.fillRect(0, 0, 1, 1);
      const [red, green, blue, alpha] = context.getImageData(0, 0, 1, 1).data;
      return [red, green, blue, alpha / 255];
    };
    const blend = (
      foreground: [number, number, number, number],
      background: [number, number, number],
    ): [number, number, number] => [
      foreground[0] * foreground[3] + background[0] * (1 - foreground[3]),
      foreground[1] * foreground[3] + background[1] * (1 - foreground[3]),
      foreground[2] * foreground[3] + background[2] * (1 - foreground[3]),
    ];
    const ancestors: Element[] = [];
    let parent: Element | null = element;
    while (parent) {
      ancestors.push(parent);
      parent = parent.parentElement;
    }
    let background: [number, number, number] = [255, 255, 255];
    for (const ancestor of ancestors.reverse()) {
      background = blend(parse(getComputedStyle(ancestor).backgroundColor), background);
    }
    const foreground = parse(getComputedStyle(element).color);
    const linear = (value: number) => {
      const channel = value / 255;
      return channel <= 0.04045 ? channel / 12.92 : ((channel + 0.055) / 1.055) ** 2.4;
    };
    const luminance = (rgb: [number, number, number]) =>
      0.2126 * linear(rgb[0]) + 0.7152 * linear(rgb[1]) + 0.0722 * linear(rgb[2]);
    const textLuminance = luminance(blend(foreground, background));
    const backgroundLuminance = luminance(background);
    return (
      (Math.max(textLuminance, backgroundLuminance) + 0.05) /
      (Math.min(textLuminance, backgroundLuminance) + 0.05)
    );
  });
}
