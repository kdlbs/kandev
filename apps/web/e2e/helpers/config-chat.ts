import { type Locator, type Page, expect } from "@playwright/test";

export async function openConfigChatPopover(page: Page): Promise<Locator> {
  const fab = page.getByRole("button", { name: "Configuration Chat" });
  await expect(fab).toBeVisible({ timeout: 10_000 });
  await fab.click();
  const popover = page.getByTestId("config-chat-popover");
  await expect(popover).toBeVisible({ timeout: 10_000 });
  await expect(page.getByRole("dialog", { name: "Quick Chat" })).not.toBeVisible();
  return popover;
}

export async function openConfigChatFromSettings(page: Page): Promise<Locator> {
  const pageErrors: string[] = [];
  page.on("pageerror", (error) => pageErrors.push(error.message));
  await page.goto("/settings/agents");
  await page.waitForLoadState("networkidle");
  expect(pageErrors, "settings page should render without client errors").toEqual([]);
  return openConfigChatPopover(page);
}

type StartedConfigChat = { sessionId: string; taskId: string };

/** Starts a config chat from the setup form and returns the created session. */
export async function startConfigChat(dialog: Locator, prompt: string): Promise<StartedConfigChat> {
  const started = dialog
    .page()
    .waitForResponse(
      (response) =>
        response.request().method() === "POST" &&
        /\/api\/v1\/workspaces\/[^/]+\/config-chat$/.test(new URL(response.url()).pathname) &&
        response.ok(),
      { timeout: 15_000 },
    );
  const setup = dialog.getByTestId("config-chat-setup");
  await expect(setup).toBeVisible({ timeout: 10_000 });
  await expect(setup.getByText(/repositories/i)).toHaveCount(0);
  const input = setup.getByPlaceholder("Ask anything about your configuration...");
  await input.fill(prompt);
  await setup.getByRole("button", { name: "Start configuration chat" }).click();
  const response = await started;
  await expect(setup).not.toBeVisible({ timeout: 15_000 });
  await expect(dialog.getByTestId("chat-input-editor")).toBeVisible({ timeout: 15_000 });
  const body = (await response.json()) as { session_id?: string; task_id?: string };
  if (!body.session_id || !body.task_id) {
    throw new Error("config chat start response omitted the session identity");
  }
  return { sessionId: body.session_id, taskId: body.task_id };
}
