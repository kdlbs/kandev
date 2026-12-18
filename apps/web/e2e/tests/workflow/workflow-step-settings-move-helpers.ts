import type { Page } from "@playwright/test";
import { expect } from "../../fixtures/test-base";
import type { SeedData } from "../../fixtures/test-base";
import type { ApiClient } from "../../helpers/api-client";

export const MOVE_PROFILE_NAME = "Move QA";
export const MOVE_MODEL_ID = "mock-smart";

/** Creates a second profile on the seeded profile's agent for a one-off move. */
export async function createMoveProfile(apiClient: ApiClient, seedData: SeedData) {
  const { agents } = await apiClient.listAgents();
  const agent = agents.find((candidate) =>
    candidate.profiles?.some((profile) => profile.id === seedData.agentProfileId),
  );
  if (!agent) throw new Error("seeded agent profile has no owning agent");
  return apiClient.createAgentProfile(agent.id, MOVE_PROFILE_NAME, { model: "mock-fast" });
}

export async function expandStepSettings(page: Page): Promise<void> {
  await page.getByTestId("workflow-move-step-settings-toggle").click();
  await expect(page.getByTestId("workflow-move-agent-profile")).toBeVisible();
}

export async function chooseMoveProfile(page: Page, name: string): Promise<void> {
  await page.getByTestId("workflow-move-agent-profile").click();
  await page.getByRole("option", { name, exact: true }).click();
  await expect(page.getByTestId("workflow-move-agent-profile")).toContainText(name);
}

/** Picks a model in the shared model settings picker inside Step settings. */
export async function chooseMoveModel(page: Page, label: RegExp): Promise<void> {
  const field = page.getByTestId("workflow-move-model");
  await expect(page.getByTestId("model-config-resolution-loading")).toBeHidden({
    timeout: 15_000,
  });
  const settings = field.getByRole("button", { name: /^Settings for / });
  await settings.click();
  const option = page.getByRole("option", { name: label });
  await expect(option).toBeVisible({ timeout: 10_000 });
  await option.click({ force: true });
  await expect(settings).toContainText(label, { timeout: 15_000 });
  if ((await settings.getAttribute("aria-expanded")) === "true") {
    await page.keyboard.press("Escape");
  }
  await expect(settings).toHaveAttribute("aria-expanded", "false");
}

/** Session on the given profile, once it exists. */
export async function waitForProfileSession(
  apiClient: ApiClient,
  taskId: string,
  profileId: string,
): Promise<string> {
  let sessionId = "";
  await expect
    .poll(
      async () => {
        const { sessions } = await apiClient.listTaskSessions(taskId);
        sessionId = sessions.find((session) => session.agent_profile_id === profileId)?.id ?? "";
        return sessionId;
      },
      { timeout: 30_000, message: `waiting for a session on profile ${profileId}` },
    )
    .not.toBe("");
  return sessionId;
}

export async function sessionRuntimeModel(
  apiClient: ApiClient,
  sessionId: string,
): Promise<string | undefined> {
  const { session } = await apiClient.getTaskSession(sessionId);
  const metadata = (session as { metadata?: Record<string, unknown> }).metadata;
  const overrides = metadata?.runtime_config_overrides as { model?: string } | undefined;
  return overrides?.model;
}

/** Model the session records as its original configuration. */
export async function sessionOriginalModel(
  apiClient: ApiClient,
  sessionId: string,
): Promise<string | undefined> {
  const { session } = await apiClient.getTaskSession(sessionId);
  const metadata = (session as { metadata?: Record<string, unknown> }).metadata;
  const original = metadata?.original_effective_config as { model?: string } | undefined;
  return original?.model;
}
