import fs from "node:fs";
import path from "node:path";
import { expect, type Page } from "@playwright/test";
import type { ApiClient } from "../../helpers/api-client";
import type { BackendContext } from "../../fixtures/backend";
import type { SeedData } from "../../fixtures/test-base";

type ACPTrace = {
  event: string;
  session_id: string;
  attempt?: string;
};

export type CopilotManagedPluginsFixture = {
  taskId: string;
  sessionId: string;
  tracePath: string;
  dispose: () => Promise<void>;
};

export async function seedCopilotManagedPluginsTask(
  apiClient: ApiClient,
  backend: BackendContext,
  seedData: SeedData,
): Promise<CopilotManagedPluginsFixture> {
  const tracePath = path.join(backend.tmpDir, `copilot-managed-plugins-${Date.now()}.jsonl`);
  let profileId = "";
  let taskId = "";
  const { agents } = await apiClient.listAgents();
  const copilot = agents.find((agent) => agent.name === "copilot-acp");
  if (!copilot) throw new Error("Copilot is unavailable after enabling KANDEV_E2E_MOCK_COPILOT");
  const profile = await apiClient.createAgentProfile(
    copilot.id,
    `Copilot managed plugins ${Date.now().toString(36)}`,
    {
      model: "mock-fast",
      auto_fallback: false,
      env_vars: [
        { key: "E2E_MOCK_AGENT_ACP_TRACE_FILE", value: tracePath },
        { key: "E2E_MOCK_COPILOT_MANAGED_PLUGINS", value: "true" },
      ],
    },
  );
  profileId = profile.id;
  const dispose = async () => {
    if (taskId) await apiClient.deleteTask(taskId).catch(() => undefined);
    if (profileId) await apiClient.deleteAgentProfile(profileId, true).catch(() => undefined);
    fs.rmSync(tracePath, { force: true });
  };

  try {
    const task = await apiClient.createTaskWithAgent(
      seedData.workspaceId,
      "Copilot managed plugin warning",
      profile.id,
      {
        description: "/e2e:copilot-managed-plugins-setup",
        workflow_id: seedData.workflowId,
        workflow_step_id: seedData.startStepId,
        repository_ids: [seedData.repositoryId],
      },
    );
    taskId = task.id;
    if (!task.session_id) throw new Error("Copilot managed plugin task has no session ID");
    return { taskId: task.id, sessionId: task.session_id, tracePath, dispose };
  } catch (error) {
    await dispose();
    throw error;
  }
}

export function readCopilotManagedPluginsTrace(tracePath: string): ACPTrace[] {
  if (!fs.existsSync(tracePath)) return [];
  return fs
    .readFileSync(tracePath, "utf8")
    .split("\n")
    .filter(Boolean)
    .map((line) => JSON.parse(line) as ACPTrace);
}

export async function markCopilotManagedPluginsSessionRead(
  apiClient: ApiClient,
  sessionId: string,
): Promise<void> {
  const { messages } = await apiClient.listSessionMessages(sessionId);
  const latest = messages[messages.length - 1];
  if (!latest) throw new Error("Copilot managed plugin session has no message to mark read");
  const response = await apiClient.rawRequest(
    "POST",
    `/api/v1/task-sessions/${sessionId}/mark-read`,
    { message_id: latest.id },
  );
  if (!response.ok) {
    throw new Error(`mark Copilot managed plugin session read: ${response.status}`);
  }
}

export async function waitForCopilotManagedPluginsDelivery(
  apiClient: ApiClient,
  tracePath: string,
  fixture: CopilotManagedPluginsFixture,
): Promise<void> {
  await expect
    .poll(
      () =>
        readCopilotManagedPluginsTrace(tracePath).filter(
          (record) => record.event === "copilot_managed_plugins_warning",
        ).length,
      { timeout: 45_000, message: "Waiting for both mock Copilot warning frames" },
    )
    .toBe(2);
  await expect
    .poll(
      async () => {
        const { session } = await apiClient.getTaskSession(fixture.sessionId);
        return (session as { copilot_managed_plugins_warning_at?: string })
          .copilot_managed_plugins_warning_at;
      },
      { timeout: 45_000, message: "Waiting for the committed Copilot warning timestamp" },
    )
    .toBeTruthy();
}

export async function warningTextContrast(page: Page): Promise<number> {
  return page
    .getByTestId("copilot-managed-plugins-warning")
    .locator("p")
    .first()
    .evaluate((element) => {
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

export async function expectNoCopilotWarningMessages(
  apiClient: ApiClient,
  sessionId: string,
): Promise<void> {
  const { messages } = await apiClient.listSessionMessages(sessionId);
  expect(
    messages.some((message) =>
      message.content.includes("plugins required by your organization admin"),
    ),
  ).toBe(false);
}
